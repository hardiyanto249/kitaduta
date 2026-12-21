"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import {
  ArrowLeft,
  Check,
  CheckCircle2,
  CloudUpload,
  Flame,
  Pencil,
  RefreshCw,
  Search,
  Trash2,
  X,
} from "lucide-react";
import { formatRupiah } from "@/lib/format";
import { DatabaseState, Transaksi } from "@/lib/types";

interface KitaDutaSyncInfo {
  status: "SYNCED" | "FAILED" | "SKIPPED" | "PENDING";
  target_table?: string;
  ref?: string;
  message?: string;
  error?: string;
  http_status?: number;
}

function describeSync(sync?: KitaDutaSyncInfo | null): string {
  if (!sync) return "";
  if (sync.status === "SYNCED") {
    const target = sync.target_table ? ` (${sync.target_table})` : "";
    return ` • Terkirim ke KitaDuta${target}.`;
  }
  if (sync.status === "FAILED") {
    return ` • Gagal kirim ke KitaDuta: ${sync.error || "kesalahan jaringan"}.`;
  }
  if (sync.status === "SKIPPED" && sync.message) {
    return ` • KitaDuta: ${sync.message}`;
  }
  return "";
}

interface AdminInputClientProps {
  initialDb: DatabaseState;
  mode: string;
  kitadutaEnabled?: boolean;
  kitadutaUrl?: string;
}

