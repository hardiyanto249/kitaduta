#!/usr/bin/env bash
set -euo pipefail

SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP_DIR="/opt/kitadutazakat"
DOMAIN="kitaduta.lazmitra.my.id"
DB_NAME="kitadutazakat"
DB_USER="kitaduta"
DB_PASS="${DB_PASS:-$(openssl rand -hex 16)}"

echo "==> [1/6] Menyalin file aplikasi ke ${APP_DIR}..."
sudo mkdir -p "${APP_DIR}/web" "${APP_DIR}/uploads" "${APP_DIR}/deploy"
if [ "${SRC_DIR}" != "${APP_DIR}" ]; then
  sudo systemctl stop kitadutazakat 2>/dev/null || true
  sudo cp -f "${SRC_DIR}/kitadutazakat" "${APP_DIR}/kitadutazakat"
  sudo cp -rf "${SRC_DIR}/web/." "${APP_DIR}/web/"
  sudo cp -rf "${SRC_DIR}/deploy/." "${APP_DIR}/deploy/"
fi

echo "==> [2/6] Memastikan PostgreSQL & Nginx terpasang..."
if ! command -v psql >/dev/null 2>&1; then
  sudo apt-get update -y
  sudo apt-get install -y postgresql postgresql-contrib
fi
if ! command -v nginx >/dev/null 2>&1; then
  sudo apt-get update -y
  sudo apt-get install -y nginx certbot python3-certbot-nginx
fi

echo "==> [3/6] Menyiapkan user & database PostgreSQL (${DB_NAME})..."
sudo -u postgres psql -tc "SELECT 1 FROM pg_roles WHERE rolname='${DB_USER}'" | grep -q 1 || \
  sudo -u postgres psql -c "CREATE USER ${DB_USER} WITH PASSWORD '${DB_PASS}';"
sudo -u postgres psql -tc "SELECT 1 FROM pg_database WHERE datname='${DB_NAME}'" | grep -q 1 || \
  sudo -u postgres psql -c "CREATE DATABASE ${DB_NAME} OWNER ${DB_USER};"

if [ ! -f "${APP_DIR}/.env" ]; then
  echo "==> [4/6] Membuat ${APP_DIR}/.env..."
  sudo tee "${APP_DIR}/.env" >/dev/null <<EOF
PORT=8095
APP_ENV=production
TIMEZONE=Asia/Jakarta
DATABASE_URL=postgres://${DB_USER}:${DB_PASS}@127.0.0.1:5432/${DB_NAME}?sslmode=disable
UPLOAD_DIR=${APP_DIR}/uploads
EOF
  sudo chmod 600 "${APP_DIR}/.env"
else
  echo "==> [4/6] ${APP_DIR}/.env sudah ada, dipertahankan."
fi

echo "==> [5/6] Mengaktifkan systemd service kitadutazakat..."
sudo chmod +x "${APP_DIR}/kitadutazakat"
sudo cp "${APP_DIR}/deploy/kitadutazakat.service" /etc/systemd/system/kitadutazakat.service
sudo systemctl daemon-reload
sudo systemctl enable --now kitadutazakat
sudo systemctl restart kitadutazakat

echo "==> [6/6] Mengonfigurasi Nginx reverse proxy untuk ${DOMAIN}..."
if [ ! -f "/etc/nginx/sites-available/${DOMAIN}" ]; then
  sudo cp "${APP_DIR}/deploy/nginx-kitaduta.lazmitra.my.id.conf" "/etc/nginx/sites-available/${DOMAIN}"
else
  echo "    Konfigurasi Nginx /etc/nginx/sites-available/${DOMAIN} sudah ada, dipertahankan (menjaga blok SSL Certbot)."
fi
sudo ln -sf "/etc/nginx/sites-available/${DOMAIN}" "/etc/nginx/sites-enabled/${DOMAIN}"
sudo nginx -t
sudo systemctl reload nginx

echo ""
echo "✅ Deploy selesai! Cek status:"
echo "   sudo systemctl status kitadutazakat --no-pager"
echo "   curl -s http://127.0.0.1:8095/health"
echo ""
echo "🔒 Untuk mengaktifkan HTTPS (SSL Let's Encrypt), jalankan:"
echo "   sudo certbot --nginx -d ${DOMAIN}"
