# Dependency-free checks; no database credentials or running app required.
$ErrorActionPreference = 'Stop'
$scriptPath = Join-Path (Split-Path $PSScriptRoot -Parent) 'start-local.ps1'
$tokens = $null
$parseErrors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($scriptPath, [ref]$tokens, [ref]$parseErrors)
if ($parseErrors.Count) { throw ($parseErrors | Out-String) }
# Load only the launcher's functions, without executing its startup commands.
foreach ($definition in $ast.FindAll({ param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] }, $false)) {
    . ([ScriptBlock]::Create($definition.Extent.Text))
}
$listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
try {
    $listener.Start()
    $port = $listener.LocalEndpoint.Port
    if (-not (Test-TcpPort '127.0.0.1' $port)) { throw 'Open port was not detected.' }
} finally { $listener.Stop() }
if (Test-TcpPort '127.0.0.1' $port) { throw 'Closed port was detected as open.' }
Invoke-Checked 'node' @('-e', 'process.exit(0)')
$failed = $false
try { Invoke-Checked 'node' @('-e', 'process.exit(9)') } catch { $failed = $true }
if (-not $failed) { throw 'A failed command did not stop startup.' }

$script:attempts = 0
function Invoke-WebRequest {
    param($Uri, [switch]$UseBasicParsing, $TimeoutSec)
    $script:attempts++
    if ($script:attempts -eq 1) { throw 'Server not ready yet.' }
    return [PSCustomObject]@{ StatusCode = 200 }
}
$currentProcess = [Diagnostics.Process]::GetCurrentProcess()
try { Wait-ForHttp 'http://localhost:8080/health' $currentProcess '' } finally { $currentProcess.Dispose() }
if ($script:attempts -ne 2) { throw 'Readiness did not retry correctly.' }
Write-Host 'PASS: script syntax, open/closed port checks, command failures, and HTTP readiness retry.' -ForegroundColor Green
$global:LASTEXITCODE = 0
