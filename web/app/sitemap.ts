import type { MetadataRoute } from "next";
import { brand } from "@/config/brand";

const publicPaths = [
  { path: "", priority: 1.0 },
  { path: "/features", priority: 0.9 },
  { path: "/pricing", priority: 0.8 },
  { path: "/about", priority: 0.6 },
  { path: "/contact", priority: 0.7 },
  { path: "/privacy", priority: 0.3 },
  { path: "/terms", priority: 0.3 },
] as const;

export default function sitemap(): MetadataRoute.Sitemap {
  const base = brand.siteUrl.replace(/\/+$/, "");
  const lastModified = new Date();
  return publicPaths.map(({ path, priority }) => ({
    url: `${base}${path || "/"}`,
    lastModified,
    priority,
  }));
}
