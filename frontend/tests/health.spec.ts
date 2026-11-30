import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("home page renders backend health status and passes accessibility checks", async ({
  page,
}) => {
  await page.goto("/");

  await expect(page.getByRole("heading", { name: "MiniCRM" })).toBeVisible();
  await expect(page.getByText("minicrm-api")).toBeVisible();
  await expect(page.getByText("OK", { exact: true })).toBeVisible();

  const axeResults = await new AxeBuilder({ page }).analyze();
  expect(axeResults.violations).toEqual([]);
});
