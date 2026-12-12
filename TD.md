# Technical Design Document (TD) — Portal Duta Zakat

| Atribut | Detail |
|---|---|
| **Nama Sistem** | Portal Duta Zakat & Admin |
| **Versi Dokumen** | 2.0 |
| **Tanggal Penyusunan** | 10 Desember 2026 |
| **Runtime Backend** | Google Apps Script (V8 Engine) |
| **File Sumber Utama** | `kode_gs_lengkap_diperkuat_keamanan_validasi.js`, `frontend_final_index_html_aman_xss_terintegrasi_sesi.html` |

---

## 1. Ikhtisar Arsitektur Sistem

Portal Duta Zakat menggunakan arsitektur **Serverless Monolith di Google Workspace**:
- **Presentation Layer (SPA)**: Satu file HTML/JS (`index.html` dari `frontend_final_index_html_aman_xss_terintegrasi_sesi.html`) yang disajikan oleh `HtmlService.createHtmlOutputFromFile('index')` dan berkomunikasi ke server melalui RPC asinkron `google.script.run`.
- **Application & API Layer**: Satu skrip Google Apps Script (`kode_gs_lengkap_diperkuat_keamanan_validasi.js`) yang menangani:
  - Permintaan web (`doGet` tanpa parameter `action`)
  - RPC internal dari UI (`loginUser`, `getAdminDashboardData`, `importRekapBatch`, dll.)
  - Endpoint REST API publik (`doGet` dengan `?action=...` dan `doPost`)
- **Ephemeral State & Security Layer**: `CacheService.getScriptCache()` untuk penyimpanan token sesi (`SESS_*`) dan penghitung rate limit (`RL_*`, `LOGIN_FAIL_*`, `API_RL_*`).
- **Persistence Layer**: Google Sheets (7 tab database terstruktur) dan Google Drive (2 folder penyimpanan lampiran dokumen & template piagam).
- **External Integration**: `UrlFetchApp` untuk pengiriman pesan ke 4 provider WhatsApp Gateway (StarSender, Fonnte, OneSender, Wablas/Wablast).

```mermaid
flowchart TD
    Browser["Browser Client (SPA HTML/Tailwind/Chart.js/SheetJS)"]
    ExtApp["Sistem Mitra Eksternal (cURL/Python/JS)"]
    GAS["Google Apps Script Web App (kode_gs...js)"]
    Cache["CacheService (ScriptCache: Session & Rate Limit)"]
    Sheets["Google Sheets (7 Tab Database)"]
    Drive["Google Drive (Berkas Pendaftar & Template Piagam)"]
    WA["WhatsApp Gateway (StarSender / Fonnte / OneSender / Wablas)"]

    Browser -- "HTTP GET (Web UI) & google.script.run RPC" --> GAS
    ExtApp -- "HTTP GET/POST + api_key (REST API)" --> GAS
    GAS <-- "Read/Write TTL Cache" --> Cache
    GAS <-- "SpreadsheetApp CRUD" --> Sheets
    GAS <-- "DriveApp Blob/Base64" --> Drive
    GAS -- "UrlFetchApp HTTPS POST" --> WA
```

---

## 2. Stack Teknologi & Dependensi

### 2.1. Backend (Google Apps Script)
| Layanan GAS | Fungsi dalam Sistem |
|---|---|
| `HtmlService` | Menyajikan UI (`index.html`) dengan `XFrameOptionsMode.ALLOWALL` dan viewport meta tag. |
| `ContentService` | Mengembalikan respons JSON terformat untuk REST API (`MimeType.JSON`). |
| `SpreadsheetApp` | Baca/tulis ke 7 sheet pada spreadsheet aktif. |
| `DriveApp` | Membuat folder otomatis dan menyimpan/membaca file dokumen pendaftar & blangko piagam. |
| `CacheService` | Menyimpan token sesi (TTL 14.400 detik) dan counter rate limiting (TTL 60–1.800 detik). |
| `Utilities` | `computeDigest(SHA_256)` untuk hashing PIN, `getUuid()` untuk token sesi, `formatDate()`, `base64Decode`/`base64Encode`, dan `sleep(600)` untuk throttling broadcast WA. |
| `UrlFetchApp` | Panggilan HTTP POST ke API WhatsApp Gateway. |
| `Session` | Mengambil timezone script (`Session.getScriptTimeZone()`) untuk format tanggal/timestamp. |

