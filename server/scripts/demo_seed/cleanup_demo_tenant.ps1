# WP-22 Windows PowerShell 一键安全移除演示租户数据与演示图片
param(
    [string]$Config = "config/config.yaml"
)

$ErrorActionPreference = "Stop"
$ServerDir = Resolve-Path (Join-Path $PSScriptRoot "..\..")
Push-Location $ServerDir
try {
    Write-Host "==> 正在安全移除演示租户 (00000000-0000-7000-8000-000000000099)..." -ForegroundColor Yellow
    go run ./cmd/dbinit -config $Config -mode demo-cleanup
    if ($LASTEXITCODE -ne 0) { throw "dbinit -mode demo-cleanup failed" }
    Write-Host "✓ 演示租户数据与附件文件已彻底清除（零残留）！" -ForegroundColor Green
} finally {
    Pop-Location
}
