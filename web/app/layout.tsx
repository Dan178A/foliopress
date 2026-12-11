import type { Metadata } from "next";

import "./globals.css";

export const metadata: Metadata = {
  title: "FolioPress — editor de informes técnicos",
  description:
    "Editor por bloques con compilación determinista a PDF y DOCX desde un contrato JSON en milímetros.",
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="es">
      <body className="min-h-screen bg-ink text-stone-100 antialiased">{children}</body>
    </html>
  );
}
