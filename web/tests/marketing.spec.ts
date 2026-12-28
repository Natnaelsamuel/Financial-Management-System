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

test("hero demo plays timeline without layout shift and fits all viewports", async ({
  page,
}) => {
  const consoleErrors: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") consoleErrors.push(msg.text());
  });
  page.on("pageerror", (err) => consoleErrors.push(err.message));

  for (const width of [360, 768, 1280, 1920]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    await expect(
      page.getByRole("heading", {
        level: 1,
        name: "Books you can trust. Every change on the record.",
      }),
    ).toBeVisible();
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow, `horizontal overflow at ${width}px`).toBe(false);
  }

  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");
  const demo = page.getByTestId("hero-product-demo");
  await expect(demo).toBeVisible();
  await expect(demo.getByText("Sample data")).toBeVisible();
  await expect(
    page.getByText(/Animated preview of a new journal entry/),
  ).toBeAttached();

  const initialBox = await demo.boundingBox();
  expect(initialBox).not.toBeNull();

  // Wait for full timeline completion (toast + stamp + trial balance card at ~4.0s)
  await expect(demo.getByText("Posted JE-000042", { exact: true })).toBeVisible(
    {
      timeout: 7000,
    },
  );
  await expect(
    demo.getByText("Selam K. posted JE-000042, just now"),
  ).toBeVisible({ timeout: 7000 });
  await expect(demo.getByText("115,000.00").first()).toBeVisible({
    timeout: 7000,
  });

  const finalBox = await demo.boundingBox();
  expect(finalBox).not.toBeNull();
  expect(Math.round(finalBox!.height)).toBe(Math.round(initialBox!.height));
  expect(Math.round(finalBox!.width)).toBe(Math.round(initialBox!.width));

  expect(consoleErrors).toEqual([]);
});

test("hero renders final state immediately with reduced motion", async ({
  page,
}) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");
  const demo = page.getByTestId("hero-product-demo");
  await expect(
    demo.getByText("Posted JE-000042", { exact: true }),
  ).toBeVisible();
  await expect(
    demo.getByText("Selam K. posted JE-000042, just now"),
  ).toBeVisible();
  await expect(demo.getByText("115,000.00").first()).toBeVisible();

  const demoAnim = await page
    .locator(".mk-balanced-pulse")
    .first()
    .evaluate((el) => getComputedStyle(el).animationName);
  expect(demoAnim).toBe("none");
});

test("renders Step W.3 sections cleanly with coming soon labels and no overflow", async ({
  page,
}) => {
  const consoleErrors: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") consoleErrors.push(msg.text());
  });
  page.on("pageerror", (err) => consoleErrors.push(err.message));

  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");

  // Capability strip (4 items)
  const capStrip = page.getByRole("region", { name: "Core capabilities" });
  await expect(capStrip.getByRole("listitem")).toHaveCount(4);
  await expect(
    capStrip.getByText("Audit trail on every change."),
  ).toBeVisible();
  await expect(
    capStrip.getByText("Post as you go, or in batches."),
  ).toBeVisible();

  // Accountability timeline (5 events + Sample data + reversal)
  const accountability = page.locator("#accountability");
  await expect(
    accountability.getByRole("heading", { name: "Who changed this number?" }),
  ).toBeVisible();
  await expect(accountability.getByText("Sample data")).toBeVisible();
  const timeline = accountability.getByRole("list", {
    name: "Sample audit timeline",
  });
  await expect(timeline.getByRole("listitem")).toHaveCount(5);
  await expect(timeline.getByText("Reversed posted entry")).toBeVisible();
  await expect(timeline.getByText("Booked to wrong month")).toBeVisible();

  // Feature bento grid (8 built + 2 coming soon)
  const bento = page.locator("#capabilities");
  await expect(bento.getByRole("article")).toHaveCount(10);
  await expect(bento.getByText("Coming soon")).toHaveCount(2);
  await expect(
    bento.getByRole("heading", { name: "Bank reconciliation" }),
  ).toBeVisible();
  await expect(
    bento.getByRole("heading", { name: "Financial statements" }),
  ).toBeVisible();

  // How it works (4 numbered steps)
  const how = page.locator("#how-it-works");
  await expect(how.getByRole("listitem")).toHaveCount(4);
  await expect(how.getByText("Register your company")).toBeVisible();
  await expect(how.getByText("We review and approve it")).toBeVisible();
  await expect(how.getByText("Set up and invite your team")).toBeVisible();
  await expect(how.getByText("Start recording")).toBeVisible();

  for (const width of [360, 768, 1280, 1920]) {
    await page.setViewportSize({ width, height: 900 });
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow, `horizontal overflow at ${width}px`).toBe(false);
  }

  expect(consoleErrors).toEqual([]);
});

