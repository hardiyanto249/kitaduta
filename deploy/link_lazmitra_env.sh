#!/usr/bin/env bash
set -euo pipefail

KD_ENV="/opt/kitadutazakat/.env"
LM_DIR="/home/yanhardiyanto/lazmitra-app"
LM_ENV="${LM_DIR}/.env.local"

DBURL="$(grep '^DATABASE_URL=' "${KD_ENV}" | cut -d= -f2- | tr -d '\r\n')"
if [ -z "${DBURL}" ]; then
  echo "ERROR: DATABASE_URL tidak ditemukan di ${KD_ENV}"
  exit 1
fi

grep -v '^KITADUTA_DATABASE_URL=' "${LM_ENV}" > /tmp/lm.env.tmp || true
printf "KITADUTA_DATABASE_URL=%s\n" "${DBURL}" >> /tmp/lm.env.tmp
mv /tmp/lm.env.tmp "${LM_ENV}"
chown yanhardiyanto:yanhardiyanto "${LM_ENV}"
chmod 600 "${LM_ENV}"

echo "✅ KITADUTA_DATABASE_URL berhasil ditautkan ke ${LM_ENV}"
sudo -u yanhardiyanto bash -c "cd ${LM_DIR} && pm2 restart lazmitra-app --update-env"
echo "✅ lazmitra-app berhasil di-restart!"
