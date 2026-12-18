# Run from the project root after docker compose up.
$ErrorActionPreference = 'Stop'
$catalog = docker compose ps -q catalog
$gateway = docker compose ps -q gateway
if (!$catalog -or !$gateway) { throw 'Start the Compose stack first' }
$network = docker inspect $gateway --format '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}}{{end}}'
$image = 'grafana/k6@sha256:3d8e5c7f1d53ec59408c2ffbd9943602a0985ffcbd4a2430ec00f3ffca89796e'
$dir = (Resolve-Path ./benchmarks).Path
foreach ($vus in 50,200,500) {
    foreach ($mode in 'direct','gateway') {
        $id = docker run -d --network $network -v "${dir}:/bench:ro" -e "MODE=$mode" $image run --no-usage-report --quiet --vus $vus --duration 20s /bench/load.js
        if ($LASTEXITCODE) { throw 'Could not start k6' }
        Start-Sleep -Seconds 3
        $targets = @($catalog)
        if ($mode -eq 'gateway') { $targets += $gateway }
        $samples = foreach ($i in 1..3) {
            $cpu = docker stats --no-stream --format '{{.CPUPerc}}' @targets
            if ($LASTEXITCODE -or @($cpu).Count -ne $targets.Count) { throw 'Missing CPU data' }
            ($cpu | ForEach-Object { [double]::Parse($_.TrimEnd('%'), [cultureinfo]::InvariantCulture) } | Measure-Object -Sum).Sum
            Start-Sleep -Seconds 2
        }
        $code = docker wait $id
        if ($code -ne '0') { docker logs $id; throw 'k6 failed' }
        $result = docker logs $id | ConvertFrom-Json
        if (!$result.requests) { throw 'No requests recorded' }
        $result | Select-Object @{n='mode';e={$mode}},@{n='vus';e={$vus}},*,@{n='cpuPercent';e={($samples | Measure-Object -Average).Average}} | ConvertTo-Json -Compress
        docker rm $id | Out-Null
    }
}
