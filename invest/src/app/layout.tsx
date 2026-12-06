import type { Metadata, Viewport } from "next";
import { Geist_Mono, Inter } from "next/font/google";
import "./globals.css";
import { Providers } from "./providers";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { GridBackdrop } from "@/components/ui/grid-pattern";

const inter = Inter({ variable: "--font-inter", subsets: ["latin"] });
const mono = Geist_Mono({ variable: "--font-geist-mono", subsets: ["latin"] });

export const metadata: Metadata = {
  title: { default: "Herdr Invest: AI-run funds you can verify", template: "%s | Herdr Invest" },
  description: "Invest in AI-run funds on Hedera. The AI can trade but never withdraw, every decision is on Hedera, and you can exit anytime.",
  icons: { icon: "/logo-mark.png" },
};

export const viewport: Viewport = { themeColor: "#101010" };

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`dark ${inter.variable} ${mono.variable}`}>
      <body className="relative flex min-h-dvh flex-col bg-background font-sans text-foreground antialiased">
        <Providers>
          <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[60] focus:rounded-full focus:bg-card focus:px-4 focus:py-2">
            Skip to content
          </a>
          <GridBackdrop />
          <SiteHeader />
          <main id="main" className="mx-auto w-full max-w-[1400px] flex-1">{children}</main>
          <SiteFooter />
        </Providers>
      </body>
    </html>
  );
}
