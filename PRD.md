# Product Requirements Document (PRD) — Portal Duta Zakat

| Atribut | Detail |
|---|---|
| **Nama Produk** | Portal Duta Zakat & Admin |
| **Versi Dokumen** | 2.0 (Post-Security Hardening & REST API) |
| **Tanggal Penyusunan** | 10 Desember 2026 |
| **Platform Target** | Google Apps Script Web App, Google Sheets, Google Drive |
| **URL Deployment** | `https://script.google.com/macros/s/AKfycbzy_QVzPmn-0Bv3tDPW_5gur9ip7qdrGjYJl15WpCFxv7izmG0vj-7A1EzD_TxOOC-qmA/exec` |
| **Basis Kode Terkait** | `kode_gs_lengkap_diperkuat_keamanan_validasi.js`, `frontend_final_index_html_aman_xss_terintegrasi_sesi.html` |

---

## 1. Ringkasan Eksekutif & Latar Belakang

**Portal Duta Zakat** adalah aplikasi web kolaboratif berbasis Google Workspace (Google Apps Script + Google Sheets + Google Drive) untuk mengelola, memantau, dan mengaudit penghimpunan dana zakat, infak, sedekah, dan fidyah oleh para Duta Zakat yang tersebar di berbagai Mitra Lembaga Amil Zakat (LAZ).

### Masalah yang Diselesaikan
1. **Fragmentasi Data Lintas Lembaga**: Duta Zakat bermitra dengan beberapa LAZ sekaligus (misalnya BAZNAS, IZI, LAZ Al-Azhar, Dompet Dhuafa), sehingga sulit melihat akumulasi total organisasi maupun pemeringkatan lintas lembaga dalam satu tempat.
2. **Rekapitulasi Manual & Risiko Kesalahan**: Pembaruan capaian mingguan melalui spreadsheet manual rawan menimpa histori pekan sebelumnya tanpa jejak arsip atau mekanisme rollback.
3. **Keterbatasan Transparansi untuk Duta**: Duta kesulitan memantau rincian 6 jenis akad penghimpunan, progres target pribadi, estimasi reward, dan riwayat kenaikan mingguan secara mandiri.
4. **Distribusi Informasi & Apresiasi Lambat**: Pengiriman laporan capaian lewat WhatsApp, verifikasi pendaftar baru, serta penerbitan piagam penghargaan membutuhkan proses administratif yang lama.
5. **Kebutuhan Integrasi Sistem Eksternal**: Sistem pihak ketiga atau CRM lembaga mitra perlu mendorong data transaksi penghimpunan maupun menarik statistik capaian secara terprogram.

---

## 2. Tujuan Bisnis & Metrik Keberhasilan (KPI)

| Tujuan Bisnis | Metrik Keberhasilan |
|---|---|
| **Sentralisasi Penghimpunan Multi-LAZ** | 100% data rekap penghimpunan dari seluruh mitra lembaga terakumulasi ke dalam 6 akad standar dalam satu dashboard. |
| **Transparansi & Motivasi Duta** | Duta dapat memantau progres pribadi, dual leaderboard (internal & lintas lembaga), dan estimasi reward secara real-time setelah login. |
| **Efisiensi Operasional Admin** | Proses impor rekap Excel/CSV + pengarsipan pekan lama + blast notifikasi WhatsApp selesai dalam satu alur kerja tanpa kehilangan data historis. |
| **Keamanan & Tata Kelola Akses** | Seluruh fungsi admin terlindungi sesi server-side, PIN tersimpan dalam hash SHA-256 salted, endpoint REST API menggunakan key terpisah dari WhatsApp Gateway, dan output UI aman dari XSS. |
| **Otomatisasi Apresiasi** | Duta yang mencapai target 100% dapat langsung mengunduh E-Piagam beresolusi tinggi (2000×1414 px) secara mandiri. |

---

## 3. Persona Pengguna & Matriks Hak Akses

### 3.1. Daftar Persona
1. **Calon Duta Zakat (Publik / Unauthenticated)**
   - Mengakses halaman login/registrasi publik, mendaftar secara mandiri, atau memulihkan PIN yang terlupa via WhatsApp.
2. **Member / Duta Zakat**
   - Relawan/duta penghimpun dana zakat yang telah disetujui admin dan terdaftar di `Data_Member`.