### 2.2. Frontend (Client-Side)
| Library / API | Versi / Sumber | Kegunaan |
|---|---|---|
| **Tailwind CSS** | `https://cdn.tailwindcss.com` | Styling antarmuka responsif dan utility classes. |
| **Chart.js** | `https://cdn.jsdelivr.net/npm/chart.js` | Bar chart perbandingan antar-lembaga (`lembagaChart`) & Doughnut chart proporsi 6 akad (`adminJenisChart`). |
| **SheetJS (XLSX)** | `https://cdn.sheetjs.com/xlsx-0.20.1/package/dist/xlsx.full.min.js` | Parsing unggahan `.xlsx`/`.xls`/`.csv` di client dan ekspor workbook multi-sheet `.xlsx`. |
| **Google Fonts** | `Cinzel` & `Plus Jakarta Sans` | Tipografi UI dan penulisan judul resmi E-Piagam. |
| **HTML5 Canvas 2D API** | Native Browser | Rendering sertifikat E-Piagam 2000×1414 px dan konversi ke PNG (`canvas.toDataURL('image/png')`). |

---

## 3. Desain Skema Database (Google Sheets)

Fungsi `setupDatabaseSheets()` menginisialisasi 7 tab sheet berikut pada spreadsheet aktif (dan menghapus `Sheet1` bawaan jika kosong dan jumlah sheet > 7):

### 3.1. `Data_Member`
Menyimpan seluruh akun Duta Zakat aktif.
| Kolom (Idx) | Nama Header | Tipe / Format | Keterangan |
|---|---|---|---|
| A (0) | `ID_Organisasi` | String (max 40) | ID seragam organisasi (misal: `ORG-ZAKAT`). |
| B (1) | `Nama_Lengkap` | String (max 80) | Nama lengkap duta. |
| C (2) | `No_WA` | String (`'08...` / `628...`) | Disimpan dengan prefix apostrof `'` agar angka nol awal tidak hilang. |
| D (3) | `PIN` | String | Format `SHA256$<64-hex>` (migrasi otomatis dari plaintext saat login). |
| E (4) | `Lembaga_Zakat` | String (max 80) | Nama mitra lembaga zakat (mengacu ke `Target_Lembaga`). |
| F (5) | `ID_Duta_Lembaga` | String (max 40) | Kode unik duta di lembaga mitra (kunci gabungan `Lembaga|ID_Duta`). |
| G (6) | `Target_Pribadi` | Number | Target penghimpunan pribadi dalam Rupiah. |

### 3.2. `Rekap_Penghimpunan`
Menyimpan seluruh transaksi / catatan akumulasi penghimpunan aktif saat ini.
| Kolom (Idx) | Nama Header | Tipe / Format | Keterangan |
|---|---|---|---|
| A (0) | `Tanggal_Update` | Date / String (`yyyy-MM-dd`) | Tanggal laporan/transaksi. |
| B (1) | `Lembaga_Zakat` | String | Nama mitra lembaga zakat. |
| C (2) | `ID_Duta_Lembaga` | String | ID duta di lembaga terkait. |
| D (3) | `Jenis_Penghimpunan` | String | Salah satu dari 6 nilai kanonik `DAFTAR_JENIS_PENGHIMPUNAN`. |
| E (4) | `Nama_Donatur` | String | Nama donatur / `"Akumulasi Lembaga"` / `"Akumulasi API"`. |
| F (5) | `Nominal_Terkumpul` | Number | Nominal > 0 dalam Rupiah. |
| G (6) | `Batch_ID` | String | Format `BATCH-yyyyMMdd-HHmmss`, `API-yyyyMMdd-HHmmss`, atau `APIBATCH-yyyyMMdd-HHmmss`. |

### 3.3. `Riwayat_Arsip`
Menyimpan snapshot data `Rekap_Penghimpunan` dari pekan sebelumnya saat admin mengimpor rekap baru untuk lembaga terkait.
| Kolom (Idx) | Nama Header | Tipe / Format | Keterangan |
|---|---|---|---|
| A (0) | `Tanggal_Arsip` | String (`yyyy-MM-dd HH:mm`) | Waktu pengarsipan dilakukan. |
| B (1) | `Tanggal_Laporan` | Date / String | Nilai kolom A asal dari `Rekap_Penghimpunan`. |
| C (2) | `Lembaga_Zakat` | String | Nama lembaga zakat. |
| D (3) | `ID_Duta_Lembaga` | String | ID duta lembaga. |
| E (4) | `Jenis_Penghimpunan` | String | Jenis akad penghimpunan. |
| F (5) | `Nama_Donatur` | String | Nama donatur / keterangan. |
| G (6) | `Nominal_Akumulasi` | Number | Nominal transaksi/akumulasi yang diarsipkan. |
| H (7) | `Batch_ID` | String | Kode batch asal (atau `ARSIP-<today>` jika kosong). |