test("supports Step W.4 showcase keyboard tabs, FAQ accordion, and full-page layout", async ({
  page,
}) => {
  const consoleErrors: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") consoleErrors.push(msg.text());
  });
  page.on("pageerror", (err) => consoleErrors.push(err.message));

  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto("/");

  // Showcase tabs + arrow-key navigation
  const tablist = page.getByRole("tablist", { name: "Product areas" });
  const journalsTab = tablist.getByRole("tab", { name: "Journal entries" });
  const receivablesTab = tablist.getByRole("tab", { name: "Receivables" });
  const payablesTab = tablist.getByRole("tab", { name: "Payables" });
  const auditTab = tablist.getByRole("tab", { name: "Audit log" });

  await journalsTab.focus();
  await expect(page.getByText("INV-000018")).toBeVisible();
  await page.keyboard.press("ArrowRight");
  await expect(receivablesTab).toBeFocused();
  await expect(receivablesTab).toHaveAttribute("aria-selected", "true");
  await expect(page.getByText("Abebe Trading")).toBeVisible();
  await page.keyboard.press("ArrowRight");
  await expect(payablesTab).toBeFocused();
  await expect(page.getByText("Abay Supplies PLC")).toBeVisible();
  await page.keyboard.press("ArrowRight");
  await expect(auditTab).toBeFocused();
  await expect(page.getByText("Changed member role")).toBeVisible();
  await page.keyboard.press("ArrowLeft");
  await expect(payablesTab).toBeFocused();

  // Accounting trust, Security, Peachtree, Roadmap, CTA band
  await expect(
    page.getByRole("navigation", { name: "Primary" }).getByRole("link", {
      name: "About",
    }),
  ).toBeVisible();
  await expect(page.locator("#about-preview")).toBeVisible();

  await expect(
    page.getByRole("heading", { name: "Debits equal credits. Always." }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Your data stays yours." }),
  ).toBeVisible();
  await expect(
    page.getByText("Passwords stored with Argon2id hashing."),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Moving from Peachtree?" }),
  ).toBeVisible();
  await expect(page.locator("#roadmap").getByRole("article")).toHaveCount(3);
  await expect(
    page.getByRole("heading", { name: "Ready to see your books clearly?" }),
  ).toBeVisible();

  // FAQ accordion: one open at a time, keyboard operable
  const faq = page.locator("#faq");
  const firstQ = faq.getByRole("button", { name: "Who is it for?" });
  const secondQ = faq.getByRole("button", { name: "How do I get access?" });
  await expect(firstQ).toHaveAttribute("aria-expanded", "true");
  await expect(secondQ).toHaveAttribute("aria-expanded", "false");
  await secondQ.focus();
  await page.keyboard.press("Enter");
  await expect(firstQ).toHaveAttribute("aria-expanded", "false");
  await expect(secondQ).toHaveAttribute("aria-expanded", "true");

  for (const width of [360, 768, 1280, 1920]) {
    await page.setViewportSize({ width, height: 900 });
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow, `horizontal overflow at ${width}px`).toBe(false);
  }

  expect(consoleErrors).toEqual([]);
});

