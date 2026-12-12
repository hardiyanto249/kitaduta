# LAZMitra Wilayah (`lazmitra.my.id`) — Prototipe Opsi 1 (Next.js + Supabase)

Prototipe kerja Sistem Penghimpunan, Bio Link Pribadi (pengganti 150 akun Lynk.id), Smart Redirector Affiliate, dan Mesin Agregasi 4 LAZ (**Harfa, Yakesma, IZI, Rumah Zakat**) untuk 141–150 anggota wilayah (Ramadhan 1448 H & sepanjang tahun).

## Fitur Utama yang Sudah Berfungsi di Prototipe

1. **Gerbang Masuk Tanpa Password (`/`)**: Anggota cukup mengetik 2–3 huruf nama sendiri untuk langsung masuk ke Portal Sebar.
2. **Portal Sebar 1-Klik WA & IG (`/saya/[slug]`)**:
   - Menampilkan **7 Modul Program** (Zakat Fitrah, Zakat Maal, Zakat Profesi, Fidyah, Infak Terikat, Sedekah, Bantuan Dunia Islam) sesuai konfigurasi periode aktif.
   - Tombol besar **Sebarkan ke WhatsApp** (langsung mengisi copywriting dakwah + Smart Link affiliate LAZ pilihan anggota).
   - Tombol **Salin Caption IG** & **Generator Poster PNG + QR Code otomatis** siap unggah ke Status WA / IG Story.
   - Kartu **Perolehan ZISWAF Saya** & **Link Bio Pribadi**.
3. **Halaman Bio Link Publik (`/p/[slug]`)**: Pengganti Lynk.id otomatis di domain sendiri (`lazmitra.my.id/p/nama`), lengkap dengan tombol **"Sebarkan ke WA"** di setiap 7 menu program (user cukup input nomor WA tujuan → otomatis membuka `https://wa.me/628xxx?text=...` dengan teks ajakan + link affiliate terpasang, atau pilih kontak/grup WA) serta **Form Konfirmasi Transfer Manual** agar tidak masuk *No Name*.
4. **Smart Redirector (`/go/[slug]/[program]`)**: Mencatat klik, menyediakan Open Graph Preview WA/IG, dan mengalihkan donatur ke URL affiliate resmi 4 LAZ.
5. **Dashboard Admin & Agregasi 4 LAZ (`/admin`)**:
   - **Importer Universal CSV/Excel 4 LAZ**: Auto-matching 3 lapis (Kode Mitra → 3 digit Kode Unik Transfer → Antrean *No Name*), normalisasi 7 kategori program, dan anti-duplikat berbasis hash.
   - **Master Mapping 141 Anggota Wilayah**: Kunci 1 anggota = maksimal 1 LAZ + tombol 1-klik kirim link pribadi ke WA anggota.
   - **Konfigurasi Multi-Periode & Non-Ramadhan**: Toggle program musiman & edit template URL affiliate 4 LAZ secara terpusat.
   - **1-Klik Export Excel (`.xlsx`)**: Format multi-sheet (`RINGKASAN`, `HARFA`, `YAKESMA`, `IZI`, `RUMAHZAKAT`, `WILAYAH`, `PERORANGAN`, `NO_NAME`) lengkap dengan bagi hasil 25%/75% dan 100%/0%.

---

## Cara Menjalankan di Komputer Lokal (Mode Prototipe)

Tanpa perlu setup database terlebih dahulu, prototipe otomatis berjalan menggunakan data riil anggota wilayah (`data/seed_relawan.json` -> `data/db.json`):

```bash
cd D:\Users\Yan\Panziswil\1448H\lazmitra-app
pnpm install
pnpm run dev
```

Buka browser ke:
- Beranda: `http://localhost:3000`
- Contoh Portal Relawan (Harfa): `http://localhost:3000/saya/muthmainah`
- Contoh Bio Link Publik (RZ): `http://localhost:3000/p/andon-insani`
- Dashboard Admin & Importer 4 LAZ: `http://localhost:3000/admin`

---

## Panduan Deploy Produksi ke `https://lazmitra.my.id`

Hasil pengecekan DNS domain `lazmitra.my.id`:
- Nameserver aktif di **Jagoan Hosting** (`ns1.jagoanhosting.com`, `ns2.jagoanhosting.com`).
- A Record saat ini (`157.66.34.57`) mengembalikan `HTTP 502 Bad Gateway` (nginx reverse proxy aktif namun service backend di server tersebut sedang tidak jalan).

### Jalur A — Deploy ke Vercel + Supabase (Direkomendasikan, Rp 0/bulan)
1. **Siapkan Supabase**:
   - Buat proyek gratis di [supabase.com](https://supabase.com).
   - Buka **SQL Editor** → jalankan isi file `supabase/schema.sql`.
   - Salin `NEXT_PUBLIC_SUPABASE_URL`, `NEXT_PUBLIC_SUPABASE_ANON_KEY`, dan `SUPABASE_SERVICE_ROLE_KEY`.
2. **Deploy ke Vercel**:
   - Push folder `lazmitra-app` ke repository GitHub/GitLab privat.
   - Import repository di [vercel.com](https://vercel.com) → masukkan Environment Variables (`.env.example`) dengan `NEXT_PUBLIC_SITE_URL=https://lazmitra.my.id`.
3. **Arahkan DNS `lazmitra.my.id` di Panel Jagoan Hosting**:
   - Di Vercel Project → **Settings → Domains** → tambahkan `lazmitra.my.id`.
   - Buka DNS Management di **Jagoan Hosting**, ubah:
     - `A Record` (`@` / `lazmitra.my.id`) → **`76.76.21.21`**
     - `CNAME` (`www`) → **`cname.vercel-dns.com`**
   - Tunggu propagasi 5–30 menit, HTTPS/SSL otomatis aktif dari Vercel!

### Jalur B — Deploy ke VPS Nginx Eksisting (`157.66.34.57`)
Jika Anda sudah memiliki VPS aktif di IP `157.66.34.57`:
```bash
pnpm install && pnpm run build
pm2 start npm --name lazmitra -- start
```
Lalu pastikan `nginx` melakukan `proxy_pass http://127.0.0.1:3000;`.
