$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
New-Item -ItemType Directory -Force -Path .deploy-local/config | Out-Null
function New-GatewaySecret {
    $bytes = New-Object byte[] 24
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    return [BitConverter]::ToString($bytes).Replace('-', '')
}
if (!(Test-Path docker-compose.yml)) {
    $template = Get-Content -Raw -Encoding UTF8 docker-compose.example.yml
    if (Test-Path .deploy-local/mysql.env) {
        $legacy = Get-Content -Raw .deploy-local/mysql.env | ConvertFrom-StringData
        $password = $legacy.MYSQL_PASSWORD
        $rootPassword = $legacy.MYSQL_ROOT_PASSWORD
        if (!$password -or !$rootPassword) { throw 'Missing legacy MySQL credentials' }
    } else {
        $password = New-GatewaySecret
        $rootPassword = New-GatewaySecret
    }
    $yaml = $template.Replace('__GATEWAY_PASSWORD__', $password).Replace('__ROOT_PASSWORD__', $rootPassword).Replace('__RABBITMQ_PASSWORD__', (New-GatewaySecret))
    [IO.File]::WriteAllText("$PSScriptRoot/docker-compose.yml", $yaml, [Text.UTF8Encoding]::new($false))
}
if (!(Test-Path .deploy-local/config/config.yaml)) {
    @"
env: local
app: {name: pay-gateway, mode: release, port: 8989}
jwt: {issuer: pay-gateway, expire: 86400, secret: "$(New-GatewaySecret)"}
log: {level: info, dir: ./logs, max_size: 100, max_backups: 7, max_age: 30}
redis: {enable: true, addr: "redis:6379"}
upload: {drive: local, local: {path: ./uploads}}
"@ | Set-Content -Encoding Ascii .deploy-local/config/config.yaml
}
docker compose up -d --build --wait
if ($LASTEXITCODE) { throw 'Deployment failed' }
