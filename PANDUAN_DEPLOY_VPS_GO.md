# Panduan Onboarding & Operasional VPS (GoLang + PostgreSQL)
## Portal Duta Zakat — KitaDuta (`kitaduta.lazmitra.my.id`)

Panduan ini disusun sebagai referensi operasional tim admin dan maintenance server untuk instalasi baru, deployment pembaruan, backup data, serta troubleshooting harian **Portal Duta Zakat (KitaDuta)** di VPS Ubuntu/Debian.

---

## 1. Prasyarat VPS
- **OS:** Ubuntu 22.04 / 24.04 LTS atau Debian 12
- **Go:** 1.22+ (direkomendasikan Go 1.25.x; hanya dibutuhkan saat *compile* binary)
- **PostgreSQL:** 14+
- **Nginx + Certbot:** untuk reverse proxy HTTPS domain publik
- **Akses SSH:** user dengan hak `sudo`

---

## 2. Setup Awal PostgreSQL & Go

```bash
sudo apt update && sudo apt install -y postgresql postgresql-contrib nginx git curl
sudo -u postgres psql
```

Di dalam prompt `postgres=#`, buat user dan database:

```sql
CREATE USER kitaduta WITH PASSWORD 'GantiPasswordKuat123!';
CREATE DATABASE kitadutazakat OWNER kitaduta;
GRANT ALL PRIVILEGES ON DATABASE kitadutazakat TO kitaduta;
\q
```

Jika Go belum terpasang di VPS:

```bash
curl -fsSL https://go.dev/dl/go1.25.1.linux-amd64.tar.gz -o /tmp/go.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf /tmp/go.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' | sudo tee /etc/profile.d/golang.sh
source /etc/profile.d/golang.sh
go version
```

---

## 3. Build Binary & Konfigurasi `.env`

1. Masuk ke direktori aplikasi (default produksi: `/opt/kitadutazakat`):
   ```bash
   cd /opt/kitadutazakat
   cp .env.example .env
   nano .env
   ```
   Pastikan variabel penting berikut sudah diisi dengan benar:
   - `PORT=8095` (atau `8080` sesuai `proxy_pass` di Nginx)
   - `DATABASE_URL=postgres://kitaduta:GantiPasswordKuat123!@127.0.0.1:5432/kitadutazakat?sslmode=disable`
   - `UPLOAD_DIR=./uploads`
   - `WEB_DIR=./web`

2. Jalankan unit test dan compile binary tunggal:
   ```bash
   go test ./...
   go build -ldflags="-s -w" -o kitadutazakat ./cmd/server
   ```
   *(Migrasi skema `internal/db/migrations/001_init.sql` dan seed awal otomatis dijalankan aman secara idempoten saat aplikasi pertama kali start.)*

---

## 4. Menjalankan Layanan dengan Systemd

Contoh unit service tersedia di [`deploy/kitadutazakat.service`](deploy/kitadutazakat.service):

```bash
sudo mkdir -p /opt/kitadutazakat/uploads
sudo cp /opt/kitadutazakat/deploy/kitadutazakat.service /etc/systemd/system/kitadutazakat.service
sudo systemctl daemon-reload
sudo systemctl enable --now kitadutazakat
sudo systemctl status kitadutazakat --no-pager
```

Uji health check lokal:
```bash
curl -fsS http://127.0.0.1:8095/health
```

---

## 5. Reverse Proxy Nginx & SSL HTTPS (Certbot)

Contoh konfigurasi Nginx tersedia di [`deploy/nginx-kitaduta.lazmitra.my.id.conf`](deploy/nginx-kitaduta.lazmitra.my.id.conf):

```bash
sudo cp /opt/kitadutazakat/deploy/nginx-kitaduta.lazmitra.my.id.conf /etc/nginx/sites-available/kitaduta.lazmitra.my.id
sudo ln -sf /etc/nginx/sites-available/kitaduta.lazmitra.my.id /etc/nginx/sites-enabled/
sudo nginx -t && sudo systemctl reload nginx
```