### 3.4. `Target_Lembaga`
Menyimpan daftar mitra lembaga, target kolektif, dan referensi blangko piagam kustom.
| Kolom (Idx) | Nama Header | Tipe / Format | Keterangan |
|---|---|---|---|
| A (0) | `Lembaga_Zakat` | String (max 80) | Nama unik lembaga zakat. Seed awal: `BAZNAS`. |
| B (1) | `Target_Kolektif` | Number | Target penghimpunan lembaga. Seed awal: `500000000`. |
| C (2) | `Template_Piagam_DriveID` | String | File ID Google Drive gambar blangko piagam atau `-` untuk template bawaan. |

### 3.5. `Data_Admin`
Menyimpan akun administrator portal.
| Kolom (Idx) | Nama Header | Tipe / Format | Keterangan |
|---|---|---|---|
| A (0) | `No_WA` | String | Nomor WA login admin (disimpan dengan prefix `'`). Seed: `'081234567890`. |
| B (1) | `PIN` | String | Hash `SHA256$<hex>`. Seed: `hashPin('999999')`. |
| C (2) | `Nama_Admin` | String (max 80) | Nama tampilan admin. Seed: `Admin Utama`. |

### 3.6. `Pendaftaran_Duta`
Menyimpan antrean pendaftaran mandiri calon duta.
| Kolom (Idx) | Nama Header | Tipe / Format | Keterangan |
|---|---|---|---|
| A (0) | `Timestamp` | String (`yyyy-MM-dd HH:mm`) | Waktu pengajuan. |
| B (1) | `Nama_Lengkap` | String | Nama lengkap pendaftar. |
| C (2) | `No_WA` | String | Nomor WA pendaftar (prefix `'`). |
| D (3) | `PIN_Pilihan` | String | Hash `SHA256$<hex>` dari PIN pilihan pendaftar. |
| E (4) | `Lembaga_Pilihan` | String | Nama lembaga pilihan dari `Target_Lembaga`. |
| F (5) | `Domisili_Keterangan` | String | Domisili / keterangan singkat. |
| G (6) | `Link_Dokumen` | String | URL file Google Drive atau `-`. |
| H (7) | `Status` | Enum String | `Pending`, `Disetujui`, atau `Ditolak`. |

### 3.7. `Pengaturan_WA`
Penyimpanan konfigurasi sistem key-value (`Parameter`, `Nilai`).
| Parameter Key | Nilai Default / Format | Keterangan |
|---|---|---|
| `PROVIDER` | `starsender` | `starsender` \| `fonnte` \| `onesender` \| `wablas` |
| `API_KEY` | `""` | Token/API Key khusus WhatsApp Gateway (tidak dikirim ke client). |
| `REST_API_KEY` | `""` | Kunci autentikasi terpisah khusus endpoint REST API (tidak dikirim ke client). |
| `CUSTOM_ENDPOINT` | `""` | URL kustom endpoint WA Gateway (opsional). |
| `URL_PORTAL` | `""` | URL deployment Web App untuk tautan di pesan WA. |
| `NAMA_ORGANISASI` | `ORGANISASI PENGELOLA DUTA ZAKAT` | Muncul di E-Piagam & template WA. |
| `NAMA_KETUA` | `Pimpinan Organisasi` | Penandatangan di template standar E-Piagam. |
| `ID_ORGANISASI_TETAP` | `ORG-ZAKAT` | Nilai default ID Organisasi pada Verifikasi & Tambah Member. |
| `REWARD_MIN_NOMINAL` | `5000000` | Syarat minimum penghimpunan untuk reward duta (Rp). |
| `REWARD_PERSEN` | `5` | Persentase reward duta (0–100). |
| `PEMBAGIAN_AKAD_JSON` | JSON `DEFAULT_PEMBAGIAN_AKAD` | Matriks persentase `{ laz, daerah, wilayah }` per 6 akad. |
| `TPL_WA_CAPAIAN` | `DEFAULT_WA_TEMPLATES.capaian` | Template WA update capaian. |
| `TPL_WA_AKTIVASI` | `DEFAULT_WA_TEMPLATES.aktivasi` | Template WA aktivasi pendaftar disetujui. |
| `TPL_WA_AKUN` | `DEFAULT_WA_TEMPLATES.akun` | Template WA informasi akun login member. |

---

## 4. Desain Penyimpanan Google Drive

