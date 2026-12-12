"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import {
  Award,
  ChevronDown,
  ChevronUp,
  Flag,
  Flame,
  Radio,
  Search,
  Send,
  Sparkles,
  Trophy,
  Users,
  UsersRound,
  Webhook,
  Zap,
} from "lucide-react";
import { formatRupiah } from "@/lib/format";
import type {
  LiveSnapshot,
  LiveUserRow,
  RealtimeHighlight,
} from "@/lib/realtime";

interface LiveRaceClientProps {
  initialSnapshot: LiveSnapshot;
}

type LiveTab = "race" | "users" | "groups";
type MetricMode = "total" | "hak_salur";
type UserSortMode = "total" | "hak_salur" | "lk";

/**
 * SVG Kuda berlari membawa bendera kode Duta Zakat.
 */
function HorseRiderSvg({
  code,
  color,
  isSurging,
}: {
  code: string;
  color: string;
  isSurging: boolean;
}) {
  const shortCode = code.length > 10 ? code.slice(0, 10) : code;
  return (
    <div
      className={`relative flex items-end select-none ${
        isSurging ? "animate-bounce" : ""
      }`}
    >
      {/* Bendera Kode di atas kuda */}
      <div className="relative -mr-3 mb-4 flex items-center">
        <div
          className="flex items-center gap-1 rounded-md px-2 py-0.5 font-mono text-[10px] font-extrabold text-white shadow-md ring-1 ring-white/40"
          style={{ backgroundColor: color }}
        >
          <Flag className="h-2.5 w-2.5 shrink-0" />
          <span>{shortCode}</span>
        </div>
        <div className="h-6 w-0.5 bg-slate-700" />
      </div>

      {/* Siluet Kuda Berlari (menghadap kanan -> bergerak kiri ke kanan) */}
      <svg
        viewBox="0 0 64 44"
        className="h-9 w-12 drop-shadow-sm"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        aria-hidden="true"
      >
        {/* Debu / efek kecepatan saat melesat */}
        {isSurging && (
          <g opacity="0.75">
            <line x1="1" y1="22" x2="10" y2="22" stroke="#f59e0b" strokeWidth="2" strokeLinecap="round" />
            <line x1="3" y1="28" x2="12" y2="28" stroke="#fbbf24" strokeWidth="2" strokeLinecap="round" />
          </g>
        )}
        {/* Ekor */}
        <path
          d="M15 20 C10 18, 7 22, 6 26 C9 25, 12 24, 15 23 Z"
          fill="#334155"
        />
        {/* Badan & Leher Kuda */}
        <path
          d="M15 20 C20 16, 31 16, 39 17 L46 9 C48 7, 51 7, 53 9 L58 13 C59 14, 58 16, 56 16 L51 16 L46 23 C45 26, 40 28, 35 28 L22 28 C17 28, 14 25, 15 20 Z"
          fill={color}
        />
        {/* Surai */}
        <path
          d="M39 16 L45 8 L48 9 L42 17 Z"
          fill="#0f172a"
          opacity="0.65"
        />
        {/* Pelana */}
        <ellipse cx="30" cy="19" rx="6" ry="3" fill="#fbbf24" />
        {/* Kaki Belakang */}
        <path
          d="M20 27 L13 38 L16 39 L23 28 Z"
          fill="#1e293b"
        />
        <path
          d="M24 27 L22 39 L25 39 L27 28 Z"
          fill="#334155"
        />
        {/* Kaki Depan (melangkah ke kanan) */}
        <path
          d="M38 26 L47 36 L44 38 L35 28 Z"
          fill="#1e293b"
        />
        <path
          d="M41 25 L53 32 L51 35 L39 27 Z"
          fill="#334155"
        />
        {/* Mata */}
        <circle cx="52.5" cy="11.5" r="1.2" fill="#ffffff" />
      </svg>
    </div>
  );
}

