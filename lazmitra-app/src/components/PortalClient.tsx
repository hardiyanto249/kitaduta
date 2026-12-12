"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import QRCode from "qrcode";
import {
  ArrowLeft,
  Check,
  ChevronDown,
  ChevronUp,
  Copy,
  ExternalLink,
  Image as ImageIcon,
  Instagram,
  Link2,
  MessageCircle,
  QrCode,
  Settings2,
  Smartphone,
  TrendingUp,
  X,
} from "lucide-react";
import {
  buildBioUrl,
  buildInstagramCaption,
  buildSmartGoUrl,
  buildWhatsAppMessage,
  formatRupiah,
  getDisplayLabel,
  resolveAffiliateUrl,
} from "@/lib/format";
import {
  ClickLog,
  LazConfig,
  LinkProgramLaz,
  Program,
  Relawan,
  Transaksi,
} from "@/lib/types";
import { ProgramIcon } from "./ProgramIcon";
import { PosterModal } from "./PosterModal";
import { ShareWaModal } from "./ShareWaModal";

interface PortalClientProps {
  relawan: Relawan;
  laz: LazConfig | null;
  programs: Program[];
  links: LinkProgramLaz[];
  transaksi: Transaksi[];
  clicks: ClickLog[];
  activePeriodeNama: string;
  targetIndividu: number;
}

