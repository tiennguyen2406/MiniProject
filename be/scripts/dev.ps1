$ErrorActionPreference = "Stop"

$beRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
$repoRoot = Resolve-Path (Join-Path $beRoot "..")
$envFile = Join-Path $beRoot ".env"

if (-not (Test-Path $envFile)) {
    throw "Không tìm thấy $envFile. Hãy sao chép be\.env.example thành be\.env và điền mật khẩu cục bộ."
}

Get-Content $envFile | ForEach-Object {
    $line = $_.Trim()
    if ($line -and -not $line.StartsWith("#") -and $line -match "^([^=]+)=(.*)$") {
        [Environment]::SetEnvironmentVariable($matches[1].Trim(), $matches[2].Trim(), "Process")
    }
}

Write-Host "1/3. Đảm bảo PostgreSQL & NATS đang chạy..." -ForegroundColor Cyan
Push-Location $beRoot
docker compose --env-file .env -f deploy/compose.yaml up -d --wait
if ($LASTEXITCODE -ne 0) { Pop-Location; exit $LASTEXITCODE }

Write-Host "2/3. Biên dịch stock, order, bff vào be/bin/..." -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path (Join-Path $beRoot "bin") | Out-Null
go build -o bin/stock.exe ./services/stock/cmd/server
if ($LASTEXITCODE -ne 0) { Pop-Location; exit $LASTEXITCODE }
go build -o bin/order.exe ./services/order/cmd/server
if ($LASTEXITCODE -ne 0) { Pop-Location; exit $LASTEXITCODE }
go build -o bin/bff.exe ./services/bff/cmd/server
if ($LASTEXITCODE -ne 0) { Pop-Location; exit $LASTEXITCODE }
Pop-Location

Write-Host "3/3. Khởi chạy stock (19051), order (19052), bff (8080) và web (3000)..." -ForegroundColor Green
$procs = @()
try {
    $procs += Start-Process -FilePath (Join-Path $beRoot "bin\stock.exe") -WorkingDirectory $beRoot -NoNewWindow -PassThru
    $procs += Start-Process -FilePath (Join-Path $beRoot "bin\order.exe") -WorkingDirectory $beRoot -NoNewWindow -PassThru
    $procs += Start-Process -FilePath (Join-Path $beRoot "bin\bff.exe") -WorkingDirectory $beRoot -NoNewWindow -PassThru
    $procs += Start-Process -FilePath "cmd.exe" -ArgumentList "/c pnpm dev" -WorkingDirectory (Join-Path $repoRoot "fe") -NoNewWindow -PassThru

    Write-Host "`nTất cả dịch vụ đã chạy! Mở trình duyệt tại: http://127.0.0.1:3000" -ForegroundColor Yellow
    Write-Host "Nhấn Ctrl+C để dừng toàn bộ.`n" -ForegroundColor Yellow

    while ($true) {
        Start-Sleep -Seconds 1
    }
} finally {
    Write-Host "`nĐang dừng toàn bộ dịch vụ..." -ForegroundColor Cyan
    foreach ($p in $procs) {
        if ($p -and -not $p.HasExited) {
            Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
        }
    }
}