export function AdminInputClient({
  initialDb,
  mode,
  kitadutaEnabled = false,
  kitadutaUrl = "https://kitaduta.lazmitra.my.id",
}: AdminInputClientProps) {
  const [db, setDb] = useState<DatabaseState>(initialDb);
  const [loading, setLoading] = useState(false);
  const [syncingHash, setSyncingHash] = useState<string | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  const [manualUserSearch, setManualUserSearch] = useState("");
  const [manualKodeWilayah, setManualKodeWilayah] = useState(
    initialDb.relawan[0]?.kode_wilayah || ""
  );
  const [manualLazId, setManualLazId] = useState(
    initialDb.relawan[0]?.laz_id || initialDb.laz[0]?.laz_id || "HARFA"
  );
  const [manualProgramId, setManualProgramId] = useState(
    initialDb.program[0]?.program_id || "maal"
  );
  const [manualNominal, setManualNominal] = useState("");
  const [manualTanggal, setManualTanggal] = useState(() =>
    new Date().toISOString().slice(0, 10)
  );
  const [manualDonatur, setManualDonatur] = useState("");
  const [manualCatatan, setManualCatatan] = useState("");
  const [manualStatus, setManualStatus] = useState<"VERIFIED" | "PERLU_CEK">(
    "VERIFIED"
  );
  const [manualSaving, setManualSaving] = useState(false);

  // Edit & filter state untuk tabel transaksi user
  const [editingTrxHash, setEditingTrxHash] = useState<string | null>(null);
  const [tableUserFilter, setTableUserFilter] = useState<string>("ALL");
  const [tableSourceFilter, setTableSourceFilter] = useState<string>("ALL");
  const [tableSearch, setTableSearch] = useState("");

  const showToast = (msg: string) => {
    setToast(msg);
    setTimeout(() => setToast(null), 3500);
  };

  const refreshState = async () => {
    setLoading(true);
    try {
      const res = await fetch("/api/state", { cache: "no-store" });
      const json = await res.json();
      if (json.db) setDb(json.db);
    } finally {
      setLoading(false);
    }
  };

  // Auto-refresh realtime via SSE (/api/live/stream) saat ada webhook/transaksi baru masuk
  useEffect(() => {
    let es: EventSource | null = null;
    let retryTimer: ReturnType<typeof setTimeout> | null = null;
    let unmounted = false;

    const syncLatestState = async (highlightMsg?: string) => {
      try {
        const res = await fetch("/api/state", { cache: "no-store" });
        const json = await res.json();
        if (!unmounted && json.db) {
          setDb(json.db);
          if (highlightMsg) showToast(highlightMsg);
        }
      } catch {
        // ignore transient network errors
      }
    };

    const connect = () => {
      if (unmounted) return;
      es = new EventSource("/api/live/stream");

      es.addEventListener("update", (ev) => {
        try {
          const parsed = JSON.parse((ev as MessageEvent).data);
          const hl = parsed?.event?.highlight;
          const msg =
            parsed?.event?.type === "WEBHOOK" && hl
              ? `Realtime masuk: ${formatRupiah(Number(hl.nominal || 0))} — ${
                  hl.nama_relawan || hl.kode_wilayah || "Donatur"
                } (${hl.laz_id || "LAZ"})`
              : undefined;
          void syncLatestState(msg);
        } catch {
          void syncLatestState();
        }
      });

      es.onerror = () => {
        es?.close();
        if (!unmounted) {
          retryTimer = setTimeout(connect, 3000);
        }
      };
    };

    connect();
    return () => {
      unmounted = true;
      es?.close();
      if (retryTimer) clearTimeout(retryTimer);
    };
  }, []);

  const progMap = useMemo(
    () => new Map(db.program.map((p) => [p.program_id, p])),
    [db.program]
  );
  const lazMap = useMemo(
    () => new Map(db.laz.map((l) => [l.laz_id, l])),
    [db.laz]
  );

  const filteredUsers = useMemo(() => {
    const q = manualUserSearch.trim().toLowerCase();
    if (!q) return db.relawan;
    return db.relawan.filter(
      (r) =>
        r.nama.toLowerCase().includes(q) ||
        r.kode_wilayah.toLowerCase().includes(q) ||
        r.kode_mitra.toLowerCase().includes(q) ||
        (r.group_name || "").toLowerCase().includes(q) ||
        (r.laz_id || "").toLowerCase().includes(q)
    );
  }, [db.relawan, manualUserSearch]);

  const handleSelectUser = (kodeWilayah: string) => {
    setManualKodeWilayah(kodeWilayah);
    const rel = db.relawan.find((r) => r.kode_wilayah === kodeWilayah);
    if (rel?.laz_id) {
      setManualLazId(rel.laz_id);
    }
  };

  const startEditTrx = (t: Transaksi) => {
    setEditingTrxHash(t.trx_hash);
    setManualKodeWilayah(t.kode_wilayah || "");
    setManualLazId(t.laz_id);
    setManualProgramId(t.program_id);
    setManualNominal(String(t.nominal));
    setManualTanggal(t.tanggal);
    setManualDonatur(t.nama_donatur);
    setManualCatatan(t.catatan || "");
    setManualStatus(t.status);
    if (typeof window !== "undefined") {
      window.scrollTo({ top: 0, behavior: "smooth" });
    }
  };

  const cancelEditTrx = () => {
    setEditingTrxHash(null);
    setManualNominal("");
    setManualDonatur("");
    setManualCatatan("");
    setManualStatus("VERIFIED");
  };

  const handleRetrySync = async (t: Transaksi) => {
    setSyncingHash(t.trx_hash);
    try {
      const res = await fetch("/api/admin/transaksi", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          trx_hash: t.trx_hash,
          status: "VERIFIED",
        }),
      });
      const json = await res.json();
      if (!res.ok) {
        showToast(json.error || "Gagal sinkronisasi ke KitaDuta");
        return;
      }
      const syncNote = describeSync(json.kitaduta);
      showToast(
        syncNote
          ? `Sinkronisasi selesai${syncNote}`
          : "Status sinkronisasi diperbarui."
      );
      await refreshState();
    } catch (err) {
      showToast(err instanceof Error ? err.message : "Terjadi kesalahan jaringan");
    } finally {
      setSyncingHash(null);
    }
  };

  const handleDeleteTrx = async (t: Transaksi) => {
    const rel = db.relawan.find((r) => r.kode_wilayah === t.kode_wilayah);
    const labelUser = rel?.nama || t.kode_wilayah || "No Name";
    if (
      typeof window !== "undefined" &&
      !window.confirm(
        `Hapus transaksi ${formatRupiah(t.nominal)} milik ${labelUser} (${t.laz_id}, ${t.tanggal})?`
      )
    ) {
      return;
    }
    const res = await fetch(
      `/api/admin/transaksi?trx_hash=${encodeURIComponent(t.trx_hash)}`,
      { method: "DELETE" }
    );
    const json = await res.json();
    if (res.ok) {
      if (editingTrxHash === t.trx_hash) cancelEditTrx();
      showToast(`Transaksi ${formatRupiah(t.nominal)} milik ${labelUser} berhasil dihapus.`);
      await refreshState();
    } else {
      showToast(json.error || "Gagal menghapus transaksi");
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!manualKodeWilayah) {
      showToast("Pilih Duta Zakat / User terlebih dahulu!");
      return;
    }
    const cleanNominal = Number(String(manualNominal).replace(/[^\d]/g, ""));
    if (!cleanNominal || cleanNominal <= 0) {
      showToast("Nominal wajib diisi lebih dari 0!");
      return;
    }

    const isEdit = Boolean(editingTrxHash);
    // Pengaman B1: deteksi potensi dobel (duta + LAZ + nominal sama dalam rentang ±1 hari)
    if (!isEdit && typeof window !== "undefined") {
      const targetTime = Date.parse(manualTanggal);
      const similar = db.transaksi.filter((t) => {
        if (t.kode_wilayah !== manualKodeWilayah) return false;
        if (t.laz_id !== manualLazId) return false;
        if (Number(t.nominal) !== cleanNominal) return false;
        const txTime = Date.parse(t.tanggal);
        if (Number.isFinite(targetTime) && Number.isFinite(txTime)) {
          return Math.abs(targetTime - txTime) <= 86400000; // ±1 hari
        }
        return t.tanggal === manualTanggal;
      });
      if (similar.length > 0) {
        const preview = similar
          .slice(0, 3)
          .map(
            (s) =>
              `• ${s.tanggal} | ${s.laz_id} | ${formatRupiah(s.nominal)} (${s.sumber_data}${
                s.nama_donatur ? ` — ${s.nama_donatur}` : ""
              })`
          )
          .join("\n");
        const okProceed = window.confirm(
          `⚠️ POTENSI DATA DOBEL TERDETEKSI!\n\nSudah ada ${similar.length} transaksi serupa untuk duta ini:\n${preview}\n\n• Jika transaksi ini sama (mis. sudah masuk otomatis via API LAZ), klik BATAL agar tidak terhitung ganda.\n• Jika memang 2 transaksi/donatur berbeda dengan nominal sama, klik OK untuk tetap menyimpan.`
        );
        if (!okProceed) return;
      }
    }

    setManualSaving(true);
    try {
      const res = await fetch("/api/admin/transaksi", {
        method: isEdit ? "PATCH" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          ...(isEdit ? { trx_hash: editingTrxHash } : {}),
          kode_wilayah: manualKodeWilayah,
          laz_id: manualLazId,
          program_id: manualProgramId,
          nominal: cleanNominal,
          tanggal: manualTanggal,
          nama_donatur: manualDonatur.trim() || "Hamba Allah",
          catatan: manualCatatan.trim(),
          status: manualStatus,
        }),
      });
      const json = await res.json();
      if (!res.ok) {
        showToast(
          json.error ||
            (isEdit ? "Gagal memperbarui transaksi" : "Gagal menyimpan transaksi manual")
        );
        return;
      }
      const rel = db.relawan.find((r) => r.kode_wilayah === manualKodeWilayah);
      const syncNote = describeSync(json.kitaduta);
      showToast(
        isEdit
          ? `Perubahan disimpan! ${formatRupiah(cleanNominal)} untuk ${
              rel?.nama || manualKodeWilayah
            } (${manualLazId}).${syncNote}`
          : manualStatus === "VERIFIED"
          ? `Tersimpan & TERVERIFIKASI! ${formatRupiah(cleanNominal)} untuk ${
              rel?.nama || manualKodeWilayah
            } (${manualLazId}).${syncNote}`
          : `Tersimpan ke antrean verifikasi untuk ${rel?.nama || manualKodeWilayah}.`
      );
      setEditingTrxHash(null);
      setManualNominal("");
      setManualDonatur("");
      setManualCatatan("");
      await refreshState();
    } catch (err) {
      showToast(err instanceof Error ? err.message : "Terjadi kesalahan jaringan");
    } finally {
      setManualSaving(false);
    }
  };

  const filteredTransactions = useMemo(() => {
    const q = tableSearch.trim().toLowerCase();
    return db.transaksi.filter((t) => {
      if (tableUserFilter !== "ALL" && t.kode_wilayah !== tableUserFilter)
        return false;
      if (tableSourceFilter !== "ALL" && t.sumber_data !== tableSourceFilter)
        return false;
      if (!q) return true;
      const rel = db.relawan.find((r) => r.kode_wilayah === t.kode_wilayah);
      return (
        (rel?.nama || "").toLowerCase().includes(q) ||
        (rel?.kode_mitra || "").toLowerCase().includes(q) ||
        (t.kode_wilayah || "").toLowerCase().includes(q) ||
        t.nama_donatur.toLowerCase().includes(q) ||
        t.laz_id.toLowerCase().includes(q) ||
        (t.lk || "").toLowerCase().includes(q) ||
        (t.catatan || "").toLowerCase().includes(q)
      );
    });
  }, [db.transaksi, db.relawan, tableUserFilter, tableSourceFilter, tableSearch]);

  return (
    <div className="min-h-screen bg-[#f4f7f5] pb-16">
      {toast && (
        <div className="fixed bottom-5 left-1/2 z-50 flex -translate-x-1/2 items-center gap-2 rounded-full bg-slate-900 px-5 py-3 text-sm font-semibold text-white shadow-xl">
          <Check className="h-4 w-4 text-emerald-400" />
          {toast}
        </div>
      )}

      {/* Header */}
      <header className="bg-emerald-950 text-white shadow">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-6">
          <div className="flex items-center gap-3">
            <Link
              href="/admin"
              className="rounded-lg bg-white/10 p-2 text-emerald-200 hover:bg-white/20"
              title="Kembali ke Dashboard Admin"
            >
              <ArrowLeft className="h-4 w-4" />
            </Link>
            <div>
              <h1 className="text-lg font-extrabold tracking-tight">
                Input Setoran Manual Admin
              </h1>
              <p className="text-xs text-emerald-300">
                Untuk Duta Zakat yang setor mandiri &amp; lapor manual ke Admin • Mode:{" "}
                {mode === "POSTGRES_LOCAL"
                  ? "PostgreSQL Lokal"
                  : mode === "SUPABASE"
                  ? "Supabase PostgreSQL"
                  : "Prototipe Lokal (JSON)"}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={refreshState}
              disabled={loading}
              className="inline-flex items-center gap-1.5 rounded-xl bg-white/10 px-3 py-2 text-xs font-semibold text-white hover:bg-white/20"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} />
              Refresh
            </button>
            <Link
              href="/live"
              className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-3.5 py-2 text-xs font-extrabold text-white shadow hover:bg-emerald-500"
            >
              <Flame className="h-3.5 w-3.5 text-amber-300" />
              Live Arena
            </Link>
            <Link
              href="/admin"
              className="inline-flex items-center gap-1.5 rounded-xl bg-amber-400 px-3.5 py-2 text-xs font-extrabold text-emerald-950 shadow hover:bg-amber-300"
            >
              Dashboard Admin
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-5xl space-y-6 px-4 pt-6 sm:px-6">
        {/* Form Card */}
        <section
          className={`rounded-2xl border p-5 shadow-sm sm:p-6 ${
            editingTrxHash
              ? "border-amber-400 bg-amber-50/40"
              : "border-emerald-200 bg-white"
          }`}
        >
          <div className="flex flex-wrap items-center justify-between gap-2 border-b pb-4">
            <div>
              <h2 className="text-base font-extrabold text-slate-900">
                {editingTrxHash
                  ? "Mode Koreksi / Edit Transaksi"
                  : "Form Input Transaksi Manual"}
              </h2>
              <p className="mt-1 text-xs text-slate-500">
                {editingTrxHash
                  ? "Ubah data transaksi yang perlu dikoreksi di bawah ini lalu klik Simpan Perubahan."
                  : "Secara default status otomatis TERVERIFIKASI (VERIFIED) dan langsung menggerakkan data secara realtime di Live Arena."}
              </p>
            </div>
            {editingTrxHash ? (
              <button
                type="button"
                onClick={cancelEditTrx}
                className="inline-flex items-center gap-1 rounded-full bg-amber-200 px-3 py-1 text-xs font-extrabold text-amber-950 hover:bg-amber-300"
              >
                <X className="h-3.5 w-3.5" />
                Batal Edit
              </button>
            ) : (
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="rounded-full bg-emerald-100 px-3 py-1 text-xs font-extrabold text-emerald-800 ring-1 ring-emerald-300">
                  Default: VERIFIED
                </span>
                <span
                  title={
                    kitadutaEnabled
                      ? `Auto-hit POST ${kitadutaUrl}/api/transaksi setelah VERIFIED tersimpan ke DB`
                      : "Set KITADUTA_API_KEY di .env.local untuk mengaktifkan auto-sync KitaDuta"
                  }
                  className={`rounded-full px-3 py-1 text-xs font-extrabold ring-1 ${
                    kitadutaEnabled
                      ? "bg-sky-50 text-sky-800 ring-sky-300"
                      : "bg-amber-50 text-amber-800 ring-amber-300"
                  }`}
                >
                  {kitadutaEnabled
                    ? "API KitaDuta: Aktif"
                    : "API KitaDuta: Belum Aktif"}
                </span>
              </div>
            )}
          </div>

          <form onSubmit={handleSubmit} className="mt-4 space-y-4">
            {/* Baris 1: Cari & Pilih User */}
            <div className="grid gap-3 md:grid-cols-2">
              <div>
                <label className="block text-xs font-bold text-slate-700">
                  Cari Duta Zakat / User (Ketik Nama, Kode, atau Group)
                </label>
                <div className="relative mt-1">
                  <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                  <input
                    type="text"
                    value={manualUserSearch}
                    onChange={(e) => setManualUserSearch(e.target.value)}
                    placeholder="cth: BNTN48, Banten_009, Group 01..."
                    className="w-full rounded-xl border border-slate-300 bg-slate-50 py-2 pl-9 pr-3 text-xs focus:border-emerald-600 focus:bg-white focus:outline-none"
                  />
                </div>
              </div>

              <div>
                <label className="block text-xs font-bold text-slate-700">
                  Pilih Duta Zakat / User * ({filteredUsers.length} hasil)
                </label>
                <select
                  required
                  value={manualKodeWilayah}
                  onChange={(e) => handleSelectUser(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-800 focus:border-emerald-600 focus:outline-none"
                >
                  <option value="">-- Pilih Duta Zakat --</option>
                  {filteredUsers.map((r) => (
                    <option key={r.kode_wilayah} value={r.kode_wilayah}>
                      {r.nama} • {r.kode_mitra || r.kode_wilayah} (
                      {r.laz_id || "Belum pilih LAZ"}
                      {r.group_name ? ` • ${r.group_name}` : ""})
                    </option>
                  ))}
                </select>
              </div>
            </div>

            {/* Baris 2: Lembaga Mitra (LAZ / LK), Program, Tanggal */}
            <div className="grid gap-3 md:grid-cols-3">
              <div>
                <label className="block text-xs font-bold text-slate-700">
                  Lembaga Tujuan (LAZ / LK) *
                </label>
                <select
                  required
                  value={manualLazId}
                  onChange={(e) => setManualLazId(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-800 focus:border-emerald-600 focus:outline-none"
                >
                  {db.laz
                    .slice()
                    .sort((a, b) => (a.urutan ?? 99) - (b.urutan ?? 99))
                    .map((l) => (
                      <option key={l.laz_id} value={l.laz_id}>
                        [{l.kode || l.laz_id}] {l.singkatan} — {l.nama}
                        {(l.hitung_hak_salur ?? true)
                          ? " (LAZ • Hak Salur)"
                          : " (LK • Non-Hak Salur)"}
                      </option>
                    ))}
                </select>
                <p className="mt-1 text-[11px] text-slate-400">
                  Otomatis mengikuti LAZ utama user; ganti ke ADARA / SPM / MDR jika setoran via LK.
                </p>
              </div>

              <div>
                <label className="block text-xs font-bold text-slate-700">
                  Jenis Program ZISWAF *
                </label>
                <select
                  required
                  value={manualProgramId}
                  onChange={(e) => setManualProgramId(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-800 focus:border-emerald-600 focus:outline-none"
                >
                  {db.program
                    .slice()
                    .sort((a, b) => a.urutan - b.urutan)
                    .map((p) => (
                      <option key={p.program_id} value={p.program_id}>
                        {p.nama}
                      </option>
                    ))}
                </select>
              </div>

              <div>
                <label className="block text-xs font-bold text-slate-700">
                  Tanggal Setoran *
                </label>
                <input
                  type="date"
                  required
                  value={manualTanggal}
                  onChange={(e) => setManualTanggal(e.target.value)}
                  className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs focus:border-emerald-600 focus:outline-none"
                />
              </div>
            </div>

            {/* Baris 3: Nominal (+ Quick Buttons) & Nama Donatur */}
            <div className="grid gap-3 md:grid-cols-2">
              <div>
                <label className="block text-xs font-bold text-slate-700">
                  Nominal Setoran (Rp) *
                </label>
                <input
                  type="number"
                  required
                  min={1000}
                  value={manualNominal}
                  onChange={(e) => setManualNominal(e.target.value)}
                  placeholder="Contoh: 1500000"
                  className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 font-mono text-sm font-bold text-slate-900 focus:border-emerald-600 focus:outline-none"
                />
                <div className="mt-1.5 flex flex-wrap gap-1.5">
                  {[100000, 250000, 500000, 1000000, 2500000, 5000000].map(
                    (amt) => (
                      <button
                        key={amt}
                        type="button"
                        onClick={() => setManualNominal(String(amt))}
                        className="rounded-lg border border-slate-200 bg-slate-50 px-2 py-0.5 text-[10px] font-bold text-slate-600 hover:bg-emerald-50 hover:text-emerald-800"
                      >
                        {amt >= 1000000
                          ? `${amt / 1000000} jt`
                          : `${amt / 1000} rb`}
                      </button>
                    )
                  )}
                </div>
              </div>

              <div>
                <label className="block text-xs font-bold text-slate-700">
                  Nama Donatur / Muzakki
                </label>
                <input
                  type="text"
                  value={manualDonatur}
                  onChange={(e) => setManualDonatur(e.target.value)}
                  placeholder="Kosongkan untuk 'Hamba Allah'"
                  className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs focus:border-emerald-600 focus:outline-none"
                />
              </div>
            </div>

            {/* Baris 4: Catatan & Status */}
            <div className="grid gap-3 md:grid-cols-3">
              <div className="md:col-span-2">
                <label className="block text-xs font-bold text-slate-700">
                  Catatan / Bank Tujuan / Info Bukti Transfer
                </label>
                <input
                  type="text"
                  value={manualCatatan}
                  onChange={(e) => setManualCatatan(e.target.value)}
                  placeholder="Mis: Setor mandiri ke BSI Harfa, bukti transfer via WA admin"
                  className="mt-1 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs focus:border-emerald-600 focus:outline-none"
                />
              </div>

              <div>
                <label className="block text-xs font-bold text-slate-700">
                  Status Transaksi
                </label>
                <select
                  value={manualStatus}
                  onChange={(e) =>
                    setManualStatus(e.target.value as "VERIFIED" | "PERLU_CEK")
                  }
                  className="mt-1 w-full rounded-xl border border-emerald-300 bg-emerald-50/60 px-3 py-2 text-xs font-extrabold text-emerald-900 focus:border-emerald-600 focus:outline-none"
                >
                  <option value="VERIFIED">
                    ✓ VERIFIED (Terverifikasi — Default)
                  </option>
                  <option value="PERLU_CEK">
                    ⏳ PERLU_CEK (Masuk Antrean Verifikasi)
                  </option>
                </select>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-end gap-2 border-t pt-4">
              {editingTrxHash && (
                <button
                  type="button"
                  onClick={cancelEditTrx}
                  className="rounded-xl border border-slate-300 bg-white px-4 py-2.5 text-xs font-bold text-slate-700 hover:bg-slate-50"
                >
                  Batal
                </button>
              )}
              <button
                type="submit"
                disabled={manualSaving}
                className={`inline-flex items-center gap-2 rounded-xl px-6 py-2.5 text-xs font-extrabold text-white shadow disabled:opacity-50 ${
                  editingTrxHash
                    ? "bg-amber-600 hover:bg-amber-700"
                    : "bg-emerald-700 hover:bg-emerald-800"
                }`}
              >
                <CheckCircle2 className="h-4 w-4" />
                {manualSaving
                  ? "Menyimpan..."
                  : editingTrxHash
                  ? "Simpan Perubahan Transaksi"
                  : manualStatus === "VERIFIED"
                  ? "Simpan Transaksi Terverifikasi"
                  : "Simpan ke Antrean Verifikasi"}
              </button>
            </div>
          </form>
        </section>

        {/* Kelola, Edit & Hapus Data Transaksi User */}
        <section className="rounded-2xl border border-slate-200 bg-white shadow-sm">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
            <div>
              <h3 className="text-sm font-extrabold text-slate-900">
                Kelola &amp; Koreksi Data Transaksi User ({filteredTransactions.length})
              </h3>
              <p className="text-xs text-slate-500">
                Admin dapat memfilter transaksi per user lalu klik{" "}
                <strong>Edit</strong> atau <strong>Hapus</strong> jika ada input
                yang perlu dikoreksi.
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <div className="relative min-w-[190px]">
                <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <input
                  type="text"
                  value={tableSearch}
                  onChange={(e) => setTableSearch(e.target.value)}
                  placeholder="Cari donatur, catatan, kode..."
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pl-8 pr-3 text-xs focus:border-emerald-600 focus:bg-white focus:outline-none"
                />
              </div>

              <select
                value={tableUserFilter}
                onChange={(e) => setTableUserFilter(e.target.value)}
                className="max-w-[210px] rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-semibold text-slate-700"
              >
                <option value="ALL">Semua User ({db.transaksi.length} trx)</option>
                {db.relawan.map((r) => (
                  <option key={r.kode_wilayah} value={r.kode_wilayah}>
                    {r.nama} ({r.kode_mitra || r.kode_wilayah})
                  </option>
                ))}
              </select>

              <select
                value={tableSourceFilter}
                onChange={(e) => setTableSourceFilter(e.target.value)}
                className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-semibold text-slate-700"
              >
                <option value="ALL">Semua Sumber</option>
                <option value="KONFIRMASI_MANUAL">Manual Admin/User</option>
                <option value="WEBHOOK">Webhook</option>
                <option value="CSV_LAZ">Import CSV/Excel</option>
              </select>
            </div>
          </div>

          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-slate-50 text-slate-500">
                <tr>
                  <th className="px-4 py-2.5">Tanggal</th>
                  <th className="px-4 py-2.5">Duta Zakat</th>
                  <th className="px-4 py-2.5">Lembaga / LK</th>
                  <th className="px-4 py-2.5">Program &amp; Donatur</th>
                  <th className="px-4 py-2.5 text-right">Nominal</th>
                  <th className="px-4 py-2.5 text-center">Status</th>
                  <th className="px-4 py-2.5 text-right">Aksi Admin</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {filteredTransactions.slice(0, 60).map((t) => {
                  const rel = db.relawan.find(
                    (r) => r.kode_wilayah === t.kode_wilayah
                  );
                  const l = lazMap.get(t.laz_id);
                  const isEditingThis = editingTrxHash === t.trx_hash;
                  return (
                    <tr
                      key={t.trx_hash}
                      className={
                        isEditingThis
                          ? "bg-amber-50/80"
                          : "hover:bg-slate-50/70"
                      }
                    >
                      <td className="px-4 py-2.5 whitespace-nowrap">
                        <div>{t.tanggal}</div>
                        <div className="text-[10px] text-slate-400">
                          {t.sumber_data}
                        </div>
                      </td>
                      <td className="px-4 py-2.5">
                        <div className="font-bold text-slate-900">
                          {rel?.nama || t.kode_wilayah || "No Name"}
                        </div>
                        <div className="text-[11px] text-slate-400">
                          {rel?.kode_mitra || t.kode_mitra_raw || "-"}
                          {rel?.group_name ? ` • ${rel.group_name}` : ""}
                        </div>
                      </td>
                      <td className="px-4 py-2.5">
                        <span
                          className="inline-flex rounded-full px-2 py-0.5 text-[10px] font-extrabold text-white"
                          style={{
                            backgroundColor: l?.warna_hex || "#475569",
                          }}
                        >
                          {l?.singkatan || t.laz_id}
                        </span>
                        {t.lk && (
                          <span className="ml-1 rounded bg-pink-100 px-1.5 py-0.5 text-[10px] font-bold text-pink-800">
                            LK: {t.lk}
                          </span>
                        )}
                      </td>
                      <td className="px-4 py-2.5">
                        <div className="font-semibold text-slate-800 flex flex-wrap items-center gap-1.5">
                          <span>{progMap.get(t.program_id)?.nama || t.jenis_raw}</span>
                          {(t.catatan || "").includes("[POTENSI-DOBEL]") && (
                            <span
                              title="Terdeteksi transaksi manual lain dengan duta, lembaga, nominal, dan tanggal (±1 hari) yang sama. Mohon periksa agar tidak terhitung ganda."
                              className="inline-flex rounded bg-amber-100 border border-amber-300 px-1.5 py-0.5 text-[10px] font-bold text-amber-900"
                            >
                              ⚠️ Cek Dobel
                            </span>
                          )}
                        </div>
                        <div className="text-[11px] text-slate-400">
                          {t.nama_donatur}
                          {t.catatan ? ` — ${t.catatan}` : ""}
                        </div>
                      </td>
                      <td className="px-4 py-2.5 text-right font-extrabold text-emerald-700">
                        {formatRupiah(t.nominal)}
                      </td>
                      <td className="px-4 py-2.5 text-center">
                        <div className="flex flex-col items-center gap-1">
                          <span
                            className={`rounded-full px-2 py-0.5 text-[10px] font-extrabold ${
                              t.status === "VERIFIED"
                                ? "bg-emerald-100 text-emerald-800"
                                : "bg-amber-100 text-amber-800"
                            }`}
                          >
                            {t.status}
                          </span>
                          {t.kitaduta_sync_status && (
                            <span
                              title={
                                t.kitaduta_sync_status === "SYNCED"
                                  ? `Terkirim ke ${t.kitaduta_sync_target || "KitaDuta"}${t.kitaduta_sync_ref ? ` (${t.kitaduta_sync_ref})` : ""}`
                                  : t.kitaduta_sync_error || t.kitaduta_sync_status
                              }
                              className={`rounded-full px-2 py-0.5 text-[9px] font-bold ${
                                t.kitaduta_sync_status === "SYNCED"
                                  ? "bg-sky-100 text-sky-800"
                                  : t.kitaduta_sync_status === "FAILED"
                                  ? "bg-rose-100 text-rose-800"
                                  : "bg-slate-100 text-slate-600"
                              }`}
                            >
                              KD: {t.kitaduta_sync_status}
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="px-4 py-2.5 text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1.5">
                          {t.status === "VERIFIED" &&
                            t.kitaduta_sync_status !== "SYNCED" && (
                              <button
                                type="button"
                                disabled={syncingHash === t.trx_hash}
                                onClick={() => handleRetrySync(t)}
                                title="Kirim / Sync ulang ke API KitaDuta"
                                className="inline-flex items-center gap-1 rounded-lg border border-sky-200 bg-sky-50 px-2.5 py-1 text-[11px] font-bold text-sky-800 hover:bg-sky-100 disabled:opacity-50"
                              >
                                <CloudUpload className="h-3 w-3" />
                                {syncingHash === t.trx_hash ? "..." : "Sync"}
                              </button>
                            )}
                          <button
                            type="button"
                            onClick={() => startEditTrx(t)}
                            className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-bold text-slate-700 hover:bg-amber-50 hover:border-amber-300 hover:text-amber-900"
                          >
                            <Pencil className="h-3 w-3" />
                            Edit
                          </button>
                          <button
                            type="button"
                            onClick={() => handleDeleteTrx(t)}
                            className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1 text-[11px] font-bold text-rose-700 hover:bg-rose-100"
                          >
                            <Trash2 className="h-3 w-3" />
                            Hapus
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
                {filteredTransactions.length === 0 && (
                  <tr>
                    <td
                      colSpan={7}
                      className="px-4 py-6 text-center text-slate-400"
                    >
                      Tidak ada data transaksi yang cocok dengan filter.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
            {filteredTransactions.length > 60 && (
              <div className="border-t bg-slate-50 px-4 py-2.5 text-center text-xs text-slate-500">
                Menampilkan 60 dari {filteredTransactions.length} transaksi.
                Gunakan filter user atau pencarian di atas untuk menemukan data
                tertentu.
              </div>
            )}
          </div>
        </section>
      </main>
    </div>
  );
}