export function PortalClient({
  relawan,
  laz,
  programs,
  links,
  transaksi,
  clicks,
  activePeriodeNama,
  targetIndividu,
}: PortalClientProps) {
  const [currentRelawan, setCurrentRelawan] = useState<Relawan>(relawan);
  const [origin, setOrigin] = useState("https://lazmitra.my.id");
  const [toast, setToast] = useState<string | null>(null);
  const [showHistory, setShowHistory] = useState(false);
  const [showBioQr, setShowBioQr] = useState(false);
  const [bioQrDataUrl, setBioQrDataUrl] = useState("");
  const [posterProgram, setPosterProgram] = useState<Program | null>(null);
  const [waShareProgram, setWaShareProgram] = useState<Program | null>(null);

  // Self-service Konfigurasi Nama Tampilan (autentikasi User & Pass dari kolom KODE file FILLED)
  const [configOpen, setConfigOpen] = useState(false);
  const [cfgUser, setCfgUser] = useState(relawan.auth_user || relawan.kode_mitra || "");
  const [cfgPass, setCfgPass] = useState("");
  const [cfgDisplayName, setCfgDisplayName] = useState(relawan.display_name || "");
  const [cfgSaving, setCfgSaving] = useState(false);
  const [cfgError, setCfgError] = useState<string | null>(null);

  const handleSaveDisplayName = async (e: React.FormEvent) => {
    e.preventDefault();
    setCfgSaving(true);
    setCfgError(null);
    try {
      const res = await fetch("/api/relawan/profile", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          slug: currentRelawan.slug,
          username: cfgUser.trim(),
          password: cfgPass.trim(),
          display_name: cfgDisplayName.trim(),
        }),
      });
      const json = await res.json();
      if (!res.ok) {
        setCfgError(json.error || "Gagal menyimpan nama tampilan.");
        return;
      }
      if (json.relawan) {
        setCurrentRelawan(json.relawan);
      }
      setCfgPass("");
      setConfigOpen(false);
      showToast(json.message || "Nama tampilan berhasil diperbarui!");
    } catch (err) {
      setCfgError(err instanceof Error ? err.message : "Terjadi kesalahan jaringan.");
    } finally {
      setCfgSaving(false);
    }
  };

  useEffect(() => {
    if (typeof window !== "undefined") {
      setOrigin(window.location.origin);
    }
  }, []);

  const bioUrlPublic = buildBioUrl("https://lazmitra.my.id", relawan.slug);
  const bioUrlLive = buildBioUrl(origin, relawan.slug);

  useEffect(() => {
    if (!showBioQr) return;
    QRCode.toDataURL(bioUrlLive, { width: 280, margin: 1 }).then(
      setBioQrDataUrl
    );
  }, [showBioQr, bioUrlLive]);

  const showToast = (msg: string) => {
    setToast(msg);
    setTimeout(() => setToast(null), 2600);
  };

  const progMap = useMemo(
    () => new Map(programs.map((p) => [p.program_id, p])),
    [programs]
  );

  const verifiedTrx = useMemo(
    () =>
      transaksi.filter((t) => {
        if (t.status !== "VERIFIED") return false;
        const p = progMap.get(t.program_id);
        return p ? p.aktif !== false : true;
      }),
    [transaksi, progMap]
  );
  const totalNominal = useMemo(
    () => verifiedTrx.reduce((sum, t) => sum + t.nominal, 0),
    [verifiedTrx]
  );
  const pctTarget = Math.min(
    100,
    Math.round((totalNominal / Math.max(targetIndividu, 1)) * 100)
  );

  const handleCopy = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      showToast(label);
    } catch {
      showToast("Gagal menyalin otomatis. Silakan salin manual.");
    }
  };

  const activePrograms = programs
    .filter((p) => p.aktif)
    .sort((a, b) => a.urutan - b.urutan);

  return (
    <div className="min-h-screen bg-[#f4f7f5] pb-20">
      {/* Toast Notification */}
      {toast && (
        <div className="fixed bottom-5 left-1/2 z-50 flex -translate-x-1/2 items-center gap-2 rounded-full bg-slate-900 px-5 py-3 text-sm font-semibold text-white shadow-xl">
          <Check className="h-4 w-4 text-emerald-400" />
          {toast}
        </div>
      )}

      {/* Top Greeting Bar */}
      <header className="islamic-pattern bg-gradient-to-br from-emerald-950 via-emerald-900 to-teal-800 pb-14 pt-5 text-white">
        <div className="mx-auto max-w-2xl px-4">
          <div className="flex items-center justify-between">
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 rounded-full bg-white/10 px-3 py-1.5 text-xs font-medium text-emerald-100 hover:bg-white/20"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Ganti Anggota
            </Link>
            <span className="rounded-full bg-amber-400/20 px-3 py-1 text-xs font-semibold text-amber-200 ring-1 ring-amber-300/30">
              {activePeriodeNama}
            </span>
          </div>

          <div className="mt-5">
            <p className="text-xs font-medium text-emerald-200">
              Assalamu&apos;alaikum Warahmatullahi Wabarakatuh,
            </p>
            <div className="mt-0.5 flex flex-wrap items-center justify-between gap-2">
              <h1 className="text-2xl font-extrabold tracking-tight">
                {getDisplayLabel(currentRelawan)}
              </h1>
              <button
                type="button"
                onClick={() => {
                  setCfgError(null);
                  setCfgDisplayName(currentRelawan.display_name || "");
                  setConfigOpen(true);
                }}
                className="inline-flex items-center gap-1.5 rounded-xl bg-amber-400 px-3 py-1.5 text-xs font-extrabold text-emerald-950 shadow-sm transition hover:bg-amber-300"
              >
                <Settings2 className="h-3.5 w-3.5" />
                Konfigurasi Nama
              </button>
            </div>
            <div className="mt-2.5 flex flex-wrap items-center gap-2 text-xs">
              {laz ? (
                <span
                  className="inline-flex items-center gap-1.5 rounded-full px-3 py-1 font-bold text-white shadow-sm"
                  style={{ backgroundColor: laz.warna_hex }}
                >
                  Mitra Resmi: {laz.nama}
                </span>
              ) : (
                <span className="inline-flex items-center rounded-full bg-amber-500 px-3 py-1 font-bold text-white">
                  LAZ Belum Dipilih — Hubungi Admin
                </span>
              )}
              <span className="rounded-full bg-white/15 px-3 py-1 font-mono text-emerald-100">
                Kode User: {currentRelawan.auth_user || currentRelawan.kode_mitra || currentRelawan.kode_wilayah}
              </span>
              {currentRelawan.kode_mitra && currentRelawan.kode_mitra !== currentRelawan.auth_user && (
                <span className="rounded-full bg-white/10 px-2.5 py-1 font-mono text-emerald-200">
                  ID Affiliate: {currentRelawan.kode_mitra}
                </span>
              )}
              {currentRelawan.kode_unik > 0 && (
                <span className="rounded-full bg-white/10 px-2.5 py-1 text-emerald-200">
                  Kode Unik: {String(currentRelawan.kode_unik).padStart(3, "0")}
                </span>
              )}
            </div>
          </div>
        </div>
      </header>

      <main className="mx-auto -mt-9 max-w-2xl space-y-5 px-4">
        {/* Card 1: Perolehan Saya */}
        <section className="rounded-2xl border border-emerald-100 bg-white p-5 shadow-lg shadow-emerald-950/5">
          <div className="flex items-start justify-between gap-3">
            <div>
              <div className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-emerald-700">
                <TrendingUp className="h-4 w-4" />
                Perolehan ZISWAF Saya
              </div>
              <div className="mt-1 text-3xl font-extrabold text-slate-900">
                {formatRupiah(totalNominal)}
              </div>
            </div>
            <div className="text-right">
              <div className="text-xs text-slate-500">Capaian Target</div>
              <div className="text-lg font-extrabold text-emerald-700">
                {pctTarget}%
              </div>
            </div>
          </div>

          <div className="mt-3 h-3 w-full overflow-hidden rounded-full bg-slate-100">
            <div
              className="h-full rounded-full bg-gradient-to-r from-emerald-600 to-teal-500 transition-all duration-500"
              style={{ width: `${pctTarget}%` }}
            />
          </div>

          <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500">
            <span>Target: {formatRupiah(targetIndividu)}</span>
            <span>
              <strong>{verifiedTrx.length}</strong> transaksi •{" "}
              <strong>{clicks.length}</strong> klik link
            </span>
          </div>

          <button
            type="button"
            onClick={() => setShowHistory((v) => !v)}
            className="mt-3 flex w-full items-center justify-center gap-1.5 rounded-xl bg-slate-50 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-100"
          >
            {showHistory
              ? "Sembunyikan Rincian Donasi Masuk"
              : `Lihat Rincian Donasi Masuk (${transaksi.length})`}
            {showHistory ? (
              <ChevronUp className="h-4 w-4" />
            ) : (
              <ChevronDown className="h-4 w-4" />
            )}
          </button>

          {showHistory && (
            <div className="mt-3 divide-y rounded-xl border border-slate-100 bg-slate-50/50 text-xs">
              {transaksi.length === 0 ? (
                <div className="p-4 text-center text-slate-500">
                  Belum ada donasi tercatat. Yuk mulai sebarkan link di bawah!
                </div>
              ) : (
                transaksi.map((t) => (
                  <div
                    key={t.trx_hash}
                    className="flex items-center justify-between gap-2 p-3"
                  >
                    <div>
                      <div className="font-bold text-slate-800">
                        {t.nama_donatur}
                      </div>
                      <div className="text-slate-500">
                        {t.tanggal} •{" "}
                        {progMap.get(t.program_id)?.nama || t.jenis_raw}
                        {t.status === "PERLU_CEK" && (
                          <span className="ml-1.5 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-bold text-amber-800">
                            Menunggu Verifikasi
                          </span>
                        )}
                      </div>
                    </div>
                    <div className="font-bold text-emerald-700">
                      {formatRupiah(t.nominal)}
                    </div>
                  </div>
                ))
              )}
            </div>
          )}
        </section>

        {/* Card 2: Link Bio Pribadi (Pengganti Lynk.id) */}
        <section className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-purple-100 text-purple-700">
                <Link2 className="h-5 w-5" />
              </div>
              <div>
                <h2 className="text-sm font-bold text-slate-900">
                  Link Bio Instagram & Profil Saya
                </h2>
                <p className="text-xs text-slate-500">
                  1 halaman berisi semua 7 program (pengganti Lynk.id)
                </p>
              </div>
            </div>
          </div>

          <div className="mt-3 flex items-center justify-between gap-2 rounded-xl border border-emerald-200 bg-emerald-50/60 px-3.5 py-2.5">
            <span className="truncate font-mono text-xs font-bold text-emerald-900">
              {bioUrlPublic}
            </span>
            <button
              type="button"
              onClick={() =>
                handleCopy(
                  bioUrlLive,
                  "Link Bio tersalin! Tinggal tempel di Bio Instagram."
                )
              }
              className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-emerald-700 px-3 py-1.5 text-xs font-bold text-white hover:bg-emerald-800"
            >
              <Copy className="h-3.5 w-3.5" />
              Salin
            </button>
          </div>

          <div className="mt-2.5 grid grid-cols-2 gap-2">
            <Link
              href={`/p/${relawan.slug}`}
              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 py-2.5 text-xs font-bold text-slate-700 hover:bg-slate-50"
            >
              <ExternalLink className="h-4 w-4" />
              Lihat Halaman Bio
            </Link>
            <button
              type="button"
              onClick={() => setShowBioQr((v) => !v)}
              className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 py-2.5 text-xs font-bold text-slate-700 hover:bg-slate-50"
            >
              <QrCode className="h-4 w-4" />
              {showBioQr ? "Tutup QR Code" : "Tampilkan QR Code"}
            </button>
          </div>

          {showBioQr && bioQrDataUrl && (
            <div className="mt-3 flex flex-col items-center rounded-xl border bg-slate-50 p-4 text-center">
              <img
                src={bioQrDataUrl}
                alt="QR Bio Link"
                className="h-44 w-44 rounded-lg border bg-white p-2 shadow-sm"
              />
              <p className="mt-2 text-xs text-slate-600">
                Tunjukkan QR ini ke teman/keluarga untuk langsung membuka 7
                pilihan ZISWAF Anda.
              </p>
            </div>
          )}
        </section>

        {/* Card 3: 7 Modul Program ZISWAF (1-Klik Sebar WA & IG) */}
        <section className="space-y-3">
          <div className="px-1">
            <h2 className="text-base font-extrabold text-slate-900">
              Pilih Program untuk Disebarkan ({activePrograms.length} Modul)
            </h2>
            <p className="text-xs text-slate-500">
              Cukup tekan tombol hijau <strong>&ldquo;Sebarkan ke WA&rdquo;</strong>{" "}
              — kalimat ajakan & kode affiliate Anda sudah otomatis terisi!
            </p>
          </div>

          {!laz && (
            <div className="rounded-2xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900">
              Anda belum tercatat memilih salah satu LAZ Mitra. Silakan hubungi
              Admin Wilayah untuk menetapkan LAZ pilihan Anda.
            </div>
          )}

          {activePrograms.map((prog) => {
            const igCaption = buildInstagramCaption(
              prog,
              relawan,
              laz?.nama || "LAZ Mitra",
              bioUrlPublic
            );
            const resolvedTarget = resolveAffiliateUrl(
              relawan,
              prog.program_id,
              links
            );

            return (
              <article
                key={prog.program_id}
                className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm transition hover:border-emerald-300"
              >
                <div className="flex items-start gap-3">
                  <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200/70">
                    <ProgramIcon ikon={prog.ikon} className="h-5 w-5" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <h3 className="text-base font-extrabold text-slate-900">
                        {prog.nama}
                      </h3>
                      {prog.hanya_ramadhan && (
                        <span className="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-800">
                          Spesial Ramadhan
                        </span>
                      )}
                    </div>
                    <p className="mt-0.5 text-xs leading-relaxed text-slate-600">
                      {prog.deskripsi}
                    </p>
                  </div>
                </div>

                {/* Tombol Utama Super Besar untuk 90% User Gaptek */}
                <div className="mt-4 grid grid-cols-1 gap-2 sm:grid-cols-2">
                  <button
                    type="button"
                    onClick={() => setWaShareProgram(prog)}
                    className="flex items-center justify-center gap-2 rounded-xl bg-[#16a34a] px-4 py-3.5 text-sm font-extrabold text-white shadow-sm transition hover:bg-[#15803d] active:scale-[0.99]"
                  >
                    <MessageCircle className="h-5 w-5" />
                    Sebarkan ke WA
                  </button>

                  <button
                    type="button"
                    onClick={() =>
                      handleCopy(
                        igCaption,
                        `Caption IG "${prog.nama}" tersalin! Siap ditempel.`
                      )
                    }
                    className="flex items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-fuchsia-600 to-purple-600 px-4 py-3.5 text-sm font-extrabold text-white shadow-sm transition hover:opacity-95 active:scale-[0.99]"
                  >
                    <Instagram className="h-5 w-5" />
                    Salin Caption IG
                  </button>
                </div>

                {/* Aksi Sekunder: Buat Poster & Uji Redirect */}
                <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-2.5">
                  <button
                    type="button"
                    disabled={!laz}
                    onClick={() => setPosterProgram(prog)}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-amber-50 px-3 py-1.5 text-xs font-bold text-amber-900 ring-1 ring-amber-200 hover:bg-amber-100 disabled:opacity-40"
                  >
                    <ImageIcon className="h-3.5 w-3.5" />
                    Unduh Poster WA/IG + QR
                  </button>

                  <Link
                    href={`/go/${relawan.slug}/${prog.program_id}?ch=wa`}
                    className="inline-flex items-center gap-1 text-xs font-semibold text-emerald-700 hover:underline"
                    title={`Tujuan akhir: ${resolvedTarget}`}
                  >
                    Tes Link Donasi
                    <ExternalLink className="h-3.5 w-3.5" />
                  </Link>
                </div>
              </article>
            );
          })}
        </section>

        {/* Panduan Mini Simpan di Layar Utama HP (PWA) */}
        <section className="rounded-2xl border border-emerald-200 bg-emerald-50/70 p-4 text-xs text-emerald-950">
          <div className="flex items-center gap-2 font-bold">
            <Smartphone className="h-4 w-4 text-emerald-700" />
            Tips Praktis: Simpan Aplikasi Ini di Layar Utama HP
          </div>
          <p className="mt-1.5 leading-relaxed text-emerald-900">
            Agar besok tidak perlu mencari link lagi di chat WA: tekan tombol{" "}
            <strong>titik tiga (⋮)</strong> di pojok kanan atas Chrome (Android)
            atau tombol <strong>Share (↑)</strong> di Safari (iPhone), lalu pilih{" "}
            <strong>&ldquo;Tambahkan ke Layar Utama / Add to Home Screen&rdquo;</strong>.
          </p>
        </section>
      </main>

      {/* Modal Sebarkan ke WA */}
      {waShareProgram && (
        <ShareWaModal
          open={Boolean(waShareProgram)}
          onClose={() => setWaShareProgram(null)}
          title={`Sebarkan ${waShareProgram.nama} ke WA`}
          subtitle={`Link affiliate ${laz?.nama || "LAZ Mitra"} (${currentRelawan.kode_mitra || currentRelawan.kode_wilayah}) otomatis terpasang`}
          defaultMessage={buildWhatsAppMessage(
            waShareProgram,
            currentRelawan,
            laz?.nama || "LAZ Mitra",
            buildSmartGoUrl(origin, currentRelawan.slug, waShareProgram.program_id, "wa")
          )}
          onCustomizeRecipient={(recipientName) =>
            buildWhatsAppMessage(
              waShareProgram,
              currentRelawan,
              laz?.nama || "LAZ Mitra",
              buildSmartGoUrl(
                origin,
                currentRelawan.slug,
                waShareProgram.program_id,
                "wa"
              ),
              recipientName
            )
          }
        />
      )}

      {/* Modal Poster Generator */}
      {posterProgram && laz && (
        <PosterModal
          open={Boolean(posterProgram)}
          onClose={() => setPosterProgram(null)}
          program={posterProgram}
          relawan={currentRelawan}
          laz={laz}
          smartUrl={buildSmartGoUrl(
            origin,
            currentRelawan.slug,
            posterProgram.program_id,
            "ig"
          )}
          bioUrl={bioUrlPublic}
        />
      )}

      {/* Modal Konfigurasi Nama Tampilan (Verifikasi User & Pass dari Kolom KODE) */}
      {configOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/60 p-4 backdrop-blur-sm">
          <div className="w-full max-w-md overflow-hidden rounded-2xl bg-white shadow-2xl">
            <div className="flex items-center justify-between border-b bg-emerald-900 px-5 py-4 text-white">
              <div>
                <h3 className="text-base font-extrabold">Konfigurasi Nama Tampilan</h3>
                <p className="text-[11px] text-emerald-200">
                  Gunakan User &amp; Pass dari kolom KODE untuk mengganti kode dengan nama Anda
                </p>
              </div>
              <button
                type="button"
                onClick={() => setConfigOpen(false)}
                className="rounded-lg p-1 text-emerald-200 hover:bg-white/10 hover:text-white"
              >
                <X className="h-5 w-5" />
              </button>
            </div>
            <form onSubmit={handleSaveDisplayName} className="space-y-4 p-5">
              <div>
                <label className="mb-1 block text-xs font-bold text-slate-700">
                  Username (Kode User)
                </label>
                <input
                  type="text"
                  required
                  value={cfgUser}
                  onChange={(e) => setCfgUser(e.target.value)}
                  placeholder="Contoh: BNTN21 / BTWL10029 / Banten_008"
                  className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 font-mono text-sm focus:border-emerald-600 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-bold text-slate-700">
                  Password (dari kolom KODE)
                </label>
                <input
                  type="password"
                  required
                  value={cfgPass}
                  onChange={(e) => setCfgPass(e.target.value)}
                  placeholder="Masukkan password akun mitra Anda"
                  className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-600 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-bold text-slate-700">
                  Nama Tampilan Baru
                </label>
                <input
                  type="text"
                  maxLength={80}
                  value={cfgDisplayName}
                  onChange={(e) => setCfgDisplayName(e.target.value)}
                  placeholder="Kosongkan jika ingin kembali menampilkan Kode User"
                  className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-600 focus:outline-none"
                />
                <p className="mt-1 text-[11px] text-slate-400">
                  Nama ini akan muncul di Bio Link, Portal Sebar, pesan WhatsApp, dan Poster Anda.
                </p>
              </div>
              {cfgError && (
                <div className="rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs font-semibold text-rose-700">
                  {cfgError}
                </div>
              )}
              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setConfigOpen(false)}
                  className="rounded-xl px-4 py-2 text-xs font-semibold text-slate-600 hover:bg-slate-100"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={cfgSaving}
                  className="rounded-xl bg-emerald-700 px-5 py-2 text-xs font-bold text-white shadow hover:bg-emerald-800 disabled:opacity-60"
                >
                  {cfgSaving ? "Memverifikasi..." : "Simpan Nama Tampilan"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
