$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
New-Item -ItemType Directory -Force -Path .deploy-local/config | Out-Null
function New-GatewaySecret {
    $bytes = New-Object byte[] 24
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    return [BitConverter]::ToString($bytes).Replace('-', '')
}
if (!(Test-Path .deploy-local/mysql.env)) {
    @(
        "MYSQL_ROOT_PASSWORD=$(New-GatewaySecret)"
        "MYSQL_DATABASE=go_payment_admin"
        "MYSQL_USER=gateway"
        "MYSQL_PASSWORD=$(New-GatewaySecret)"
    ) | Set-Content -Encoding Ascii .deploy-local/mysql.env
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
Push-Location server
try {
    $oldOS, $oldArch, $oldCGO = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
    $env:GOOS = 'linux'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    go build -trimpath -ldflags '-s -w' -o ../.deploy-local/gateway ./cmd/server
    if ($LASTEXITCODE) { throw 'Go build failed' }
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCGO
    Pop-Location
}
Push-Location web
try {
    npm.cmd ci --prefer-offline --no-audit --no-fund
    if ($LASTEXITCODE) { throw 'npm ci failed' }
    npm.cmd run build
    if ($LASTEXITCODE) { throw 'Web build failed' }
} finally {
    Pop-Location
}
docker compose -f compose.local.yaml up -d --wait mysql redis
if ($LASTEXITCODE) { throw 'Dependencies unavailable' }
docker compose -f compose.local.yaml up -d --wait --force-recreate --no-deps server web
if ($LASTEXITCODE) { throw 'Deployment failed' }
