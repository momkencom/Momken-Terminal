import type { Metadata, Viewport } from "next";
import { Providers } from "./providers";
import { Toaster } from "@/components/ui/sonner";
import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "Momken Terminal",
    template: "%s · Momken Terminal",
  },
  description: "A lightweight workspace to connect devices with Connector Agent and manage Docker, tasks and infrastructure monitoring.",
  applicationName: "Momken Terminal",
  keywords: ["Connector Agent", "device management", "Docker", "monitoring", "tasks", "infrastructure"],
  openGraph: {
    title: "Momken Terminal",
    description: "Connect your devices. Manage your infrastructure.",
    type: "website",
    siteName: "Momken Terminal",
  },
  twitter: {
    card: "summary_large_image",
    title: "Momken Terminal",
    description: "Connect your devices. Manage your infrastructure.",
  },
};
export const viewport: Viewport = { width: "device-width", initialScale: 1, themeColor: "#111827" };

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="ar" dir="rtl" suppressHydrationWarning>
      <body className="min-h-svh font-sans antialiased">
        <Providers>
          {children}
          <Toaster position="top-center" richColors closeButton />
        </Providers>
      </body>
    </html>
  );
}
