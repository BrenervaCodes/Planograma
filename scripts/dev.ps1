# Windows portable installation. Never reset or seed an existing database.
$ErrorActionPreference = 'Stop'
Import-Module "$PSHOME\Modules\Microsoft.PowerShell.Security\Microsoft.PowerShell.Security.psd1"
$root = Split-Path -Parent $PSScriptRoot
$local = Join-Path $root 'tmp\local-api'
$backend = Join-Path $root 'backend'
$pg = Join-Path $local 'pgsql\bin'
$data = Join-Path $local 'data'
$api = Join-Path $local 'gondora-api.exe'
$vite = Join-Path $root 'node_modules\vite\bin\vite.js'
$web = 'http://127.0.0.1:4192'
$target = 'http://127.0.0.1:18091'
Set-Location $root

if (!(Test-Path $vite)) { throw 'Rode npm ci na raiz antes de iniciar.' }
foreach ($file in 'go\bin\go.exe','pgsql\bin\pg_ctl.exe','gopath\bin\goose.exe',
    'data\PG_VERSION','DB_PASSWORD.sec','SESSION_SECRET.sec','PASSWORD_PEPPER.sec') {
    if (!(Test-Path (Join-Path $local $file))) {
        throw "Ambiente local incompleto: tmp/local-api/$file. Consulte o README ou use npm run dev:mock."
    }
}
$ports = [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners().Port
if ($ports -contains 4192 -and $ports -contains 18091 -and
    (Get-Process -Name gondora-api -ErrorAction SilentlyContinue | Where-Object Path -eq $api)) {
    Invoke-RestMethod "$web/api/ready" -TimeoutSec 3 | Out-Null
    Write-Host "Gondora ja esta rodando em $web/login"
    exit 0
}
foreach ($port in 4192,18091) {
    if ($ports -contains $port) {
        throw "Porta $port em uso. Verifique o terminal anterior antes de reiniciar."
    }
}

Write-Host 'Compilando API Go...'
$env:GOPATH = "$local\gopath"
$env:GOCACHE = "$local\cache"
& "$local\go\bin\go.exe" -C $backend build -buildvcs=false -tags dev -o $api ./cmd/api
if ($LASTEXITCODE) { throw 'Falha ao compilar a API.' }

& "$pg\pg_ctl.exe" -D $data status | Out-Null
if ($LASTEXITCODE -eq 3) {
    Write-Host 'Iniciando PostgreSQL...'
    # Keep PostgreSQL in its own console so Ctrl+C only reaches this development session.
    $pgArgs = '-D "{0}" -l "{1}\postgres.log" -o "-h 127.0.0.1 -p 55491" -w start' -f $data, $local
    $startup = Start-Process -FilePath "$pg\pg_ctl.exe" -ArgumentList $pgArgs -PassThru -WindowStyle Hidden
    $startup.WaitForExit()
    if ($startup.ExitCode) { throw 'Falha ao iniciar PostgreSQL. Consulte tmp/local-api/postgres.log.' }
} elseif ($LASTEXITCODE) {
    throw 'Nao foi possivel verificar o banco local.'
}

$env:DB_HOST = '127.0.0.1'
$env:DB_PORT = '55491'
$env:DB_USER = 'planograma'
$env:DB_NAME = 'planograma_dev'
$env:DB_SSL_MODE = 'disable'
$env:ENV = 'development'
$env:HTTP_HOST = '127.0.0.1'
$env:HTTP_PORT = '18091'
$env:DEV_RESET = 'false'
$env:CORS_ALLOWED_ORIGINS = $web
$env:UPLOAD_DIR = "$local\uploads"
$server = $null
try {
    $keys = 'DB_PASSWORD','SESSION_SECRET','PASSWORD_PEPPER'
    try {
        foreach ($key in $keys) {
            $protected = Get-Content -LiteralPath "$local\$key.sec" | ConvertTo-SecureString
            [Environment]::SetEnvironmentVariable($key, [Net.NetworkCredential]::new('', $protected).Password, 'Process')
        }
        $env:PGPASSWORD = $env:DB_PASSWORD
        Write-Host 'Verificando migracoes do PostgreSQL local...'
        & "$local\gopath\bin\goose.exe" -dir "$backend\db\migrations" postgres 'host=127.0.0.1 port=55491 user=planograma dbname=planograma_dev sslmode=disable' up
        if ($LASTEXITCODE) { throw 'Falha ao verificar migracoes.' }
        $server = Start-Process -FilePath $api -WorkingDirectory $backend -WindowStyle Hidden -PassThru `
            -RedirectStandardOutput "$local\api.log" -RedirectStandardError "$local\api-error.log"
    } finally {
        foreach ($key in ($keys + 'PGPASSWORD')) {
            [Environment]::SetEnvironmentVariable($key, $null, 'Process')
        }
    }
    $ready = $false
    for ($i = 0; $i -lt 30 -and !$server.HasExited; $i++) {
        try {
            Invoke-RestMethod "$target/api/ready" -TimeoutSec 2 | Out-Null
            $ready = $true
            break
        } catch { Start-Sleep -Milliseconds 350 }
    }
    if (!$ready -or $server.HasExited) { throw 'API indisponivel. Consulte tmp/local-api/api-error.log e api.log.' }
    $env:VITE_ENABLE_MOCKS = 'false'
    $env:VITE_LOCAL_DEMO = 'true'
    $env:VITE_API_BASE_URL = '/api'
    $env:API_PROXY_TARGET = $target
    Write-Host "Gondora com API e PostgreSQL em $web - Ctrl+C para encerrar frontend e API."
    & node $vite --host 127.0.0.1 --port 4192 --strictPort
    if ($LASTEXITCODE) { throw 'Falha ao executar o frontend.' }
} finally {
    if ($server -and !$server.HasExited) { $server.Kill() }
}