1. **Folder `Berkas_Pendaftaran_Duta_Zakat`**:
   - Dibuat otomatis oleh `submitPendaftaranDuta()` jika `form.fileData` dan `form.fileName` dikirim.
   - Penamaan file: `${nama.replace(/\s+/g, '_')}_${Date.now()}_${sanitizeText(form.fileName, 50)}`.
   - URL file (`file.getUrl()`) disimpan ke kolom `Link_Dokumen`.
2. **Folder `Template_Piagam_Lembaga_Zakat`**:
   - Dibuat otomatis oleh `saveCertTemplateToDrive_()` saat admin mengunggah blangko piagam (.jpg/.jpeg/.png, limit 4 MB di client).
   - Penamaan file: `Piagam_${lembagaName.replace(/\s+/g, '_')}_${Date.now()}_${sanitizeText(fileName, 50)}`.
   - ID file (`file.getId()`) disimpan ke kolom `Template_Piagam_DriveID` di `Target_Lembaga`.
   - Saat member yang mencapai 100% membuka dashboard (`buildMemberDashboardData_`), server membaca blob via `DriveApp.getFileById(id)` dan meng-encode ke `data:${mime};base64,${b64}` agar dapat digambar di HTML5 Canvas tanpa masalah CORS.

---

## 5. Arsitektur Keamanan & Manajemen Sesi

### 5.1. Hashing & Validasi PIN
- Fungsi `hashPin(pin)` menggunakan `Utilities.computeDigest(Utilities.DigestAlgorithm.SHA_256, 'PDZ_SALT_2026_V2_' + raw)` dan mengembalikan format `SHA256$<hex>`.
- `verifyPinMatch(storedPin, inputPin)` mengecek format `SHA256$`; untuk kompatibilitas mundur, PIN lama plaintext masih dicocokkan langsung dan langsung dimigrasi ke `SHA256$` pada saat `loginUser()` berhasil.
- Validasi format PIN (`isValidPin`): tepat 6 digit angka `/^\d{6}$/`.

### 5.2. Rate Limiting (`CacheService`)
| Aksi | Key Cache | Batas Maks | Jendela Waktu (TTL) | Perilaku |
|---|---|---:|---:|---|
| Login gagal (`loginUser`) | `LOGIN_FAIL_<cleanWa>` | 5 gagal | 900 dtk (15 mnt) | Hanya bertambah saat gagal; dihapus (`remove`) saat berhasil. |
| Lupa PIN (`requestForgotPin`) | `RL_FORGOT_PIN_<cleanWa>` | 2 req | 900 dtk (15 mnt) | Memblokir permintaan berulang untuk mencegah spam WA. |
| Daftar Duta (`submitPendaftaranDuta`) | `RL_REGISTER_DUTA_<cleanWa>` | 3 req | 1800 dtk (30 mnt) | Membatasi spam pendaftaran. |
| REST API POST (`doPost`) | `API_RL_<apiKey32>` | 60 req | 60 dtk (1 mnt) | Mengembalikan error JSON rate limit. |

### 5.3. Manajemen Sesi & Otorisasi Server-Side
- `createSessionToken(payload)` menghasilkan token `Utilities.getUuid() + '-' + Utilities.getUuid()` dan menyimpannya ke `CacheService` dengan key `SESS_<token>` selama **14.400 detik (4 jam)**.
- Payload sesi:
  - Admin: `{ role: 'admin', noWa, rawWa, nama, rowIndex }`
  - Member: `{ role: 'member', noWa, rawWa, rowIndex }`
- `getSessionData(token)` melakukan **sliding expiration** (memperbarui TTL 14.400 detik setiap kali token valid diakses).
- Seluruh fungsi admin wajib memanggil `requireAdminSession(sessionToken)` pada baris pertama; `changeMemberPin` dan `getMemberSessionData` wajib memanggil `requireMemberSession(sessionToken)`.
- Seluruh fungsi helper internal sensitif (`readWaConfig_`, `readRewardAndSplitConfig_`, `buildAdminDashboardData_`, `buildMemberDashboardData_`, `sendSingleWa_`, `broadcastCapaianToMembers_`, `apiAuthCheck_`, dll.) menggunakan akhiran garis bawah `_` agar tidak diekspos oleh Google Apps Script ke `google.script.run`.

