"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  CheckCircle2,
  ChevronRight,
  ExternalLink,
  MessageCircle,
  ReceiptText,
  Share2,
  ShieldCheck,
  Sparkles,
  X,
} from "lucide-react";
import {
  buildBioUrl,
  buildSmartGoUrl,
  buildWhatsAppMessage,
  getDisplayInitials,
  getDisplayLabel,
} from "@/lib/format";
import { LazConfig, Program, Relawan } from "@/lib/types";
import { ProgramIcon } from "./ProgramIcon";
import { ShareWaModal } from "./ShareWaModal";

interface BioLinkClientProps {
  relawan: Relawan;
  laz: LazConfig | null;
  programs: Program[];
  activePeriodeNama: string;
}

export function BioLinkClient({
  relawan,
  laz,
  programs,
  activePeriodeNama,
}: BioLinkClientProps) {
  const [origin, setOrigin] = useState("https://lazmitra.my.id");
  const [modalOpen, setModalOpen] = useState(false);
  const [shareProgram, setShareProgram] = useState<Program | null>(null);
  const [shareAllOpen, setShareAllOpen] = useState(false);

  const [namaDonatur, setNamaDonatur] = useState("");
  const [programId, setProgramId] = useState(
    programs[0]?.program_id || "sedekah"
  );
  const [nominal, setNominal] = useState("");
  const [lk, setLk] = useState("");
  const [catatan, setCatatan] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [submittedMsg, setSubmittedMsg] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  useEffect(() => {
    if (typeof window !== "undefined") {
      setOrigin(window.location.origin);
    }
  }, []);

  const activePrograms = programs
    .filter((p) => p.aktif)
    .sort((a, b) => a.urutan - b.urutan);

  const accent = laz?.warna_hex || "#059669";
  const lazNama = laz?.nama || "LAZ Mitra";
  const bioUrl = buildBioUrl(origin, relawan.slug);

  const buildAllBioMessage = (recipientName?: string) => {
    const sapaan = recipientName?.trim()
      ? `Assalamu'alaikum ${recipientName.trim()} 🙏`
      : "Assalamu'alaikum Bapak/Ibu/Sahabat 🙏";
    return `${sapaan}\n\nMari sempurnakan kebaikan ${activePeriodeNama} melalui *${lazNama}* (Zakat Fitrah, Zakat Maal, Zakat Profesi, Fidyah, Infak Terikat, Sedekah & Bantuan Dunia Islam).\n\nSemua program bisa diakses mudah lewat 1 tautan berikut:\n👉 ${bioUrl}\n\nSemoga Allah melimpahkan keberkahan bagi kita semua. Aamiin 🤲\n— ${getDisplayLabel(relawan)}`;
  };

  const handleConfirmSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitting(true);
    setErrorMsg(null);
    try {
      const res = await fetch("/api/confirm", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          slug: relawan.slug,
          nama_donatur: namaDonatur || "Hamba Allah",
          program_id: programId,
          nominal,
          lk,
          catatan,
        }),
      });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error || "Gagal mengirim konfirmasi");
      setSubmittedMsg(
        "Alhamdulillah! Konfirmasi donasi Anda sudah tercatat atas nama relawan ini dan diteruskan ke admin untuk verifikasi."
      );
      setNamaDonatur("");
      setNominal("");
      setLk("");
      setCatatan("");
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : "Terjadi kesalahan");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen bg-gradient-to-b from-emerald-950 via-emerald-900 to-[#eef4f0] px-4 pb-16 pt-8">
      <div className="mx-auto max-w-md">
        {/* Profile Header (Link-in-Bio Aesthetic) */}
        <div className="text-center text-white">
          <div className="mx-auto flex h-20 w-20 items-center justify-center rounded-full bg-white/15 text-2xl font-extrabold text-amber-200 shadow-lg ring-4 ring-white/20">
            {getDisplayInitials(relawan)}
          </div>
          <div className="mt-3 inline-flex items-center gap-1.5 rounded-full bg-white/15 px-3 py-1 text-[11px] font-semibold text-amber-200">
            <Sparkles className="h-3.5 w-3.5" />
            Sinergi ZISWAF • {activePeriodeNama}
          </div>
          <h1 className="mt-2 text-2xl font-extrabold">{getDisplayLabel(relawan)}</h1>
          <p className="mt-1 text-xs text-emerald-100">
            Sahabat Kebaikan Wilayah • Penyaluran Resmi Melalui
          </p>
          {laz && (
            <div
              className="mt-2 inline-flex items-center gap-1.5 rounded-full px-4 py-1.5 text-xs font-extrabold text-white shadow-md"
              style={{ backgroundColor: accent }}
            >
              <ShieldCheck className="h-4 w-4" />
              {laz.nama}
            </div>
          )}

          {/* Tombol Sebarkan Semua Menu sekaligus */}
          <div className="mt-4">
            <button
              type="button"
              onClick={() => setShareAllOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-full bg-amber-400 px-4 py-2 text-xs font-extrabold text-emerald-950 shadow-md transition hover:bg-amber-300"
            >
              <Share2 className="h-3.5 w-3.5" />
              Sebarkan Semua Menu Ini ke WA
            </button>
          </div>
        </div>

        {/* 7 Program Cards — Masing-masing punya link Donasi + tombol "Sebarkan ke WA" */}
        <div className="mt-6 space-y-3">
          {activePrograms.map((prog) => (
            <div
              key={prog.program_id}
              className="overflow-hidden rounded-2xl bg-white shadow-md shadow-emerald-950/10 transition hover:shadow-lg"
            >
              {/* Area Utama: Klik untuk langsung Donasi */}
              <Link
                href={`/go/${relawan.slug}/${prog.program_id}?ch=bio`}
                className="group flex items-center gap-3.5 p-4 pb-3"
              >
                <div
                  className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl text-white shadow-sm"
                  style={{ backgroundColor: accent }}
                >
                  <ProgramIcon ikon={prog.ikon} className="h-6 w-6" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="text-base font-extrabold text-slate-900 group-hover:text-emerald-800">
                    {prog.nama}
                  </div>
                  <div className="line-clamp-2 text-xs text-slate-500">
                    {prog.deskripsi}
                  </div>
                </div>
                <ChevronRight className="h-5 w-5 shrink-0 text-slate-400 transition group-hover:translate-x-0.5 group-hover:text-emerald-700" />
              </Link>

              {/* Bar Aksi Bawah di Setiap Menu: "Sebarkan ke WA" + "Link Donasi" */}
              <div className="flex items-center justify-between gap-2 border-t border-slate-100 bg-slate-50/80 px-4 py-2.5">
                <button
                  type="button"
                  onClick={() => setShareProgram(prog)}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-[#16a34a] px-3.5 py-1.5 text-xs font-extrabold text-white shadow-sm transition hover:bg-[#15803d] active:scale-[0.98]"
                >
                  <MessageCircle className="h-3.5 w-3.5" />
                  Sebarkan ke WA
                </button>

                <Link
                  href={`/go/${relawan.slug}/${prog.program_id}?ch=bio`}
                  className="inline-flex items-center gap-1 text-xs font-bold text-emerald-700 hover:underline"
                >
                  Tunaikan Donasi
                  <ExternalLink className="h-3.5 w-3.5" />
                </Link>
              </div>
            </div>
          ))}
        </div>

        {/* Tombol Konfirmasi Donasi Manual (Anti No Name!) */}
        <div className="mt-6 rounded-2xl border border-emerald-200 bg-white/95 p-4 text-center shadow-sm">
          <p className="text-xs font-medium text-slate-600">
            Sudah berdonasi via transfer bank manual{" "}
            {relawan.kode_unik > 0
              ? `(kode unik ${String(relawan.kode_unik).padStart(3, "0")})`
              : ""}
            ?
          </p>
          <button
            type="button"
            onClick={() => {
              setSubmittedMsg(null);
              setErrorMsg(null);
              setModalOpen(true);
            }}
            className="mt-2.5 inline-flex w-full items-center justify-center gap-2 rounded-xl border-2 border-emerald-700 bg-emerald-50 px-4 py-2.5 text-sm font-extrabold text-emerald-800 hover:bg-emerald-100"
          >
            <ReceiptText className="h-4 w-4" />
            Konfirmasi Transfer Manual di Sini
          </button>
        </div>

        {/* Footer */}
        <footer className="mt-8 text-center text-xs text-slate-500">
          <div className="font-semibold text-slate-700">
            lazmitra.my.id/p/{relawan.slug}
          </div>
          <div className="mt-1">
            Kode Mitra {laz?.singkatan || "LAZ"}:{" "}
            <span className="font-mono font-bold">
              {relawan.kode_mitra || relawan.kode_wilayah}
            </span>
          </div>
          <div className="mt-3">
            <Link
              href={`/saya/${relawan.slug}`}
              className="text-[11px] font-semibold text-emerald-700 underline"
            >
              Lihat Perolehan & Poster IG di Portal Saya →
            </Link>
          </div>
        </footer>
      </div>

      {/* Modal Sebarkan ke WA (Per Program) */}
      {shareProgram && (
        <ShareWaModal
          open={Boolean(shareProgram)}
          onClose={() => setShareProgram(null)}
          title={`Sebarkan ${shareProgram.nama} ke WA`}
          subtitle={`Link affiliate ${lazNama} (${relawan.kode_mitra || relawan.kode_wilayah}) otomatis terpasang`}
          defaultMessage={buildWhatsAppMessage(
            shareProgram,
            relawan,
            lazNama,
            buildSmartGoUrl(origin, relawan.slug, shareProgram.program_id, "wa")
          )}
          onCustomizeRecipient={(recipientName) =>
            buildWhatsAppMessage(
              shareProgram,
              relawan,
              lazNama,
              buildSmartGoUrl(
                origin,
                relawan.slug,
                shareProgram.program_id,
                "wa"
              ),
              recipientName
            )
          }
        />
      )}

      {/* Modal Sebarkan Semua Menu (Bio Link) ke WA */}
      <ShareWaModal
        open={shareAllOpen}
        onClose={() => setShareAllOpen(false)}
        title="Sebarkan Semua 7 Menu ke WA"
        subtitle={`Mengirimkan tautan lengkap lazmitra.my.id/p/${relawan.slug}`}
        defaultMessage={buildAllBioMessage()}
        onCustomizeRecipient={(recipientName) =>
          buildAllBioMessage(recipientName)
        }
      />

      {/* Modal Konfirmasi Manual */}
      {modalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm">
          <div className="w-full max-w-md rounded-2xl bg-white p-5 shadow-2xl">
            <div className="flex items-center justify-between border-b pb-3">
              <div>
                <h3 className="text-base font-extrabold text-slate-900">
                  Konfirmasi Donasi Manual
                </h3>
                <p className="text-xs text-slate-500">
                  Otomatis tercatat untuk {getDisplayLabel(relawan)} ({lazNama})
                </p>
              </div>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                className="rounded-full p-1 text-slate-400 hover:bg-slate-100"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {submittedMsg ? (
              <div className="py-6 text-center">
                <CheckCircle2 className="mx-auto h-12 w-12 text-emerald-600" />
                <p className="mt-3 text-sm font-medium text-slate-700">
                  {submittedMsg}
                </p>
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="mt-4 rounded-xl bg-emerald-700 px-6 py-2.5 text-sm font-bold text-white"
                >
                  Tutup
                </button>
              </div>
            ) : (
              <form onSubmit={handleConfirmSubmit} className="mt-4 space-y-3">
                <div>
                  <label className="block text-xs font-bold text-slate-700">
                    Nama Donatur / Muzakki
                  </label>
                  <input
                    type="text"
                    value={namaDonatur}
                    onChange={(e) => setNamaDonatur(e.target.value)}
                    placeholder="Boleh diisi 'Hamba Allah'"
                    className="mt-1 w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm focus:border-emerald-600 focus:outline-none"
                  />
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700">
                    Jenis Program
                  </label>
                  <select
                    value={programId}
                    onChange={(e) => setProgramId(e.target.value)}
                    className="mt-1 w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm focus:border-emerald-600 focus:outline-none"
                  >
                    {activePrograms.map((p) => (
                      <option key={p.program_id} value={p.program_id}>
                        {p.nama}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700">
                    Nominal Transfer (Rp) *
                  </label>
                  <input
                    type="number"
                    required
                    min={1000}
                    value={nominal}
                    onChange={(e) => setNominal(e.target.value)}
                    placeholder="Contoh: 500000"
                    className="mt-1 w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm focus:border-emerald-600 focus:outline-none"
                  />
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700">
                    Jika bantuan kemanusiaan Palestina tidak melalui LAZ, pilih Lembaga Kemanusiaan tujuan:
                  </label>
                  <select
                    value={lk}
                    onChange={(e) => setLk(e.target.value)}
                    className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3 py-2.5 text-sm focus:border-emerald-600 focus:outline-none"
                  >
                    <option value="">-- Melalui LK (Opsional) --</option>
                    <option value="SPM">SPM</option>
                    <option value="ADARA">ADARA</option>
                    <option value="MANDIRI">MANDIRI</option>
                  </select>
                </div>
                <div>
                  <label className="block text-xs font-bold text-slate-700">
                    Catatan / Bank Tujuan
                  </label>
                  <input
                    type="text"
                    value={catatan}
                    onChange={(e) => setCatatan(e.target.value)}
                    placeholder="Mis: Transfer BSI a.n. Ahmad"
                    className="mt-1 w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm focus:border-emerald-600 focus:outline-none"
                  />
                </div>

                {errorMsg && (
                  <div className="rounded-lg bg-red-50 p-2.5 text-xs font-semibold text-red-700">
                    {errorMsg}
                  </div>
                )}

                <button
                  type="submit"
                  disabled={submitting}
                  className="w-full rounded-xl bg-emerald-700 py-3 text-sm font-extrabold text-white shadow hover:bg-emerald-800 disabled:opacity-50"
                >
                  {submitting ? "Mengirim..." : "Kirim Konfirmasi Donasi"}
                </button>
              </form>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
