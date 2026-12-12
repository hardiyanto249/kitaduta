"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import {
  AlertCircle,
  ArrowLeft,
  BarChart3,
  Building2,
  Check,
  CheckCircle2,
  Download,
  ExternalLink,
  FileSpreadsheet,
  Link2,
  MessageCircle,
  Pencil,
  Plus,
  RefreshCw,
  Save,
  Search,
  Settings2,
  Trash2,
  Upload,
  Users,
  X,
} from "lucide-react";
import {
  buildBioUrl,
  buildPortalUrl,
  buildWhatsAppShareUrl,
  formatRupiah,
} from "@/lib/format";
import {
  DatabaseState,
  LazConfig,
  LazId,
  ParsedImportRow,
  Relawan,
} from "@/lib/types";

const LAZ_COLOR_PRESETS = [
  { label: "Teal", hex: "#0d9488", bg: "bg-teal-50 border-teal-200", text: "text-teal-800" },
  { label: "Hijau", hex: "#16a34a", bg: "bg-green-50 border-green-200", text: "text-green-800" },
  { label: "Oranye", hex: "#ea580c", bg: "bg-orange-50 border-orange-200", text: "text-orange-800" },
  { label: "Biru", hex: "#2563eb", bg: "bg-blue-50 border-blue-200", text: "text-blue-800" },
  { label: "Pink", hex: "#db2777", bg: "bg-pink-50 border-pink-200", text: "text-pink-800" },
  { label: "Ungu", hex: "#7c3aed", bg: "bg-violet-50 border-violet-200", text: "text-violet-800" },
  { label: "Kuning", hex: "#ca8a04", bg: "bg-amber-50 border-amber-200", text: "text-amber-800" },
  { label: "Slate", hex: "#475569", bg: "bg-slate-50 border-slate-200", text: "text-slate-800" },
];

const EMPTY_LAZ_DRAFT: LazConfig = {
  laz_id: "",
  kode: "",
  nama: "",
  singkatan: "",
  platform_nama: "",
  warna_hex: "#0d9488",
  badge_bg: "bg-teal-50 border-teal-200",
  badge_text: "text-teal-800",
  url_dashboard: "",
  contoh_kode: "",
  catatan_teknis: "",
  aktif: true,
  hitung_target_user: true,
  hitung_hak_salur: true,
  urutan: 1,
};

interface AdminClientProps {
  initialDb: DatabaseState;
  mode: string;
}

type TabKey = "ringkasan" | "import" | "relawan" | "konfigurasi" | "verifikasi";

