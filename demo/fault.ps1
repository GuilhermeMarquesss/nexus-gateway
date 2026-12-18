# Exercise the two synthetic orders replicas in an already running stack.
$ErrorActionPreference = 'Stop'
$base = 'http://' + (docker compose port gateway 8080)
function Get-NexusOrderStatus {
    $result = curl.exe -sS --max-time 5 -o NUL -w '%{http_code}' "$base/api/orders/42"
    if ($LASTEXITCODE) { throw 'Gateway unreachable' }
    return $result
}
foreach ($name in 'orders','orders-b') {
    if (!(docker compose ps --status running -q $name)) { throw "Start $name before this demo" }
}
if ((Get-NexusOrderStatus) -ne '200') { throw 'Orders must be available before this demo' }
try {
    docker compose stop orders
    if ($LASTEXITCODE) { throw 'Unable to stop orders' }
    Start-Sleep -Seconds 5
    foreach ($i in 1..4) {
        $response = Invoke-RestMethod "$base/api/orders/42"
        if ($response.service -ne 'orders-b') { throw 'Unexpected destination' }
        Write-Output $response.service
    }
    docker compose stop orders-b
    if ($LASTEXITCODE) { throw 'Unable to stop orders-b' }
    Start-Sleep -Seconds 5
    if ((Get-NexusOrderStatus) -ne '503') { throw 'Expected 503 with both replicas offline' }
    Write-Output 'Both replicas unavailable: HTTP 503'
} finally {
    docker compose start orders orders-b
}
Start-Sleep -Seconds 5
$services = 1..4 | ForEach-Object { (Invoke-RestMethod "$base/api/orders/42").service }
if ($services -notcontains 'orders' -or $services -notcontains 'orders-b') { throw 'Incomplete recovery' }
Write-Output $services
