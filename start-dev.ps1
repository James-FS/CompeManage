#!/usr/bin/env pwsh

[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'

if ($PSVersionTable.PSEdition -ne 'Core' -or $PSVersionTable.PSVersion.Major -lt 7) {
    throw '请使用 PowerShell 7 运行此脚本：pwsh -File .\start-dev.ps1'
}

$projectRoot = $PSScriptRoot
$backendDir = Join-Path $projectRoot 'CompeManage_backend'
$frontendDir = Join-Path $projectRoot 'CompeManage_frontend\CompeManage'

$requiredFiles = @(
    (Join-Path $backendDir '.env'),
    (Join-Path $backendDir 'config\config-dev.yaml')
)
$missingFiles = @($requiredFiles | Where-Object { -not (Test-Path -LiteralPath $_) })
if ($missingFiles.Count -gt 0) {
    Write-Host '缺少本地开发配置，请先按 README.md 的说明创建并填写：' -ForegroundColor Yellow
    $missingFiles | ForEach-Object { Write-Host "  $_" }
    throw '配置检查未通过；为避免覆盖本地配置，启动脚本不会自动创建这些文件。'
}

if (-not (Test-Path -LiteralPath (Join-Path $frontendDir 'node_modules'))) {
    throw "前端依赖尚未安装。请先在 '$frontendDir' 运行 npm ci。"
}

$docker = Get-Command docker -ErrorAction SilentlyContinue
$go = Get-Command go -ErrorAction SilentlyContinue
$npm = Get-Command npm -ErrorAction SilentlyContinue
$pwsh = Get-Command pwsh -ErrorAction SilentlyContinue
if (-not $docker) { throw '找不到 docker 命令，请安装并启动 Docker Desktop。' }
if (-not $go) { throw '找不到 go 命令，请安装 Go 并确认它在 PATH 中。' }
if (-not $npm) { throw '找不到 npm 命令，请安装 Node.js 并确认它在 PATH 中。' }
if (-not $pwsh) { throw '找不到 pwsh 命令，请确认 PowerShell 7 已加入 PATH。' }

function Test-TcpPort {
    param([int]$Port)

    $client = [System.Net.Sockets.TcpClient]::new()
    try {
        $connection = $client.ConnectAsync('127.0.0.1', $Port)
        return $connection.Wait(800) -and $client.Connected
    } catch {
        return $false
    } finally {
        $client.Dispose()
    }
}

function Test-DockerEngine {
    $null = & $docker.Source info --format '{{.ServerVersion}}' 2>$null
    return $LASTEXITCODE -eq 0
}

if (-not (Test-DockerEngine)) {
    $desktopPaths = @(
        (Join-Path $env:ProgramFiles 'Docker\Docker\Docker Desktop.exe'),
        (Join-Path $env:LOCALAPPDATA 'Programs\Docker\Docker\Docker Desktop.exe')
    )
    $dockerDesktop = $desktopPaths | Where-Object { Test-Path -LiteralPath $_ } | Select-Object -First 1

    if (-not $dockerDesktop) {
        throw 'Docker Engine 未运行，且找不到 Docker Desktop。请打开 Docker Desktop 后重新运行脚本。'
    }

    if (-not (Get-Process -Name 'Docker Desktop' -ErrorAction SilentlyContinue)) {
        Write-Host '正在启动 Docker Desktop…' -ForegroundColor Cyan
        Start-Process -FilePath $dockerDesktop
    } else {
        Write-Host '等待 Docker Desktop 引擎启动…' -ForegroundColor Cyan
    }

    $dockerDeadline = (Get-Date).AddSeconds(120)
    do {
        Start-Sleep -Seconds 3
        $dockerReady = Test-DockerEngine
        if ($dockerReady) { break }
    } while ((Get-Date) -lt $dockerDeadline)

    if (-not $dockerReady) {
        throw 'Docker Engine 未在 120 秒内就绪。请检查 Docker Desktop 后重新运行脚本。'
    }
}

Write-Host '启动 MySQL 和 Redis…' -ForegroundColor Cyan
Push-Location $backendDir
try {
    & $docker.Source compose up -d
    if ($LASTEXITCODE -ne 0) {
        throw "docker compose up -d 失败，退出码：$LASTEXITCODE"
    }
    $mysqlEndpoint = & $docker.Source compose port mysql-db 3306
    if ($LASTEXITCODE -ne 0 -or $mysqlEndpoint -notmatch ':(\d+)$') {
        throw '无法获取 MySQL 容器映射到本机的端口。'
    }
    $mysqlPort = [int]$Matches[1]
    $redisEndpoint = & $docker.Source compose port redis 6379
    if ($LASTEXITCODE -ne 0 -or $redisEndpoint -notmatch ':(\d+)$') {
        throw '无法获取 Redis 容器映射到本机的端口。'
    }
    $redisPort = [int]$Matches[1]
} finally {
    Pop-Location
}

Write-Host '等待 MySQL 和 Redis 就绪…' -ForegroundColor Cyan
$deadline = (Get-Date).AddSeconds(90)
do {
    $mysqlReady = Test-TcpPort -Port $mysqlPort
    $redisReady = Test-TcpPort -Port $redisPort
    if ($mysqlReady -and $redisReady) { break }
    Start-Sleep -Seconds 2
} while ((Get-Date) -lt $deadline)

if (-not $mysqlReady -or -not $redisReady) {
    throw 'MySQL 或 Redis 未在 90 秒内就绪。请检查 Docker Desktop 和后端窗口中的容器状态。'
}

$backendCommand = '$Host.UI.RawUI.WindowTitle = ''CompeManage Backend''; go run main.go'
$frontendCommand = '$Host.UI.RawUI.WindowTitle = ''CompeManage Frontend''; npm run dev -- --strictPort'

Write-Host '打开后端和前端终端…' -ForegroundColor Cyan
Start-Process -FilePath $pwsh.Source -WorkingDirectory $backendDir -ArgumentList @(
    '-NoExit',
    '-Command',
    $backendCommand
)
Start-Process -FilePath $pwsh.Source -WorkingDirectory $frontendDir -ArgumentList @(
    '-NoExit',
    '-Command',
    $frontendCommand
)

Write-Host '启动命令已发送。前端地址：http://localhost:5219' -ForegroundColor Green
Write-Host '停止服务：分别在前端和后端窗口按 Ctrl+C；数据库容器继续运行。' -ForegroundColor Gray