export function AdminClient({ initialDb, mode }: AdminClientProps) {
  const [db, setDb] = useState<DatabaseState>(initialDb);
  const [tab, setTab] = useState<TabKey>("ringkasan");
  const [toast, setToast] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  // Import ETL state
  const [importLaz, setImportLaz] = useState<LazId>("HARFA");
  const [previewRows, setPreviewRows] = useState<ParsedImportRow[]>([]);
  const [importing, setImporting] = useState(false);

  // Relawan filter & inline edit state
  const [relSearch, setRelSearch] = useState("");
  const [relFilter, setRelFilter] = useState<string>("ALL");
  const [editingCode, setEditingCode] = useState<string | null>(null);
  const [editDraft, setEditDraft] = useState<{
    laz_id: LazId | "";
    kode_mitra: string;
    kode_unik: number;
    no_wa: string;
  }>({ laz_id: "", kode_mitra: "", kode_unik: 0, no_wa: "" });

  // Config link edit state
  const [linkDrafts, setLinkDrafts] = useState<Record<string, string>>(() => {
    const map: Record<string, string> = {};
    for (const l of initialDb.links) map[l.id] = l.url_template;
    return map;
  });

  // Verifikasi No Name state
  const [assignMap, setAssignMap] = useState<Record<string, string>>({});

  // Lembaga Mitra CRUD state (Config)
  const [lazFormOpen, setLazFormOpen] = useState(false);
  const [editingLazId, setEditingLazId] = useState<string | null>(null);
  const [lazDraft, setLazDraft] = useState<LazConfig>(EMPTY_LAZ_DRAFT);
  const [lazSaving, setLazSaving] = useState(false);
  const [targetUserDraft, setTargetUserDraft] = useState<number>(
    initialDb.target_user_nominal ?? 10000000
  );

  const showToast = (msg: string) => {
    setToast(msg);
    setTimeout(() => setToast(null), 3200);
  };

  const refreshState = async () => {
    setLoading(true);
    try {
      const res = await fetch("/api/state", { cache: "no-store" });
      const json = await res.json();
      if (json.db) {
        setDb(json.db);
        const map: Record<string, string> = {};
        for (const l of json.db.links) map[l.id] = l.url_template;
        setLinkDrafts(map);
      }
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

  // ==================== ANALYTICS COMPUTATIONS ====================
  const progMap = useMemo(
    () => new Map(db.program.map((p) => [p.program_id, p])),
    [db.program]
  );
  const lazMap = useMemo(
    () => new Map(db.laz.map((l) => [l.laz_id, l])),
    [db.laz]
  );

  const verifiedTrx = useMemo(
    () => db.transaksi.filter((t) => t.status === "VERIFIED"),
    [db.transaksi]
  );
  const pendingTrx = useMemo(
    () =>
      db.transaksi.filter(
        (t) => t.status === "PERLU_CEK" || !t.kode_wilayah
      ),
    [db.transaksi]
  );

  const targetUserNominal = db.target_user_nominal ?? 10000000;

  const totals = useMemo(() => {
    let total = 0;
    let totalHakSalurBasis = 0;
    let hakMitra = 0;
    let hakWilayah = 0;
    for (const t of verifiedTrx) {
      const p = progMap.get(t.program_id);
      const l = lazMap.get(t.laz_id);
      const incTarget = l?.hitung_target_user ?? true;
      const incHakSalur = l?.hitung_hak_salur ?? true;
      if (incTarget) {
        total += t.nominal;
      }
      if (incHakSalur) {
        totalHakSalurBasis += t.nominal;
        hakMitra += Math.round(t.nominal * (p?.pct_mitra ?? 0.25));
        hakWilayah += Math.round(t.nominal * (p?.pct_wilayah ?? 0.75));
      }
    }
    return { total, totalHakSalurBasis, hakMitra, hakWilayah };
  }, [verifiedTrx, progMap, lazMap]);

  const perLazStats = useMemo(() => {
    return db.laz.map((l) => {
      const sub = verifiedTrx.filter((t) => t.laz_id === l.laz_id);
      const total = sub.reduce((s, t) => s + t.nominal, 0);
      const incHakSalur = l.hitung_hak_salur ?? true;
      const hakMitra = incHakSalur
        ? sub.reduce(
            (s, t) =>
              s + Math.round(t.nominal * (progMap.get(t.program_id)?.pct_mitra ?? 0.25)),
            0
          )
        : 0;
      const hakWilayah = incHakSalur
        ? sub.reduce(
            (s, t) =>
              s +
              Math.round(t.nominal * (progMap.get(t.program_id)?.pct_wilayah ?? 0.75)),
            0
          )
        : 0;
      const anggotaCount = db.relawan.filter((r) => r.laz_id === l.laz_id).length;
      const clicksCount = db.clicks.filter((c) => c.laz_id === l.laz_id).length;
      return {
        ...l,
        total,
        hakMitra,
        hakWilayah,
        trxCount: sub.length,
        anggotaCount,
        clicksCount,
      };
    });
  }, [db.laz, db.relawan, db.clicks, verifiedTrx, progMap]);

  const leaderboard = useMemo(() => {
    return db.relawan
      .map((r) => {
        const sub = verifiedTrx.filter((t) => t.kode_wilayah === r.kode_wilayah);
        const total = sub.reduce((s, t) => {
          const l = lazMap.get(t.laz_id);
          return (l?.hitung_target_user ?? true) ? s + t.nominal : s;
        }, 0);
        const totalHakSalurBasis = sub.reduce((s, t) => {
          const l = lazMap.get(t.laz_id);
          return (l?.hitung_hak_salur ?? true) ? s + t.nominal : s;
        }, 0);
        const clicks = db.clicks.filter(
          (c) => c.kode_wilayah === r.kode_wilayah
        ).length;
        return { ...r, total, totalHakSalurBasis, trxCount: sub.length, clicks };
      })
      .sort((a, b) => b.total - a.total);
  }, [db.relawan, db.clicks, verifiedTrx, lazMap]);

  const filteredRelawan = useMemo(() => {
    const q = relSearch.trim().toLowerCase();
    const lazIdSet = new Set(db.laz.map((l) => l.laz_id));
    return db.relawan.filter((r) => {
      if (relFilter === "NO_LAZ" && r.laz_id) return false;
      if (relFilter === "NO_CODE" && (!r.laz_id || r.kode_mitra)) return false;
      if (lazIdSet.has(relFilter) && r.laz_id !== relFilter) return false;
      if (!q) return true;
      return (
        r.nama.toLowerCase().includes(q) ||
        r.kode_wilayah.toLowerCase().includes(q) ||
        r.kode_mitra.toLowerCase().includes(q) ||
        r.kelas.toLowerCase().includes(q) ||
        r.inisial.toLowerCase().includes(q)
      );
    });
  }, [db.relawan, db.laz, relSearch, relFilter]);

  // ==================== HANDLERS ====================
  const handleFileUpload = async (file: File) => {
    setImporting(true);
    try {
      const fd = new FormData();
      fd.append("laz_id", importLaz);
      fd.append("file", file);
      const res = await fetch("/api/import", { method: "POST", body: fd });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error || "Gagal membaca file");
      setPreviewRows(json.rows || []);
      showToast(`Berhasil membaca ${(json.rows || []).length} baris dari ${file.name}`);
    } catch (err) {
      showToast(err instanceof Error ? err.message : "Gagal upload file");
    } finally {
      setImporting(false);
    }
  };

  const handleLoadSample = async () => {
    setImporting(true);
    try {
      const res = await fetch("/api/import", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action: "sample", laz_id: importLaz }),
      });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error || "Gagal memuat sampel");
      setPreviewRows(json.rows || []);
      showToast(
        `Data sampel ${importLaz} berhasil diparsing (${(json.rows || []).length} baris)`
      );
    } catch (err) {
      showToast(err instanceof Error ? err.message : "Error sampel");
    } finally {
      setImporting(false);
    }
  };

  const handleCommitImport = async () => {
    if (previewRows.length === 0) return;
    setImporting(true);
    try {
      const res = await fetch("/api/import", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action: "commit", rows: previewRows }),
      });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error || "Gagal menyimpan impor");
      showToast(
        `Sukses! ${json.inserted} transaksi baru masuk agregasi, ${json.skipped} duplikat dilewati.`
      );
      setPreviewRows([]);
      await refreshState();
    } catch (err) {
      showToast(err instanceof Error ? err.message : "Gagal commit");
    } finally {
      setImporting(false);
    }
  };

  const startEditRelawan = (r: Relawan) => {
    setEditingCode(r.kode_wilayah);
    setEditDraft({
      laz_id: r.laz_id,
      kode_mitra: r.kode_mitra,
      kode_unik: r.kode_unik,
      no_wa: r.no_wa,
    });
  };

  const saveEditRelawan = async (kodeWilayah: string) => {
    const res = await fetch("/api/relawan", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ kode_wilayah: kodeWilayah, ...editDraft }),
    });
    if (res.ok) {
      setEditingCode(null);
      showToast("Data mapping relawan diperbarui!");
      await refreshState();
    } else {
      showToast("Gagal memperbarui data relawan");
    }
  };

  const handleToggleProgram = async (programId: string, aktif: boolean) => {
    const res = await fetch("/api/programs", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ program_id: programId, aktif }),
    });
    if (res.ok) {
      showToast(
        aktif
          ? "Program diaktifkan di seluruh 141 halaman relawan!"
          : "Program disembunyikan (riwayat transaksi tetap aman)."
      );
      await refreshState();
    }
  };

  const handleSwitchPeriode = async (periodeId: string) => {
    const res = await fetch("/api/programs", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ active_periode_id: periodeId }),
    });
    if (res.ok) {
      showToast("Periode aktif diperbarui!");
      await refreshState();
    }
  };

  const handleSaveLinkTemplate = async (programId: string, lazId: LazId) => {
    const key = `${programId}_${lazId}`;
    const urlTemplate = linkDrafts[key] || "";
    const res = await fetch("/api/programs", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        program_id: programId,
        laz_id: lazId,
        url_template: urlTemplate,
      }),
    });
    if (res.ok) {
      showToast(`Template URL ${lazId} (${programId}) tersimpan!`);
      await refreshState();
    }
  };

  const handleVerifyNoName = async (trxHash: string, defaultKode?: string | null) => {
    const chosenKode = assignMap[trxHash] || defaultKode || "";
    if (!chosenKode) {
      showToast("Pilih nama anggota wilayah terlebih dahulu!");
      return;
    }
    const res = await fetch("/api/confirm", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ trx_hash: trxHash, kode_wilayah: chosenKode }),
    });
    if (res.ok) {
      showToast("Transaksi terverifikasi dan masuk rekap anggota!");
      await refreshState();
    }
  };

  // ==================== LEMBAGA MITRA CRUD HANDLERS ====================
  const openCreateLaz = () => {
    setEditingLazId(null);
    const maxUrutan = db.laz.reduce((m, l) => Math.max(m, l.urutan ?? 0), 0);
    setLazDraft({
      ...EMPTY_LAZ_DRAFT,
      urutan: maxUrutan + 1,
    });
    setLazFormOpen(true);
  };

  const openEditLaz = (item: LazConfig) => {
    setEditingLazId(item.laz_id);
    setLazDraft({
      ...EMPTY_LAZ_DRAFT,
      ...item,
    });
    setLazFormOpen(true);
  };

  const handleSaveLaz = async (e: React.FormEvent) => {
    e.preventDefault();
    setLazSaving(true);
    try {
      const isEdit = Boolean(editingLazId);
      const res = await fetch("/api/laz", {
        method: isEdit ? "PATCH" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          ...lazDraft,
          laz_id: isEdit ? editingLazId : lazDraft.laz_id || lazDraft.singkatan,
          urutan: Number(lazDraft.urutan || 99),
        }),
      });
      const json = await res.json();
      if (!res.ok) {
        showToast(json.error || "Gagal menyimpan Lembaga Mitra");
        return;
      }
      setLazFormOpen(false);
      setEditingLazId(null);
      showToast(
        isEdit
          ? `Lembaga Mitra ${json.laz?.singkatan || ""} berhasil diperbarui!`
          : `Lembaga Mitra ${json.laz?.singkatan || ""} berhasil ditambahkan!`
      );
      await refreshState();
    } catch (err) {
      showToast(err instanceof Error ? err.message : "Terjadi kesalahan jaringan");
    } finally {
      setLazSaving(false);
    }
  };

  const handleToggleLazAktif = async (item: LazConfig) => {
    const res = await fetch("/api/laz", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ laz_id: item.laz_id, aktif: !item.aktif }),
    });
    const json = await res.json();
    if (res.ok) {
      showToast(
        !item.aktif
          ? `${item.singkatan} (${item.kode}) diaktifkan!`
          : `${item.singkatan} (${item.kode}) dinonaktifkan.`
      );
      await refreshState();
    } else {
      showToast(json.error || "Gagal mengubah status Lembaga Mitra");
    }
  };

  const handleToggleLazCalc = async (
    item: LazConfig,
    field: "hitung_target_user" | "hitung_hak_salur"
  ) => {
    const currentVal =
      field === "hitung_target_user"
        ? item.hitung_target_user ?? true
        : item.hitung_hak_salur ?? true;
    const res = await fetch("/api/laz", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ laz_id: item.laz_id, [field]: !currentVal }),
    });
    const json = await res.json();
    if (res.ok) {
      const label =
        field === "hitung_target_user" ? "Target User" : "Hak Salur";
      showToast(
        `${item.singkatan}: ${!currentVal ? "masuk" : "dikeluarkan dari"} hitungan ${label}.`
      );
      await refreshState();
    } else {
      showToast(json.error || "Gagal mengubah aturan perhitungan");
    }
  };

  const handleSaveTargetUser = async () => {
    const res = await fetch("/api/programs", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ target_user_nominal: Number(targetUserDraft || 10000000) }),
    });
    if (res.ok) {
      showToast(`Target akumulasi per user diperbarui menjadi ${formatRupiah(targetUserDraft)}!`);
      await refreshState();
    } else {
      showToast("Gagal memperbarui target user");
    }
  };

  const handleDeleteLaz = async (item: LazConfig) => {
    if (
      typeof window !== "undefined" &&
      !window.confirm(
        `Hapus Lembaga Mitra "${item.singkatan} (${item.kode}) — ${item.nama}"?`
      )
    ) {
      return;
    }
    const res = await fetch(
      `/api/laz?laz_id=${encodeURIComponent(item.laz_id)}`,
      { method: "DELETE" }
    );
    const json = await res.json();
    if (res.ok) {
      showToast(`Lembaga Mitra ${item.singkatan} (${item.kode}) dihapus.`);
      await refreshState();
    } else {
      showToast(json.error || "Gagal menghapus Lembaga Mitra");
    }
  };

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
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-6">
          <div className="flex items-center gap-3">
            <Link
              href="/"
              className="rounded-lg bg-white/10 p-2 text-emerald-200 hover:bg-white/20"
              title="Kembali ke Beranda"
            >
              <ArrowLeft className="h-4 w-4" />
            </Link>
            <div>
              <h1 className="text-lg font-extrabold tracking-tight">
                Dashboard Admin & Agregasi Lembaga Mitra — lazmitra.my.id
              </h1>
              <p className="text-xs text-emerald-300">
                Khusus Anggota Wilayah ({db.relawan.length} orang) • {db.laz.length} Lembaga Mitra • Mode:{" "}
                {mode === "POSTGRES_LOCAL"
                  ? "PostgreSQL Lokal"
                  : mode === "SUPABASE"
                  ? "Supabase PostgreSQL"
                  : "Prototipe Lokal (JSON)"}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Link
              href="/admin/input"
              className="inline-flex items-center gap-1.5 rounded-xl bg-white/15 px-3.5 py-2 text-xs font-extrabold text-white ring-1 ring-white/25 hover:bg-white/25"
            >
              <Plus className="h-3.5 w-3.5" />
              Input Manual
            </Link>
            <Link
              href="/live"
              className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-3.5 py-2 text-xs font-extrabold text-white shadow hover:bg-emerald-500"
            >
              Live Arena
            </Link>
            <button
              type="button"
              onClick={refreshState}
              disabled={loading}
              className="inline-flex items-center gap-1.5 rounded-xl bg-white/10 px-3 py-2 text-xs font-semibold text-white hover:bg-white/20"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? "animate-spin" : ""}`} />
              Refresh
            </button>
            <a
              href="/api/export"
              className="inline-flex items-center gap-1.5 rounded-xl bg-amber-400 px-4 py-2 text-xs font-extrabold text-emerald-950 shadow hover:bg-amber-300"
            >
              <Download className="h-4 w-4" />
              Export Excel (.xlsx)
            </a>
          </div>
        </div>

        {/* Tab Bar */}
        <nav className="mx-auto flex max-w-7xl gap-1 overflow-x-auto border-t border-white/10 px-4 sm:px-6">
          {[
            { id: "ringkasan", label: "Ringkasan & Rekap", icon: BarChart3 },
            { id: "import", label: "Importer 4 LAZ (ETL)", icon: Upload },
            {
              id: "relawan",
              label: `Master Mapping (${db.relawan.length})`,
              icon: Users,
            },
            {
              id: "konfigurasi",
              label: `Konfigurasi & Lembaga Mitra (${db.laz.length})`,
              icon: Settings2,
            },
            {
              id: "verifikasi",
              label: `Verifikasi / No Name (${pendingTrx.length})`,
              icon: AlertCircle,
            },
          ].map((item) => {
            const Icon = item.icon;
            const active = tab === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setTab(item.id as TabKey)}
                className={`inline-flex shrink-0 items-center gap-2 border-b-2 px-4 py-3 text-xs font-bold transition ${
                  active
                    ? "border-amber-400 text-amber-300"
                    : "border-transparent text-emerald-200 hover:text-white"
                }`}
              >
                <Icon className="h-4 w-4" />
                {item.label}
              </button>
            );
          })}
        </nav>
      </header>

      <main className="mx-auto max-w-7xl px-4 pt-6 sm:px-6">
        {/* ==================== TAB 1: RINGKASAN ==================== */}
        {tab === "ringkasan" && (
          <div className="space-y-6">
            {/* KPI Cards */}
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <div className="rounded-2xl border border-emerald-200 bg-white p-5 shadow-sm">
                <div className="text-xs font-bold uppercase text-slate-500">
                  Total Akumulasi (Target User)
                </div>
                <div className="mt-1 text-2xl font-extrabold text-emerald-800">
                  {formatRupiah(totals.total)}
                </div>
                <div className="mt-1 text-xs text-slate-500">
                  {verifiedTrx.length} trx •{" "}
                  {leaderboard.filter((u) => u.total >= targetUserNominal).length} user
                  capai {formatRupiah(targetUserNominal)}
                </div>
              </div>

              <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
                <div className="text-xs font-bold uppercase text-slate-500">
                  Target Hak Salur (LAZ Saja)
                </div>
                <div className="mt-1 text-2xl font-extrabold text-slate-900">
                  {formatRupiah(totals.hakWilayah)}
                </div>
                <div className="mt-1 text-xs text-slate-500">
                  Basis LAZ: {formatRupiah(totals.totalHakSalurBasis)} • Mitra:{" "}
                  {formatRupiah(totals.hakMitra)}
                </div>
              </div>

              <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
                <div className="text-xs font-bold uppercase text-slate-500">
                  Aktivitas Sebar Link
                </div>
                <div className="mt-1 text-2xl font-extrabold text-blue-700">
                  {db.clicks.length} Klik
                </div>
                <div className="mt-1 text-xs text-slate-500">
                  {db.relawan.filter((r) => r.kode_mitra).length} /{" "}
                  {db.relawan.length} anggota sudah punya kode mitra
                </div>
              </div>

              <div className="rounded-2xl border border-amber-200 bg-amber-50/70 p-5 shadow-sm">
                <div className="text-xs font-bold uppercase text-amber-800">
                  Antrean Verifikasi / No Name
                </div>
                <div className="mt-1 text-2xl font-extrabold text-amber-900">
                  {pendingTrx.length} Item
                </div>
                <button
                  type="button"
                  onClick={() => setTab("verifikasi")}
                  className="mt-1 text-xs font-bold text-amber-800 underline"
                >
                  Proses verifikasi sekarang →
                </button>
              </div>
            </div>

            {/* Breakdown Lembaga Mitra */}
            <section>
              <h2 className="mb-3 text-base font-extrabold text-slate-900">
                Agregasi per Lembaga Mitra ({db.laz.length})
              </h2>
              <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                {perLazStats.map((l) => (
                  <div
                    key={l.laz_id}
                    className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span
                        className="rounded-full px-2.5 py-1 text-xs font-bold text-white"
                        style={{ backgroundColor: l.warna_hex }}
                      >
                        {l.kode ? `${l.singkatan} • ${l.kode}` : l.nama}
                      </span>
                      <span className="text-xs font-semibold text-slate-500">
                        {l.anggotaCount} anggota
                      </span>
                    </div>
                    <div className="mt-1.5 text-xs font-semibold text-slate-500">
                      {l.nama}
                    </div>
                    <div className="mt-3 text-xl font-extrabold text-slate-900">
                      {formatRupiah(l.total)}
                    </div>
                    <div className="mt-2 space-y-1 border-t pt-2 text-xs text-slate-600">
                      <div className="flex justify-between">
                        <span>Hak Mitra:</span>
                        <strong>{formatRupiah(l.hakMitra)}</strong>
                      </div>
                      <div className="flex justify-between">
                        <span>Hak Wilayah:</span>
                        <strong className="text-emerald-700">
                          {formatRupiah(l.hakWilayah)}
                        </strong>
                      </div>
                      <div className="flex justify-between text-slate-400">
                        <span>Transaksi / Klik:</span>
                        <span>
                          {l.trxCount} trx • {l.clicksCount} klik
                        </span>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </section>

            {/* Leaderboard Top Relawan */}
            <section className="rounded-2xl border border-slate-200 bg-white shadow-sm">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b px-5 py-4">
                <div>
                  <h2 className="text-base font-extrabold text-slate-900">
                    Peringkat Perolehan Anggota Wilayah (Top 20)
                  </h2>
                  <p className="text-xs text-slate-500">
                    Otomatis teragregasi dari seluruh 4 LAZ tanpa input manual
                  </p>
                </div>
                <a
                  href="/api/export"
                  className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-1.5 text-xs font-bold text-emerald-800 hover:bg-emerald-100"
                >
                  <FileSpreadsheet className="h-4 w-4" />
                  Unduh Semua 141 Anggota (.xlsx)
                </a>
              </div>
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="bg-slate-50 text-slate-500">
                    <tr>
                      <th className="px-4 py-3">#</th>
                      <th className="px-4 py-3">Anggota</th>
                      <th className="px-4 py-3">LAZ & Kode</th>
                      <th className="px-4 py-3 text-right">Klik</th>
                      <th className="px-4 py-3 text-right">Trx</th>
                      <th className="px-4 py-3 text-right">Basis Hak Salur</th>
                      <th className="px-4 py-3 text-right">Total User (Target)</th>
                      <th className="px-4 py-3 text-right">Portal</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y">
                    {leaderboard.slice(0, 20).map((r, idx) => {
                      const l = r.laz_id ? lazMap.get(r.laz_id) : null;
                      return (
                        <tr key={r.kode_wilayah} className="hover:bg-slate-50/70">
                          <td className="px-4 py-3 font-bold text-slate-400">
                            {idx + 1}
                          </td>
                          <td className="px-4 py-3">
                            <div className="font-bold text-slate-900">{r.nama}</div>
                            <div className="text-[11px] text-slate-400">
                              {r.kode_wilayah} • {r.kelas}
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            {l ? (
                              <span
                                className={`inline-flex rounded-full border px-2 py-0.5 text-[11px] font-bold ${l.badge_bg} ${l.badge_text}`}
                              >
                                {l.singkatan} • {r.kode_mitra || "Belum ada kode"}
                              </span>
                            ) : (
                              <span className="text-slate-400">Belum pilih LAZ</span>
                            )}
                          </td>
                          <td className="px-4 py-3 text-right text-slate-600">
                            {r.clicks}
                          </td>
                          <td className="px-4 py-3 text-right text-slate-600">
                            {r.trxCount}
                          </td>
                          <td className="px-4 py-3 text-right font-semibold text-slate-700">
                            {formatRupiah(r.totalHakSalurBasis)}
                          </td>
                          <td className="px-4 py-3 text-right font-extrabold text-emerald-700">
                            <div>{formatRupiah(r.total)}</div>
                            {r.total >= targetUserNominal && (
                              <span className="inline-block rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
                                Capai Target
                              </span>
                            )}
                          </td>
                          <td className="px-4 py-3 text-right">
                            <Link
                              href={`/saya/${r.slug}`}
                              className="inline-flex items-center gap-1 font-semibold text-emerald-700 hover:underline"
                            >
                              Buka
                              <ExternalLink className="h-3 w-3" />
                            </Link>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </section>
          </div>
        )}

        {/* ==================== TAB 2: IMPORTER 4 LAZ (ETL) ==================== */}
        {tab === "import" && (
          <div className="space-y-5">
            <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
              <h2 className="text-base font-extrabold text-slate-900">
                Universal Importer Laporan 4 LAZ (CSV / Excel Mentah)
              </h2>
              <p className="mt-1 text-xs leading-relaxed text-slate-600">
                Tarik laporan mentah harian/mingguan dari portal atau bendahara
                masing-masing LAZ, lalu unggah di sini. Sistem otomatis
                mencocokkan <strong>Kode Mitra</strong>,{" "}
                <strong>3 Digit Kode Unik Transfer</strong>, menyeragamkan{" "}
                <strong>7 Kategori Program</strong>, dan{" "}
                <strong>mencegah duplikasi</strong> apabila Anda mengunggah
                file rekap kumulatif.
              </p>

              {/* Step 1: Pilih LAZ */}
              <div className="mt-4">
                <div className="text-xs font-bold text-slate-700">
                  1. Pilih Sumber LAZ:
                </div>
                <div className="mt-2 flex flex-wrap gap-2">
                  {db.laz.map((l) => (
                    <button
                      key={l.laz_id}
                      type="button"
                      onClick={() => {
                        setImportLaz(l.laz_id);
                        setPreviewRows([]);
                      }}
                      className={`rounded-xl border px-4 py-2 text-xs font-bold transition ${
                        importLaz === l.laz_id
                          ? "border-emerald-700 bg-emerald-700 text-white shadow"
                          : "border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100"
                      }`}
                    >
                      {l.nama} ({l.contoh_kode})
                    </button>
                  ))}
                </div>
              </div>

              {/* Step 2: Upload atau Uji Sampel */}
              <div className="mt-5 grid gap-4 md:grid-cols-2">
                <label className="flex cursor-pointer flex-col items-center justify-center rounded-2xl border-2 border-dashed border-emerald-300 bg-emerald-50/40 p-6 text-center transition hover:bg-emerald-50">
                  <Upload className="h-8 w-8 text-emerald-700" />
                  <span className="mt-2 text-sm font-bold text-emerald-950">
                    Klik untuk Pilih File CSV / XLSX dari {importLaz}
                  </span>
                  <span className="mt-1 text-xs text-slate-500">
                    Mendukung format upload_csv (izi1.csv, rz1.csv, yakesma1.csv)
                    & ekspor Excel LAZ
                  </span>
                  <input
                    type="file"
                    accept=".csv,.xlsx,.xls"
                    className="hidden"
                    onChange={(e) => {
                      const f = e.target.files?.[0];
                      if (f) handleFileUpload(f);
                      e.target.value = "";
                    }}
                  />
                </label>

                <div className="flex flex-col justify-between rounded-2xl border border-amber-200 bg-amber-50/60 p-5">
                  <div>
                    <div className="text-sm font-extrabold text-amber-950">
                      Ingin Langsung Melihat Cara Kerja Auto-Matching?
                    </div>
                    <p className="mt-1 text-xs leading-relaxed text-amber-900">
                      Klik tombol di bawah untuk menguji mesin ETL dengan sampel
                      data nyata <strong>{importLaz}</strong> (termasuk contoh
                      kode mitra, transfer kode unik 3 digit, dan kasus tanpa
                      kode / <em>No Name</em>).
                    </p>
                  </div>
                  <button
                    type="button"
                    disabled={importing}
                    onClick={handleLoadSample}
                    className="mt-4 inline-flex items-center justify-center gap-2 rounded-xl bg-amber-500 px-4 py-2.5 text-xs font-extrabold text-white shadow hover:bg-amber-600 disabled:opacity-50"
                  >
                    <FileSpreadsheet className="h-4 w-4" />
                    Uji Impor dengan Data Sampel {importLaz}
                  </button>
                </div>
              </div>
            </section>

            {/* Preview Table */}
            {previewRows.length > 0 && (
              <section className="rounded-2xl border border-slate-200 bg-white shadow-sm">
                <div className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
                  <div>
                    <h3 className="text-sm font-extrabold text-slate-900">
                      Pratinjau Hasil Normalisasi ({previewRows.length} baris)
                    </h3>
                    <p className="text-xs text-slate-500">
                      Baru:{" "}
                      <strong>
                        {previewRows.filter((r) => !r.is_duplicate).length}
                      </strong>{" "}
                      • Auto-Match:{" "}
                      <strong className="text-emerald-700">
                        {
                          previewRows.filter(
                            (r) => !r.is_duplicate && r.matched_kode_wilayah
                          ).length
                        }
                      </strong>{" "}
                      • Duplikat (dilewati):{" "}
                      <strong>
                        {previewRows.filter((r) => r.is_duplicate).length}
                      </strong>
                    </p>
                  </div>
                  <button
                    type="button"
                    disabled={importing}
                    onClick={handleCommitImport}
                    className="inline-flex items-center gap-2 rounded-xl bg-emerald-700 px-5 py-2.5 text-xs font-extrabold text-white shadow hover:bg-emerald-800 disabled:opacity-50"
                  >
                    <CheckCircle2 className="h-4 w-4" />
                    Simpan ke Agregasi Wilayah
                  </button>
                </div>

                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs">
                    <thead className="bg-slate-50 text-slate-500">
                      <tr>
                        <th className="px-3 py-2.5">Tanggal</th>
                        <th className="px-3 py-2.5">Donatur</th>
                        <th className="px-3 py-2.5">Jenis → Program</th>
                        <th className="px-3 py-2.5 text-right">Nominal</th>
                        <th className="px-3 py-2.5">Kode Raw</th>
                        <th className="px-3 py-2.5">Status Matching</th>
                        <th className="px-3 py-2.5">Anggota Wilayah</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y">
                      {previewRows.map((row, idx) => (
                        <tr
                          key={row.trx_hash + idx}
                          className={row.is_duplicate ? "bg-slate-50 opacity-55" : ""}
                        >
                          <td className="px-3 py-2.5 whitespace-nowrap">
                            {row.tanggal}
                          </td>
                          <td className="px-3 py-2.5">
                            <div className="font-bold text-slate-800">
                              {row.nama_donatur}
                            </div>
                            <div className="text-[11px] text-slate-400">
                              {row.catatan}
                            </div>
                          </td>
                          <td className="px-3 py-2.5">
                            <div className="text-[11px] text-slate-400">
                              {row.jenis_raw}
                            </div>
                            <div className="font-bold text-emerald-800">
                              → {progMap.get(row.program_id)?.nama || row.program_id}
                            </div>
                          </td>
                          <td className="px-3 py-2.5 text-right font-bold">
                            {formatRupiah(row.nominal)}
                          </td>
                          <td className="px-3 py-2.5 font-mono text-[11px]">
                            {row.kode_mitra_raw || "-"}
                          </td>
                          <td className="px-3 py-2.5">
                            {row.is_duplicate ? (
                              <span className="rounded-full bg-slate-200 px-2 py-0.5 text-[10px] font-bold text-slate-700">
                                DUPLIKAT (SKIP)
                              </span>
                            ) : row.match_method === "KODE_MITRA" ? (
                              <span className="rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
                                MATCH KODE MITRA
                              </span>
                            ) : row.match_method === "KODE_UNIK" ? (
                              <span className="rounded-full bg-blue-100 px-2 py-0.5 text-[10px] font-bold text-blue-800">
                                MATCH KODE UNIK
                              </span>
                            ) : (
                              <span className="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-800">
                                NO NAME (PERLU CEK)
                              </span>
                            )}
                          </td>
                          <td className="px-3 py-2.5">
                            {row.is_duplicate ? (
                              <span className="text-slate-400">
                                {row.matched_nama_relawan || "-"}
                              </span>
                            ) : (
                              <select
                                value={row.matched_kode_wilayah || ""}
                                onChange={(e) => {
                                  const val = e.target.value || null;
                                  const rel = db.relawan.find(
                                    (r) => r.kode_wilayah === val
                                  );
                                  setPreviewRows((prev) =>
                                    prev.map((item, i) =>
                                      i === idx
                                        ? {
                                            ...item,
                                            matched_kode_wilayah: val,
                                            matched_nama_relawan: rel?.nama || null,
                                          }
                                        : item
                                    )
                                  );
                                }}
                                className="rounded-lg border border-slate-200 px-2 py-1 text-xs"
                              >
                                <option value="">-- Masuk Antrean No Name --</option>
                                {db.relawan.map((r) => (
                                  <option key={r.kode_wilayah} value={r.kode_wilayah}>
                                    {r.nama} ({r.laz_id || "?"} • {r.kode_mitra || r.kode_wilayah})
                                  </option>
                                ))}
                              </select>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </section>
            )}
          </div>
        )}

        {/* ==================== TAB 3: MASTER MAPPING RELAWAN ==================== */}
        {tab === "relawan" && (
          <section className="rounded-2xl border border-slate-200 bg-white shadow-sm">
            <div className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
              <div className="relative min-w-[240px] flex-1">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
                <input
                  type="text"
                  value={relSearch}
                  onChange={(e) => setRelSearch(e.target.value)}
                  placeholder="Cari nama, kelas, kode wilayah, atau kode mitra..."
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 py-2 pl-9 pr-3 text-xs focus:border-emerald-600 focus:bg-white focus:outline-none"
                />
              </div>

              <div className="flex flex-wrap gap-1.5">
                {[
                  { id: "ALL", label: "Semua" },
                  ...db.laz.map((l) => ({
                    id: l.laz_id,
                    label: l.kode ? `${l.singkatan} (${l.kode})` : l.singkatan,
                  })),
                  { id: "NO_CODE", label: "Belum Ada Kode Mitra" },
                  { id: "NO_LAZ", label: "Belum Pilih LAZ" },
                ].map((f) => (
                  <button
                    key={f.id}
                    type="button"
                    onClick={() => setRelFilter(f.id)}
                    className={`rounded-lg px-2.5 py-1.5 text-xs font-bold ${
                      relFilter === f.id
                        ? "bg-emerald-700 text-white"
                        : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                    }`}
                  >
                    {f.label}
                  </button>
                ))}
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-slate-50 text-slate-500">
                  <tr>
                    <th className="px-4 py-3">Kode & Nama Wilayah</th>
                    <th className="px-4 py-3">LAZ Pilihan (Maks 1)</th>
                    <th className="px-4 py-3">Kode Mitra Affiliate</th>
                    <th className="px-4 py-3">Kode Unik</th>
                    <th className="px-4 py-3">Link Pribadi (lazmitra.my.id)</th>
                    <th className="px-4 py-3 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {filteredRelawan.slice(0, 60).map((r) => {
                    const isEditing = editingCode === r.kode_wilayah;
                    const portalUrl = buildPortalUrl(
                      "https://lazmitra.my.id",
                      r.slug
                    );
                    const bioUrl = buildBioUrl("https://lazmitra.my.id", r.slug);
                    const waInvite = buildWhatsAppShareUrl(
                      `Assalamu'alaikum Bapak/Ibu *${r.nama}* 🙏\n\nBerikut tautan pribadi Anda untuk menyebarkan ZISWAF 1448 H (${r.laz_id || "LAZ Mitra"}) cukup dengan 1 klik ke WhatsApp & Instagram:\n\n📱 *Portal Sebar Saya:*\n${portalUrl}\n\n🔗 *Link Bio Instagram (Pengganti Lynk.id):*\n${bioUrl}\n\nSilakan simpan halaman ini ke Layar Utama HP agar selalu praktis dipakai. Jazakumullahu khairan!`
                    );

                    return (
                      <tr key={r.kode_wilayah} className="hover:bg-slate-50/70">
                        <td className="px-4 py-3">
                          <div className="font-bold text-slate-900">{r.nama}</div>
                          <div className="text-[11px] text-slate-400">
                            {r.kode_wilayah} • {r.kelas} • {r.inisial}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          {isEditing ? (
                            <select
                              value={editDraft.laz_id}
                              onChange={(e) =>
                                setEditDraft((d) => ({
                                  ...d,
                                  laz_id: e.target.value as LazId | "",
                                }))
                              }
                              className="rounded-lg border px-2 py-1 text-xs"
                            >
                              <option value="">-- Belum Pilih --</option>
                              {db.laz.map((l) => (
                                <option key={l.laz_id} value={l.laz_id}>
                                  {l.nama}
                                </option>
                              ))}
                            </select>
                          ) : r.laz_id ? (
                            <span
                              className={`rounded-full border px-2.5 py-0.5 text-[11px] font-bold ${
                                lazMap.get(r.laz_id)?.badge_bg
                              } ${lazMap.get(r.laz_id)?.badge_text}`}
                            >
                              {lazMap.get(r.laz_id)?.singkatan}
                            </span>
                          ) : (
                            <span className="text-amber-600">Belum pilih</span>
                          )}
                        </td>
                        <td className="px-4 py-3 font-mono">
                          {isEditing ? (
                            <input
                              type="text"
                              value={editDraft.kode_mitra}
                              onChange={(e) =>
                                setEditDraft((d) => ({
                                  ...d,
                                  kode_mitra: e.target.value,
                                }))
                              }
                              placeholder="BNTN48 / Banten_001"
                              className="w-36 rounded-lg border px-2 py-1 font-mono text-xs"
                            />
                          ) : (
                            r.kode_mitra || (
                              <span className="font-sans text-slate-400">-</span>
                            )
                          )}
                        </td>
                        <td className="px-4 py-3 font-mono">
                          {isEditing ? (
                            <input
                              type="number"
                              value={editDraft.kode_unik}
                              onChange={(e) =>
                                setEditDraft((d) => ({
                                  ...d,
                                  kode_unik: Number(e.target.value || 0),
                                }))
                              }
                              className="w-20 rounded-lg border px-2 py-1 font-mono text-xs"
                            />
                          ) : r.kode_unik > 0 ? (
                            String(r.kode_unik).padStart(3, "0")
                          ) : (
                            "-"
                          )}
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex items-center gap-2">
                            <Link
                              href={`/saya/${r.slug}`}
                              className="font-mono text-[11px] font-bold text-emerald-700 hover:underline"
                            >
                              /saya/{r.slug}
                            </Link>
                            <Link
                              href={`/p/${r.slug}`}
                              className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold text-slate-600 hover:bg-slate-200"
                            >
                              /p
                            </Link>
                          </div>
                        </td>
                        <td className="px-4 py-3 text-right">
                          {isEditing ? (
                            <div className="inline-flex gap-1.5">
                              <button
                                type="button"
                                onClick={() => saveEditRelawan(r.kode_wilayah)}
                                className="rounded-lg bg-emerald-700 px-2.5 py-1 text-xs font-bold text-white"
                              >
                                Simpan
                              </button>
                              <button
                                type="button"
                                onClick={() => setEditingCode(null)}
                                className="rounded-lg border px-2.5 py-1 text-xs"
                              >
                                Batal
                              </button>
                            </div>
                          ) : (
                            <div className="inline-flex items-center gap-1.5">
                              <button
                                type="button"
                                onClick={() => startEditRelawan(r)}
                                className="rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-100"
                              >
                                Edit
                              </button>
                              <a
                                href={waInvite}
                                target="_blank"
                                rel="noopener noreferrer"
                                title="Kirim Link Pribadi ke WA Anggota"
                                className="inline-flex items-center gap-1 rounded-lg bg-emerald-50 px-2.5 py-1 text-xs font-bold text-emerald-700 ring-1 ring-emerald-200 hover:bg-emerald-100"
                              >
                                <MessageCircle className="h-3.5 w-3.5" />
                                Kirim WA
                              </a>
                            </div>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
              {filteredRelawan.length > 60 && (
                <div className="border-t bg-slate-50 px-4 py-2.5 text-center text-xs text-slate-500">
                  Menampilkan 60 dari {filteredRelawan.length} anggota. Gunakan
                  kolom pencarian di atas untuk menemukan anggota tertentu.
                </div>
              )}
            </div>
          </section>
        )}

        {/* ==================== TAB 4: KONFIGURASI LEMBAGA MITRA, PROGRAM & LINK ==================== */}
        {tab === "konfigurasi" && (
          <div className="space-y-6">
            {/* CRUD Master Lembaga Mitra (LAZ / LK / LM) */}
            <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b pb-4">
                <div>
                  <div className="flex items-center gap-2">
                    <Building2 className="h-5 w-5 text-emerald-700" />
                    <h2 className="text-base font-extrabold text-slate-900">
                      Master Lembaga Mitra ({db.laz.length})
                    </h2>
                  </div>
                  <p className="mt-1 text-xs text-slate-500">
                    Kelola daftar Lembaga Mitra beserta kodenya (LAZ, LK, LM) — tambah, ubah, nonaktifkan, atau hapus secara terpusat.
                  </p>
                </div>
                <button
                  type="button"
                  onClick={openCreateLaz}
                  className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-extrabold text-white shadow hover:bg-emerald-800"
                >
                  <Plus className="h-4 w-4" />
                  Tambah Lembaga Mitra
                </button>
              </div>

              {/* Form Tambah / Edit Lembaga Mitra */}
              {lazFormOpen && (
                <form
                  onSubmit={handleSaveLaz}
                  className="mt-4 rounded-2xl border border-emerald-200 bg-emerald-50/40 p-4"
                >
                  <div className="mb-3 flex items-center justify-between">
                    <h3 className="text-sm font-extrabold text-emerald-950">
                      {editingLazId
                        ? `Edit Lembaga Mitra: ${editingLazId}`
                        : "Tambah Lembaga Mitra Baru"}
                    </h3>
                    <button
                      type="button"
                      onClick={() => {
                        setLazFormOpen(false);
                        setEditingLazId(null);
                      }}
                      className="rounded-lg p-1 text-slate-500 hover:bg-slate-200"
                    >
                      <X className="h-4 w-4" />
                    </button>
                  </div>

                  <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        Kode Lembaga *
                      </label>
                      <input
                        type="text"
                        required
                        value={lazDraft.kode}
                        onChange={(e) =>
                          setLazDraft((d) => ({ ...d, kode: e.target.value.toUpperCase() }))
                        }
                        placeholder="cth: LAZ-01, LK-01, LM-01"
                        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-mono text-xs uppercase focus:border-emerald-600 focus:outline-none"
                      />
                    </div>

                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        Singkatan *
                      </label>
                      <input
                        type="text"
                        required
                        value={lazDraft.singkatan}
                        onChange={(e) =>
                          setLazDraft((d) => ({
                            ...d,
                            singkatan: e.target.value.toUpperCase(),
                          }))
                        }
                        placeholder="cth: HARFA, ADARA, SPM"
                        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-mono text-xs uppercase focus:border-emerald-600 focus:outline-none"
                      />
                    </div>

                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        Nama Lembaga Mitra *
                      </label>
                      <input
                        type="text"
                        required
                        value={lazDraft.nama}
                        onChange={(e) =>
                          setLazDraft((d) => ({ ...d, nama: e.target.value }))
                        }
                        placeholder="cth: Adara Relief International"
                        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-emerald-600 focus:outline-none"
                      />
                    </div>

                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        ID Sistem {editingLazId ? "(Terkunci)" : "(Opsional)"}
                      </label>
                      <input
                        type="text"
                        disabled={Boolean(editingLazId)}
                        value={lazDraft.laz_id}
                        onChange={(e) =>
                          setLazDraft((d) => ({
                            ...d,
                            laz_id: e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, ""),
                          }))
                        }
                        placeholder="Otomatis dari Singkatan"
                        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-mono text-xs uppercase disabled:bg-slate-100 disabled:text-slate-500"
                      />
                    </div>

                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        Platform / Website
                      </label>
                      <input
                        type="text"
                        value={lazDraft.platform_nama}
                        onChange={(e) =>
                          setLazDraft((d) => ({ ...d, platform_nama: e.target.value }))
                        }
                        placeholder="cth: adararelief.com"
                        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-emerald-600 focus:outline-none"
                      />
                    </div>

                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        URL Dashboard / Portal
                      </label>
                      <input
                        type="text"
                        value={lazDraft.url_dashboard}
                        onChange={(e) =>
                          setLazDraft((d) => ({ ...d, url_dashboard: e.target.value }))
                        }
                        placeholder="https://..."
                        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-mono text-xs focus:border-emerald-600 focus:outline-none"
                      />
                    </div>

                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        Contoh Kode Mitra
                      </label>
                      <input
                        type="text"
                        value={lazDraft.contoh_kode}
                        onChange={(e) =>
                          setLazDraft((d) => ({ ...d, contoh_kode: e.target.value }))
                        }
                        placeholder="cth: BNTN48 / LK-01"
                        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-mono text-xs focus:border-emerald-600 focus:outline-none"
                      />
                    </div>

                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        Urutan Tampil
                      </label>
                      <input
                        type="number"
                        min={1}
                        value={lazDraft.urutan ?? 1}
                        onChange={(e) =>
                          setLazDraft((d) => ({
                            ...d,
                            urutan: Number(e.target.value || 1),
                          }))
                        }
                        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-mono text-xs focus:border-emerald-600 focus:outline-none"
                      />
                    </div>
                  </div>

                  <div className="mt-3 grid gap-3 sm:grid-cols-2">
                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        Warna Badge
                      </label>
                      <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                        {LAZ_COLOR_PRESETS.map((preset) => (
                          <button
                            key={preset.hex}
                            type="button"
                            onClick={() =>
                              setLazDraft((d) => ({
                                ...d,
                                warna_hex: preset.hex,
                                badge_bg: preset.bg,
                                badge_text: preset.text,
                              }))
                            }
                            className={`flex items-center gap-1 rounded-lg border px-2 py-1 text-[11px] font-bold ${
                              lazDraft.warna_hex === preset.hex
                                ? "border-slate-900 ring-2 ring-slate-900/20"
                                : "border-slate-200 bg-white"
                            }`}
                          >
                            <span
                              className="inline-block h-3 w-3 rounded-full"
                              style={{ backgroundColor: preset.hex }}
                            />
                            {preset.label}
                          </button>
                        ))}
                      </div>
                    </div>

                    <div>
                      <label className="block text-[11px] font-bold text-slate-700">
                        Catatan Teknis
                      </label>
                      <input
                        type="text"
                        value={lazDraft.catatan_teknis}
                        onChange={(e) =>
                          setLazDraft((d) => ({ ...d, catatan_teknis: e.target.value }))
                        }
                        placeholder="Catatan format kode atau referral..."
                        className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-emerald-600 focus:outline-none"
                      />
                    </div>
                  </div>

                  <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
                    <div className="flex flex-wrap items-center gap-4">
                      <label className="inline-flex items-center gap-2 text-xs font-bold text-slate-700">
                        <input
                          type="checkbox"
                          checked={lazDraft.aktif}
                          onChange={(e) =>
                            setLazDraft((d) => ({ ...d, aktif: e.target.checked }))
                          }
                          className="h-4 w-4 rounded border-slate-300 text-emerald-700"
                        />
                        Status Aktif
                      </label>
                      <label className="inline-flex items-center gap-2 text-xs font-bold text-emerald-800">
                        <input
                          type="checkbox"
                          checked={lazDraft.hitung_target_user ?? true}
                          onChange={(e) =>
                            setLazDraft((d) => ({
                              ...d,
                              hitung_target_user: e.target.checked,
                            }))
                          }
                          className="h-4 w-4 rounded border-slate-300 text-emerald-700"
                        />
                        Masuk Hitungan Target User
                      </label>
                      <label className="inline-flex items-center gap-2 text-xs font-bold text-blue-800">
                        <input
                          type="checkbox"
                          checked={lazDraft.hitung_hak_salur ?? true}
                          onChange={(e) =>
                            setLazDraft((d) => ({
                              ...d,
                              hitung_hak_salur: e.target.checked,
                            }))
                          }
                          className="h-4 w-4 rounded border-slate-300 text-blue-700"
                        />
                        Masuk Hitungan Hak Salur
                      </label>
                    </div>

                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => {
                          setLazFormOpen(false);
                          setEditingLazId(null);
                        }}
                        className="rounded-xl border border-slate-300 bg-white px-4 py-2 text-xs font-bold text-slate-700 hover:bg-slate-50"
                      >
                        Batal
                      </button>
                      <button
                        type="submit"
                        disabled={lazSaving}
                        className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-extrabold text-white shadow hover:bg-emerald-800 disabled:opacity-50"
                      >
                        <Save className="h-3.5 w-3.5" />
                        {lazSaving
                          ? "Menyimpan..."
                          : editingLazId
                          ? "Simpan Perubahan"
                          : "Tambah Lembaga"}
                      </button>
                    </div>
                  </div>
                </form>
              )}

              {/* Pengaturan Target Akumulasi User (Custom) */}
              <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-200 bg-amber-50/70 px-4 py-3">
                <div>
                  <div className="text-xs font-extrabold text-amber-950">
                    Pengaturan Custom Perhitungan Target &amp; Hak Salur
                  </div>
                  <p className="text-[11px] text-amber-900">
                    Atur nominal Target User di bawah, dan klik tombol <strong>Target User</strong> / <strong>Hak Salur</strong> pada tabel untuk memilih lembaga mana saja yang masuk hitungan.
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  <label className="text-xs font-bold text-amber-950">
                    Target User (Rp):
                  </label>
                  <input
                    type="number"
                    min={0}
                    step={500000}
                    value={targetUserDraft}
                    onChange={(e) => setTargetUserDraft(Number(e.target.value || 0))}
                    className="w-36 rounded-lg border border-amber-300 bg-white px-2.5 py-1.5 font-mono text-xs font-bold text-slate-900 focus:border-emerald-600 focus:outline-none"
                  />
                  <button
                    type="button"
                    onClick={handleSaveTargetUser}
                    className="inline-flex items-center gap-1 rounded-lg bg-amber-600 px-3 py-1.5 text-xs font-extrabold text-white hover:bg-amber-700"
                  >
                    <Save className="h-3.5 w-3.5" />
                    Simpan Target
                  </button>
                </div>
              </div>

              {/* Daftar Lembaga Mitra */}
              <div className="mt-4 overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="bg-slate-50 text-slate-500">
                    <tr>
                      <th className="px-3 py-2.5">#</th>
                      <th className="px-3 py-2.5">Kode</th>
                      <th className="px-3 py-2.5">Singkatan &amp; Nama</th>
                      <th className="px-3 py-2.5">Platform / Contoh Kode</th>
                      <th className="px-3 py-2.5 text-right">Anggota</th>
                      <th className="px-3 py-2.5 text-center">Masuk Target User</th>
                      <th className="px-3 py-2.5 text-center">Masuk Hak Salur</th>
                      <th className="px-3 py-2.5 text-center">Status</th>
                      <th className="px-3 py-2.5 text-right">Aksi</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y">
                    {db.laz
                      .slice()
                      .sort((a, b) => (a.urutan ?? 99) - (b.urutan ?? 99))
                      .map((l, idx) => {
                        const anggotaCount = db.relawan.filter(
                          (r) => r.laz_id === l.laz_id
                        ).length;
                        const incTarget = l.hitung_target_user ?? true;
                        const incHakSalur = l.hitung_hak_salur ?? true;
                        return (
                          <tr key={l.laz_id} className="hover:bg-slate-50/70">
                            <td className="px-3 py-2.5 font-mono text-slate-400">
                              {l.urutan ?? idx + 1}
                            </td>
                            <td className="px-3 py-2.5">
                              <span
                                className="inline-flex rounded-lg px-2.5 py-1 font-mono text-[11px] font-extrabold text-white"
                                style={{ backgroundColor: l.warna_hex }}
                              >
                                {l.kode || "-"}
                              </span>
                            </td>
                            <td className="px-3 py-2.5">
                              <div className="flex items-center gap-1.5">
                                <span className="font-extrabold text-slate-900">
                                  {l.singkatan}
                                </span>
                                <span className="text-[11px] text-slate-400">
                                  ({l.laz_id})
                                </span>
                              </div>
                              <div className="text-[11px] text-slate-600">{l.nama}</div>
                            </td>
                            <td className="px-3 py-2.5">
                              <div className="text-slate-700">
                                {l.platform_nama || "-"}
                              </div>
                              <div className="font-mono text-[11px] text-slate-400">
                                cth: {l.contoh_kode || "-"}
                              </div>
                            </td>
                            <td className="px-3 py-2.5 text-right font-bold text-slate-700">
                              {anggotaCount}
                            </td>
                            <td className="px-3 py-2.5 text-center">
                              <button
                                type="button"
                                onClick={() =>
                                  handleToggleLazCalc(l, "hitung_target_user")
                                }
                                title="Klik untuk ubah apakah masuk hitungan Target User"
                                className={`rounded-full px-2.5 py-0.5 text-[10px] font-extrabold transition ${
                                  incTarget
                                    ? "bg-emerald-100 text-emerald-800 ring-1 ring-emerald-300"
                                    : "bg-slate-100 text-slate-500 ring-1 ring-slate-200"
                                }`}
                              >
                                {incTarget ? "✓ YA" : "✕ TIDAK"}
                              </button>
                            </td>
                            <td className="px-3 py-2.5 text-center">
                              <button
                                type="button"
                                onClick={() =>
                                  handleToggleLazCalc(l, "hitung_hak_salur")
                                }
                                title="Klik untuk ubah apakah masuk hitungan Target Hak Salur"
                                className={`rounded-full px-2.5 py-0.5 text-[10px] font-extrabold transition ${
                                  incHakSalur
                                    ? "bg-blue-100 text-blue-800 ring-1 ring-blue-300"
                                    : "bg-slate-100 text-slate-500 ring-1 ring-slate-200"
                                }`}
                              >
                                {incHakSalur ? "✓ YA" : "✕ TIDAK"}
                              </button>
                            </td>
                            <td className="px-3 py-2.5 text-center">
                              <button
                                type="button"
                                onClick={() => handleToggleLazAktif(l)}
                                className={`rounded-full px-2.5 py-0.5 text-[10px] font-extrabold transition ${
                                  l.aktif
                                    ? "bg-emerald-100 text-emerald-800 ring-1 ring-emerald-300"
                                    : "bg-slate-200 text-slate-600"
                                }`}
                              >
                                {l.aktif ? "AKTIF" : "NONAKTIF"}
                              </button>
                            </td>
                            <td className="px-3 py-2.5 text-right">
                              <div className="inline-flex items-center gap-1.5">
                                <button
                                  type="button"
                                  onClick={() => openEditLaz(l)}
                                  className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-[11px] font-bold text-slate-700 hover:bg-slate-100"
                                >
                                  <Pencil className="h-3 w-3" />
                                  Edit
                                </button>
                                <button
                                  type="button"
                                  onClick={() => handleDeleteLaz(l)}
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
                  </tbody>
                </table>
              </div>
            </section>

            {/* Switcher Periode Multi-Tahun */}
            <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
              <h2 className="text-base font-extrabold text-slate-900">
                Periode Aktif (Mendukung Non-Ramadhan / Sepanjang Tahun)
              </h2>
              <p className="mt-1 text-xs text-slate-500">
                Ubah periode aktif atau matikan program musiman (Zakat Fitrah &
                Fidyah) saat Ramadhan selesai — perubahan langsung tampil serentak
                di seluruh 141 halaman relawan tanpa perlu edit satu per satu.
              </p>
              <div className="mt-3 flex flex-wrap gap-2">
                {db.periode.map((p) => (
                  <button
                    key={p.periode_id}
                    type="button"
                    onClick={() => handleSwitchPeriode(p.periode_id)}
                    className={`rounded-xl border px-4 py-2.5 text-left text-xs transition ${
                      db.active_periode_id === p.periode_id
                        ? "border-emerald-700 bg-emerald-700 text-white shadow"
                        : "border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100"
                    }`}
                  >
                    <div className="font-extrabold">{p.nama}</div>
                    <div className="mt-0.5 text-[11px] opacity-80">
                      {p.tgl_mulai} s/d {p.tgl_selesai}
                    </div>
                  </button>
                ))}
              </div>
            </section>

            {/* Toggle Program + Matrix Template URL 4 LAZ */}
            <section className="space-y-4">
              {db.program
                .slice()
                .sort((a, b) => a.urutan - b.urutan)
                .map((prog) => (
                  <div
                    key={prog.program_id}
                    className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-3 border-b pb-3">
                      <div>
                        <div className="flex items-center gap-2">
                          <h3 className="text-sm font-extrabold text-slate-900">
                            {prog.urutan}. {prog.nama}
                          </h3>
                          <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-bold text-slate-600">
                            Mitra {Math.round(prog.pct_mitra * 100)}% / Wilayah{" "}
                            {Math.round(prog.pct_wilayah * 100)}%
                          </span>
                          {prog.hanya_ramadhan && (
                            <span className="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-800">
                              Ramadhan Only
                            </span>
                          )}
                        </div>
                        <p className="mt-0.5 text-xs text-slate-500">
                          {prog.deskripsi}
                        </p>
                      </div>

                      <button
                        type="button"
                        onClick={() =>
                          handleToggleProgram(prog.program_id, !prog.aktif)
                        }
                        className={`rounded-full px-4 py-1.5 text-xs font-extrabold transition ${
                          prog.aktif
                            ? "bg-emerald-100 text-emerald-800 ring-1 ring-emerald-300"
                            : "bg-slate-200 text-slate-600"
                        }`}
                      >
                        {prog.aktif ? "● AKTIF (Tampil di HP)" : "○ NONAKTIF"}
                      </button>
                    </div>

                    {/* 4 LAZ URL Template */}
                    <div className="mt-3 grid gap-2.5 md:grid-cols-2">
                      {db.laz.map((l) => {
                        const key = `${prog.program_id}_${l.laz_id}`;
                        return (
                          <div
                            key={key}
                            className="flex items-center gap-2 rounded-xl border border-slate-200 bg-slate-50 p-2"
                          >
                            <span
                              className="w-20 shrink-0 rounded-lg px-2 py-1 text-center text-[11px] font-extrabold text-white"
                              style={{ backgroundColor: l.warna_hex }}
                            >
                              {l.singkatan}
                            </span>
                            <input
                              type="text"
                              value={linkDrafts[key] || ""}
                              onChange={(e) =>
                                setLinkDrafts((prev) => ({
                                  ...prev,
                                  [key]: e.target.value,
                                }))
                              }
                              className="min-w-0 flex-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 font-mono text-[11px] text-slate-700 focus:border-emerald-600 focus:outline-none"
                              placeholder="https://...?ref={kode_mitra}"
                            />
                            <button
                              type="button"
                              onClick={() =>
                                handleSaveLinkTemplate(prog.program_id, l.laz_id)
                              }
                              title="Simpan Template URL"
                              className="rounded-lg bg-emerald-700 p-2 text-white hover:bg-emerald-800"
                            >
                              <Save className="h-3.5 w-3.5" />
                            </button>
                          </div>
                        );
                      })}
                    </div>
                    <div className="mt-2 flex items-center gap-1.5 text-[11px] text-slate-400">
                      <Link2 className="h-3.5 w-3.5" />
                      Gunakan placeholder <code className="font-mono text-emerald-700">{"{kode_mitra}"}</code> — otomatis diganti kode affiliate masing-masing anggota saat link diklik.
                    </div>
                  </div>
                ))}
            </section>
          </div>
        )}

        {/* ==================== TAB 5: VERIFIKASI NO NAME & MANUAL ==================== */}
        {tab === "verifikasi" && (
          <section className="rounded-2xl border border-slate-200 bg-white shadow-sm">
            <div className="border-b px-5 py-4">
              <h2 className="text-base font-extrabold text-slate-900">
                Antrean Verifikasi & Transaksi &ldquo;No Name&rdquo; ({pendingTrx.length})
              </h2>
              <p className="text-xs text-slate-500">
                Mencakup transaksi impor tanpa kode mitra/unik serta kiriman
                form Konfirmasi Donasi Manual dari halaman Bio Link donatur.
              </p>
            </div>

            {pendingTrx.length === 0 ? (
              <div className="p-10 text-center text-sm text-slate-500">
                <CheckCircle2 className="mx-auto h-10 w-10 text-emerald-500" />
                <div className="mt-2 font-bold text-slate-700">
                  Semua transaksi sudah terverifikasi!
                </div>
              </div>
            ) : (
              <div className="divide-y">
                {pendingTrx.map((t) => (
                  <div
                    key={t.trx_hash}
                    className="flex flex-wrap items-center justify-between gap-4 p-4 hover:bg-slate-50/70"
                  >
                    <div className="min-w-[240px] flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-800">
                          {t.sumber_data}
                        </span>
                        <span className="font-bold text-slate-900">
                          {t.nama_donatur}
                        </span>
                        <span className="text-xs text-slate-400">
                          • {t.tanggal} • {t.laz_id}
                        </span>
                        {t.lk && (
                          <span className="rounded-full bg-pink-100 px-2 py-0.5 text-[10px] font-bold text-pink-800">
                            LK: {t.lk}
                          </span>
                        )}
                      </div>
                      <div className="mt-1 text-xs text-slate-600">
                        {progMap.get(t.program_id)?.nama || t.jenis_raw} —{" "}
                        <strong className="text-emerald-700">
                          {formatRupiah(t.nominal)}
                        </strong>
                      </div>
                      {t.catatan && (
                        <div className="mt-0.5 text-[11px] text-slate-400">
                          Catatan: {t.catatan}
                        </div>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                      <select
                        value={assignMap[t.trx_hash] ?? t.kode_wilayah ?? ""}
                        onChange={(e) =>
                          setAssignMap((prev) => ({
                            ...prev,
                            [t.trx_hash]: e.target.value,
                          }))
                        }
                        className="rounded-xl border border-slate-300 px-3 py-2 text-xs"
                      >
                        <option value="">-- Pilih Anggota Wilayah --</option>
                        {db.relawan.map((r) => (
                          <option key={r.kode_wilayah} value={r.kode_wilayah}>
                            {r.nama} ({r.laz_id || "?"} • {r.kode_mitra || r.kode_wilayah})
                          </option>
                        ))}
                      </select>
                      <button
                        type="button"
                        onClick={() =>
                          handleVerifyNoName(t.trx_hash, t.kode_wilayah)
                        }
                        className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-extrabold text-white hover:bg-emerald-800"
                      >
                        <Check className="h-3.5 w-3.5" />
                        Verifikasi
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}
      </main>
    </div>
  );
}
