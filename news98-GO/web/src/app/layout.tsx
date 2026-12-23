import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "News98 CRM",
  description: "九八新聞台後台",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="zh-Hant-TW" className="h-full antialiased">
      <body className="min-h-full flex flex-col">{children}</body>
    </html>
  );
}
