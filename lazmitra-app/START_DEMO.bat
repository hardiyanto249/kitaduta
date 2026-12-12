@echo off
title LAZMitra Wilayah - Prototipe Lokal (lazmitra.my.id)
cd /d "%~dp0"
echo ============================================================
echo   LAZMitra Wilayah (lazmitra.my.id) - Prototipe Opsi 1
echo ============================================================
echo   Beranda        : http://localhost:3000
echo   Portal Relawan : http://localhost:3000/saya/muthmainah
echo   Bio Link Publik: http://localhost:3000/p/andon-insani
echo   Dashboard Admin: http://localhost:3000/admin
echo ============================================================
echo.
start "" http://localhost:3000
pnpm run start
pause
