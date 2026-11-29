import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Momken Terminal — Infrastructure workspace",
  description: "A secure terminal and infrastructure workspace for your servers, files, databases and AI agents.",
  applicationName: "Momken Terminal",
  keywords: ["SSH", "terminal", "SFTP", "server management", "MCP", "infrastructure"],
  openGraph: { title: "Momken Terminal", description: "Your infrastructure, one workspace.", type: "website" },
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="ar" dir="rtl"><body>{children}</body></html>;
}