3. **Administrator**
   - Koordinator atau pengelola portal yang terdaftar di `Data_Admin` dengan akses penuh ke seluruh tab manajemen dan konfigurasi sistem.
4. **Sistem Mitra Eksternal (API Consumer)**
   - Aplikasi atau skrip otomasi pihak ketiga yang berinteraksi melalui endpoint REST API (`doGet` / `doPost`) menggunakan `REST_API_KEY`.

### 3.2. Matriks Hak Akses (RBAC)

| Kapabilitas / Fitur | Publik | Member | Admin | API Consumer |
|---|:---:|:---:|:---:|:---:|
| Melihat daftar lembaga untuk registrasi (`getPublicInitData`) | ✅ | ✅ | ✅ | ❌ |
| Mendaftar sebagai calon duta (`submitPendaftaranDuta`) | ✅ | ❌ | ❌ | ❌ |
| Permintaan Lupa PIN via WA (`requestForgotPin`) | ✅ | ✅ | ✅ | ❌ |
| Login dengan No. WA & PIN (`loginUser`) | ✅ | ✅ | ✅ | ❌ |
| Melihat Dashboard Pribadi, 6 Akad, Reward, Dual Leaderboard, Tren Pekan | ❌ | ✅ | ❌ | ❌ |
| Pratinjau & Unduh E-Piagam (jika progres ≥ 100%) | ❌ | ✅ | ❌ | ❌ |
| Mengganti PIN sendiri (`changeMemberPin`) | ❌ | ✅ | ❌ | ❌ |
| Melihat Dashboard Eksekutif, Grafik 6 Akad, Pembagian Hasil | ❌ | ❌ | ✅ | ❌ |
| Ekspor Laporan Lengkap Multi-Sheet `.xlsx` | ❌ | ❌ | ✅ | ❌ |
| Impor Rekap Penghimpunan + Arsip Otomatis + Rollback Batch | ❌ | ❌ | ✅ | ❌ |
| CRUD Member, Impor Massal Member, Reset PIN, Kirim WA Capaian/Blast | ❌ | ❌ | ✅ | ❌ |
| Verifikasi Pendaftaran (`Setujui` / `Tolak`) | ❌ | ❌ | ✅ | ❌ |
| CRUD Mitra Lembaga + Upload/Hapus Blangko Piagam Kustom | ❌ | ❌ | ✅ | ❌ |
| Pengaturan Sistem (WA Gateway, REST API Key, Reward, Split 6 Akad, Template WA, CRUD Admin) | ❌ | ❌ | ✅ | ❌ |
| Akses REST API (`getStats`, `getMember`, `addPenghimpunan`, `addPenghimpunanBatch`) | ❌ | ❌ | ❌ | ✅ (dengan `api_key`) |

---

## 4. Kategori Akad Penghimpunan & Aturan Bisnis Inti

### 4.1. Daftar 6 Akad Resmi
Sistem menstandarkan seluruh transaksi penghimpunan ke dalam 6 kategori kanonik:
1. `Zakat Fitrah`
2. `Zakat Maal/Zakat Profesi`
3. `Fidyah`
4. `Infak Sedekah`
5. `Infak Terikat Daerah`
6. `Infak Palestina`

### 4.2. Aturan Reward Duta Zakat
- Konfigurasi tersimpan di `Pengaturan_WA`:
  - `REWARD_MIN_NOMINAL` (default: `Rp 5.000.000`)
  - `REWARD_PERSEN` (default: `5%`)
- **Kelayakan (`eligible`)**: `terkumpul >= rewardMinNominal` dan `(rewardMinNominal > 0 || terkumpul > 0)`.
- **Nominal Estimasi Reward**: `Math.round((terkumpul * rewardPersen) / 100)` jika layak, atau `0` jika belum memenuhi syarat minimum.

### 4.3. Matriks Pembagian Hasil (LAZ Mitra · Daerah · Wilayah)
Setiap akad memiliki persentase pembagian alokasi ke **LAZ Mitra**, **Daerah**, dan **Wilayah** yang dapat disesuaikan di Tab 5 Pengaturan Sistem. Nilai default:

| Jenis Penghimpunan | LAZ Mitra (%) | Daerah (%) | Wilayah (%) | Total (%) |
|---|---:|---:|---:|---:|
| Zakat Fitrah | 12.5 | 50.0 | 37.5 | 100.0 |
| Zakat Maal/Zakat Profesi | 12.5 | 50.0 | 37.5 | 100.0 |
| Fidyah | 12.5 | 50.0 | 37.5 | 100.0 |
| Infak Sedekah | 20.0 | 50.0 | 30.0 | 100.0 |
| Infak Terikat Daerah | 10.0 | 70.0 | 20.0 | 100.0 |
| Infak Palestina | 15.0 | 35.0 | 50.0 | 100.0 |

---

## 5. Kebutuhan Fungsional (Functional Requirements)

### FR-01: Autentikasi Terpadu & Pemulihan PIN
- **Login (`loginUser`)**:
  - Pengguna masuk menggunakan **Nomor WhatsApp** (normalisasi otomatis `08...` → `628...`) dan **PIN 6 digit**.
  - Sistem mengecek kecocokan kredensial di `Data_Admin` terlebih dahulu, lalu `Data_Member`.
  - **Rate Limiting**: Maksimal **5 percobaan gagal** per nomor WhatsApp dalam jendela **15 menit (900 detik)**; percobaan ke-6 dikunci sementara dengan pesan error yang jelas. Counter di-reset otomatis saat login berhasil.
  - **Anti-Enumerasi Status Akun**: Jika kombinasi WA/PIN tidak cocok di `Data_Member`, sistem mengembalikan pesan generik *"Nomor WhatsApp atau PIN tidak terdaftar."* tanpa membocorkan apakah nomor berstatus pending.
  - **Sesi Server-Side**: Menghasilkan `sessionToken` (dua UUID tergabung) yang aktif selama **4 jam (14.400 detik)** dan diperpanjang otomatis setiap kali dipakai.
- **Lupa PIN (`requestForgotPin`)**:
  - Terbatas maksimal **2 permintaan** per nomor WhatsApp dalam **15 menit**.
  - Membutuhkan WhatsApp Gateway aktif (`API_KEY` terisi).
  - Mengembalikan pesan netral identik baik untuk nomor terdaftar maupun tidak terdaftar guna mencegah *account enumeration*.
  - Jika nomor ditemukan di `Data_Member` atau `Data_Admin`, sistem membuat PIN sementara 6 digit acak, mengirimkannya ke WhatsApp pengguna, dan menyimpan hash SHA-256 ke spreadsheet apabila pengiriman WA berhasil.
- **Logout (`logout` / `destroySessionToken`)**:
  - Menghapus token sesi di server (`CacheService`) dan membersihkan state UI di browser.

### FR-02: Pendaftaran Mandiri Calon Duta Zakat
- **Alur Pengguna**: Pada tab *"Daftar Duta Baru"* di halaman awal, calon duta mengisi:
  - Nama Lengkap (minimal 3 karakter, maks 80).
  - Nomor WhatsApp aktif (validasi format Indonesia: 10–15 digit, diawali `08` atau `628`).
  - Buat PIN Login (tepat 6 digit angka `^\d{6}$`).
  - Pilihan Mitra Lembaga Zakat (dimuat dinamis dari `Target_Lembaga`).
  - Domisili / Keterangan Singkat (minimal 3 karakter, maks 160).
  - *(Opsional backend)* Dukungan unggah dokumen pendukung ke folder Google Drive `Berkas_Pendaftaran_Duta_Zakat`.
- **Aturan & Validasi**:
  - Rate limit pendaftaran: maksimal **3 percobaan** per nomor WA dalam **30 menit (1800 detik)**.
  - Menolak nomor WA yang sudah aktif di `Data_Member` atau sedang memiliki pengajuan `Pending` di `Pendaftaran_Duta`.
  - Menolak nama lembaga yang tidak terdaftar di `Target_Lembaga`.
  - PIN disimpan dalam bentuk hash `SHA256$...` pada sheet `Pendaftaran_Duta` dengan status awal `Pending`.
- **Catatan Backlog UI (K-04)**: Saat ini form registrasi baru memiliki 1 input PIN tanpa kolom *Konfirmasi PIN*. Penambahan kolom *Konfirmasi PIN* sisi client menjadi target peningkatan UX minor.