### 5.4. Perlindungan Data Klien & Anti-XSS
- **Secret Isolation**: `buildAdminDashboardData_()` selalu mengosongkan `settings.apiKey = ''` dan `settings.restApiKey = ''`, hanya mengirim boolean `hasApiKey` dan `hasRestApiKey`.
- **Masking PIN**: `members` dan `admins` yang dikirim ke frontend selalu mengisi field `pin: '••••••'`.
- **Sanitasi Input & Output**:
  - Server: `sanitizeText(str, maxLen)` menghapus karakter newline/tab (`[\r\n\t]+`) dan memotong panjang string.
  - Client: `escapeHtml(unsafe)` mengubah `& < > " '` menjadi entitas HTML pada seluruh render tabel dinamis (`innerHTML`), kartu pendaftar, dan link dokumen (plus pengecekan `/^https?:\/\//i` untuk `fileUrl`).

### 5.5. Status Audit Keamanan (Berdasarkan Laporan 27 Nov vs Kode 29 Nov)
- **K-01 (Rate Limiting Login)**: Teratasi pada `loginUser()`.
- **K-02 (Account Status Enumeration)**: Teratasi; `loginUser()` tidak lagi mengecek `Pendaftaran_Duta` saat gagal login dan selalu mengembalikan pesan generik `'Nomor WhatsApp atau PIN tidak terdaftar.'`.
- **K-03 (Exposure API Key di DOM)**: Teratasi; key tidak dikirim ke frontend dan tombol "Lihat" dihapus.
- **K-04 & K-05 (Backlog Minor)**:
  - `K-04`: Tambahkan input `reg-pin-confirm` pada `#register-form` dan validasi kesesuaian sebelum memanggil `submitPendaftaranDuta`.
  - `K-05`: Ganti `alert(...)` pada `handleResetMemberPin()` dengan modal UI internal yang menyertakan salin otomatis ke clipboard dan pembersihan state modal saat ditutup.
- **K-06 / S-01**: Perlu verifikasi manual via DevTools Console pada Web App terpublikasi untuk memastikan pemanggilan `google.script.run.getAdminDashboardData('')` ditolak dengan error otorisasi dan `google.script.run.readWaConfig_()` tidak tersedia.

---

## 6. Spesifikasi Kontrak API & RPC

### 6.1. Daftar Fungsi `google.script.run` (Publik & Terproteksi)

| Nama Fungsi | Otorisasi | Parameter | Output Ringkas |
|---|---|---|---|
| `getPublicInitData()` | Publik | `-` | `{ lembagaList: string[] }` |
| `submitPendaftaranDuta(form)` | Publik | `{ nama, noWa, pin, lembaga, keterangan, fileName?, fileData? }` | `{ success, message? }` |
| `requestForgotPin(noWa)` | Publik | `noWa: string` | `{ success, message }` (netral anti-enumerasi) |
| `loginUser(noWa, pin)` | Publik | `noWa: string, pin: string` | `{ success, role, sessionToken, adminData? / pribadi & global & orgInfo? }` |
| `destroySessionToken(token)` | Token | `token: string` | `{ success: true }` |
| `getMemberSessionData(token)` | Member | `sessionToken: string` | Payload dashboard member lengkap |
| `changeMemberPin(token, oldPin, newPin)` | Member | `sessionToken, oldPin, newPin` | `{ success, message }` |
| `getAdminDashboardData(token)` | Admin | `sessionToken: string` | Payload dashboard admin lengkap |
| `importRekapBatch(token, lembaga, rows, sendWa)` | Admin | `sessionToken, lembaga, rows[], sendWa` | `{ success, batchId, importedCount, archivedCount, waReport, adminData }` |
| `rollbackImportBatch(token, batchId)` | Admin | `sessionToken, batchId` | `{ success, deletedCount, restoredCount, adminData }` |
| `addMember(token, form)` | Admin | `sessionToken, { idOrg, nama, noWa, pin, lembaga, idDuta, target }` | `{ success, adminData }` |
| `importMembersBatch(token, defaultLembaga, rows)` | Admin | `sessionToken, defaultLembaga, rows[]` | `{ success, importedCount, skippedDuplicate, adminData }` |
| `updateMember(token, form)` | Admin | `sessionToken, { rowIndex, idOrg, nama, noWa, pin?, lembaga, idDuta, target }` | `{ success, adminData }` |
| `deleteMember(token, rowIndex)` | Admin | `sessionToken, rowIndex` | `{ success, adminData }` |
| `resetMemberPinByAdmin(token, rowIndex)` | Admin | `sessionToken, rowIndex` | `{ success, nama, newPin, waSent, adminData }` |
| `sendSingleMemberCapaianWa(token, rowIndex)` | Admin | `sessionToken, rowIndex` | `{ success, message }` |
| `sendMemberAccountInfo(token, rowIndex)` | Admin | `sessionToken, rowIndex` | `{ success, message }` |
| `sendManualBlastToAll(token)` | Admin | `sessionToken` | `{ success, waReport: { sent, failed, error? } }` |
| `approveApplicant(token, payload)` | Admin | `sessionToken, { rowIndex, idOrg, idDuta, target }` | `{ success, waSent, adminData }` |
| `rejectApplicant(token, rowIndex)` | Admin | `sessionToken, rowIndex` | `{ success, adminData }` |
| `addLembaga(token, form)` | Admin | `sessionToken, { nama, target, certImageData?, certFileName? }` | `{ success, adminData }` |
| `updateLembaga(token, form)` | Admin | `sessionToken, { rowIndex, nama, target, certImageData?, certFileName?, removeCustomCert? }` | `{ success, adminData }` |
| `deleteLembaga(token, rowIndex)` | Admin | `sessionToken, rowIndex` | `{ success, adminData }` |
| `saveSystemSettings(token, form)` | Admin | `sessionToken, settingsPayload` | `{ success, adminData }` |
| `testSendWa(token, targetPhone)` | Admin | `sessionToken, targetPhone` | `{ success, message }` |
| `addAdmin(token, form)` | Admin | `sessionToken, { nama, noWa, pin }` | `{ success, adminData }` |
| `updateAdmin(token, form)` | Admin | `sessionToken, { rowIndex, nama, noWa, pin? }` | `{ success, updatedAdmin, adminData }` |
| `deleteAdmin(token, rowIndex)` | Admin | `sessionToken, rowIndex` | `{ success, adminData }` |

