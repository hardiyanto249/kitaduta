param(
  [string]$VpsHost = "root@157.66.34.57",
  [int]$Port = 22,
  [string]$IdentityFile = ""
)

$ErrorActionPreference = "Stop"
$ProjectDir = Split-Path -Parent $PSScriptRoot
Set-Location $ProjectDir

Write-Host "=== [1/4] Export snapshot PostgreSQL lokal ke data/db.json ===" -ForegroundColor Cyan
node scripts/export-local-pg-to-json.mjs

Write-Host "=== [2/4] Bungkus aplikasi (tanpa node_modules, .next, .env.local) ===" -ForegroundColor Cyan
$BundlePath = Join-Path $env:TEMP "lazmitra-deploy.tar.gz"
if (Test-Path $BundlePath) { Remove-Item $BundlePath -Force }
tar -czf $BundlePath `
  --exclude="node_modules" `
  --exclude=".next" `
  --exclude=".env.local" `
  --exclude=".env" `
  --exclude="tsconfig.tsbuildinfo" `
  --exclude="START_DEMO.bat" `
  .

$SshArgs = @("-p", "$Port")
$ScpArgs = @("-P", "$Port")
if ($IdentityFile -ne "") {
  $SshArgs += @("-i", $IdentityFile)
  $ScpArgs += @("-i", $IdentityFile)
}

Write-Host "=== [3/4] Upload paket ke VPS ($VpsHost) ===" -ForegroundColor Cyan
& ssh @SshArgs $VpsHost "mkdir -p /var/www/lazmitra-app"
& scp @ScpArgs $BundlePath "${VpsHost}:/tmp/lazmitra-deploy.tar.gz"

Write-Host "=== [4/4] Ekstrak, migrasi DB terisolasi, build & start PM2 di VPS ===" -ForegroundColor Cyan
& ssh @SshArgs $VpsHost "tar -xzf /tmp/lazmitra-deploy.tar.gz -C /var/www/lazmitra-app && rm -f /tmp/lazmitra-deploy.tar.gz && sed -i 's/\r$//' /var/www/lazmitra-app/scripts/vps-setup.sh && chmod +x /var/www/lazmitra-app/scripts/vps-setup.sh && bash /var/www/lazmitra-app/scripts/vps-setup.sh"

Remove-Item $BundlePath -Force -ErrorAction SilentlyContinue
Write-Host "`nDEPLOY SELESAI! Buka https://lazmitra.my.id/live" -ForegroundColor Green