### FR-03: Dashboard Member — Capaian Pribadi, Reward & 6 Akad
- Menampilkan identitas member: Nama lengkap, Mitra Lembaga, ID Duta, lencana Peringkat di Lembaga (`#rank`), dan Peringkat Lintas Lembaga (`#rank`).
- Menampilkan 3 kartu metrik utama: **Terkumpul Pribadi**, **Target Pribadi**, dan **Sisa Target**, dilengkapi progress bar persentase capaian (maksimal tampilan 100%).
- Menampilkan **Kartu Estimasi Reward Duta Zakat** dengan badge status (*Memenuhi Syarat* / *Belum Memenuhi Syarat*), syarat minimum nominal, persentase reward, dan estimasi nominal dalam Rupiah.
- Menampilkan grid 6 kartu rincian capaian pribadi untuk masing-masing jenis akad.

### FR-04: Dashboard Member — Capaian Kolektif & Dual Leaderboard
- Menampilkan kartu akumulasi kolektif organisasi (`Total Terkumpul` vs `Total Target` seluruh lembaga beserta progress bar) dan grafik batang (*Bar Chart* Chart.js) perbandingan **Terkumpul vs Target** tiap Mitra Lembaga.
- Menampilkan **Leaderboard Top 10 Duta Zakat** dengan pengalih cakupan (*toggle*):
  - **Lintas Lembaga**: Top 10 duta terbaik dari seluruh mitra lembaga.
  - **Internal Lembaga**: Top 10 duta terbaik sesama lembaga milik user.
  - Menampilkan badge medali (🥇, 🥈, 🥉) untuk peringkat 1–3, penanda baris *"Anda"*, serta indikator posisi dan jumlah total peserta.

### FR-05: Dashboard Member — Tren Mingguan & Rincian Akad Terkini
- **Tren Perkembangan Pekan**: Menggabungkan riwayat snapshot dari `Riwayat_Arsip` (dikelompokkan per `Batch_ID`) dan capaian aktif terkini, menghitung selisih kenaikan antarperiode (`kenaikanPekan`), serta menandai baris aktif terbaru.
- **Rincian Akad Terkini**: Tabel daftar transaksi/catatan penghimpunan aktif pribadi (tanggal, jenis akad, keterangan/donatur, nominal) yang dapat difilter per akad melalui dropdown (Semua Jenis / 1 dari 6 akad) beserta ringkasan jumlah catatan dan subtotal nominal terfilter.

### FR-06: E-Piagam Penghargaan Otomatis
- **Kondisi Muncul**: Banner E-Piagam hanya tampil apabila `targetPribadi > 0` dan `totalTerkumpulPribadi >= targetPribadi` (capaian ≥ 100%).
- **Pratinjau & Desain**:
  - Dirender menggunakan HTML5 Canvas beresolusi tinggi **2000 × 1414 px** (rasio landscape A4).
  - **Dua Mode Latar**:
    1. *Blangko Kustom Lembaga*: Jika lembaga memiliki `Template_Piagam_DriveID` valid, backend mengunduh file gambar dari Google Drive sebagai data URI base64 dan merender teks nama duta, nomor piagam, ID, nominal capaian, dan tanggal terbit di atasnya.
    2. *Template Standar Sistem*: Bingkai ornamen hijau-emas, nomor piagam otomatis (`01/PIAGAM-DZ/<LEMBAGA>/<ID_DUTA>/<TAHUN>`), tanda tangan Pimpinan Lembaga & Ketua Organisasi Kolaborasi, serta stempel verifikasi digital.
- **Ekspor**: Tombol unduh menghasilkan file PNG bernama `E-Piagam_<Lembaga>_<Nama>.png`.

### FR-07: Ganti PIN Mandiri Member
- Member dapat membuka modal **Ganti PIN Keamanan**, memasukkan *PIN Lama*, *PIN Baru (6 digit)*, dan *Konfirmasi PIN Baru*.
- Validasi kecocokan PIN baru & konfirmasi di sisi client; validasi token sesi (`requireMemberSession`), kecocokan PIN lama, format 6 digit, dan larangan PIN baru sama dengan PIN lama di sisi server.

