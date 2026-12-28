import type { Metadata } from "next";
import { cookies } from "next/headers";
import type { ReactNode } from "react";
import { Inter, JetBrains_Mono, Plus_Jakarta_Sans } from "next/font/google";
import { MarketingFooter } from "@/components/marketing/footer";
import { MarketingProvider } from "@/components/marketing/marketing-provider";
import { MarketingNavbar } from "@/components/marketing/navbar";
import { brand } from "@/config/brand";
import "./marketing.css";

const plusJakartaSans = Plus_Jakarta_Sans({
  subsets: ["latin"],
  variable: "--font-mk-heading",
  display: "swap",
});

const inter = Inter({
  subsets: ["latin"],
  variable: "--font-mk-body",
  display: "swap",
});

const jetbrainsMono = JetBrains_Mono({
  subsets: ["latin"],
  variable: "--font-mk-mono",
  display: "swap",
});

export const metadata: Metadata = {
  metadataBase: new URL(brand.siteUrl),
  title: {
    default: `${brand.name} — ${brand.tagline}`,
    template: `%s | ${brand.name}`,
  },
  description: brand.description,
  alternates: {
    canonical: "/",
  },
  openGraph: {
    type: "website",
    siteName: brand.name,
    title: `${brand.name} — ${brand.tagline}`,
    description: brand.description,
    url: "/",
  },
  twitter: {
    card: "summary_large_image",
    title: `${brand.name} — ${brand.tagline}`,
    description: brand.description,
  },
};

export default async function MarketingLayout({
  children,
}: {
  children: ReactNode;
}) {
  const cookieStore = await cookies();
  const signedIn =
    cookieStore.has("access_token") || cookieStore.has("refresh_token");

  const organizationLd = {
    "@context": "https://schema.org",
    "@type": "Organization",
    name: brand.name,
    url: brand.siteUrl,
    description: brand.description,
    email: brand.contactEmail,
  };

  return (
    <div
      className={`mk-root ${plusJakartaSans.variable} ${inter.variable} ${jetbrainsMono.variable}`}
    >
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{
          __html: JSON.stringify(organizationLd).replace(/</g, "\\u003c"),
        }}
      />
      <MarketingProvider>
        <div className="flex min-h-svh flex-col">
          <MarketingNavbar signedIn={signedIn} />
          <main id="marketing-main" className="flex-1">
            {children}
          </main>
          <MarketingFooter />
        </div>
      </MarketingProvider>
    </div>
  );
}
