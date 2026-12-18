# Nexus Gateway

O Nexus Gateway é um proxy reverso escrito em Go que centraliza o acesso a microsserviços. Ele recebe requisições HTTP, aplica as regras de acesso da rota e encaminha cada chamada para uma instância saudável do serviço de destino.

Por exemplo, ao consultar `/api/orders/42`, o cliente só precisa conhecer o endereço do gateway. O gateway escolhe qual réplica de pedidos vai atender à requisição e devolve a resposta ao cliente.

## Arquitetura

O ambiente local usa Docker Compose para executar duas instâncias do gateway, duas réplicas do serviço de pedidos, um serviço de catálogo e um Redis. O Prometheus coleta as métricas das duas instâncias e o Grafana exibe o histórico. Os serviços de pedidos e catálogo são simulados e retornam dados de demonstração.

```mermaid
flowchart LR
    C[Cliente HTTP] -->|8080 ou 8082| G

    subgraph G["Nexus Gateway · 2 instâncias"]
        R[Identificação e roteamento] -->|Rota pública| B[Seleção e proteção por circuito]
        R -->|Rota protegida| A[Validação da chave]
        A --> Q[Controle de cota]
        Q -->|Chamada autorizada| B
    end

    Q <-->|Cota compartilhada| D[(Redis)]
    Y[Configuração YAML] -.-> R

    subgraph S["Microsserviços"]
        P1[Pedidos · orders]
        P2[Pedidos · orders-b]
        K[Catálogo · catalog]
    end

    B --> P1
    B --> P2
    B --> K

    M[Prometheus] -.->|Coleta em /metrics| G
    F[Grafana] -->|Consulta| M

    classDef gateway fill:#211d3c,stroke:#a78bfa,color:#f5f3ff
    classDef service fill:#102b49,stroke:#60a5fa,color:#eff6ff
    classDef data fill:#352112,stroke:#fb923c,color:#fff7ed
    class R,A,Q,B gateway
    class P1,P2,K service
    class D,Y data
```

O cliente escolhe a qual gateway se conectar. Cada gateway distribui as requisições entre as réplicas disponíveis do serviço de destino. Os dois consultam o mesmo Redis, por isso trocar de gateway não renova a cota do cliente.

## Rotas

| Prefixo | Acesso | Destino |
| --- | --- | --- |
| `/api/orders` | Público | `orders` e `orders-b`, em alternância |
| `/api/catalog` | Público | `catalog` |
| `/api/private` | Chave de API e cota compartilhada | `catalog` |

### Roteamento e disponibilidade

O gateway escolhe o prefixo mais específico que corresponde a segmentos completos do caminho. Assim, `/api/orders/42` corresponde a `/api/orders`, enquanto `/api/orders-old` retorna `404`.

A cada dois segundos, o gateway consulta `/healthz` nos serviços. O algoritmo *round robin* alterna entre as instâncias que passaram na última verificação. Se uma réplica falhar, ela sai da rotação até voltar a responder com sucesso. Se todas as réplicas da rota estiverem indisponíveis, o gateway retorna `503`.

Cada requisição recebe um `X-Request-ID`. Esse identificador aparece na resposta e nos logs em JSON, junto com o método HTTP, o código de resposta e a duração da chamada.

### Proteção contra falhas

Um serviço pode responder normalmente em `/healthz` e ainda falhar ao processar pedidos. Por isso, cada gateway também acompanha o resultado das chamadas reais com um *circuit breaker* por destino. Rotas que apontam para a mesma origem compartilham esse circuito.

| Estado | Comportamento |
| --- | --- |
| Fechado | Aceita chamadas. Três falhas consecutivas abrem o circuito. |
| Aberto | Durante dez segundos, o gateway ignora esse destino e procura outra instância disponível. |
| Semiaberto | A próxima chamada testa o destino. Se funcionar, o circuito fecha. Se falhar, começa uma nova pausa de dez segundos. |

Erros de transporte, tempo limite excedido e respostas HTTP 5xx contam como falhas. Se não houver destino disponível, o gateway retorna `503`. As verificações de saúde e a prontidão são independentes do circuito.

Para `GET` e `HEAD` sem corpo, o gateway pode tentar outra instância uma única vez após erro de conexão ou resposta `502`, `503` ou `504`. Uma resposta com `Retry-After` impede a repetição. As duas tentativas compartilham o prazo da rota, o identificador da requisição e o mesmo crédito de cota. O gateway não repete operações como `POST`.

### Cabeçalhos HTTP

O gateway descarta os cabeçalhos de encaminhamento recebidos e gera `X-Forwarded-For` e `X-Forwarded-Proto` a partir da conexão direta. Ele remove os campos específicos de cada conexão nos dois sentidos. Esta versão não encaminha campos enviados após o corpo (*trailers*) nem aceita troca de protocolo, como WebSocket.

### Autenticação e limite de requisições

Na rota protegida, o gateway calcula o hash SHA-256 da chave recebida em `X-API-Key` e o compara em tempo constante com o valor configurado. O gateway remove a chave antes de encaminhar a requisição. Chaves ausentes, duplicadas ou inválidas resultam em `401`.

O controle de cota usa o algoritmo *token bucket*. Na configuração de exemplo, a rota começa com três créditos e recupera um a cada dez segundos, até o máximo de três. Cada chamada autorizada consome um crédito.