test("renders Step W.5 inner pages with unique metadata and honest content", async ({
  page,
}) => {
  const consoleErrors: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") consoleErrors.push(msg.text());
  });
  page.on("pageerror", (err) => consoleErrors.push(err.message));

  await page.emulateMedia({ reducedMotion: "reduce" });
  const titles = new Set<string>();
  const descriptions = new Set<string>();

  for (const route of publicRoutes) {
    await page.goto(route.path);
    const title = await page.title();
    const description = await page
      .locator('meta[name="description"]')
      .getAttribute("content");
    expect(title).toBeTruthy();
    expect(description).toBeTruthy();
    titles.add(title);
    descriptions.add(description ?? "");
  }
  expect(titles.size).toBe(publicRoutes.length);
  expect(descriptions.size).toBe(publicRoutes.length);

  // Features page: all 7 areas
  await page.goto("/features");
  for (const areaId of [
    "#accounting-core",
    "#receivables",
    "#payables",
    "#tax",
    "#controls-audit",
    "#team-roles",
    "#imports-pdfs",
  ]) {
    await expect(page.locator(areaId)).toBeVisible();
  }

  // Pricing page: Early access, no prices, Coming soon list, FAQ
  await page.goto("/pricing");
  await expect(
    page.getByRole("heading", { name: "Early access to Mizan" }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "What is included today" }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Coming soon" }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Pricing FAQ" }),
  ).toBeVisible();

  // About page: 3 principles
  await page.goto("/about");
  await expect(
    page.getByRole("heading", { name: "Accountability", exact: true }),
  ).toBeVisible();
  await expect(page.getByRole("heading", { name: "Accuracy" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Simplicity" })).toBeVisible();

  // Contact page: mailto link + form
  await page.goto("/contact");
  await expect(page.locator('main a[href^="mailto:"]').first()).toBeVisible();
  await expect(page.getByLabel("Your name")).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Open email draft" }),
  ).toBeVisible();

  expect(consoleErrors).toEqual([]);
});

test("meets Step W.6 SEO, icon, OG image, 404, and 1024/1440 responsive checks", async ({
  page,
  request,
}) => {
  const consoleErrors: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") consoleErrors.push(msg.text());
  });
  page.on("pageerror", (err) => consoleErrors.push(err.message));

  await page.emulateMedia({ reducedMotion: "reduce" });

  // Canonical links across all public routes
  for (const route of publicRoutes) {
    await page.goto(route.path);
    const canonical = await page
      .locator('link[rel="canonical"]')
      .getAttribute("href");
    expect(canonical, `canonical for ${route.path}`).toBeTruthy();
    if (route.path !== "/") {
      expect(canonical).toContain(route.path);
    }
  }

  // Organization structured data on /
  await page.goto("/");
  const ldJson = await page
    .locator('script[type="application/ld+json"]')
    .first()
    .textContent();
  expect(ldJson).toBeTruthy();
  const parsed = JSON.parse(ldJson ?? "{}");
  expect(parsed["@type"]).toBe("Organization");
  expect(parsed.name).toBe("Mizan");

  // Responsive overflow pass at 360, 768, 1024, 1440, 1920
  for (const width of [360, 768, 1024, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 });
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow, `horizontal overflow at ${width}px`).toBe(false);
  }

  // SEO assets: icon, apple-icon, and resolved OG/Twitter images
  for (const assetPath of ["/icon.svg", "/apple-icon"]) {
    const response = await request.get(assetPath);
    expect(response.status(), assetPath).toBe(200);
  }
  const ogImage = await page
    .locator('meta[property="og:image"]')
    .getAttribute("content");
  const twitterImage = await page
    .locator('meta[name="twitter:image"]')
    .getAttribute("content");
  expect(ogImage).toBeTruthy();
  expect(twitterImage).toBeTruthy();
  for (const imageUrl of [ogImage!, twitterImage!]) {
    const parsedUrl = new URL(imageUrl);
    const response = await request.get(parsedUrl.pathname);
    expect(response.status(), parsedUrl.pathname).toBe(200);
  }

  expect(consoleErrors).toEqual([]);

  // Styled 404 page (navigation intentionally logs a browser 404 console error)
  const missing = await page.goto("/this-page-does-not-exist");
  expect(missing?.status()).toBe(404);
  await expect(
    page.getByRole("heading", { level: 1, name: "Page not found" }),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: "Back to home" })).toBeVisible();
});