export function LiveRaceClient({ initialSnapshot }: LiveRaceClientProps) {
  const [snapshot, setSnapshot] = useState<LiveSnapshot>(initialSnapshot);
  const [tab, setTab] = useState<LiveTab>("race");
  const [connected, setConnected] = useState(false);

  // Race Tab controls
  const [raceMetric, setRaceMetric] = useState<MetricMode>("total");
  const [raceLimit, setRaceLimit] = useState<number>(15);
  const [raceGroupFilter, setRaceGroupFilter] = useState<string>("ALL");

  // User Tab controls
  const [userMetric, setUserMetric] = useState<UserSortMode>("total");
  const [userSearch, setUserSearch] = useState("");
  const [userLazFilter, setUserLazFilter] = useState("ALL");
  const [userLkFilter, setUserLkFilter] = useState("ALL");
  const [userGroupFilter, setUserGroupFilter] = useState("ALL");

  // Group Tab controls
  const [groupMetric, setGroupMetric] = useState<MetricMode>("total");
  const [expandedGroup, setExpandedGroup] = useState<string | null>(null);

  // Live highlight & webhook simulator
  const [lastHighlight, setLastHighlight] = useState<RealtimeHighlight | null>(
    null
  );
  const [surgingKode, setSurgingKode] = useState<string | null>(null);
  const [simOpen, setSimOpen] = useState(false);
  const [simKode, setSimKode] = useState(
    initialSnapshot.users[0]?.kode_wilayah || "BNTN48"
  );
  const [simNominal, setSimNominal] = useState("1000000");
  const [simLk, setSimLk] = useState("");
  const [simSending, setSimSending] = useState(false);
  const [simMsg, setSimMsg] = useState<string | null>(null);
  const [origin, setOrigin] = useState("http://localhost:3001");

  const surgeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (typeof window !== "undefined") {
      setOrigin(window.location.origin);
    }
  }, []);

  // Koneksi Realtime SSE (/api/live/stream)
  useEffect(() => {
    let es: EventSource | null = null;
    let retryTimer: ReturnType<typeof setTimeout> | null = null;

    const connect = () => {
      es = new EventSource("/api/live/stream");

      es.addEventListener("open", () => {
        setConnected(true);
      });

      es.addEventListener("snapshot", (ev) => {
        try {
          const parsed = JSON.parse((ev as MessageEvent).data);
          if (parsed.snapshot) setSnapshot(parsed.snapshot);
          setConnected(true);
        } catch {
          // ignore
        }
      });

      es.addEventListener("update", (ev) => {
        try {
          const parsed = JSON.parse((ev as MessageEvent).data);
          if (parsed.snapshot) setSnapshot(parsed.snapshot);
          if (parsed.event?.highlight) {
            const hl: RealtimeHighlight = parsed.event.highlight;
            setLastHighlight(hl);
            if (hl.kode_wilayah) {
              setSurgingKode(hl.kode_wilayah);
              if (surgeTimerRef.current) clearTimeout(surgeTimerRef.current);
              surgeTimerRef.current = setTimeout(() => {
                setSurgingKode(null);
              }, 4500);
            }
          }
          setConnected(true);
        } catch {
          // ignore
        }
      });

      es.onerror = () => {
        setConnected(false);
        es?.close();
        retryTimer = setTimeout(connect, 3000);
      };
    };

    connect();
    return () => {
      es?.close();
      if (retryTimer) clearTimeout(retryTimer);
      if (surgeTimerRef.current) clearTimeout(surgeTimerRef.current);
    };
  }, []);

  const targetNominal = snapshot.target_user_nominal || 10000000;

  const groupNames = useMemo(
    () =>
      snapshot.groups
        .map((g) => g.group_name)
        .sort((a, b) => a.localeCompare(b)),
    [snapshot.groups]
  );

  // ==================== COMPUTED LISTS ====================
  const raceUsers = useMemo(() => {
    const filtered =
      raceGroupFilter === "ALL"
        ? snapshot.users
        : snapshot.users.filter((u) => u.group_name === raceGroupFilter);

    const sorted = [...filtered].sort((a, b) => {
      const av =
        raceMetric === "total" ? a.total_target_user : a.total_hak_salur;
      const bv =
        raceMetric === "total" ? b.total_target_user : b.total_hak_salur;
      return bv - av || a.nama.localeCompare(b.nama);
    });

    if (raceLimit === 0) return sorted;
    return sorted.slice(0, raceLimit);
  }, [snapshot.users, raceGroupFilter, raceMetric, raceLimit]);

  const raceMaxScale = useMemo(() => {
    const maxVal = raceUsers.reduce((m, u) => {
      const v =
        raceMetric === "total" ? u.total_target_user : u.total_hak_salur;
      return Math.max(m, v);
    }, 0);
    return Math.max(targetNominal, maxVal);
  }, [raceUsers, raceMetric, targetNominal]);

  const filteredUsers = useMemo(() => {
    const q = userSearch.trim().toLowerCase();
    return snapshot.users
      .filter((u) => {
        if (userLazFilter !== "ALL" && u.laz_id !== userLazFilter) return false;
        if (userLkFilter === "ANY_LK" && u.total_lk <= 0) return false;
        if (
          userLkFilter !== "ALL" &&
          userLkFilter !== "ANY_LK" &&
          (u.per_mitra[userLkFilter] || 0) <= 0
        ) {
          return false;
        }
        if (userGroupFilter !== "ALL" && u.group_name !== userGroupFilter)
          return false;
        if (!q) return true;
        return (
          u.nama.toLowerCase().includes(q) ||
          u.kode_wilayah.toLowerCase().includes(q) ||
          u.kode_mitra.toLowerCase().includes(q) ||
          u.group_name.toLowerCase().includes(q) ||
          u.laz_singkatan.toLowerCase().includes(q)
        );
      })
      .sort((a, b) => {
        const av =
          userMetric === "total"
            ? a.total_target_user
            : userMetric === "hak_salur"
            ? a.total_hak_salur
            : userLkFilter !== "ALL" && userLkFilter !== "ANY_LK"
            ? a.per_mitra[userLkFilter] || 0
            : a.total_lk;
        const bv =
          userMetric === "total"
            ? b.total_target_user
            : userMetric === "hak_salur"
            ? b.total_hak_salur
            : userLkFilter !== "ALL" && userLkFilter !== "ANY_LK"
            ? b.per_mitra[userLkFilter] || 0
            : b.total_lk;
        return bv - av || b.total_target_user - a.total_target_user || a.nama.localeCompare(b.nama);
      });
  }, [
    snapshot.users,
    userSearch,
    userLazFilter,
    userLkFilter,
    userGroupFilter,
    userMetric,
  ]);

  const sortedGroups = useMemo(() => {
    return [...snapshot.groups].sort((a, b) => {
      const ap =
        groupMetric === "total" ? a.pct_proporsional : a.pct_hak_salur;
      const bp =
        groupMetric === "total" ? b.pct_proporsional : b.pct_hak_salur;
      const av =
        groupMetric === "total" ? a.total_target_user : a.total_hak_salur;
      const bv =
        groupMetric === "total" ? b.total_target_user : b.total_hak_salur;
      return bp - ap || bv - av || a.group_name.localeCompare(b.group_name);
    });
  }, [snapshot.groups, groupMetric]);

  // ==================== WEBHOOK SIMULATOR HANDLER ====================
  const handleSendTestWebhook = async (e: React.FormEvent) => {
    e.preventDefault();
    setSimSending(true);
    setSimMsg(null);
    try {
      const res = await fetch("/api/webhook/donasi", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          kode_wilayah: simKode,
          nominal: Number(simNominal || 0),
          lk: simLk,
          nama_donatur: "Hamba Allah (Live Webhook)",
          program_id: simLk ? "dunia_islam" : "maal",
          catatan: simLk
            ? `Live Webhook LK ${simLk}`
            : "Live Webhook Terverifikasi",
          status: "VERIFIED",
        }),
      });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error || "Gagal kirim webhook");
      setSimMsg(
        `Terkirim! +${formatRupiah(Number(simNominal))} untuk ${
          json.matched_relawan?.nama || simKode
        } (${json.transaksi?.laz_id}).`
      );
    } catch (err) {
      setSimMsg(err instanceof Error ? err.message : "Error webhook");
    } finally {
      setSimSending(false);
    }
  };

  return (
    <div className="min-h-screen bg-[#f2f6f3] pb-16">
      {/* Header Arena Live */}
      <header className="bg-gradient-to-r from-emerald-950 via-emerald-900 to-teal-900 text-white shadow-lg">
        <div className="mx-auto max-w-7xl px-4 py-4 sm:px-6">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-3">
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <h1 className="text-lg font-extrabold tracking-tight sm:text-xl">
                    Arena Live Fastabiqul Khairat
                  </h1>
                  <span
                    className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-extrabold ${
                      connected
                        ? "bg-emerald-400/20 text-emerald-200 ring-1 ring-emerald-400/50"
                        : "bg-amber-400/20 text-amber-200 ring-1 ring-amber-400/50"
                    }`}
                  >
                    <span
                      className={`h-2 w-2 rounded-full ${
                        connected ? "animate-ping bg-emerald-400" : "bg-amber-400"
                      }`}
                    />
                    {connected ? "LIVE REALTIME" : "MENGHUBUNGKAN..."}
                  </span>
                </div>
                <p className="text-xs text-emerald-200">
                  {snapshot.active_periode_nama} • Data Terverifikasi Realtime via
                  Webhook &amp; SSE • Target User:{" "}
                  <strong className="text-amber-300">
                    {formatRupiah(targetNominal)}
                  </strong>
                </p>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={() => setSimOpen((v) => !v)}
                className="inline-flex items-center gap-1.5 rounded-xl bg-amber-400 px-3.5 py-2 text-xs font-extrabold text-emerald-950 shadow hover:bg-amber-300"
              >
                <Webhook className="h-4 w-4" />
                {simOpen ? "Tutup Panel Webhook" : "Test / Info Webhook"}
              </button>
            </div>
          </div>

          {/* KPI Strip */}
          <div className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-xl bg-white/10 px-4 py-3 ring-1 ring-white/15">
              <div className="text-[11px] font-semibold text-emerald-200">
                Total Akumulasi (Target User)
              </div>
              <div className="mt-0.5 text-xl font-extrabold text-white">
                {formatRupiah(snapshot.summary.total_target_user)}
              </div>
              <div className="text-[11px] text-emerald-200/80">
                {snapshot.summary.total_trx_verified} transaksi terverifikasi
              </div>
            </div>

            <div className="rounded-xl bg-white/10 px-4 py-3 ring-1 ring-white/15">
              <div className="text-[11px] font-semibold text-emerald-200">
                Total Basis Hak Salur (LAZ)
              </div>
              <div className="mt-0.5 text-xl font-extrabold text-amber-300">
                {formatRupiah(snapshot.summary.total_hak_salur_basis)}
              </div>
              <div className="text-[11px] text-emerald-200/80">
                Hak Wilayah: {formatRupiah(snapshot.summary.total_hak_wilayah)}
              </div>
            </div>

            <div className="rounded-xl bg-white/10 px-4 py-3 ring-1 ring-white/15">
              <div className="text-[11px] font-semibold text-emerald-200">
                Duta Zakat Capai Target
              </div>
              <div className="mt-0.5 text-xl font-extrabold text-white">
                {snapshot.summary.users_reached_target}{" "}
                <span className="text-sm font-semibold text-emerald-200">
                  / {snapshot.summary.total_users} user
                </span>
              </div>
              <div className="text-[11px] text-emerald-200/80">
                Akumulasi ≥ {formatRupiah(targetNominal)}
              </div>
            </div>

            <div className="rounded-xl bg-white/10 px-4 py-3 ring-1 ring-white/15">
              <div className="text-[11px] font-semibold text-emerald-200">
                Kompetisi Group Wilayah
              </div>
              <div className="mt-0.5 text-xl font-extrabold text-white">
                {snapshot.summary.total_groups} Group
              </div>
              <div className="text-[11px] text-emerald-200/80">
                Peringkat proporsional real / target
              </div>
            </div>
          </div>
        </div>

        {/* Navigation Tabs */}
        <nav className="mx-auto mt-3 flex max-w-7xl gap-1 overflow-x-auto border-t border-white/10 px-4 sm:px-6">
          {[
            {
              id: "race",
              label: "Live Pergerakan Kuda (Fastabiqul Khairat)",
              icon: Flame,
            },
            {
              id: "users",
              label: `List Penghimpunan User (${snapshot.summary.total_users})`,
              icon: Users,
            },
            {
              id: "groups",
              label: `List Penghimpunan Group (${snapshot.summary.total_groups})`,
              icon: UsersRound,
            },
          ].map((item) => {
            const Icon = item.icon;
            const active = tab === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setTab(item.id as LiveTab)}
                className={`inline-flex shrink-0 items-center gap-2 border-b-2 px-4 py-3 text-xs font-extrabold transition ${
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

      <main className="mx-auto max-w-7xl px-4 pt-5 sm:px-6">
        {/* Live Highlight Ticker saat ada donasi masuk */}
        {lastHighlight && (
          <div className="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-amber-300 bg-gradient-to-r from-amber-50 to-emerald-50 px-4 py-3 shadow-sm">
            <div className="flex items-center gap-2.5 text-xs font-bold text-slate-800">
              <span className="inline-flex h-7 w-7 items-center justify-center rounded-full bg-amber-400 text-emerald-950">
                <Zap className="h-4 w-4" />
              </span>
              <span>
                <strong className="text-emerald-900">
                  {lastHighlight.nama_relawan}
                </strong>{" "}
                ({lastHighlight.group_name}) baru melesat{" "}
                <strong className="text-emerald-700">
                  +{formatRupiah(lastHighlight.nominal)}
                </strong>{" "}
                dari <em>{lastHighlight.nama_donatur}</em> via{" "}
                <span className="rounded bg-slate-900 px-1.5 py-0.5 font-mono text-[10px] text-white">
                  {lastHighlight.laz_id}
                </span>
              </span>
            </div>
            <span className="text-[11px] font-semibold text-slate-500">
              Sumber: {lastHighlight.sumber}
            </span>
          </div>
        )}

        {/* Panel Simulasi & Dokumentasi Webhook */}
        {simOpen && (
          <section className="mb-5 rounded-2xl border border-emerald-200 bg-white p-5 shadow-sm">
            <div className="grid gap-5 lg:grid-cols-2">
              <div>
                <h2 className="flex items-center gap-2 text-sm font-extrabold text-emerald-950">
                  <Send className="h-4 w-4 text-emerald-700" />
                  Simulasi Kirim Webhook Donasi (Live Test)
                </h2>
                <p className="mt-1 text-xs text-slate-500">
                  Uji pergerakan kuda secara langsung: kirim transaksi terverifikasi
                  ke <code>POST /api/webhook/donasi</code> dan lihat kuda melesat
                  dari kiri ke kanan secara realtime.
                </p>
                <form
                  onSubmit={handleSendTestWebhook}
                  className="mt-3 grid gap-2.5 sm:grid-cols-2"
                >
                  <div>
                    <label className="block text-[11px] font-bold text-slate-600">
                      Pilih Duta Zakat
                    </label>
                    <select
                      value={simKode}
                      onChange={(e) => setSimKode(e.target.value)}
                      className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-2 text-xs"
                    >
                      {snapshot.users.map((u) => (
                        <option key={u.kode_wilayah} value={u.kode_wilayah}>
                          {u.kode_mitra} — {u.nama} ({u.group_name})
                        </option>
                      ))}
                    </select>
                  </div>
                  <div>
                    <label className="block text-[11px] font-bold text-slate-600">
                      Nominal (Rp)
                    </label>
                    <input
                      type="number"
                      min={10000}
                      step={100000}
                      value={simNominal}
                      onChange={(e) => setSimNominal(e.target.value)}
                      className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-2 font-mono text-xs"
                    />
                  </div>
                  <div>
                    <label className="block text-[11px] font-bold text-slate-600">
                      Jalur Mitra (LAZ User / LK)
                    </label>
                    <select
                      value={simLk}
                      onChange={(e) => setSimLk(e.target.value)}
                      className="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-2 text-xs"
                    >
                      <option value="">LAZ Utama User (Masuk Hak Salur)</option>
                      <option value="ADARA">LK: ADARA (Di luar Hak Salur)</option>
                      <option value="SPM">LK: SPM (Di luar Hak Salur)</option>
                      <option value="MANDIRI">LK: MANDIRI (Di luar Hak Salur)</option>
                    </select>
                  </div>
                  <div className="flex items-end">
                    <button
                      type="submit"
                      disabled={simSending}
                      className="w-full rounded-xl bg-emerald-700 px-4 py-2 text-xs font-extrabold text-white shadow hover:bg-emerald-800 disabled:opacity-50"
                    >
                      {simSending ? "Mengirim..." : "Kirim Webhook Live →"}
                    </button>
                  </div>
                </form>
                {simMsg && (
                  <div className="mt-2 rounded-lg bg-emerald-50 px-3 py-2 text-xs font-semibold text-emerald-800">
                    {simMsg}
                  </div>
                )}
              </div>

              <div className="rounded-xl bg-slate-900 p-4 text-slate-100">
                <div className="flex items-center justify-between text-xs font-bold text-amber-300">
                  <span>Endpoint Webhook Realtime</span>
                  <span className="font-mono text-[10px] text-emerald-300">
                    POST {origin}/api/webhook/donasi
                  </span>
                </div>
                <pre className="mt-2 overflow-x-auto text-[11px] leading-relaxed text-slate-200">
{`curl -X POST "${origin}/api/webhook/donasi" \\
  -H "Content-Type: application/json" \\
  -d '{
    "kode_wilayah": "BNTN48",
    "laz_id": "HARFA",
    "nama_donatur": "Hamba Allah",
    "nominal": 1500000,
    "program_id": "maal",
    "status": "VERIFIED"
  }'`}
                </pre>
              </div>
            </div>
          </section>
        )}

        {/* ==================== TAB 1: LIVE HORSE RACE ==================== */}
        {tab === "race" && (
          <div className="space-y-5">
            {/* Race Controls */}
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-xs font-extrabold text-slate-700">
                  Mode Balapan:
                </span>
                <button
                  type="button"
                  onClick={() => setRaceMetric("total")}
                  className={`rounded-xl px-3 py-1.5 text-xs font-bold transition ${
                    raceMetric === "total"
                      ? "bg-emerald-700 text-white shadow"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                  }`}
                >
                  Total Target User (LAZ + LK)
                </button>
                <button
                  type="button"
                  onClick={() => setRaceMetric("hak_salur")}
                  className={`rounded-xl px-3 py-1.5 text-xs font-bold transition ${
                    raceMetric === "hak_salur"
                      ? "bg-blue-700 text-white shadow"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                  }`}
                >
                  Hak Salur (LAZ Saja)
                </button>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <select
                  value={raceGroupFilter}
                  onChange={(e) => setRaceGroupFilter(e.target.value)}
                  className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-semibold text-slate-700"
                >
                  <option value="ALL">Semua Group (25)</option>
                  {groupNames.map((g) => (
                    <option key={g} value={g}>
                      {g}
                    </option>
                  ))}
                </select>

                <select
                  value={raceLimit}
                  onChange={(e) => setRaceLimit(Number(e.target.value))}
                  className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-semibold text-slate-700"
                >
                  <option value={15}>Top 15 Terdepan</option>
                  <option value={30}>Top 30 Terdepan</option>
                  <option value={50}>Top 50 Terdepan</option>
                  <option value={0}>Semua ({snapshot.users.length})</option>
                </select>
              </div>
            </div>

            {/* Arena Lintasan Kuda */}
            <section className="overflow-hidden rounded-2xl border border-emerald-200 bg-white shadow-sm">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-gradient-to-r from-emerald-50 via-white to-amber-50 px-5 py-3.5">
                <div className="flex items-center gap-2">
                  <Trophy className="h-5 w-5 text-amber-500" />
                  <div>
                    <h2 className="text-sm font-extrabold text-slate-900">
                      Lintasan Pacu Penghimpunan Duta Zakat (Kiri → Kanan)
                    </h2>
                    <p className="text-[11px] text-slate-500">
                      Setiap donasi terverifikasi masuk via Webhook/Admin langsung
                      menggeser kuda ke kanan menuju garis finis{" "}
                      <strong>{formatRupiah(targetNominal)}</strong>.
                    </p>
                  </div>
                </div>
                <div className="flex items-center gap-2 text-[11px] font-bold text-slate-500">
                  <Radio className="h-3.5 w-3.5 text-emerald-600" />
                  Update: {new Date(snapshot.updated_at).toLocaleTimeString("id-ID")}
                </div>
              </div>

              {/* Milestone Ruler */}
              <div className="grid grid-cols-[170px_1fr_115px] items-center border-b bg-slate-50 px-4 py-2 text-[10px] font-extrabold uppercase tracking-wider text-slate-400">
                <div>Peringkat &amp; Duta</div>
                <div className="relative h-4">
                  <span className="absolute left-0">Start (0%)</span>
                  <span className="absolute left-1/4 -translate-x-1/2">25%</span>
                  <span className="absolute left-1/2 -translate-x-1/2">50%</span>
                  <span className="absolute left-3/4 -translate-x-1/2">75%</span>
                  <span className="absolute right-0 text-amber-600">
                    🏁 Finis ({formatRupiah(raceMaxScale)})
                  </span>
                </div>
                <div className="text-right">Perolehan</div>
              </div>

              {/* Lanes */}
              <div className="divide-y divide-emerald-100/80">
                {raceUsers.map((u, idx) => {
                  const val =
                    raceMetric === "total"
                      ? u.total_target_user
                      : u.total_hak_salur;
                  const pctVisual = Math.min(
                    100,
                    raceMaxScale > 0 ? (val / raceMaxScale) * 100 : 0
                  );
                  const pctTarget =
                    targetNominal > 0 ? (val / targetNominal) * 100 : 0;
                  const isSurging = surgingKode === u.kode_wilayah;
                  const reached = val >= targetNominal;

                  return (
                    <div
                      key={u.kode_wilayah}
                      className={`grid grid-cols-[170px_1fr_115px] items-center gap-3 px-4 py-2.5 transition-colors ${
                        isSurging
                          ? "bg-amber-50/90 ring-2 ring-inset ring-amber-400"
                          : idx % 2 === 0
                          ? "bg-emerald-50/20"
                          : "bg-white"
                      }`}
                    >
                      {/* Info Duta */}
                      <div className="flex min-w-0 items-center gap-2">
                        <span
                          className={`flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11px] font-extrabold ${
                            idx === 0
                              ? "bg-amber-400 text-amber-950 shadow"
                              : idx === 1
                              ? "bg-slate-300 text-slate-900"
                              : idx === 2
                              ? "bg-orange-300 text-orange-950"
                              : "bg-slate-100 text-slate-500"
                          }`}
                        >
                          {idx + 1}
                        </span>
                        <div className="min-w-0">
                          <div className="truncate text-xs font-extrabold text-slate-900">
                            {u.nama}
                          </div>
                          <div className="flex items-center gap-1 text-[10px] text-slate-500">
                            <span
                              className="inline-block h-2 w-2 rounded-full"
                              style={{ backgroundColor: u.laz_warna }}
                            />
                            <span className="truncate">
                              {u.laz_singkatan} • {u.group_name}
                            </span>
                          </div>
                        </div>
                      </div>

                      {/* Lintasan Balap (Track) */}
                      <div className="relative h-12 overflow-hidden rounded-xl border border-emerald-200/70 bg-gradient-to-r from-emerald-50/70 via-lime-50/40 to-amber-50/70">
                        {/* Garis grid 25%, 50%, 75% */}
                        <div className="pointer-events-none absolute inset-y-0 left-1/4 border-l border-dashed border-emerald-200" />
                        <div className="pointer-events-none absolute inset-y-0 left-1/2 border-l border-dashed border-emerald-200" />
                        <div className="pointer-events-none absolute inset-y-0 left-3/4 border-l border-dashed border-emerald-200" />
                        {/* Garis finis checkered di kanan */}
                        <div
                          className="pointer-events-none absolute inset-y-0 right-0 w-2.5 opacity-60"
                          style={{
                            backgroundImage:
                              "repeating-linear-gradient(0deg, #0f172a 0 5px, #ffffff 5px 10px)",
                          }}
                        />

                        {/* Jejak progres (trail) */}
                        <div
                          className="absolute inset-y-0 left-0 rounded-r-xl transition-all duration-1000 ease-out"
                          style={{
                            width: `${pctVisual}%`,
                            background: `linear-gradient(90deg, ${u.laz_warna}18, ${u.laz_warna}44)`,
                          }}
                        />

                        {/* Kuda + Bendera Kode bergerak dari kiri ke kanan */}
                        <div
                          className="absolute bottom-0.5 transition-all duration-1000 ease-out"
                          style={{
                            left: `calc(${pctVisual}% - ${
                              pctVisual > 82 ? "86px" : pctVisual > 12 ? "44px" : "0px"
                            })`,
                          }}
                        >
                          <HorseRiderSvg
                            code={u.kode_mitra || u.kode_wilayah}
                            color={u.laz_warna}
                            isSurging={isSurging}
                          />
                        </div>
                      </div>

                      {/* Nominal & % */}
                      <div className="text-right">
                        <div className="text-xs font-extrabold text-emerald-800">
                          {formatRupiah(val)}
                        </div>
                        <div className="mt-0.5 flex items-center justify-end gap-1 text-[10px]">
                          {reached ? (
                            <span className="inline-flex items-center gap-0.5 rounded-full bg-amber-100 px-1.5 py-0.5 font-extrabold text-amber-800">
                              <Sparkles className="h-2.5 w-2.5" />
                              {pctTarget.toFixed(0)}%
                            </span>
                          ) : (
                            <span className="font-semibold text-slate-500">
                              {pctTarget.toFixed(1)}%
                            </span>
                          )}
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            </section>

            {/* Feed Transaksi Terverifikasi Terbaru */}
            <section className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
              <h3 className="text-xs font-extrabold uppercase tracking-wider text-slate-500">
                Aktivitas Terverifikasi Terbaru (Live Feed)
              </h3>
              <div className="mt-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                {snapshot.recent_verified.slice(0, 6).map((t) => (
                  <div
                    key={t.trx_hash}
                    className="flex items-center justify-between gap-2 rounded-xl border border-slate-100 bg-slate-50/70 px-3 py-2 text-xs"
                  >
                    <div className="min-w-0">
                      <div className="truncate font-bold text-slate-900">
                        {t.nama_relawan}{" "}
                        <span className="font-normal text-slate-400">
                          ({t.group_name})
                        </span>
                      </div>
                      <div className="truncate text-[11px] text-slate-500">
                        {t.nama_donatur} • {t.laz_id}
                        {t.lk ? ` (LK: ${t.lk})` : ""}
                      </div>
                    </div>
                    <div className="shrink-0 text-right">
                      <div className="font-extrabold text-emerald-700">
                        {formatRupiah(t.nominal)}
                      </div>
                      <div className="text-[10px] text-slate-400">
                        {t.sumber_data}
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </section>
          </div>
        )}

        {/* ==================== TAB 2: LIST PENGHIMPUNAN USER ==================== */}
        {tab === "users" && (
          <section className="rounded-2xl border border-slate-200 bg-white shadow-sm">
            <div className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
              {/* Filter / Sorting: Total vs Hak Salur vs LK */}
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setUserMetric("total")}
                  className={`rounded-xl px-3.5 py-2 text-xs font-extrabold transition ${
                    userMetric === "total"
                      ? "bg-emerald-700 text-white shadow"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                  }`}
                >
                  Total Akumulasi (LAZ + LK)
                </button>
                <button
                  type="button"
                  onClick={() => setUserMetric("hak_salur")}
                  className={`rounded-xl px-3.5 py-2 text-xs font-extrabold transition ${
                    userMetric === "hak_salur"
                      ? "bg-blue-700 text-white shadow"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                  }`}
                >
                  Hak Salur (LAZ Saja)
                </button>
                <button
                  type="button"
                  onClick={() => setUserMetric("lk")}
                  className={`rounded-xl px-3.5 py-2 text-xs font-extrabold transition ${
                    userMetric === "lk"
                      ? "bg-pink-700 text-white shadow"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                  }`}
                >
                  Urutkan Via LK
                </button>
              </div>

              {/* Search & Filter */}
              <div className="flex flex-wrap items-center gap-2">
                <div className="relative min-w-[200px]">
                  <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                  <input
                    type="text"
                    value={userSearch}
                    onChange={(e) => setUserSearch(e.target.value)}
                    placeholder="Cari nama, kode, group..."
                    className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pl-8 pr-3 text-xs focus:border-emerald-600 focus:bg-white focus:outline-none"
                  />
                </div>
                <select
                  value={userLazFilter}
                  onChange={(e) => setUserLazFilter(e.target.value)}
                  className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-semibold text-slate-700"
                >
                  <option value="ALL">Semua LAZ</option>
                  {snapshot.laz_list
                    .filter((l) => l.hitung_hak_salur)
                    .map((l) => (
                      <option key={l.laz_id} value={l.laz_id}>
                        {l.singkatan} ({l.kode})
                      </option>
                    ))}
                </select>
                <select
                  value={userLkFilter}
                  onChange={(e) => setUserLkFilter(e.target.value)}
                  className="rounded-xl border border-pink-200 bg-pink-50/60 px-2.5 py-1.5 text-xs font-semibold text-pink-900"
                >
                  <option value="ALL">Semua LK</option>
                  <option value="ANY_LK">Semua User yg Ada LK</option>
                  {snapshot.laz_list
                    .filter((l) => !l.hitung_hak_salur)
                    .map((l) => (
                      <option key={l.laz_id} value={l.laz_id}>
                        LK: {l.singkatan} ({l.kode})
                      </option>
                    ))}
                </select>
                <select
                  value={userGroupFilter}
                  onChange={(e) => setUserGroupFilter(e.target.value)}
                  className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-semibold text-slate-700"
                >
                  <option value="ALL">Semua Group</option>
                  {groupNames.map((g) => (
                    <option key={g} value={g}>
                      {g}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-slate-50 text-slate-500">
                  <tr>
                    <th className="px-4 py-3">#</th>
                    <th className="px-4 py-3">Duta Zakat</th>
                    <th className="px-4 py-3">Group</th>
                    <th className="px-4 py-3">LAZ Utama</th>
                    <th className="px-4 py-3 text-right">
                      <button
                        type="button"
                        onClick={() => setUserMetric("hak_salur")}
                        className={`font-bold hover:text-blue-700 ${
                          userMetric === "hak_salur" ? "text-blue-700 underline" : ""
                        }`}
                      >
                        LAZ (Hak Salur) {userMetric === "hak_salur" ? "↓" : ""}
                      </button>
                    </th>
                    <th className="px-4 py-3 text-right">
                      <button
                        type="button"
                        onClick={() => setUserMetric("lk")}
                        className={`font-bold hover:text-pink-700 ${
                          userMetric === "lk" ? "text-pink-700 underline" : ""
                        }`}
                      >
                        Via LK {userMetric === "lk" ? "↓" : ""}
                      </button>
                    </th>
                    <th className="px-4 py-3 text-right">
                      <button
                        type="button"
                        onClick={() => setUserMetric("total")}
                        className={`font-bold hover:text-emerald-700 ${
                          userMetric === "total" ? "text-emerald-700 underline" : ""
                        }`}
                      >
                        {userMetric === "total"
                          ? "Total Akumulasi ↓"
                          : userMetric === "hak_salur"
                          ? "Basis Hak Salur"
                          : "Total Via LK"}
                      </button>
                    </th>
                    <th className="px-4 py-3 w-40">Progress Target</th>
                    <th className="px-4 py-3 text-right">Trx</th>
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {filteredUsers.map((u, idx) => {
                    const activeVal =
                      userMetric === "total"
                        ? u.total_target_user
                        : userMetric === "hak_salur"
                        ? u.total_hak_salur
                        : u.total_lk;
                    const pct =
                      targetNominal > 0
                        ? Math.min(100, (activeVal / targetNominal) * 100)
                        : 0;
                    const isSurging = surgingKode === u.kode_wilayah;
                    const lkDetails = snapshot.laz_list
                      .filter((l) => !l.hitung_hak_salur && (u.per_mitra[l.laz_id] || 0) > 0)
                      .map((l) => `${l.singkatan}: ${formatRupiah(u.per_mitra[l.laz_id])}`);

                    return (
                      <tr
                        key={u.kode_wilayah}
                        className={`transition-colors ${
                          isSurging
                            ? "bg-amber-50"
                            : "hover:bg-slate-50/70"
                        }`}
                      >
                        <td className="px-4 py-3 font-bold text-slate-400">
                          {idx + 1}
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex items-center gap-1.5">
                            <span className="font-bold text-slate-900">
                              {u.nama}
                            </span>
                            {u.is_ketua && (
                              <span className="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-extrabold text-amber-800">
                                Ketua
                              </span>
                            )}
                          </div>
                          <div className="font-mono text-[11px] text-slate-400">
                            {u.kode_mitra}
                          </div>
                        </td>
                        <td className="px-4 py-3 font-semibold text-slate-700">
                          {u.group_name}
                        </td>
                        <td className="px-4 py-3">
                          <span
                            className="inline-flex rounded-full px-2 py-0.5 text-[10px] font-extrabold text-white"
                            style={{ backgroundColor: u.laz_warna }}
                          >
                            {u.laz_singkatan}
                          </span>
                        </td>
                        <td className="px-4 py-3 text-right font-semibold text-blue-700">
                          {formatRupiah(u.total_hak_salur)}
                        </td>
                        <td className="px-4 py-3 text-right font-semibold text-pink-700">
                          <div>{u.total_lk > 0 ? formatRupiah(u.total_lk) : "-"}</div>
                          {lkDetails.length > 0 && (
                            <div className="text-[10px] font-normal text-pink-600/80">
                              {lkDetails.join(" • ")}
                            </div>
                          )}
                        </td>
                        <td className="px-4 py-3 text-right font-extrabold text-emerald-800">
                          {formatRupiah(activeVal)}
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex items-center gap-2">
                            <div className="h-2 flex-1 overflow-hidden rounded-full bg-slate-100">
                              <div
                                className={`h-full rounded-full transition-all duration-700 ${
                                  activeVal >= targetNominal
                                    ? "bg-amber-500"
                                    : userMetric === "total"
                                    ? "bg-emerald-600"
                                    : userMetric === "hak_salur"
                                    ? "bg-blue-600"
                                    : "bg-pink-600"
                                }`}
                                style={{ width: `${pct}%` }}
                              />
                            </div>
                            <span className="w-10 text-right font-mono text-[11px] font-bold text-slate-600">
                              {((activeVal / targetNominal) * 100).toFixed(0)}%
                            </span>
                          </div>
                        </td>
                        <td className="px-4 py-3 text-right text-slate-500">
                          {u.trx_count}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>
        )}

        {/* ==================== TAB 3: LIST PENGHIMPUNAN GROUP ==================== */}
        {tab === "groups" && (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
              <div>
                <h2 className="text-sm font-extrabold text-slate-900">
                  Peringkat Proporsional Group Wilayah ({sortedGroups.length} Group)
                </h2>
                <p className="mt-0.5 text-xs text-slate-500">
                  Rumus proporsional:{" "}
                  <strong>
                    Total Real Terverifikasi Group ÷ (Jumlah Anggota ×{" "}
                    {formatRupiah(targetNominal)}) × 100%
                  </strong>
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setGroupMetric("total")}
                  className={`rounded-xl px-3.5 py-2 text-xs font-extrabold transition ${
                    groupMetric === "total"
                      ? "bg-emerald-700 text-white shadow"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                  }`}
                >
                  Total (LAZ + LK)
                </button>
                <button
                  type="button"
                  onClick={() => setGroupMetric("hak_salur")}
                  className={`rounded-xl px-3.5 py-2 text-xs font-extrabold transition ${
                    groupMetric === "hak_salur"
                      ? "bg-blue-700 text-white shadow"
                      : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                  }`}
                >
                  Hak Salur (LAZ Saja)
                </button>
              </div>
            </div>

            <div className="space-y-3">
              {sortedGroups.map((g, idx) => {
                const realVal =
                  groupMetric === "total"
                    ? g.total_target_user
                    : g.total_hak_salur;
                const pct =
                  groupMetric === "total"
                    ? g.pct_proporsional
                    : g.pct_hak_salur;
                const isOpen = expandedGroup === g.group_name;
                const members: LiveUserRow[] = isOpen
                  ? snapshot.users
                      .filter((u) => u.group_name === g.group_name)
                      .sort((a, b) =>
                        groupMetric === "total"
                          ? b.total_target_user - a.total_target_user
                          : b.total_hak_salur - a.total_hak_salur
                      )
                  : [];

                return (
                  <div
                    key={g.group_name}
                    className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm"
                  >
                    <button
                      type="button"
                      onClick={() =>
                        setExpandedGroup(isOpen ? null : g.group_name)
                      }
                      className="flex w-full flex-wrap items-center justify-between gap-4 p-4 text-left hover:bg-slate-50/70"
                    >
                      <div className="flex items-center gap-3">
                        <span
                          className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-sm font-extrabold ${
                            idx === 0
                              ? "bg-amber-400 text-amber-950 shadow"
                              : idx === 1
                              ? "bg-slate-300 text-slate-900"
                              : idx === 2
                              ? "bg-orange-300 text-orange-950"
                              : "bg-emerald-50 text-emerald-800"
                          }`}
                        >
                          #{idx + 1}
                        </span>
                        <div>
                          <div className="flex items-center gap-2">
                            <span className="text-sm font-extrabold text-slate-900">
                              {g.group_name}
                            </span>
                            <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-bold text-slate-600">
                              Ketua: {g.ketua_nama} ({g.ketua_kode})
                            </span>
                          </div>
                          <div className="mt-0.5 text-xs text-slate-500">
                            {g.jumlah_anggota} anggota ({g.anggota_aktif_menghimpun}{" "}
                            sudah menghimpun) • Target Group:{" "}
                            <strong>{formatRupiah(g.target_group)}</strong> •{" "}
                            {g.trx_count} trx
                          </div>
                        </div>
                      </div>

                      <div className="flex items-center gap-4">
                        <div className="min-w-[160px] text-right">
                          <div className="text-sm font-extrabold text-emerald-800">
                            {formatRupiah(realVal)}
                          </div>
                          <div className="mt-1 flex items-center gap-2">
                            <div className="h-2.5 flex-1 overflow-hidden rounded-full bg-slate-100">
                              <div
                                className={`h-full rounded-full transition-all duration-700 ${
                                  pct >= 100
                                    ? "bg-amber-500"
                                    : groupMetric === "total"
                                    ? "bg-emerald-600"
                                    : "bg-blue-600"
                                }`}
                                style={{ width: `${Math.min(100, pct)}%` }}
                              />
                            </div>
                            <span className="inline-flex items-center gap-0.5 font-mono text-xs font-extrabold text-slate-800">
                              {pct >= 100 && (
                                <Award className="h-3.5 w-3.5 text-amber-500" />
                              )}
                              {pct.toFixed(2)}%
                            </span>
                          </div>
                        </div>
                        {isOpen ? (
                          <ChevronUp className="h-4 w-4 text-slate-400" />
                        ) : (
                          <ChevronDown className="h-4 w-4 text-slate-400" />
                        )}
                      </div>
                    </button>

                    {/* Rincian Anggota Group */}
                    {isOpen && (
                      <div className="border-t bg-slate-50/70 px-4 py-3">
                        <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                          {members.map((m) => (
                            <div
                              key={m.kode_wilayah}
                              className="flex items-center justify-between rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs"
                            >
                              <div className="min-w-0">
                                <div className="flex items-center gap-1.5">
                                  <span className="truncate font-bold text-slate-900">
                                    {m.nama}
                                  </span>
                                  {m.is_ketua && (
                                    <span className="rounded bg-amber-100 px-1.5 py-0.5 text-[9px] font-extrabold text-amber-800">
                                      Ketua
                                    </span>
                                  )}
                                </div>
                                <div className="text-[11px] text-slate-400">
                                  {m.laz_singkatan} • {m.kode_mitra}
                                </div>
                              </div>
                              <div className="text-right">
                                <div className="font-extrabold text-emerald-700">
                                  {formatRupiah(
                                    groupMetric === "total"
                                      ? m.total_target_user
                                      : m.total_hak_salur
                                  )}
                                </div>
                                <div className="text-[10px] text-slate-400">
                                  {m.trx_count} trx
                                </div>
                              </div>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        )}
      </main>
    </div>
  );
}
