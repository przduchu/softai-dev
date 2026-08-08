# Przebudowa softai-cli na Windows (PowerShell).
# Użycie:
#   .\rebuild.ps1
#   .\rebuild.ps1 -Pull
#   .\rebuild.ps1 -All   # dist/ cross-OS
param(
    [switch]$Pull,
    [switch]$All
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

Write-Host "==> softai-dev rebuild $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')"
Write-Host "    cwd: $PWD"

if ($Pull) {
    Write-Host "==> git pull --ff-only"
    git pull --ff-only
}

Write-Host "==> go test ./..."
go test ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> go vet ./..."
go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "==> go build → softai-cli.exe"
go build -o softai-cli.exe ./cmd/softai-cli
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Get-Item softai-cli.exe | Format-List Name, Length, LastWriteTime

if ($All) {
    Write-Host "==> cross-build → dist/"
    New-Item -ItemType Directory -Force -Path dist | Out-Null
    $targets = @(
        @{ GOOS = "windows"; GOARCH = "amd64"; Out = "dist/softai-cli-windows-amd64.exe" },
        @{ GOOS = "windows"; GOARCH = "arm64"; Out = "dist/softai-cli-windows-arm64.exe" },
        @{ GOOS = "linux";   GOARCH = "amd64"; Out = "dist/softai-cli-linux-amd64" },
        @{ GOOS = "linux";   GOARCH = "arm64"; Out = "dist/softai-cli-linux-arm64" },
        @{ GOOS = "darwin";  GOARCH = "amd64"; Out = "dist/softai-cli-darwin-amd64" },
        @{ GOOS = "darwin";  GOARCH = "arm64"; Out = "dist/softai-cli-darwin-arm64" }
    )
    foreach ($t in $targets) {
        Write-Host "    $($t.GOOS)/$($t.GOARCH) → $($t.Out)"
        $env:GOOS = $t.GOOS
        $env:GOARCH = $t.GOARCH
        $env:CGO_ENABLED = "0"
        go build -o $t.Out ./cmd/softai-cli
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Get-ChildItem dist | Format-Table Name, Length
}

Write-Host ""
Write-Host "Uruchom:    .\softai-cli.exe"
Write-Host "GitHub CLI: gh auth login"
