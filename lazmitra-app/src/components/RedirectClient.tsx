"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  ArrowLeft,
  CheckCircle2,
  ExternalLink,
  Pause,
  ShieldCheck,
} from "lucide-react";

interface RedirectClientProps {
  relawanNama: string;
  relawanSlug: string;
  lazNama: string;
  lazColor: string;
  kodeMitra: string;
  programNama: string;
  targetUrl: string;
  channel: string;
}

export function RedirectClient({
  relawanNama,
  relawanSlug,
  lazNama,
  lazColor,
  kodeMitra,
  programNama,
  targetUrl,
  channel,
}: RedirectClientProps) {
  const [countdown, setCountdown] = useState(4);
  const [paused, setPaused] = useState(false);

  useEffect(() => {
    if (paused) return;
    if (countdown <= 0) {
      window.location.href = targetUrl;
      return;
    }
    const timer = setTimeout(() => setCountdown((c) => c - 1), 1000);
    return () => clearTimeout(timer);
  }, [countdown, paused, targetUrl]);

  return (
    <div className="flex min-h-screen items-center justify-center bg-gradient-to-br from-emerald-950 via-emerald-900 to-teal-800 p-4">
      <div className="w-full max-w-md rounded-3xl bg-white p-6 text-center shadow-2xl">
        <div
          className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl text-white shadow-md"
          style={{ backgroundColor: lazColor }}
        >
          <ShieldCheck className="h-8 w-8" />
        </div>

        <div className="mt-4 inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-3 py-1 text-xs font-bold text-emerald-800">
          <CheckCircle2 className="h-3.5 w-3.5" />
          Klik Tercatat • Smart Redirector Aktif
        </div>

        <h1 className="mt-3 text-xl font-extrabold text-slate-900">
          Mengarahkan ke {lazNama}
        </h1>
        <p className="mt-1 text-sm text-slate-600">
          Program: <strong>{programNama}</strong>
        </p>

        <div className="mt-4 rounded-2xl border border-slate-200 bg-slate-50 p-3.5 text-left text-xs text-slate-600">
          <div className="flex justify-between py-1">
            <span>Sahabat Kebaikan</span>
            <strong className="text-slate-900">{relawanNama}</strong>
          </div>
          <div className="flex justify-between border-t border-slate-200/70 py-1">
            <span>Kode Affiliate Tertanam</span>
            <strong className="font-mono text-emerald-700">{kodeMitra}</strong>
          </div>
          <div className="flex justify-between border-t border-slate-200/70 py-1">
            <span>Kanal Sumber</span>
            <strong className="uppercase text-slate-800">{channel}</strong>
          </div>
          <div className="mt-2 break-all rounded-lg bg-white p-2 font-mono text-[11px] text-emerald-800 ring-1 ring-slate-200">
            {targetUrl}
          </div>
        </div>

        <div className="mt-5 space-y-2.5">
          <a
            href={targetUrl}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-emerald-700 px-4 py-3 text-sm font-extrabold text-white shadow hover:bg-emerald-800"
          >
            Lanjut ke Halaman Donasi Sekarang
            <ExternalLink className="h-4 w-4" />
          </a>

          {!paused ? (
            <button
              type="button"
              onClick={() => setPaused(true)}
              className="inline-flex items-center gap-1.5 text-xs font-semibold text-slate-500 hover:text-slate-800"
            >
              <Pause className="h-3.5 w-3.5" />
              Otomatis dialihkan dalam {countdown} detik (Klik untuk jeda)
            </button>
          ) : (
            <div className="text-xs font-semibold text-amber-700">
              Pengalihan dijeda (Mode Pratinjau Prototipe)
            </div>
          )}
        </div>

        <div className="mt-5 border-t pt-4">
          <Link
            href={`/saya/${relawanSlug}`}
            className="inline-flex items-center gap-1 text-xs font-bold text-emerald-700 hover:underline"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            Kembali ke Portal Sebar
          </Link>
        </div>
      </div>
    </div>
  );
}
