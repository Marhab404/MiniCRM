import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("home page renders shell, health status, supports dark mode, and passes accessibility checks", async ({
  page,
}) => {
  await page.goto("/");

  await expect(page.getByRole("heading", { name: "MiniCRM" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Overview" })).toBeVisible();
  await expect(page.getByText("minicrm-api")).toBeVisible();
  await expect(page.getByText("OK", { exact: true })).toBeVisible();

  const lightAxe = await new AxeBuilder({ page }).analyze();
  expect(lightAxe.violations).toEqual([]);

  await page.getByRole("button", { name: "Dark" }).click();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await page.waitForTimeout(300);

  const darkAxe = await new AxeBuilder({ page }).analyze();
  expect(darkAxe.violations).toEqual([]);
});

test("mobile viewport opens navigation drawer cleanly", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await expect(page.getByText("minicrm-api")).toBeVisible();

  await page.getByRole("button", { name: "Open navigation menu" }).click();
  await expect(
    page.getByRole("dialog").getByRole("link", { name: "Overview" }),
  ).toBeVisible();
});
