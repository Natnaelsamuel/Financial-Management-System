import { expect, test } from "@playwright/test";

const publicRoutes = [
  { path: "/", heading: "Books you can trust. Every change on the record." },
  {
    path: "/features",
    heading: "Everything built for clear, accountable books.",
  },
  { path: "/pricing", heading: "Early access" },
  {
    path: "/about",
    heading: "Built for accountability from the first entry.",
  },
  { path: "/contact", heading: "Get in touch." },
  { path: "/privacy", heading: "Privacy policy" },
  { path: "/terms", heading: "Terms of service" },
] as const;

test("renders all public marketing routes without login or console errors", async ({
  page,
  request,
}) => {
  const consoleErrors: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") consoleErrors.push(msg.text());
  });
  page.on("pageerror", (err) => consoleErrors.push(err.message));

  for (const route of publicRoutes) {
    const response = await page.goto(route.path);
    expect(response?.status(), route.path).toBe(200);
    await expect(page).toHaveURL(
      new RegExp(`${route.path === "/" ? "/$" : route.path}`),
    );
    await expect(
      page.getByRole("heading", { level: 1, name: route.heading }),
    ).toBeVisible();
    await expect(
      page.getByRole("navigation", { name: "Primary" }),
    ).toBeVisible();
    await expect(page.getByRole("contentinfo")).toBeVisible();
  }

  for (const legalPath of ["/privacy", "/terms"]) {
    await page.goto(legalPath);
    await expect(page.getByText(/Draft, pending legal review\./)).toBeVisible();
  }

  expect(consoleErrors).toEqual([]);

  const sitemap = await request.get("/sitemap.xml");
  expect(sitemap.status()).toBe(200);
  expect(await sitemap.text()).toContain("/features");

  const robots = await request.get("/robots.txt");
  expect(robots.status()).toBe(200);
  expect(await robots.text()).toContain("Sitemap:");
});

test("supports marketing navigation, Get started CTA, mobile menu, and signed-in Open app", async ({
  page,
  context,
}) => {
  await page.goto("/");
  await page
    .getByRole("banner")
    .getByRole("link", { name: "Get started" })
    .click();
  await expect(page).toHaveURL(/\/signup$/);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await page.getByRole("button", { name: "Open menu" }).click();
  const mobileNav = page.getByRole("navigation", { name: "Mobile" });
  await expect(mobileNav).toBeVisible();
  await mobileNav.getByRole("link", { name: "Pricing" }).click();
  await expect(page).toHaveURL(/\/pricing$/);

  await context.addCookies([
    {
      name: "refresh_token",
      value: "signed-in-hint",
      url: "http://127.0.0.1:3100",
      httpOnly: true,
    },
  ]);
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/");
  await expect(
    page.getByRole("banner").getByRole("link", { name: "Open app" }),
  ).toBeVisible();
  await expect(
    page.getByRole("banner").getByRole("link", { name: "Sign in" }),
  ).toHaveCount(0);
});
