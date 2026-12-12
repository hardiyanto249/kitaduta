"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import {
  ArrowRight,
  CheckCircle2,
  ExternalLink,
  Search,
  ShieldCheck,
  Smartphone,
  Sparkles,
  Users,
} from "lucide-react";
import { LazConfig, Relawan } from "@/lib/types";
import { formatRupiah, getDisplayLabel } from "@/lib/format";

interface HomeClientProps {
  relawan: Relawan[];
  lazList: LazConfig[];
  totalPerolehan: number;
  totalTransaksi: number;
  activePeriodeNama: string;
  mode: string;
}

const SHOWCASE_SLUGS = [
  { slug: "bntn21", label: "Demo Mitra LAZ Harfa" },
  { slug: "btwl10029", label: "Demo Mitra Yakesma" },
  { slug: "banten_008", label: "Demo Mitra IZI" },
  { slug: "relawan_wilayahbanten1", label: "Demo Mitra Rumah Zakat" },
];

export function HomeClient({
  relawan,
  lazList,
  totalPerolehan,
  totalTransaksi,
  activePeriodeNama,
  mode,
}: HomeClientProps) {
  const [query, setQuery] = useState("");
  const lazMap = useMemo(
    () => new Map(lazList.map((l) => [l.laz_id, l])),
    [lazList]
  );

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (q.length < 2) return [];
    return relawan
      .filter(
        (r) =>
          getDisplayLabel(r).toLowerCase().includes(q) ||
          (r.auth_user || "").toLowerCase().includes(q) ||
          r.kode_wilayah.toLowerCase().includes(q) ||
          r.kode_mitra.toLowerCase().includes(q) ||
          r.kelas.toLowerCase().includes(q) ||
          r.laz_id.toLowerCase().includes(q)
      )
      .slice(0, 8);
  }, [query, relawan]);

  const showcaseUsers = useMemo(() => {
    return SHOWCASE_SLUGS.map((item) => {
      const found =
        relawan.find((r) => r.slug === item.slug) ||
        relawan.find((r) => r.kode_mitra && r.laz_id);
      return found ? { ...item, user: found } : null;
    }).filter(Boolean) as Array<{
      slug: string;
      label: string;
      user: Relawan;
    }>;
  }, [relawan]);

  return (
    <div className="min-h-screen pb-16">
      {/* Hero Header */}
      <header className="islamic-pattern relative overflow-hidden bg-gradient-to-br from-emerald-950 via-emerald-900 to-teal-800 text-white">
        <div className="mx-auto max-w-5xl px-4 pb-16 pt-6 sm:px-6">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2.5">
              <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-amber-400/20 ring-1 ring-amber-300/40">
                <Sparkles className="h-5 w-5 text-amber-300" />
              </div>
              <div>
                <div className="text-base font-bold tracking-tight">
                  lazmitra.my.id
                </div>
                <div className="text-xs text-emerald-200">
                  Sinergi ZISWAF Wilayah • {activePeriodeNama}
                </div>
              </div>
            </div>

            <div className="flex items-center gap-2">
              <span className="rounded-full bg-white/10 px-3 py-1 text-xs font-medium text-emerald-100 ring-1 ring-white/20">
                {mode === "POSTGRES_LOCAL"
                  ? "PostgreSQL Lokal"
                  : mode === "SUPABASE"
                  ? "Supabase Live"
                  : "Prototipe Lokal"}
              </span>
              <Link
                href="/live"
                className="inline-flex items-center gap-1.5 rounded-xl bg-amber-400 px-3.5 py-2 text-xs font-bold text-emerald-950 shadow transition hover:bg-amber-300"
              >
                <Sparkles className="h-4 w-4" />
                Live Arena
              </Link>
            </div>
          </div>

          <div className="mt-10 max-w-2xl">
            <div className="inline-flex items-center gap-2 rounded-full bg-emerald-800/80 px-3 py-1 text-xs font-medium text-amber-200 ring-1 ring-amber-300/30">
              <span>1 Link Pribadi</span> • <span>4 LAZ Mitra</span> •{" "}
              <span>1-Klik Sebar WA & IG</span>
            </div>
            <h1 className="mt-4 text-3xl font-extrabold leading-tight sm:text-4xl">
              Sebarkan Kebaikan ZISWAF{" "}
              <span className="text-amber-300">Tanpa Ribet</span> Memikirkan
              Link Affiliate
            </h1>
            <p className="mt-3 text-sm leading-relaxed text-emerald-100 sm:text-base">
              Dirancang khusus untuk seluruh anggota komunitas. Cukup ketik kode
              user Anda di bawah ini, pilih program, lalu klik{" "}
              <strong>&ldquo;Sebarkan ke WhatsApp&rdquo;</strong> — tautan
              affiliate LAZ pilihan Anda (Harfa, Yakesma, IZI, atau Rumah Zakat)
              otomatis terpasang rapi.
            </p>
          </div>
        </div>
      </header>

      {/* Main Content */}
      <main className="mx-auto -mt-10 max-w-5xl space-y-8 px-4 sm:px-6">
        {/* Card Pencarian Kode User Instan */}
        <section className="rounded-2xl border border-emerald-100 bg-white p-5 shadow-xl shadow-emerald-950/5 sm:p-6">
          <div className="flex items-center gap-2 text-emerald-900">
            <Smartphone className="h-5 w-5 text-emerald-600" />
            <h2 className="text-lg font-bold">
              Masuk Portal Sebar Relawan (Gunakan Kode User)
            </h2>
          </div>
          <p className="mt-1 text-sm text-slate-500">
            Ketik minimal 2 karakter kode user, kode mitra, atau kelas Anda (misal:{" "}
            <button
              type="button"
              onClick={() => setQuery("BNTN21")}
              className="font-mono font-semibold text-emerald-700 underline"
            >
              BNTN21
            </button>
            ,{" "}
            <button
              type="button"
              onClick={() => setQuery("BTWL10029")}
              className="font-mono font-semibold text-emerald-700 underline"
            >
              BTWL10029
            </button>
            ,{" "}
            <button
              type="button"
              onClick={() => setQuery("Banten_008")}
              className="font-mono font-semibold text-emerald-700 underline"
            >
              Banten_008
            </button>
            ,{" "}
            <button
              type="button"
              onClick={() => setQuery("relawan_wilayahbanten1")}
              className="font-mono font-semibold text-emerald-700 underline"
            >
              relawan_wilayahbanten1
            </button>
            )
          </p>

          <div className="relative mt-4">
            <Search className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-slate-400" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Ketik kode user atau kode mitra Anda di sini (contoh: BNTN21)..."
              className="w-full rounded-xl border-2 border-slate-200 bg-slate-50 py-3.5 pl-12 pr-4 text-base font-medium text-slate-900 transition focus:border-emerald-600 focus:bg-white focus:outline-none"
            />
          </div>

          {query.trim().length >= 2 && (
            <div className="mt-3 divide-y rounded-xl border border-slate-200 bg-white">
              {filtered.length === 0 ? (
                <div className="p-4 text-center text-sm text-slate-500">
                  Kode &ldquo;{query}&rdquo; tidak ditemukan di daftar{" "}
                  {relawan.length} akun wilayah.
                </div>
              ) : (
                filtered.map((r) => {
                  const laz = r.laz_id ? lazMap.get(r.laz_id) : null;
                  return (
                    <div
                      key={r.kode_wilayah}
                      className="flex flex-wrap items-center justify-between gap-3 p-3.5 hover:bg-emerald-50/50"
                    >
                      <div>
                        <div className="font-bold text-slate-900">
                          {getDisplayLabel(r)}{" "}
                          <span className="text-xs font-normal text-slate-400">
                            ({r.kode_wilayah} • {r.kelas})
                          </span>
                        </div>
                        <div className="mt-1 flex flex-wrap items-center gap-2 text-xs">
                          {laz ? (
                            <span
                              className={`inline-flex items-center rounded-full border px-2.5 py-0.5 font-semibold ${laz.badge_bg} ${laz.badge_text}`}
                            >
                              Mitra: {laz.nama}
                            </span>
                          ) : (
                            <span className="inline-flex items-center rounded-full border border-amber-200 bg-amber-50 px-2.5 py-0.5 font-semibold text-amber-800">
                              Belum memilih LAZ
                            </span>
                          )}
                          {r.kode_mitra && (
                            <span className="font-mono text-slate-500">
                              Kode: {r.kode_mitra}
                            </span>
                          )}
                        </div>
                      </div>
                      <div className="flex items-center gap-2">
                        <Link
                          href={`/p/${r.slug}`}
                          className="rounded-lg border border-slate-200 px-3 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-100"
                        >
                          Bio Link
                        </Link>
                        <Link
                          href={`/saya/${r.slug}`}
                          className="inline-flex items-center gap-1 rounded-lg bg-emerald-700 px-4 py-2 text-xs font-bold text-white shadow-sm hover:bg-emerald-800"
                        >
                          Buka Portal Sebar
                          <ArrowRight className="h-3.5 w-3.5" />
                        </Link>
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          )}
        </section>

        {/* Demo Cepat 4 LAZ */}
        <section>
          <div className="mb-3 flex items-center justify-between">
            <div>
              <h2 className="text-lg font-bold text-slate-900">
                Uji Coba Cepat Perwakilan 4 LAZ Mitra
              </h2>
              <p className="text-xs text-slate-500">
                Klik salah satu kartu untuk melihat langsung Portal Sebar WA/IG
                dan Halaman Bio Link (pengganti Lynk.id)
              </p>
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {showcaseUsers.map(({ label, user }) => {
              const laz = user.laz_id ? lazMap.get(user.laz_id) : null;
              return (
                <div
                  key={user.kode_wilayah}
                  className="flex flex-col justify-between rounded-2xl border border-slate-200 bg-white p-4 shadow-sm transition hover:border-emerald-300 hover:shadow-md"
                >
                  <div>
                    <div
                      className="inline-flex items-center rounded-full px-2.5 py-1 text-[11px] font-bold text-white"
                      style={{ backgroundColor: laz?.warna_hex || "#059669" }}
                    >
                      {laz?.nama || "Mitra LAZ"}
                    </div>
                    <div className="mt-3 text-base font-bold text-slate-900">
                      {getDisplayLabel(user)}
                    </div>
                    <div className="text-xs text-slate-500">{label}</div>
                    <div className="mt-2 rounded-lg bg-slate-50 p-2 font-mono text-[11px] text-slate-600">
                      <div>Kode: {user.kode_mitra || "-"}</div>
                      <div className="truncate text-emerald-700">
                        lazmitra.my.id/p/{user.slug}
                      </div>
                    </div>
                  </div>
                  <div className="mt-4 flex gap-2">
                    <Link
                      href={`/saya/${user.slug}`}
                      className="flex flex-1 items-center justify-center gap-1 rounded-xl bg-emerald-700 px-3 py-2.5 text-xs font-bold text-white hover:bg-emerald-800"
                    >
                      Portal Sebar
                      <ArrowRight className="h-3.5 w-3.5" />
                    </Link>
                    <Link
                      href={`/p/${user.slug}`}
                      title="Lihat Halaman Bio Link Publik"
                      className="flex items-center justify-center rounded-xl border border-slate-200 px-3 py-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      <ExternalLink className="h-3.5 w-3.5" />
                    </Link>
                  </div>
                </div>
              );
            })}
          </div>
        </section>

        {/* Statistik Ringkas & Keunggulan Arsitektur */}
        <section className="grid gap-4 md:grid-cols-3">
          <div className="rounded-2xl border border-emerald-100 bg-emerald-50/70 p-5">
            <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-emerald-800">
              <Users className="h-4 w-4" />
              Agregasi Wilayah Saat Ini
            </div>
            <div className="mt-2 text-2xl font-extrabold text-emerald-950">
              {formatRupiah(totalPerolehan)}
            </div>
            <div className="mt-1 text-xs text-emerald-800">
              Dari {totalTransaksi} transaksi terverifikasi • {relawan.length}{" "}
              anggota terdaftar
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 bg-white p-5">
            <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-slate-700">
              <CheckCircle2 className="h-4 w-4 text-emerald-600" />
              Pengganti 150 Akun Lynk.id
            </div>
            <p className="mt-2 text-xs leading-relaxed text-slate-600">
              Tanpa email sekali pakai (<em>mailticking</em>). Cukup 1 database
              di <strong>lazmitra.my.id</strong>, otomatis menghasilkan{" "}
              {relawan.length} halaman Bio Link pribadi dan tombol sebar WA/IG.
            </p>
          </div>

          <div className="rounded-2xl border border-slate-200 bg-white p-5">
            <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-slate-700">
              <ShieldCheck className="h-4 w-4 text-emerald-600" />
              Agregasi 4 LAZ & Export Excel
            </div>
            <p className="mt-2 text-xs leading-relaxed text-slate-600">
              Laporan transaksi dari seluruh Lembaga Mitra (LAZ &amp; LK)
              teragregasi otomatis — mencocokkan kode mitra, mencegah duplikat,
              serta menghitung target user &amp; hak salur secara akurat.
            </p>
          </div>
        </section>
      </main>
    </div>
  );
}
