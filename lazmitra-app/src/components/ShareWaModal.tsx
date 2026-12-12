"use client";

import { useEffect, useMemo, useState } from "react";
import {
  Check,
  Copy,
  MessageCircle,
  Phone,
  Send,
  User,
  Users,
  X,
} from "lucide-react";
import {
  buildWhatsAppShareUrl,
  normalizeWaPhone,
} from "@/lib/format";

interface ShareWaModalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle: string;
  defaultMessage: string;
  onCustomizeRecipient?: (recipientName: string) => string;
}

const RECENT_KEY = "lazmitra_recent_wa_phones";

export function ShareWaModal({
  open,
  onClose,
  title,
  subtitle,
  defaultMessage,
  onCustomizeRecipient,
}: ShareWaModalProps) {
  const [phone, setPhone] = useState("");
  const [recipientName, setRecipientName] = useState("");
  const [message, setMessage] = useState(defaultMessage);
  const [customEdited, setCustomEdited] = useState(false);
  const [copied, setCopied] = useState(false);
  const [recentPhones, setRecentPhones] = useState<string[]>([]);

  useEffect(() => {
    if (!open) return;
    setMessage(defaultMessage);
    setRecipientName("");
    setCustomEdited(false);
    setCopied(false);
    try {
      const saved = JSON.parse(localStorage.getItem(RECENT_KEY) || "[]");
      if (Array.isArray(saved)) setRecentPhones(saved.slice(0, 5));
    } catch {
      // ignore storage errors
    }
  }, [open, defaultMessage]);

  useEffect(() => {
    if (!open || customEdited || !onCustomizeRecipient) return;
    setMessage(onCustomizeRecipient(recipientName));
  }, [recipientName, open, customEdited, onCustomizeRecipient]);

  const normalized = useMemo(() => normalizeWaPhone(phone), [phone]);
  const isPhoneValid = normalized.length >= 9 && normalized.length <= 15;
  const directWaUrl = useMemo(
    () => buildWhatsAppShareUrl(message, isPhoneValid ? normalized : undefined),
    [message, isPhoneValid, normalized]
  );
  const pickerWaUrl = useMemo(
    () => buildWhatsAppShareUrl(message),
    [message]
  );

  if (!open) return null;

  const rememberPhone = (raw: string) => {
    const clean = raw.trim();
    if (!clean) return;
    try {
      const next = [clean, ...recentPhones.filter((p) => p !== clean)].slice(0, 5);
      setRecentPhones(next);
      localStorage.setItem(RECENT_KEY, JSON.stringify(next));
    } catch {
      // ignore storage errors
    }
  };

  const handleSendToNumber = (e: React.FormEvent) => {
    e.preventDefault();
    if (!isPhoneValid) return;
    rememberPhone(phone);
    window.open(directWaUrl, "_blank", "noopener,noreferrer");
  };

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(message);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // ignore clipboard errors
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-black/65 p-0 backdrop-blur-sm sm:items-center sm:p-4">
      <div className="max-h-[92vh] w-full max-w-md overflow-y-auto rounded-t-3xl bg-white p-5 shadow-2xl sm:rounded-2xl">
        {/* Header */}
        <div className="flex items-start justify-between gap-3 border-b pb-3">
          <div className="flex items-center gap-2.5">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-emerald-100 text-emerald-700">
              <MessageCircle className="h-5 w-5" />
            </div>
            <div>
              <h3 className="text-base font-extrabold text-slate-900">
                {title}
              </h3>
              <p className="text-xs text-slate-500">{subtitle}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup"
            className="rounded-full p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <form onSubmit={handleSendToNumber} className="mt-4 space-y-3.5">
          {/* Input Nomor WA Tujuan */}
          <div>
            <label
              htmlFor="wa-phone-input"
              className="block text-xs font-extrabold text-slate-700"
            >
              Nomor WhatsApp Tujuan
            </label>
            <div className="relative mt-1.5">
              <Phone className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
              <input
                id="wa-phone-input"
                type="tel"
                inputMode="tel"
                autoFocus
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                placeholder="Contoh: 0812 3456 7890 atau 62812..."
                className="w-full rounded-xl border-2 border-slate-200 bg-slate-50 py-3 pl-10 pr-3 text-base font-bold text-slate-900 transition focus:border-emerald-600 focus:bg-white focus:outline-none"
              />
            </div>

            {phone.trim().length > 0 && (
              <div
                className={`mt-1.5 text-xs font-semibold ${
                  isPhoneValid ? "text-emerald-700" : "text-amber-700"
                }`}
              >
                {isPhoneValid
                  ? `✓ Siap diarahkan ke: wa.me/${normalized}`
                  : "Masukkan minimal 9 digit nomor WA (contoh: 08123456789)"}
              </div>
            )}

            {recentPhones.length > 0 && (
              <div className="mt-2 flex flex-wrap items-center gap-1.5">
                <span className="text-[11px] text-slate-400">Terakhir:</span>
                {recentPhones.map((rp) => (
                  <button
                    key={rp}
                    type="button"
                    onClick={() => setPhone(rp)}
                    className="rounded-full border border-slate-200 bg-slate-50 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-slate-700 hover:border-emerald-400 hover:bg-emerald-50"
                  >
                    {rp}
                  </button>
                ))}
              </div>
            )}
          </div>

          {/* Nama Penerima (Opsional agar pesan lebih akrab) */}
          <div>
            <label
              htmlFor="wa-recipient-input"
              className="block text-xs font-bold text-slate-700"
            >
              Sapaan Nama Penerima{" "}
              <span className="font-normal text-slate-400">(opsional)</span>
            </label>
            <div className="relative mt-1">
              <User className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
              <input
                id="wa-recipient-input"
                type="text"
                value={recipientName}
                onChange={(e) => setRecipientName(e.target.value)}
                placeholder="Mis: Pak Ahmad / Bu Sari"
                className="w-full rounded-xl border border-slate-200 bg-white py-2.5 pl-10 pr-3 text-sm text-slate-900 focus:border-emerald-600 focus:outline-none"
              />
            </div>
          </div>

          {/* Pratinjau & Edit Pesan */}
          <div>
            <div className="flex items-center justify-between">
              <label
                htmlFor="wa-message-box"
                className="text-xs font-bold text-slate-700"
              >
                Pesan & Link Affiliate Otomatis
              </label>
              <button
                type="button"
                onClick={handleCopy}
                className="inline-flex items-center gap-1 text-[11px] font-bold text-emerald-700 hover:underline"
              >
                {copied ? (
                  <>
                    <Check className="h-3.5 w-3.5" />
                    Tersalin!
                  </>
                ) : (
                  <>
                    <Copy className="h-3.5 w-3.5" />
                    Salin Teks
                  </>
                )}
              </button>
            </div>
            <textarea
              id="wa-message-box"
              rows={5}
              value={message}
              onChange={(e) => {
                setCustomEdited(true);
                setMessage(e.target.value);
              }}
              className="mt-1 w-full rounded-xl border border-slate-200 bg-slate-50 p-3 text-xs leading-relaxed text-slate-700 focus:border-emerald-600 focus:bg-white focus:outline-none"
            />
          </div>

          {/* Tombol Kirim ke Nomor WA Inputan */}
          <button
            type="submit"
            disabled={!isPhoneValid}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-[#16a34a] px-4 py-3.5 text-sm font-extrabold text-white shadow-md transition hover:bg-[#15803d] active:scale-[0.99] disabled:cursor-not-allowed disabled:bg-slate-300 disabled:text-slate-500 disabled:shadow-none"
          >
            <Send className="h-4 w-4" />
            {isPhoneValid
              ? `Kirim ke WhatsApp (${phone.trim()})`
              : "Isi Nomor WA di Atas untuk Kirim Langsung"}
          </button>

          {/* Alternatif: Pilih Kontak / Grup WA langsung */}
          <a
            href={pickerWaUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="flex w-full items-center justify-center gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-xs font-extrabold text-emerald-800 transition hover:bg-emerald-100"
          >
            <Users className="h-4 w-4" />
            Atau Pilih Kontak / Grup Langsung di WhatsApp
          </a>
        </form>
      </div>
    </div>
  );
}