### FR-08: Portal Admin — Ringkasan Eksekutif, Grafik, Pembagian Hasil & Ekspor Excel
- **4 Kartu Statistik Utama**: Total Duta Terdaftar (`N Member`), Mitra Lembaga Zakat (`N Lembaga`), Total Penghimpunan Global (`Rp`), Total Estimasi Reward Duta (`Rp`).
- **Panel Akumulasi Global 6 Akad**: Grafik Donat (Chart.js) dengan *empty state* informatif bila data Rp 0, disertai 6 kartu rincian nominal & persentase kontribusi masing-masing akad.
- **Panel Pembagian Hasil**: Ringkasan total alokasi **LAZ Mitra**, **Daerah**, dan **Wilayah** serta tabel breakdown nominal dan persentase untuk masing-masing dari 6 akad.
- **Ekspor Laporan Lengkap (`.xlsx`)**: Dihasilkan di sisi client menggunakan SheetJS dengan multi-sheet:
  1. `Rekap Global Member` (seluruh member terurut nominal tertinggi + baris total keseluruhan + 6 kolom akad + reward).
  2. `Rekap Global Per Jenis` (ringkasan 6 akad & proporsi %).
  3. `Pembagian Per Jenis` (detail alokasi LAZ Mitra, Daerah, Wilayah).
  4. `Peringkat <Nama Lembaga>` (satu sheet terpisah untuk setiap lembaga terdaftar).

### FR-09: Portal Admin Tab 1 — Impor Rekap Penghimpunan & Rollback Batch
- **Unggah File**: Mendukung `.xlsx`, `.xls`, dan `.csv`, serta menyediakan tombol *Unduh Contoh Format CSV*.
- **Parsing Fleksibel**: Mengenali berbagai variasi header (`id_duta`, `jenis`/`akad`/`program`, `nominal`/`jumlah`, `tanggal`, `donatur`/`muzaki`) dan menormalkan jenis akad secara otomatis.
- **Pratinjau & Konfirmasi**: Menampilkan jumlah baris valid, total nominal, tabel preview, dan checkbox opsional *"Kirim notifikasi update capaian via WhatsApp ke member terdampak"*.
- **Pengarsipan Otomatis (`importRekapBatch`)**: Sebelum menyimpan baris baru untuk lembaga terpilih, seluruh data aktif lembaga tersebut pada `Rekap_Penghimpunan` dipindahkan ke `Riwayat_Arsip` dengan timestamp arsip. Baris baru diberi kode `BATCH-yyyyMMdd-HHmmss`.
- **Riwayat Batch & Rollback (`rollbackImportBatch`)**: Menampilkan daftar batch berstatus `Aktif` dan `Diarsipkan`. Admin dapat membatalkan batch `Aktif` untuk menghapus baris batch tersebut dari `Rekap_Penghimpunan` dan memulihkan batch arsip terakhir milik lembaga yang sama dari `Riwayat_Arsip`.

### FR-10: Portal Admin Tab 2 — Manajemen Data Member & Penyiaran WA
- **Tambah Member Manual**: Form input `idOrg` (otomatis terisi `idOrganisasiTetap`), `nama`, `noWa`, `pin` (6 digit), `lembaga`, `idDuta`, dan `target`.
- **Impor Duta Zakat Massal (`importMembersBatch`)**: Unggah file `.xlsx`/`.xls`/`.csv` daftar duta dari lembaga mitra + tombol *Unduh Template CSV Duta*. Otomatis melewati baris duplikat (berdasarkan `No_WA` atau kombinasi `Lembaga|ID_Duta`). Default PIN `123456` bila kolom PIN kosong/tidak valid.
- **Tabel Data Member**:
  - Pencarian real-time (Nama, ID Duta, ID Organisasi, Lembaga), filter per Lembaga Zakat, dan pengurutan (Nominal Tertinggi, Nominal Terendah, Persentase Target Tertinggi).
  - Menampilkan peringkat dinamis sesuai cakupan filter, total cakupan terhimpun, dan total estimasi reward.
  - PIN selalu disamarkan (`••••••`) di tabel maupun payload server.
- **Aksi Per Member**:
  - **Kirim WA**: Mengirim laporan capaian personal sesuai template ke nomor WA member.
  - **Salin Info**: Menyalin teks detail akun login member ke clipboard.
  - **Edit**: Mengubah profil/target member (PIN opsional jika ingin diganti).
  - **Reset PIN**: Menghasilkan PIN acak 6 digit baru, meng-hash ke database, dan mengirimkannya via WA jika gateway aktif. *(Catatan Backlog UI K-05: Saat ini PIN baru masih ditampilkan dalam dialog `alert()` browser; direkomendasikan diganti modal UI internal).*
  - **Hapus**: Menghapus baris member dari `Data_Member`.
