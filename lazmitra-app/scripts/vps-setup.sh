#!/usr/bin/env bash
set -euo pipefail

APP_DIR="/var/www/lazmitra-app"
APP_PORT="3010"
DB_NAME="lazmitra"
DB_USER="lazmitra_user"

echo "=== [1/5] Cek Lingkungan VPS (Read-Only) ==="
free -m
node -v
if ! command -v pnpm >/dev/null 2>&1; then
  echo "Menginstal pnpm secara global..."
  npm install -g pnpm
fi
if ! command -v pm2 >/dev/null 2>&1; then
  echo "Menginstal pm2 secara global..."
  npm install -g pm2
fi

echo "=== [2/5] Siapkan Database PostgreSQL Terisolasi ($DB_NAME) ==="
cd "$APP_DIR"

# Generate password acak untuk lazmitra_user HANYA jika .env.local belum ada di VPS
if [ ! -f "$APP_DIR/.env.local" ]; then
  DB_PASS="$(openssl rand -hex 16)"
  su - postgres -c "psql -tc \"SELECT 1 FROM pg_roles WHERE rolname='${DB_USER}'\"" | grep -q 1 || \
    su - postgres -c "psql -c \"CREATE USER ${DB_USER} WITH PASSWORD '${DB_PASS}';\""
  su - postgres -c "psql -tc \"SELECT 1 FROM pg_database WHERE datname='${DB_NAME}'\"" | grep -q 1 || \
    su - postgres -c "psql -c \"CREATE DATABASE ${DB_NAME} OWNER ${DB_USER};\""
  su - postgres -c "psql -c \"GRANT ALL PRIVILEGES ON DATABASE ${DB_NAME} TO ${DB_USER};\""
  su - postgres -c "psql -d ${DB_NAME} -c \"GRANT ALL ON SCHEMA public TO ${DB_USER};\""

  cat > "$APP_DIR/.env.local" <<EOF
NEXT_PUBLIC_SITE_URL=https://lazmitra.my.id
DATABASE_URL=postgresql://${DB_USER}:${DB_PASS}@127.0.0.1:5432/${DB_NAME}
PG_POOL_MAX=5
ADMIN_PIN=1448
EOF
  chmod 600 "$APP_DIR/.env.local"
  echo ".env.local produksi dibuat dengan database terisolasi '${DB_NAME}'."
else
  echo ".env.local sudah ada di VPS — kredensial dipertahankan."
fi

echo "=== [3/5] Install Dependencies, Migrasi DB & Build Next.js ==="
pnpm install --frozen-lockfile || pnpm install
node scripts/init-pg.mjs
NODE_OPTIONS="--max-old-space-size=1024" pnpm run build

echo "=== [4/5] Jalankan / Reload PM2 (Hemat Memori: Max 350MB, Port ${APP_PORT}) ==="
if pm2 describe lazmitra >/dev/null 2>&1; then
  pm2 reload ecosystem.config.cjs --update-env
else
  pm2 start ecosystem.config.cjs
fi
pm2 save

echo "=== [5/5] Konfigurasi Nginx Khusus lazmitra.my.id (Support SSE Realtime) ==="
NGINX_CONF="/etc/nginx/sites-available/lazmitra.my.id"
if [ -d "/etc/nginx/sites-available" ]; then
  if [ -f "$NGINX_CONF" ]; then
    cp "$NGINX_CONF" "${NGINX_CONF}.bak.$(date +%Y%m%d%H%M%S)"
  fi
  # Jika SSL certbot sudah ada, jangan timpa blok SSL — cukup update proxy_pass ke port 3010
  if grep -q "ssl_certificate" "$NGINX_CONF" 2>/dev/null; then
    echo "SSL sudah terpasang di ${NGINX_CONF}, memperbarui upstream port ke 127.0.0.1:${APP_PORT}..."
    sed -i -E "s|proxy_pass http://(127\.0\.0\.1|localhost):[0-9]+|proxy_pass http://127.0.0.1:${APP_PORT}|g" "$NGINX_CONF"
  else
    cat > "$NGINX_CONF" <<'NGINXEOF'
server {
    listen 80;
    server_name lazmitra.my.id www.lazmitra.my.id;

    # Endpoint SSE Realtime (/api/live/stream) — wajib tanpa buffering
    location /api/live/stream {
        proxy_pass http://127.0.0.1:3010;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
        chunked_transfer_encoding off;
    }

    location / {
        proxy_pass http://127.0.0.1:3010;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
NGINXEOF
    ln -sf "$NGINX_CONF" /etc/nginx/sites-enabled/lazmitra.my.id
  fi
  nginx -t && systemctl reload nginx
  echo "Nginx berhasil di-reload untuk lazmitra.my.id -> 127.0.0.1:${APP_PORT}!"
fi

echo "=== SELESAI! Cek status PM2 & Memori ==="
pm2 status
free -m
