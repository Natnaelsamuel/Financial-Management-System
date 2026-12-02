import { expect, test } from "@playwright/test";

test("the application shell loads", async ({ page }) => {
  await page.goto("/");
  await expect(
    page.getByRole("heading", {
      name: "Financial Management System",
      level: 1,
    }),
  ).toBeVisible();
});