- **Blast Massal**: Tombol *"Kirim Laporan WA ke Semua"* mengirim pesan update capaian ke seluruh member dengan jeda 600 ms antar pesan.

### FR-11: Portal Admin Tab 3 & 4 — Verifikasi Pendaftar & Mitra Lembaga
- **Tab 3 — Verifikasi Pendaftar**:
  - Menampilkan badge jumlah antrean `Pending` di sidebar.
  - Menampilkan kartu setiap pendaftar (timestamp, nama, No. WA, lembaga pilihan, domisili/keterangan, tautan dokumen pendukung jika ada).
  - Admin menetapkan `ID Organisasi` (default dari pengaturan), `ID Duta Lembaga`, dan `Target Pribadi`, lalu memilih **Setujui** (memindahkan ke `Data_Member`, mengubah status menjadi `Disetujui`, mengirim WA aktivasi) atau **Tolak** (mengubah status menjadi `Ditolak`).
- **Tab 4 — Mitra Lembaga**:
  - Menambah mitra lembaga baru dengan target kolektif dan unggah blangko piagam opsional (`.jpg`/`.jpeg`/`.png`, maksimal **4 MB**) ke Google Drive.
  - Mengedit nama lembaga (otomatis memperbarui referensi nama lembaga di `Data_Member` dan `Rekap_Penghimpunan`), target kolektif, atau mengganti/menghapus blangko piagam kustom.
  - Proteksi hapus: menolak penghapusan lembaga jika masih terdapat member aktif yang terdaftar di lembaga tersebut.

### FR-12: Portal Admin Tab 5 — Pengaturan Sistem & Akun Admin
- **Integrasi WhatsApp Gateway**: Pilihan provider (`StarSender`, `Fonnte`, `OneSender`, `Wablas/Wablast`), `API Key / Device Token` (disimpan server-side, tidak pernah dikirim balik ke DOM), `Custom Endpoint URL` opsional, dan tombol *"Kirim Tes WA"*.
- **Integrasi REST API**: Input `REST API Key` yang tersimpan **terpisah** dari API Key WA Gateway (`REST_API_KEY` vs `API_KEY`), dilengkapi status indikator aktif/belum aktif tanpa mengekspos nilai key ke DOM.
- **Identitas Organisasi & Reward**: Nama Organisasi, Nama Pimpinan/Koordinator, ID Organisasi Tetap, Syarat Minimum Reward (Rp), Persentase Reward (%), dan URL Publik Web App Portal.
- **Matriks Pembagian 6 Akad**: Tabel input persentase LAZ Mitra, Daerah, dan Wilayah per akad dengan kalkulasi total % secara langsung.
- **Editor Template Pesan WA**: 3 textarea untuk template `Update Capaian`, `Aktivasi Pendaftaran`, dan `Info Akun Login` dengan daftar 14 variabel placeholder otomatis serta tombol *Kembalikan Redaksi Bawaan*.
- **Manajemen Akun Administrator**: Tambah admin baru, edit admin (dengan notifikasi WA otomatis bila nomor/PIN berubah dan pembaruan sesi jika mengedit diri sendiri), serta hapus admin dengan proteksi server-side anti-hapus diri sendiri dan anti-hapus admin terakhir.

### FR-13: REST API Publik untuk Sistem Pihak Ketiga
- Autentikasi via `api_key` (query parameter pada `GET`, body/query pada `POST`) yang dicocokkan terhadap `REST_API_KEY`.
- Rate limiting per `api_key` pada `doPost`: maksimal **60 request per menit**.
- **Endpoint**:
  - `GET ?action=getStats&api_key=...`: Statistik global (`totalMember`, `totalGlobal`, `globalPerJenis`, `totalLembaga`).
  - `GET ?action=getMember&id_duta=...&lembaga=...&api_key=...`: Detail capaian satu duta.
  - `POST action=addPenghimpunan`: Menambahkan 1 record penghimpunan (`batchId: API-...`) dengan opsi `kirim_notif_wa`.
  - `POST action=addPenghimpunanBatch`: Menambahkan hingga **500 record** dalam 1 request (`batchId: APIBATCH-...`) dengan validasi per baris dan opsi `kirim_notif_wa`.

