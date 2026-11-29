import type { Metadata, Viewport } from "next";
import { Providers } from "./providers";
import { Toaster } from "@/components/ui/sonner";
import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "Momken Terminal",
    template: "%s · Momken Terminal",
  },
  description: "A secure workspace for SSH terminals, remote files, databases and infrastructure operations.",
  applicationName: "Momken Terminal",
  keywords: ["SSH", "terminal", "SFTP", "server management", "MCP", "infrastructure"],
  openGraph: {
    title: "Momken Terminal",
    description: "Your infrastructure, one workspace.",
    type: "website",
    siteName: "Momken Terminal",
  },
  twitter: {
    card: "summary_large_image",
    title: "Momken Terminal",
    description: "Your infrastructure, one workspace.",
  },
};
export const viewport: Viewport = { width: "device-width", initialScale: 1, themeColor: "#111827" };

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="ar" dir="rtl" suppressHydrationWarning>
      <body className="min-h-svh font-sans antialiased">
        <Providers>
          {children}
          <Toaster position="bottom-right" richColors closeButton />
        </Providers>
      </body>
    </html>
  );
}