### 6.2. Spesifikasi REST API (`doGet` & `doPost`)
> **Catatan Teknis Platform GAS**: `ContentService.createTextOutput(json).setMimeType(ContentService.MimeType.JSON)` tidak memungkinkan modifikasi HTTP status code di layer transport (Google Apps Script Web App mengembalikan HTTP 200 beserta redirect 302 untuk JSON). Oleh karena itu, klien API **wajib memeriksa field `success: boolean`** dan `error` di dalam body JSON respons.

1. **`GET ?action=getStats&api_key=<REST_API_KEY>`**
   - Mengembalikan `{ success: true, data: { totalMember, totalGlobal, globalPerJenis, totalLembaga } }`.
2. **`GET ?action=getMember&id_duta=<ID>&lembaga=<LEMBAGA>&api_key=<REST_API_KEY>`**
   - Parameter `lembaga` opsional (jika kosong, mencocokkan `id_duta` pertama yang ditemukan case-insensitive).
   - Mengembalikan `{ success: true, data: { nama, idDuta, lembaga, terkumpul, targetPribadi, persentase } }`.
3. **`POST` `action: "addPenghimpunan"`**
   - Payload wajib: `api_key`, `id_duta`, `lembaga`, `jenis`, `nominal` (> 0). Opsional: `donatur` (default `"Akumulasi API"`), `tanggal` (default hari ini `yyyy-MM-dd`), `kirim_notif_wa` (boolean).
   - Validasi `jenis` case-insensitive terhadap 6 nilai `DAFTAR_JENIS_PENGHIMPUNAN` dan menormalkan ke bentuk kanonik.
   - Menulis 1 baris ke `Rekap_Penghimpunan` dengan `batchId` berformat `API-yyyyMMdd-HHmmss`.
4. **`POST` `action: "addPenghimpunanBatch"`**
   - Payload wajib: `api_key`, `lembaga`, `records` (array 1–500 item berisi `{ id_duta, jenis, nominal, donatur?, tanggal? }`).
   - Memvalidasi tiap elemen secara independen; elemen gagal dicatat di `errors: [{ index, error }]`, elemen valid ditulis sekaligus dengan `sheetRekap.getRange(...).setValues(rows)` dan `batchId` berformat `APIBATCH-yyyyMMdd-HHmmss`.

---

## 7. Alur Data & Algoritma Bisnis Utama

### 7.1. Alur Login & Pembentukan Sesi
```mermaid
sequenceDiagram
    participant U as Browser Client
    participant S as GAS Backend (loginUser)
    participant C as CacheService
    participant DB as Google Sheets

    U->>S: loginUser(noWa, pin)
    S->>S: normalizeWa(noWa) -> cleanWa
    S->>C: get('LOGIN_FAIL_' + cleanWa)
    alt failCount >= 5
        S-->>U: { success: false, message: "Terlalu banyak percobaan..." }
    else failCount < 5
        S->>DB: Cek Data_Admin (WA + verifyPinMatch)
        alt Admin Valid
            S->>C: remove('LOGIN_FAIL_' + cleanWa)
            S->>C: put('SESS_' + uuid, adminPayload, 14400)
            S-->>U: { success: true, role: 'admin', sessionToken, adminData }
        else Cek Data_Member
            S->>DB: Cek Data_Member (WA + verifyPinMatch)
            alt Member Valid
                S->>C: remove('LOGIN_FAIL_' + cleanWa)
                S->>C: put('SESS_' + uuid, memberPayload, 14400)
                S-->>U: { success: true, role: 'member', sessionToken, pribadi, global }
            else Tidak Cocok
                S->>C: put('LOGIN_FAIL_' + cleanWa, failCount + 1, 900)
                S-->>U: { success: false, message: "Nomor WhatsApp atau PIN tidak terdaftar." }
            end
        end
    end
```

