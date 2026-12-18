# Builds the Next.js static export and copies it where go:embed can see it
# (go:embed cannot read outside the Go module, so web/out is copied into backend/internal/webui/dist).
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$web = Join-Path $root "web"
$dist = Join-Path $root "backend\internal\webui\dist"

Push-Location $web
try {
    npm ci
    if ($LASTEXITCODE -ne 0) { throw "npm ci failed" }
    npm run build
    if ($LASTEXITCODE -ne 0) { throw "npm run build failed" }
} finally { Pop-Location }

if (-not (Test-Path (Join-Path $web "out\index.html"))) { throw "web/out/index.html was not produced" }

# Keep .gitkeep so the embed directory always exists.
Get-ChildItem $dist -Force | Where-Object { $_.Name -ne ".gitkeep" } | Remove-Item -Recurse -Force
Copy-Item (Join-Path $web "out\*") $dist -Recurse -Force
Write-Host "UI copied to $dist"
