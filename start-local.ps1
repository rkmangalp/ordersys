# Run from any directory: & 'C:\Users\Rk\go\src\ordersys\start-local.ps1'
[CmdletBinding()]
param(
    [string]$MySqlHost = '127.0.0.1',
    [ValidateRange(1, 65535)][int]$MySqlPort = 3306,
    [string]$MySqlUser = 'root',
    [ValidatePattern('^[a-zA-Z0-9_]+$')][string]$Database = 'ordersys',
    [ValidateRange(1, 65535)][int]$FrontendPort = 5174,
    [switch]$SkipSeed,
    [switch]$NoBrowser
)

$ErrorActionPreference = 'Stop'
$repoPath = $PSScriptRoot
$frontendPath = Join-Path $repoPath 'frontend'
$frontendUrl = "http://localhost:$FrontendPort"
$originalEnvironment = @{}
foreach ($name in @('DATABASE_DSN', 'AUTH_COOKIE_SECURE', 'APP_ORIGIN')) {
    $originalEnvironment[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}
$backendProcess = $null
$frontendProcess = $null
$tempPath = $null

function Test-TcpPort([string]$TargetHost, [int]$Port) {
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $pending = $client.ConnectAsync($TargetHost, $Port)
        if (-not $pending.Wait(750)) { return $false }
        return $client.Connected
    } catch { return $false } finally { $client.Dispose() }
}

function Invoke-Checked([string]$Executable, [string[]]$Arguments) {
    & $Executable @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Executable failed (exit $LASTEXITCODE). See the output above." }
}

function Wait-ForHttp([string]$Url, [System.Diagnostics.Process]$Child, [string]$ErrorLog) {
    $deadline = (Get-Date).AddSeconds(30)
    do {
        if ($Child.HasExited) {
            if (Test-Path -LiteralPath $ErrorLog) { Get-Content -LiteralPath $ErrorLog -Tail 12 | Write-Host }
            throw "A server exited before it was ready. Logs: $tempPath"
        }
        try {
            $response = Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 2
            if ($response.StatusCode -eq 200) { return }
        } catch { }
        Start-Sleep -Milliseconds 250
    } while ((Get-Date) -lt $deadline)
    throw "Timed out waiting for $Url. Logs: $tempPath"
}

