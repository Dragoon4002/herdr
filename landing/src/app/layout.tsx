import type { Metadata } from "next";
import "@fontsource/inter/300.css";
import "@fontsource/inter/400.css";
import "@fontsource/geist-mono/400.css";
import "./globals.css";

export const metadata: Metadata = {
  title: "Herdr: an AI trading desk your investors can verify",
  description:
    "Herdr is an AI-powered trading desk for independent hedge fund managers. Investor money sits in a Hedera vault the AI can trade but never withdraw, and every decision is recorded on Hedera.",
  icons: { icon: "/mark.png" },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className="antialiased">{children}</body>
    </html>
  );
}
