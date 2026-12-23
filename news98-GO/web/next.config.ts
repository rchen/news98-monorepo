import type { NextConfig } from "next";

// 靜態匯出：`pnpm build` 產生 out/，由 Go 以 go:embed 打包進執行檔。
// 靜態匯出不支援 cacheComponents、partialPrefetching、rewrites、Server Actions、
// 沒有 generateStaticParams 的動態路由，詳見 ../doc/architecture.md。
const nextConfig: NextConfig = {
  output: "export",
  basePath: "/admin",
  trailingSlash: true,
  images: { unoptimized: true },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