### 7.2. Alur Impor Rekap, Pengarsipan Otomatis & Rollback
```mermaid
sequenceDiagram
    participant A as Admin UI
    participant S as GAS Backend
    participant R as Rekap_Penghimpunan
    participant AR as Riwayat_Arsip

    Note over A,AR: Skenario 1: Impor Rekap Baru (importRekapBatch)
    A->>S: importRekapBatch(token, lembaga, rows, sendWa)
    S->>R: Baca semua baris aktif
    S->>S: Pisahkan baris milik lembaga terpilih (toArchive) vs lembaga lain (keptRows)
    S->>AR: Append toArchive dengan Tanggal_Arsip & Batch_ID asal
    S->>R: Clear konten lalu tulis keptRows + formattedRows (BATCH-yyyyMMdd-HHmmss)
    opt sendWa == true
        S->>S: broadcastCapaianToMembers_(targetMembers)
    end
    S-->>A: { success: true, batchId, importedCount, archivedCount, waReport, adminData }

    Note over A,AR: Skenario 2: Pembatalan Batch Aktif (rollbackImportBatch)
    A->>S: rollbackImportBatch(token, batchId)
    S->>R: Hapus semua baris dengan Batch_ID == batchId, catat targetLembaga
    S->>AR: Cari latestArsipBatch milik targetLembaga
    S->>R: Kembalikan baris dari latestArsipBatch ke Rekap_Penghimpunan
    S->>AR: Hapus baris yang dipulihkan dari Riwayat_Arsip
    S-->>A: { success: true, deletedCount, restoredCount, adminData }
```

### 7.3. Normalisasi & Kalkulasi Bisnis
1. **Normalisasi WhatsApp (`normalizeWa` & `isValidIndoWa`)**:
   - Menghapus karakter non-digit (`\D`), mengganti awalan `0` dengan `62`.
   - Valid jika sesuai pola `/^628\d{8,12}$/` (total 11–15 digit dalam format `628...`, setara 10–14/15 digit lokal `08...`).
2. **Normalisasi Jenis Penghimpunan Frontend (`normalizeJenisPenghimpunan`)**:
   - Mencocokkan kata kunci pada string input: `fitrah` → `Zakat Fitrah`; `maal`/`mal`/`profesi`/`penghasilan` → `Zakat Maal/Zakat Profesi`; `fidyah` → `Fidyah`; `daerah`/`terikat` → `Infak Terikat Daerah`; `palestina`/`gaza` → `Infak Palestina`; selainnya fallback ke `Infak Sedekah`.
3. **Kunci Agregasi Capaian Duta**:
   - Seluruh penggabungan antara `Data_Member` dan `Rekap_Penghimpunan` menggunakan composite key case-insensitive:
     `lembaga.toLowerCase() + '|' + idDuta.toLowerCase()`.
4. **Integrasi Multi-Provider WhatsApp (`sendSingleWa_`)**:
   - **StarSender** (default): POST JSON ke `https://api.starsender.online/api/send`, header `Authorization: apiKey`, body `{ messageType: 'text', to, body }`.
   - **Fonnte**: POST form-encoded ke `https://api.fonnte.com/send`, header `Authorization: apiKey`, payload `{ target, message }`.
   - **OneSender**: POST JSON ke `https://sender.api-wa.my.id/api/v1/messages`, header `Authorization: Bearer apiKey`, body `{ recipient_type: 'individual', to, type: 'text', text: { body } }`.
   - **Wablas / Wablast**: POST JSON ke `https://pati.wablas.com/api/send-message`, header `Authorization: apiKey`, body `{ phone, message }`.
   - Seluruh provider dapat dioverride URL-nya melalui `CUSTOM_ENDPOINT`. Mengembalikan `true` jika HTTP status `200 <= code < 300`.

---

## 8. Desain Frontend & Modul UI

