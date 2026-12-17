. "$PSScriptRoot\_lib.ps1"

$RunDir = Get-RunDir
New-Item -ItemType Directory -Force $RunDir | Out-Null
$exe = Join-Path $RunDir 'telegram.exe'
$pidFile = Join-Path $RunDir 'telegram.pid'

if (Test-Path $pidFile) {
    $rawPid = (Get-Content $pidFile -ErrorAction SilentlyContinue | Select-Object -First 1)
    if ($rawPid -and $rawPid.Trim() -match '^\d+$') {
        $oldPid = [int]$rawPid.Trim()
        $proc = Get-Process -Id $oldPid -ErrorAction SilentlyContinue
        if ($proc -and $proc.Path -eq $exe) {
            Write-Host "Telegram Engine is already running (pid $oldPid)" -ForegroundColor Yellow
            exit 1
        }
    }
    Remove-Item $pidFile -Force -ErrorAction SilentlyContinue
}

Write-Host 'Building Doratou Telegram Engine...' -ForegroundColor Cyan
Invoke-Checked 'go' @('build', '-o', $exe, './cmd/telegram')

Write-Host 'Starting Doratou Telegram Engine... Press Ctrl+C to stop.' -ForegroundColor Green
$p = Start-Process -FilePath $exe -NoNewWindow -PassThru
$null = $p.Handle   # keeps the handle so ExitCode is available later
Set-Content -Path $pidFile -Value $p.Id
try {
    $p.WaitForExit()
} finally {
    if (-not $p.HasExited) { Stop-Process -Id $p.Id -Force }
    Remove-Item $pidFile -Force -ErrorAction SilentlyContinue
}
exit $p.ExitCode
