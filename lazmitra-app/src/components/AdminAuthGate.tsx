"use client";

import React, { useEffect, useState } from "react";

export function AdminAuthGate({ children }: { children: React.ReactNode }) {
  const [checked, setChecked] = useState(false);
  const [authed, setAuthed] = useState(false);
  const [pin, setPin] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    fetch("/api/admin/auth", { cache: "no-store" })
      .then((r) => r.json())
      .then((d) => {
        setAuthed(Boolean(d && d.authenticated));
        setChecked(true);
      })
      .catch(() => setChecked(true));
  }, []);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      const r = await fetch("/api/admin/auth", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pin }),
      });
      const d = await r.json();
      if (!r.ok || !d.ok) {
        setErr(d.error || "PIN Admin tidak sesuai.");
        return;
      }
      setAuthed(true);
      setPin("");
    } catch {
      setErr("Gagal menghubungi server.");
    } finally {
      setBusy(false);
    }
  }

  if (!checked) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-slate-50 text-slate-600 text-sm">
        Memeriksa sesi Admin...
      </div>
    );
  }

  if (!authed) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-slate-100 p-4">
        <form
          onSubmit={handleSubmit}
          className="w-full max-w-sm bg-white rounded-2xl shadow-lg border border-slate-200 p-6 space-y-4"
        >
          <div className="text-center space-y-1">
            <div className="text-2xl">🔐</div>
            <h1 className="text-lg font-bold text-slate-900">Akses Admin LAZMitra</h1>
            <p className="text-xs text-slate-500">
              Masukkan PIN Admin untuk mengakses halaman pengelolaan &amp; input transaksi.
            </p>
          </div>
          <div>
            <label className="block text-xs font-semibold text-slate-700 mb-1">
              PIN Admin
            </label>
            <input
              type="password"
              inputMode="numeric"
              autoFocus
              required
              value={pin}
              onChange={(e) => setPin(e.target.value)}
              placeholder="Masukkan PIN..."
              className="w-full px-3.5 py-2.5 text-center tracking-widest text-base font-bold rounded-xl border border-slate-300 outline-none focus:border-emerald-600"
            />
          </div>
          {err && (
            <div className="text-xs text-rose-700 bg-rose-50 border border-rose-200 rounded-lg px-3 py-2">
              {err}
            </div>
          )}
          <button
            type="submit"
            disabled={busy}
            className="w-full py-2.5 rounded-xl bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-bold transition disabled:opacity-60"
          >
            {busy ? "Memverifikasi..." : "Masuk Admin"}
          </button>
        </form>
      </div>
    );
  }

  return <>{children}</>;
}