---

## 6. Kebutuhan Non-Fungsional (Non-Functional Requirements)

| Kategori | Spesifikasi |
|---|---|
| **Keamanan Kredensial** | Seluruh PIN di-hash menggunakan `SHA-256` dengan salt `PDZ_SALT_2026_V2_`; PIN legacy plaintext dimigrasi otomatis saat login berhasil. API Key WA dan REST API Key tidak pernah dikirim ke client DOM. |
| **Proteksi Serangan Web** | Seluruh data dinamis dari spreadsheet di-escape dengan `escapeHtml()` sebelum disisipkan ke DOM untuk mencegah Stored XSS. Halaman disajikan dengan `XFrameOptionsMode.ALLOWALL` sesuai arsitektur Web App GAS. |
| **Otorisasi & Sesi** | Seluruh fungsi admin wajib memanggil `requireAdminSession(sessionToken)` dan fungsi member sensitif memanggil `requireMemberSession(sessionToken)`. Helper internal memakai akhiran `_` agar tidak terekspos oleh runtime `google.script.run`. |
| **Anti-Brute Force & Anti-Enumerasi** | Rate limit login (5x/15 menit), lupa PIN (2x/15 menit), pendaftaran (3x/30 menit), dan REST API POST (60x/menit). Pesan error netral pada Lupa PIN dan login gagal. |
| **Batasan Kuota & Skalabilitas** | Mengikuti batasan Google Apps Script (maks 6 menit per eksekusi RPC, `CacheService` maks 100 KB/item & TTL maks 6 jam; sesi diset 4 jam). Pengiriman WA massal diberi jeda 600 ms/pesan dan REST API batch dibatasi 500 record/request. |
| **Kompatibilitas & UX** | Antarmuka responsif (desktop & mobile) berbasis Tailwind CSS; mendukung unduh `.xlsx` (SheetJS), CSV template, grafik interaktif (Chart.js), dan ekspor PNG piagam resolusi 2000×1414 px. |

---

## 7. Status Audit Keamanan & Roadmap Backlog

Berdasarkan **Laporan Pengujian (27 November 2026)** dan pembaruan kode pada **29 November 2026**:

| ID Temuan | Deskripsi | Status Saat Ini (29 Nov 2026) |
|---|---|---|
| **K-01** | Tidak ada Rate Limiting / Brute-Force Lockout pada Login | ✅ **Sudah Diperbaiki di Backend** (`LOGIN_MAX_ATTEMPTS = 5`, lockout 15 menit via `CacheService`). Perlu uji regresi ulang di deployment aktif. |
| **K-02** | Account Status Enumeration pada Login akun pending | ✅ **Sudah Diperbaiki di Backend** (validasi WA+PIN dulu, pesan error generik jika gagal). |
| **K-03** | API Key WA Gateway dikirim penuh ke DOM client | ✅ **Sudah Diperbaiki di Backend & Frontend** (`apiKey: ''`, `restApiKey: ''`, tombol "Lihat" dihapus). |
| **K-06 / S-01** | Verifikasi otorisasi server-side fungsi admin via DevTools Console | ⚠️ **Perlu Uji Manual Pasca-Deploy** (mekanisme `requireAdminSession` dan suffix `_` sudah ada di kode, perlu konfirmasi di instance Web App terpublikasi). |
| **K-04** | Tidak ada field *Konfirmasi PIN* pada form Registrasi Publik | 📋 **Backlog P3** — Tambahkan input konfirmasi PIN dan validasi kecocokan di `#register-form`. |
| **K-05** | PIN baru hasil Reset PIN ditampilkan dalam `alert()` plaintext | 📋 **Backlog P3** — Ganti `alert()` di `handleResetMemberPin()` dengan modal UI internal + auto-copy clipboard. |
| **DOC-API** | Penyelarasan nama key pada `DOKUMENTASI_API.md` | 📋 **Minor Doc** — `DOKUMENTASI_API.md` masih menyebut "API Key / Device Token", padahal kode aktual sudah memisahkan `REST API Key` (`REST_API_KEY`) dari WA Gateway `API_KEY`. |
