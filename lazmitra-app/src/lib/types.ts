export type LazId = string;

export interface LazConfig {
  laz_id: LazId;
  kode: string;
  nama: string;
  singkatan: string;
  platform_nama: string;
  warna_hex: string;
  badge_bg: string;
  badge_text: string;
  url_dashboard: string;
  contoh_kode: string;
  catatan_teknis: string;
  aktif: boolean;
  hitung_target_user?: boolean;
  hitung_hak_salur?: boolean;
  urutan?: number;
}

export interface Periode {
  periode_id: string;
  nama: string;
  deskripsi: string;
  tgl_mulai: string;
  tgl_selesai: string;
  aktif: boolean;
  urutan: number;
}

export interface Kelas {
  kelas: string;
  jumlah_siswa: number;
  target_per_siswa: number;
}

export interface Relawan {
  kode_wilayah: string;
  kelas: string;
  inisial: string;
  nama: string;
  display_name?: string;
  slug: string;
  pin: string;
  laz_id: LazId | "";
  kode_mitra: string;
  auth_user?: string;
  auth_pass?: string;
  has_auth?: boolean;
  affiliate_links?: Record<string, string>;
  kode_unik: number;
  no_wa: string;
  group_name?: string;
  daerah?: string;
  is_ketua?: boolean;
  aktif: boolean;
}

export interface Program {
  program_id: string;
  periode_id: string;
  nama: string;
  deskripsi: string;
  ikon: string;
  template_wa: string;
  template_ig: string;
  pct_mitra: number;
  pct_wilayah: number;
  hanya_ramadhan: boolean;
  aktif: boolean;
  urutan: number;
}

export interface LinkProgramLaz {
  id: string;
  program_id: string;
  laz_id: LazId;
  url_template: string;
  catatan?: string;
}

export interface Transaksi {
  trx_hash: string;
  laz_id: LazId;
  periode_id: string;
  kode_wilayah: string | null;
  kode_mitra_raw: string;
  program_id: string;
  jenis_raw: string;
  tanggal: string;
  nama_donatur: string;
  nominal: number;
  lk?: string;
  daerah?: string;
  catatan: string;
  sumber_data: "CSV_LAZ" | "WEBHOOK" | "KONFIRMASI_MANUAL";
  status: "VERIFIED" | "PERLU_CEK";
  created_at: string;
  /** Status sinkronisasi ke Portal Duta Zakat (KitaDuta). */
  kitaduta_sync_status?: "PENDING" | "SYNCED" | "FAILED" | "SKIPPED" | null;
  kitaduta_sync_target?: string | null;
  kitaduta_sync_ref?: string | null;
  kitaduta_sync_error?: string | null;
  kitaduta_synced_at?: string | null;
}

export interface ClickLog {
  id: string;
  kode_wilayah: string;
  laz_id: LazId;
  program_id: string;
  channel: string;
  created_at: string;
}

export interface DatabaseState {
  active_periode_id: string;
  site_domain: string;
  target_user_nominal?: number;
  laz: LazConfig[];
  periode: Periode[];
  kelas: Kelas[];
  relawan: Relawan[];
  program: Program[];
  links: LinkProgramLaz[];
  transaksi: Transaksi[];
  clicks: ClickLog[];
}

export interface ParsedImportRow {
  trx_hash: string;
  laz_id: LazId;
  tanggal: string;
  nama_donatur: string;
  nominal: number;
  jenis_raw: string;
  program_id: string;
  kode_mitra_raw: string;
  catatan: string;
  matched_kode_wilayah: string | null;
  matched_nama_relawan: string | null;
  match_method: "KODE_MITRA" | "KODE_UNIK" | "UNMATCHED";
  is_duplicate: boolean;
}