Um [script Lua](internal/ratelimit/bucket.lua) consulta e atualiza o saldo em uma única operação atômica no Redis. Isso impede que dois gateways gastem o mesmo crédito simultaneamente. Quando a cota acaba, o gateway retorna `429` e informa no cabeçalho `Retry-After` quantos segundos aguardar. Se o Redis ficar indisponível, as rotas protegidas retornam `503` e as públicas continuam funcionando.

### Configuração

O arquivo [configs/compose.yaml](configs/compose.yaml) define os prefixos, os destinos, o tempo limite e as regras de acesso. Cada gateway valida as alterações e substitui a tabela de rotas de uma só vez, sem reiniciar. Se a nova configuração for inválida, a anterior permanece ativa.

## Execução local

Use o Docker Desktop com contêineres Linux no Windows ou WSL2, ou o Docker Engine com Compose v2 no Linux. Na raiz do projeto, execute o comando abaixo.

```sh
docker compose up --build -d
```

<details>
<summary>Compilação com dependências locais</summary>

Se o Docker não conseguir validar o certificado do servidor de módulos Go, use o Go 1.27.5 em uma máquina de confiança para preparar as dependências. A imagem base do Go ainda precisa estar disponível.

```sh
go mod download
go mod verify
go mod vendor
docker compose build --build-arg DEPS=offline
docker compose up -d --no-build
```

</details>

| Instância | API | Administração |
| --- | --- | --- |
| `gateway` | `127.0.0.1:8080` | `127.0.0.1:8081` |
| `gateway-b` | `127.0.0.1:8082` | `127.0.0.1:8083` |

Nas portas administrativas, `/healthz` indica se o processo responde. Já `/readyz` verifica se cada rota tem ao menos uma instância saudável e se o Redis está acessível quando há rotas protegidas.

### Exemplos de uso

Execute as duas primeiras chamadas em sequência para observar a alternância entre `orders` e `orders-b`. No Windows PowerShell, use `curl.exe` no lugar de `curl`.

```sh
curl http://127.0.0.1:8080/api/orders/42
curl http://127.0.0.1:8080/api/orders/42
curl -i -H "X-API-Key: nexus-demo" http://127.0.0.1:8082/api/private
curl http://127.0.0.1:8081/readyz
```

Para consultar os logs e encerrar o ambiente, use os comandos abaixo.

```sh
docker compose logs gateway gateway-b
docker compose down
```

## Monitoramento

O [painel do Grafana](http://127.0.0.1:3000/d/nexus/nexus-gateway) mostra as réplicas que respondem à coleta, o tráfego, os códigos HTTP, a latência p95 e as chamadas em andamento. O [Prometheus](http://127.0.0.1:9090) consulta `/metrics` nas portas administrativas a cada cinco segundos. As portas indicadas aqui são as padrão. O arquivo [`.env.example`](.env.example) lista as opções de configuração local. Se houver um `.env` personalizado, consulte as portas em uso com `docker compose ps`.

![Painel do Grafana durante os testes com 50, 200 e 500 clientes virtuais](docs/grafana.png)

A captura mostra a rodada final do k6. O painel abre nos últimos cinco minutos. Para examinar um teste anterior, selecione o intervalo correspondente no Grafana. O histórico fica no volume `prometheus-data` do projeto Compose e sobrevive a `docker compose down` seguido de `docker compose up -d`. Mantenha o mesmo nome de projeto. A opção `down -v` apaga o volume. A retenção do Prometheus é limitada e os contadores dos gateways reiniciam com os processos.

O OpenTelemetry propaga o contexto W3C de rastreamento. O serviço simulado devolve `traceparent` e o gateway registra `trace_id` nos logs. O ambiente não inclui um servidor para armazenar traces. Os percentis do k6 e as amostras de CPU estão no [relatório de desempenho](benchmarks/README.md).

## Testes

```sh
go vet ./...
go test ./...
go test -race ./...
```

Os [testes de resiliência](tests/integration/resilience_test.go) simulam falhas de serviços, verificam a recuperação após dez segundos e validam os limites de repetição e a filtragem de cabeçalhos.

O teste de cota distribuída requer a variável `TEST_REDIS_ADDR` com o endereço de um Redis dedicado a testes. Sem essa variável, a suíte pula esse caso. O detector de condições de corrida requer uma plataforma compatível, cgo e um compilador C.

### Simulação de falhas

Com o ambiente ativo, execute `./demo/fault.ps1` no PowerShell do Windows. O script interrompe as réplicas de pedidos em sequência, verifica se a segunda assume o tráfego, confirma a resposta 503 quando ambas estão fora e inicia as duas novamente. A execução afeta temporariamente a rota de pedidos.

### Desempenho

No teste local de 20 segundos com 500 clientes virtuais, uma réplica do gateway processou em média 19.964 requisições por segundo na rota pública do catálogo, com p95 de 54,31 ms e sem erros HTTP registrados pelo k6. O [relatório completo](benchmarks/README.md) compara o acesso direto e o intermediado, incluindo os erros da primeira rodada e o ajuste de conexões.

## Limitações do ambiente local

O Grafana permite visualização anônima na rede local do Compose e pela porta publicada em loopback. A chave `nexus-demo` é pública e serve apenas para demonstração. O ambiente usa HTTP sem TLS e um Redis sem persistência. Reiniciar o Redis redefine as cotas. As portas publicadas ficam restritas à máquina local, mas os contêineres da rede do Compose conseguem acessar o Redis e as interfaces administrativas.

[Decisões de arquitetura](docs/adr/) · [Plano de implementação](TASKS.md) · [Licença MIT](LICENSE)
