import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "NEO Mini — Đặt hàng và Giữ kho",
  description: "Hệ thống đặt hàng và giữ kho đa tenant NEO Mini",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="vi">
      <body className="min-h-screen antialiased">{children}</body>
    </html>
  );
}
