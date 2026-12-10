import { NextResponse, type NextRequest } from "next/server";
import { returnPath, routes } from "@/lib/routes";

export async function proxy(request: NextRequest) {
  const access = request.cookies.get("access_token")?.value;
  const refresh = request.cookies.get("refresh_token")?.value;
  const { pathname, search } = request.nextUrl;
  const next = returnPath(pathname + search);

  function redirect(path: string, params?: Record<string, string>) {
    const url = request.nextUrl.clone();
    url.pathname = path;
    url.search = new URLSearchParams(params).toString();
    const response = NextResponse.redirect(url);
    response.headers.set("Cache-Control", "private, no-store");
    return response;
  }

  if (pathname === "/") {
    return redirect(access || refresh ? routes.dashboard : routes.login);
  }

  if (access) {
    try {
      const response = await fetch(
        new URL(
          "/api/v1/auth/me",
          process.env.API_PROXY_TARGET ?? "http://127.0.0.1:8080",
        ),
        {
          headers: { Cookie: `access_token=${encodeURIComponent(access)}` },
          cache: "no-store",
          signal: AbortSignal.timeout(5000),
        },
      );
      if (response.ok) {
        const user = (await response.json()) as { is_platform_admin: boolean };
        if (user.is_platform_admin && !pathname.startsWith("/platform/")) {
          return redirect(routes.platformCompanies);
        }
        if (!user.is_platform_admin && pathname.startsWith("/platform/")) {
          return redirect(routes.dashboard);
        }
        const result = NextResponse.next();
        result.headers.set("Cache-Control", "private, no-store");
        return result;
      }
      if (response.status !== 401) {
        return redirect(routes.login, { next, notice: "connection" });
      }
    } catch {
      return redirect(routes.login, { next, notice: "connection" });
    }
  }

  return redirect(refresh ? routes.refresh : routes.login, { next });
}

export const config = {
  matcher: [
    "/",
    "/dashboard",
    "/accounts/:path*",
    "/fiscal-years",
    "/journal-entries/:path*",
    "/journal-batches/:path*",
    "/trial-balance",
    "/opening-balances",
    "/team",
    "/company-settings",
    "/company-setup",
    "/audit-log",
    "/companies/:path*",
    "/awaiting-approval",
    "/platform/:path*",
  ],
};
