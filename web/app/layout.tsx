import type { Metadata } from "next";
import type { ReactNode } from "react";
import { GeistSans } from "geist/font/sans";
import { Providers } from "@/components/providers";
import { locale, text } from "@/lib/i18n";
import "./globals.css";

export const metadata: Metadata = {
  title: text.brand,
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang={locale} suppressHydrationWarning>
      <body
        className={`${GeistSans.variable} bg-background font-sans text-foreground antialiased`}
      >
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
