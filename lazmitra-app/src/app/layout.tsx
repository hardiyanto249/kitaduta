import type { Metadata, Viewport } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "LAZMitra Wilayah — Sinergi ZISWAF 1448 H & Sepanjang Tahun",
    template: "%s | LAZMitra Wilayah",
  },
  description:
    "Portal 1-Klik Sebar ZISWAF WhatsApp & Instagram, Bio Link Pribadi, dan Sistem Agregasi 4 LAZ Mitra (Harfa, Yakesma, IZI, Rumah Zakat).",
  manifest: "/manifest.json",
  icons: {
    icon: "/icon.svg",
    apple: "/icon.svg",
  },
  openGraph: {
    title: "LAZMitra Wilayah — Sinergi ZISWAF 1448 H",
    description:
      "Salurkan Zakat Fitrah, Zakat Maal, Zakat Profesi, Fidyah, Infak Terikat, Sedekah & Bantuan Dunia Islam melalui LAZ resmi mitra kami.",
    siteName: "lazmitra.my.id",
    type: "website",
  },
};

export const viewport: Viewport = {
  themeColor: "#065f46",
  width: "device-width",
  initialScale: 1,
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="id">
      <body className="min-h-screen font-sans">{children}</body>
    </html>
  );
}