### 8.1. State Global Klien
- `currentSessionToken`: Token sesi aktif yang dikirim ke setiap pemanggilan RPC terproteksi.
- `currentMemberSession`: Snapshot data dashboard member (dipakai ulang untuk filter riwayat akad, switch leaderboard scope, dan render E-Piagam).
- `currentAdminData`: Snapshot data portal admin (dipakai ulang untuk filter tabel member, modal edit, ekspor Excel, dan hitung jumlah blast).
- `currentAdminPhone`: Nomor WA admin aktif (dipakai untuk menandai *"Sedang Aktif"* dan menonaktifkan tombol Hapus pada akun admin sendiri).
- `parsedImportRows` & `parsedMemberImportRows`: Buffer sementara hasil parsing file Excel/CSV sebelum dikirim ke server.

### 8.2. Mode Pratinjau Offline (Fallback Shim)
Di baris 1379–1391 frontend, terdapat fallback `Proxy` pada `window.google.script.run` ketika file HTML dibuka langsung secara lokal di luar runtime Apps Script (memasok daftar lembaga dummy `['BAZNAS', 'LAZ Al-Azhar', 'Dompet Dhuafa']` untuk `getPublicInitData`).

### 8.3. Engine E-Piagam Canvas (`2000 × 1414 px`)
- `drawCertificateCanvas(session)` mengecek `pribadi.customCertBase64`.
- Jika ada blangko kustom, menggambar gambar latar penuh lalu memanggil `renderCertificateTextOverlay(..., true)` (menempatkan nomor piagam, nama duta, identitas lembaga/ID, kotak nominal capaian, dan tanggal terbit).
- Jika tidak ada blangko kustom, menggambar bingkai sudut hijau (`#064e3b`) & aksen emas (`#d97706`), border ganda, judul `"PIAGAM PENGHARGAAN"`, stempel digital `"TERVERIFIKASI"`, dan 2 blok tanda tangan (`Pimpinan <Lembaga>` & `org.namaKetua`).

### 8.4. Engine Impor & Ekspor Excel (SheetJS)
- **Header Matching Toleran**: `import-file` dan `import-member-file` mencocokkan nama kolom secara case-insensitive terhadap daftar alias kandidat (misal: `no_wa`, `no wa`, `wa`, `whatsapp`, `hp`, `no_hp`, `telepon`).
- **Sanitasi Nama Sheet Excel (`sanitizeExcelSheetName`)**: Menghapus karakter terlarang `\ / ? * [ ] :`, memotong maksimal 31 karakter, dan menambahkan sufiks ` (2)`, ` (3)` jika terjadi duplikasi nama sheet antar lembaga.

---

## 9. Deployment, Konfigurasi Awal & Operasional

1. **Setup Spreadsheet Baru**:
   - Buat Google Sheets baru → buka **Extensions → Apps Script**.
   - Salin isi `kode_gs_lengkap_diperkuat_keamanan_validasi.js` ke `Code.gs`.
   - Buat file HTML bernama `index` (`index.html`) dan salin isi `frontend_final_index_html_aman_xss_terintegrasi_sesi.html`.
   - Jalankan fungsi `setupDatabaseSheets()` satu kali dari editor Apps Script dan berikan izin OAuth yang diminta (Sheets, Drive, External Request).
   - Kredensial Admin seed awal: No. WA `081234567890`, PIN `999999` *(segera ubah atau tambah admin baru dan hapus akun default setelah login pertama)*.
2. **Publikasi Web App**:
   - Klik **Deploy → New deployment** (atau **Manage Deployments → New Version**).
   - Tipe: **Web App**, *Execute as*: `Me`, *Who has access*: `Anyone` (wajib agar halaman login publik dan endpoint REST API dapat diakses).
3. **Konfigurasi Pasca-Deploy (Tab 5 Pengaturan Sistem)**:
   - Salin URL Web App hasil deploy ke kolom **URL Publik Web App Portal**.
   - Pilih Provider WhatsApp Gateway dan isi **API Key / Device Token**, lalu uji dengan tombol **Kirim Tes WA**.
   - Isi **REST API Key** terpisah jika akan mengintegrasikan sistem eksternal.
   - Sesuaikan Identitas Organisasi, Aturan Reward, Matriks Pembagian 6 Akad, dan Template Pesan WA.
4. **Pemeliharaan & Audit Berkala**:
   - Lakukan verifikasi konsistensi `Rekap_Penghimpunan` dan `Riwayat_Arsip` secara berkala melalui Google Sheets.
   - Uji fungsi otorisasi admin via DevTools Console pasca setiap rilis versi baru (`S-01`).
