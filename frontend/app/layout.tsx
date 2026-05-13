import "./globals.css";
import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "LinkRadar — Link & SEO Auditor",
  description: "Audit broken links and on-page SEO",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className="min-h-screen bg-background text-text">{children}</body>
    </html>
  );
}