Aktifkan sertifikat SSL gratis Let's Encrypt:
```bash
sudo apt install -y certbot python3-certbot-nginx
sudo certbot --nginx -d kitaduta.lazmitra.my.id
```

---

## 6. Prosedur Update Kode & Rollback Cepat

Untuk memperbarui aplikasi dari repository Git:
```bash
cd /opt/kitadutazakat
git pull origin main
go test ./...
go build -ldflags="-s -w" -o kitadutazakat.new ./cmd/server
mv kitadutazakat kitadutazakat.bak
mv kitadutazakat.new kitadutazakat
sudo systemctl restart kitadutazakat
curl -fsS http://127.0.0.1:8095/health
```

Jika terjadi kendala dan perlu rollback cepat ke binary sebelumnya:
```bash
cd /opt/kitadutazakat
mv kitadutazakat.bak kitadutazakat
sudo systemctl restart kitadutazakat
```

---

## 7. Backup Rutin Database & Folder Uploads

Data penting yang wajib di-backup berkala:
1. **Database PostgreSQL** (`kitadutazakat`)
2. **Folder `uploads/`** (berisi blangko E-Piagam kustom lembaga & berkas pendaftaran duta)

Contoh perintah backup manual / cron harian (`02:00 WIB`):
```bash
BACKUP_DIR=/var/backups/kitadutazakat
mkdir -p "$BACKUP_DIR"
STAMP=$(date +%Y%m%d_%H%M%S)

# 1. Dump PostgreSQL terkompresi
sudo -u postgres pg_dump -Fc kitadutazakat > "$BACKUP_DIR/kitadutazakat_${STAMP}.dump"

# 2. Arsipkan folder uploads/
tar -czf "$BACKUP_DIR/uploads_${STAMP}.tar.gz" -C /opt/kitadutazakat uploads

# 3. Bersihkan backup lebih lama dari 14 hari
find "$BACKUP_DIR" -type f -mtime +14 -delete
```

Untuk restore database dari dump:
```bash
sudo -u postgres pg_restore -d kitadutazakat --clean --if-exists /var/backups/kitadutazakat/kitadutazakat_YYYYMMDD_HHMMSS.dump
```

---

## 8. Troubleshooting Harian

| Gejala | Pemeriksaan Cepat | Solusi |
|---|---|---|
| **502 Bad Gateway di Browser** | `sudo systemctl status kitadutazakat` & `journalctl -u kitadutazakat -n 50 --no-pager` | Pastikan service aktif, port di `.env` cocok dengan `proxy_pass` Nginx (`8095`), dan PostgreSQL berjalan (`sudo systemctl status postgresql`). |
| **Gagal Upload Blangko / Impor Excel Besar (413)** | Cek `client_max_body_size` di config Nginx | Pastikan `client_max_body_size 12M;` (atau `15M;`) sudah terpasang lalu `sudo nginx -t && sudo systemctl reload nginx`. |
| **Login Pertama / Akun Default** | Cek tabel `data_admin` | Super Admin bawaan: No. WA `081234567890`, PIN `999999`. **Wajib segera ubah PIN** melalui Tab *Pengaturan → Manajemen Akun Administrator* setelah instalasi baru. |
| **Notifikasi WA Tidak Terkirim** | Cek Tab *Pengaturan → WA Gateway Global / Per Daerah* | Uji dengan tombol **Kirim Tes WA**, pastikan API Key aktif dan perangkat WA Gateway tersambung. |
| **Sinkronisasi LAZ Harfa Gagal** | Cek log `journalctl -u kitadutazakat -n 100` & tombol **Tes Koneksi (/ping)** di Tab Pengaturan | Pastikan `HARFA_API_KEY` valid dan firewall VPS mengizinkan koneksi HTTPS outbound ke `lazharfa.org`. |
