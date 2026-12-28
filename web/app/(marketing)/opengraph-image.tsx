import { ImageResponse } from "next/og";
import { brand } from "@/config/brand";

export const alt = `${brand.name} — ${brand.tagline}`;
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

export default function OpenGraphImage() {
  return new ImageResponse(
    <div
      style={{
        width: "100%",
        height: "100%",
        display: "flex",
        flexDirection: "column",
        justifyContent: "space-between",
        backgroundColor: "#0B1220",
        backgroundImage:
          "linear-gradient(to right, rgba(255,255,255,0.04) 1px, transparent 1px)",
        backgroundSize: "120px 100%",
        padding: "72px 84px",
        color: "#F8FAFC",
        fontFamily: "system-ui, -apple-system, sans-serif",
      }}
    >
      <div style={{ display: "flex", alignItems: "center", gap: 18 }}>
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            gap: 5,
            width: 40,
          }}
        >
          <div
            style={{
              width: 26,
              height: 6,
              borderRadius: 2,
              backgroundColor: "#FFFFFF",
            }}
          />
          <div
            style={{
              width: 26,
              height: 6,
              borderRadius: 2,
              backgroundColor: "#34D399",
              marginLeft: 14,
            }}
          />
          <div
            style={{
              width: 40,
              height: 6,
              borderRadius: 2,
              backgroundColor: "#FFFFFF",
            }}
          />
        </div>
        <div
          style={{
            fontSize: 32,
            fontWeight: 700,
            letterSpacing: "-0.03em",
            color: "#FFFFFF",
          }}
        >
          {brand.name}
        </div>
      </div>

      <div style={{ display: "flex", flexDirection: "column", gap: 22 }}>
        <div
          style={{
            fontSize: 16,
            fontWeight: 600,
            letterSpacing: "0.18em",
            textTransform: "uppercase",
            color: "#34D399",
          }}
        >
          Double-entry cloud accounting
        </div>
        <div
          style={{
            fontSize: 64,
            fontWeight: 700,
            lineHeight: 1.06,
            letterSpacing: "-0.04em",
            maxWidth: 960,
            color: "#FFFFFF",
          }}
        >
          {brand.tagline}
        </div>
        <div
          style={{
            fontSize: 24,
            lineHeight: 1.4,
            color: "#CBD5E1",
            maxWidth: 880,
          }}
        >
          A double-entry ledger, receivables, payables, and an append-only audit
          trail that shows who did what, and when.
        </div>
      </div>

      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          borderTop: "1px solid rgba(255,255,255,0.14)",
          paddingTop: 24,
          fontSize: 18,
          color: "#94A3B8",
        }}
      >
        <div>Early access</div>
        <div style={{ color: "#34D399" }}>
          Debits equal credits. Every change logged.
        </div>
      </div>
    </div>,
    size,
  );
}
