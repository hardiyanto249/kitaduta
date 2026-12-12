import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  images: {
    unoptimized: true,
  },
  async rewrites() {
    return [
      {
        source: "/presentasi/lpj/lapor",
        destination: "/presentasi/lpj/lapor/index.html",
      },
      {
        source: "/presentasi/lpj/lapor/",
        destination: "/presentasi/lpj/lapor/index.html",
      },
      {
        source: "/presentasi/lapor",
        destination: "/presentasi/lpj/lapor/index.html",
      },
      {
        source: "/presentasi/lapor/",
        destination: "/presentasi/lpj/lapor/index.html",
      },
    ];
  },
};

export default nextConfig;
