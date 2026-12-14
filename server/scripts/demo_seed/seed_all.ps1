# Windows PowerShell 一键导入演示租户基础资料 + 对账校验
param(
    [string]$Config = "config/config.yaml",
    [switch]$InitDB
)

$ErrorActionPreference = "Stop"
$ServerDir = Resolve-Path (Join-Path $PSScriptRoot "..\..")
Push-Location $ServerDir
try {
    if ($InitDB) {
        Write-Host "==> [1/3] 初始化数据库表结构、多租户与基础种子..." -ForegroundColor Cyan
        go run ./cmd/dbinit -config $Config -mode init
        if ($LASTEXITCODE -ne 0) { throw "dbinit -mode init failed" }
    }

    Write-Host "==> [2/3] 导入演示租户基础资料种子数据 (01~03) 与演示图片..." -ForegroundColor Cyan
    go run ./cmd/dbinit -config $Config -mode demo-seed
    if ($LASTEXITCODE -ne 0) { throw "dbinit -mode demo-seed failed" }

    Write-Host "==> [3/3] 执行库存与单据不变式对账校验 (I1~I8)..." -ForegroundColor Cyan
    go run ./cmd/dbinit -config $Config -mode reconcile
    if ($LASTEXITCODE -ne 0) { throw "dbinit -mode reconcile failed" }

    Write-Host "✓ 演示租户基础资料导入与零差异对账全部通过！" -ForegroundColor Green
} finally {
    Pop-Location
}
