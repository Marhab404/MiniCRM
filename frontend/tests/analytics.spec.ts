import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("analytics dashboard isolates REAL and SIMULATED snapshots, visualizes graph metrics, and passes accessibility checks", async ({
  page,
}) => {
  const suffix = Date.now();
  const email = `analytics-e2e-${suffix}@example.com`;
  const slug = `analytics-org-${suffix}`;

  await page.goto("/register/");
  await page.getByLabel(/Full name/i).fill("Analytics Owner");
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Password/i).fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/account\/?$/);

  await page.getByRole("link", { name: "Workspaces" }).click();
  await page.getByLabel(/Workspace name/i).fill("Analytics Org");
  await page.getByLabel(/Workspace slug/i).fill(slug);
  await page.getByRole("button", { name: "Create workspace" }).click();
  await expect(page.getByText(slug)).toBeVisible();

  await page.getByRole("link", { name: "Analytics" }).click();
  await expect(page).toHaveURL(/\/analytics\/?$/);

  await expect(page.getByText("REAL Workspace Snapshots")).toBeVisible();
  await expect(
    page.getByText("No analytics snapshots exported yet"),
  ).toBeVisible();

  await page.getByRole("button", { name: "Academic Demo (SIMULATED)" }).click();

  await expect(page.getByText("SIMULATED Academic Demo")).toBeVisible();
  await expect(page.getByText("Interactive Tenant Access Graph")).toBeVisible();
  await expect(page.getByText("Windowed Activity Time-Series")).toBeVisible();
  await expect(page.getByText("Graph Anomaly Review Signals")).toBeVisible();

  await page.waitForTimeout(300);
  const analyticsAxe = await new AxeBuilder({ page }).analyze();
  expect(analyticsAxe.violations).toEqual([]);
});
