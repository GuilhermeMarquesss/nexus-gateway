# Desempenho local do Nexus Gateway

Medições de 18/12/2026. O k6 fez chamadas GET contínuas para `/api/catalog`, primeiro no serviço de catálogo e depois pela réplica `gateway`. A rota é pública e usa apenas uma instância de catálogo. A medição inclui o custo dos logs e das métricas do gateway. A rota protegida com Redis não faz parte deste ensaio.

## Resultado após o ajuste

| Caminho | Clientes | Req/s | p50 ms | p95 ms | p99 ms | Erros HTTP | CPU |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Direto | 50 | 60374 | 0.52 | 2.18 | 3.93 | 0.000% | 318.3% |
| Gateway | 50 | 14585 | 3.00 | 7.04 | 9.69 | 0.000% | 523.8% |
| Direto | 200 | 57645 | 2.17 | 9.35 | 15.07 | 0.000% | 316.6% |
| Gateway | 200 | 19729 | 8.73 | 22.01 | 29.35 | 0.000% | 547.9% |
| Direto | 500 | 62052 | 4.74 | 18.31 | 32.59 | 0.000% | 298.0% |
| Gateway | 500 | 19964 | 21.65 | 54.31 | 72.42 | 0.000% | 583.4% |

O gateway atendeu 1.086.229 chamadas nessa rodada sem erros HTTP detectados pelo k6. De 200 para 500 clientes, a vazão cresceu pouco e o p95 passou de 22,01 ms para 54,31 ms. O aumento da concorrência elevou a latência sem ganho proporcional de vazão.

![Grafana durante a segunda rodada](../docs/grafana.png)

Os intervalos entre os picos correspondem aos testes diretos e à preparação dos contêineres. O painel calcula taxas em janelas de 30 segundos e estima o p95 com um histograma. A tabela usa as durações do k6. Os cartões de contagem exibem totais desde a inicialização dos processos.

## Diagnóstico da primeira rodada

| Caminho | Clientes | Req/s | p50 ms | p95 ms | p99 ms | Erros HTTP | CPU |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Direto | 50 | 56258 | 0.56 | 2.38 | 4.08 | 0.000% | 318.0% |
| Gateway | 50 | 20956 | 1.19 | 7.03 | 21.77 | 89.642% | 522.9% |
| Direto | 200 | 56351 | 2.33 | 9.65 | 15.67 | 0.000% | 313.9% |
| Gateway | 200 | 36803 | 3.37 | 15.91 | 25.15 | 99.984% | 396.6% |
| Direto | 500 | 54643 | 5.58 | 21.69 | 37.51 | 0.000% | 294.5% |
| Gateway | 500 | 23317 | 8.95 | 53.05 | 233.54 | 90.952% | 778.2% |

A vazão inclui respostas de erro. Na primeira execução com 50 clientes, 419.176 chamadas pelo gateway produziram 43.420 respostas 200, 22 respostas 502 e 375.734 respostas 503. Rejeições rápidas aumentaram o número de chamadas concluídas por segundo.

Durante a investigação, o contêiner do gateway tinha 28.229 sockets em TIME_WAIT e uma faixa de 28.232 portas efêmeras. Essa observação é compatível com pressão sobre as portas de saída. Ela não demonstra sozinha a causa de cada erro. O [transporte HTTP](../internal/proxy/transport.go) passou a manter até 512 conexões ociosas por origem e 1.024 no total. Os seis cenários foram repetidos com o mesmo script. Para reproduzir a configuração inicial em uma cópia de teste, remova as duas atribuições de limites do transporte e reconstrua a imagem.

## Ambiente e reprodução

- AMD Ryzen 5 5500, Docker Desktop no Windows, Docker Engine 25.0.3 com 12 CPUs lógicas e 7,70 GiB de memória disponível para o ambiente Linux.
- Go 1.27.5, k6 2.4.0, Prometheus 3.17.0 e Grafana 13.4.0. Gerador de carga, serviços e monitoramento na mesma máquina.
- Cada cenário durou 20 segundos, sem pausa entre chamadas, sem aquecimento separado e com uma execução por combinação em cada rodada. As respostas dos serviços são sintéticas.
- CPU é a média de três amostras de `docker stats`, somando catálogo e gateway no caminho intermediado e apenas catálogo no direto. 100% equivale a uma CPU lógica. O valor exclui o gerador de carga, os demais contêineres e o sistema operacional.
- As latências usam `http_req_duration`. A taxa de erros usa `http_req_failed`. Os [resultados em JSON](results.json) incluem contagens e valores sem arredondamento. O campo errorRate é uma fração.

Com o ambiente iniciado conforme o [README](../README.md), execute na raiz pelo PowerShell. O teste pode ocupar boa parte da CPU e gerar muitos logs durante alguns minutos.

```powershell
./benchmarks/run.ps1
```

O script usa a rede do Compose, executa o k6 em contêineres temporários e imprime uma linha JSON por cenário. As medições são específicas deste ambiente e não estabelecem capacidade de produção.