try {
    foreach ($tool in @('go', 'node', 'npm.cmd')) {
        if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) { throw "Install $tool and reopen PowerShell before running this script." }
    }
    foreach ($port in @(8080, $FrontendPort)) {
        if (Test-TcpPort 'localhost' $port) { throw "Port $port is already in use. Stop the previous server terminal, or choose another frontend port with -FrontendPort." }
    }

    if ($env:DATABASE_DSN) {
        # Honor the same connection string used by the app and migrations.
        if ($env:DATABASE_DSN -notmatch '@tcp\((?<host>[^)]+):(?<port>\d+)\)/') {
            throw 'DATABASE_DSN must use a TCP address, for example user:password@tcp(127.0.0.1:3306)/ordersys?parseTime=true.'
        }
        $MySqlHost = $Matches.host.Trim('[', ']')
        $MySqlPort = [int]$Matches.port
    }
    if (-not (Test-TcpPort $MySqlHost $MySqlPort)) {
        if ($MySqlHost -in @('localhost', '127.0.0.1', '::1')) {
            try {
                $service = Get-Service -Name MYSQL80 -ErrorAction Stop
                if ($service.Status -ne 'Running') {
                    Write-Host 'Starting MYSQL80...'
                    Start-Service -Name MYSQL80 -ErrorAction Stop
                    $service.WaitForStatus('Running', [TimeSpan]::FromSeconds(20))
                }
            } catch {
                throw "MySQL is unavailable at ${MySqlHost}:$MySqlPort. Start MYSQL80 in an administrator PowerShell with: Start-Service MYSQL80. Then rerun this script."
            }
        }
        if (-not (Test-TcpPort $MySqlHost $MySqlPort)) { throw "MySQL is not listening at ${MySqlHost}:$MySqlPort. Check the server and DATABASE_DSN port." }
    }
    if (-not $env:DATABASE_DSN) {
        $securePassword = Read-Host "MySQL password for $MySqlUser (hidden; Enter for no password)" -AsSecureString
        $password = (New-Object System.Net.NetworkCredential('', $securePassword)).Password
        $env:DATABASE_DSN = "${MySqlUser}:${password}@tcp(${MySqlHost}:${MySqlPort})/${Database}?parseTime=true&multiStatements=true"
        $password = $null
        $securePassword.Dispose()
    }
    $env:AUTH_COOKIE_SECURE = 'false'
    $env:APP_ORIGIN = $frontendUrl

    Push-Location $repoPath
    try {
        Write-Host 'Applying database migrations...'
        Invoke-Checked 'go' @('run', './cmd/migrate', 'up')
        if (-not $SkipSeed) {
            Write-Host 'Preparing sample products...'
            Invoke-Checked 'go' @('run', './cmd/seed')
        }
        if (-not (Test-Path -LiteralPath (Join-Path $frontendPath 'node_modules/vite/bin/vite.js'))) {
            Write-Host 'Installing frontend dependencies...'
            Invoke-Checked 'npm.cmd' @('--prefix', $frontendPath, 'ci')
        }
        $tempPath = Join-Path ([IO.Path]::GetTempPath()) ('ordersys-local-' + [Guid]::NewGuid().ToString('N'))
        New-Item -ItemType Directory -Path $tempPath | Out-Null
        $backendExe = Join-Path $tempPath 'ordersys.exe'
        Write-Host 'Building backend...'
        Invoke-Checked 'go' @('build', '-o', $backendExe, '.')
    } finally { Pop-Location }

    $backendError = Join-Path $tempPath 'backend-error.log'
    $frontendError = Join-Path $tempPath 'frontend-error.log'
    $backendProcess = Start-Process -FilePath $backendExe -WorkingDirectory $repoPath -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $tempPath 'backend.log') -RedirectStandardError $backendError
    Wait-ForHttp 'http://localhost:8080/health' $backendProcess $backendError
    # Launch Node directly so cleanup owns the server process rather than npm's child shell.
    $viteScript = Join-Path $frontendPath 'node_modules/vite/bin/vite.js'
    $frontendProcess = Start-Process -FilePath (Get-Command node).Source -ArgumentList @(('"' + $viteScript + '"'), '--host', 'localhost', '--port', "$FrontendPort", '--strictPort') -WorkingDirectory $frontendPath -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $tempPath 'frontend.log') -RedirectStandardError $frontendError
    Wait-ForHttp $frontendUrl $frontendProcess $frontendError
    Write-Host "`nOrderSys is ready: $frontendUrl" -ForegroundColor Green
    Write-Host "Backend: http://localhost:8080 | Logs: $tempPath"
    Write-Host 'Keep this terminal open. Press Ctrl+C to stop both servers.'
    if (-not $NoBrowser) { Start-Process $frontendUrl }
    while (-not $backendProcess.HasExited -and -not $frontendProcess.HasExited) { Start-Sleep -Milliseconds 500 }
    throw "A server stopped unexpectedly. Inspect logs in $tempPath."
} finally {
    foreach ($child in @($frontendProcess, $backendProcess)) {
        if ($null -ne $child) {
            if (-not $child.HasExited) {
                # Stop only this launcher's process tree, including Vite helpers.
                & "$env:SystemRoot\System32\taskkill.exe" /PID $child.Id /T /F 2>$null | Out-Null
            }
            $child.Dispose()
        }
    }
    foreach ($name in $originalEnvironment.Keys) { [Environment]::SetEnvironmentVariable($name, $originalEnvironment[$name], 'Process') }
    if ($tempPath) {
        $generatedExe = Join-Path $tempPath 'ordersys.exe'
        if (Test-Path -LiteralPath $generatedExe) { Remove-Item -LiteralPath $generatedExe -ErrorAction SilentlyContinue }
    }
}
