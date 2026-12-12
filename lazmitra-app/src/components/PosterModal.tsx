"use client";

import { useEffect, useRef, useState } from "react";
import QRCode from "qrcode";
import { Download, X } from "lucide-react";
import { getDisplayLabel } from "@/lib/format";
import { LazConfig, Program, Relawan } from "@/lib/types";

interface PosterModalProps {
  open: boolean;
  onClose: () => void;
  program: Program;
  relawan: Relawan;
  laz: LazConfig;
  smartUrl: string;
  bioUrl: string;
}

function wrapText(
  ctx: CanvasRenderingContext2D,
  text: string,
  x: number,
  y: number,
  maxWidth: number,
  lineHeight: number
): number {
  const words = text.split(" ");
  let line = "";
  let curY = y;
  for (let i = 0; i < words.length; i++) {
    const testLine = line + words[i] + " ";
    if (ctx.measureText(testLine).width > maxWidth && i > 0) {
      ctx.fillText(line.trim(), x, curY);
      line = words[i] + " ";
      curY += lineHeight;
    } else {
      line = testLine;
    }
  }
  ctx.fillText(line.trim(), x, curY);
  return curY;
}

export function PosterModal({
  open,
  onClose,
  program,
  relawan,
  laz,
  smartUrl,
  bioUrl,
}: PosterModalProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [dataUrl, setDataUrl] = useState<string>("");

  useEffect(() => {
    if (!open) return;
    let active = true;

    async function renderPoster() {
      const canvas = canvasRef.current;
      if (!canvas) return;
      const W = 1080;
      const H = 1600;
      canvas.width = W;
      canvas.height = H;
      const ctx = canvas.getContext("2d");
      if (!ctx) return;

      // Background gradient emerald + LAZ accent
      const grad = ctx.createLinearGradient(0, 0, W, H);
      grad.addColorStop(0, "#064e3b");
      grad.addColorStop(0.55, "#065f46");
      grad.addColorStop(1, laz.warna_hex || "#047857");
      ctx.fillStyle = grad;
      ctx.fillRect(0, 0, W, H);

      // Decorative translucent rings
      ctx.strokeStyle = "rgba(254, 243, 199, 0.14)";
      ctx.lineWidth = 3;
      ctx.beginPath();
      ctx.arc(920, 180, 260, 0, Math.PI * 2);
      ctx.stroke();
      ctx.beginPath();
      ctx.arc(140, 1450, 320, 0, Math.PI * 2);
      ctx.stroke();

      // Top Badge
      ctx.fillStyle = "rgba(255,255,255,0.14)";
      ctx.beginPath();
      ctx.roundRect(240, 90, 600, 74, 37);
      ctx.fill();
      ctx.fillStyle = "#fde68a";
      ctx.font = "bold 30px Segoe UI, Arial, sans-serif";
      ctx.textAlign = "center";
      ctx.fillText("SINERGI ZISWAF WILAYAH • 1448 H", W / 2, 138);

      // Program Title
      ctx.fillStyle = "#ffffff";
      ctx.font = "bold 84px Segoe UI, Arial, sans-serif";
      ctx.fillText(program.nama.toUpperCase(), W / 2, 310);

      // Gold divider
      ctx.fillStyle = "#fbbf24";
      ctx.fillRect(W / 2 - 120, 345, 240, 8);

      // Description
      ctx.fillStyle = "#ecfdf5";
      ctx.font = "38px Segoe UI, Arial, sans-serif";
      wrapText(ctx, program.deskripsi, W / 2, 435, 860, 56);

      // White center card with QR
      ctx.fillStyle = "#ffffff";
      ctx.beginPath();
      ctx.roundRect(120, 600, 840, 690, 44);
      ctx.fill();

      // LAZ Partner label inside card
      ctx.fillStyle = laz.warna_hex || "#059669";
      ctx.font = "bold 34px Segoe UI, Arial, sans-serif";
      ctx.fillText(`Penyaluran Resmi via ${laz.nama}`, W / 2, 680);

      // QR Code
      const qrDataUrl = await QRCode.toDataURL(smartUrl, {
        width: 420,
        margin: 1,
        color: { dark: "#064e3b", light: "#ffffff" },
      });
      const qrImg = new Image();
      await new Promise<void>((resolve) => {
        qrImg.onload = () => resolve();
        qrImg.src = qrDataUrl;
      });
      ctx.drawImage(qrImg, W / 2 - 200, 725, 400, 400);

      ctx.fillStyle = "#334155";
      ctx.font = "bold 30px Segoe UI, Arial, sans-serif";
      ctx.fillText("Scan QR atau Klik Link Berikut:", W / 2, 1185);

      ctx.fillStyle = "#047857";
      ctx.font = "bold 34px Consolas, monospace";
      const displayUrl = bioUrl.replace(/^https?:\/\//, "");
      ctx.fillText(displayUrl, W / 2, 1240);

      // Footer relawan credit
      ctx.fillStyle = "#fef3c7";
      ctx.font = "32px Segoe UI, Arial, sans-serif";
      ctx.fillText("Dipersembahkan oleh Sahabat Kebaikan:", W / 2, 1385);
      ctx.fillStyle = "#ffffff";
      ctx.font = "bold 46px Segoe UI, Arial, sans-serif";
      ctx.fillText(getDisplayLabel(relawan), W / 2, 1450);

      ctx.fillStyle = "rgba(255,255,255,0.75)";
      ctx.font = "26px Segoe UI, Arial, sans-serif";
      ctx.fillText(
        `Kode Mitra ${laz.singkatan}: ${relawan.kode_mitra || relawan.kode_wilayah} • lazmitra.my.id`,
        W / 2,
        1520
      );

      if (active) {
        setDataUrl(canvas.toDataURL("image/png"));
      }
    }

    renderPoster();
    return () => {
      active = false;
    };
  }, [open, program, relawan, laz, smartUrl, bioUrl]);

  if (!open) return null;

  const handleDownload = () => {
    if (!dataUrl) return;
    const a = document.createElement("a");
    a.href = dataUrl;
    a.download = `Poster-${program.program_id}-${relawan.slug}.png`;
    a.click();
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div className="relative flex max-h-[92vh] w-full max-w-md flex-col overflow-hidden rounded-2xl bg-white shadow-2xl">
        <div className="flex items-center justify-between border-b px-4 py-3">
          <div>
            <h3 className="text-base font-bold text-slate-900">
              Poster Siap Posting WA / IG Story
            </h3>
            <p className="text-xs text-slate-500">
              QR Code sudah otomatis tertanam kode affiliate Anda
            </p>
          </div>
          <button
            onClick={onClose}
            className="rounded-full p-1.5 text-slate-500 hover:bg-slate-100"
            aria-label="Tutup"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <div className="flex-1 overflow-auto bg-slate-100 p-4 text-center">
          <canvas ref={canvasRef} className="hidden" />
          {dataUrl ? (
            <img
              src={dataUrl}
              alt={`Poster ${program.nama}`}
              className="mx-auto max-h-[60vh] rounded-xl border shadow-md"
            />
          ) : (
            <div className="py-20 text-sm text-slate-500">
              Menyiapkan poster ber-QR Code...
            </div>
          )}
        </div>

        <div className="flex gap-2 border-t bg-white p-4">
          <button
            onClick={handleDownload}
            disabled={!dataUrl}
            className="flex flex-1 items-center justify-center gap-2 rounded-xl bg-emerald-700 px-4 py-3 text-sm font-bold text-white shadow hover:bg-emerald-800 disabled:opacity-50"
          >
            <Download className="h-4 w-4" />
            Unduh Gambar Poster (.PNG)
          </button>
        </div>
      </div>
    </div>
  );
}
