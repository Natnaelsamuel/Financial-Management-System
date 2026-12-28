import { ImageResponse } from "next/og";

export const size = { width: 180, height: 180 };
export const contentType = "image/png";

export default function AppleIcon() {
  return new ImageResponse(
    <div
      style={{
        width: "100%",
        height: "100%",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        backgroundColor: "#0B1220",
        borderRadius: 36,
      }}
    >
      <div
        style={{
          display: "flex",
          flexDirection: "column",
          gap: 14,
          width: 112,
        }}
      >
        <div
          style={{
            width: 72,
            height: 18,
            borderRadius: 5,
            backgroundColor: "#FFFFFF",
          }}
        />
        <div
          style={{
            width: 72,
            height: 18,
            borderRadius: 5,
            backgroundColor: "#34D399",
            marginLeft: 40,
          }}
        />
        <div
          style={{
            width: 112,
            height: 18,
            borderRadius: 5,
            backgroundColor: "#FFFFFF",
          }}
        />
      </div>
    </div>,
    size,
  );
}
