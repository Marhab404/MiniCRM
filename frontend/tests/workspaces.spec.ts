import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("multi-tenant workspace creation, switching, and settings flow passes E2E and accessibility checks", async ({
  page,
}) => {
  const suffix = Date.now();
  const email = `ws-e2e-${suffix}@example.com`;
  const slug1 = `acme-${suffix}`;
  const slug2 = `beta-${suffix}`;
  const slug1Updated = `acme-updated-${suffix}`;

  // Register a user first
  await page.goto("/register/");
  await page.getByLabel(/Full name/i).fill("Workspace Owner");
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Password/i).fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/account\/?$/);

  // Navigate to Workspaces
  await page.getByRole("link", { name: "Workspaces" }).click();
  await expect(page).toHaveURL(/\/workspaces\/?$/);
  await expect(page.getByText("No workspaces yet")).toBeVisible();

  // Create first workspace
  await page.getByLabel(/Workspace name/i).fill("Acme Corp");
  await page.getByLabel(/Workspace slug/i).fill(slug1);
  await page.getByRole("button", { name: "Create workspace" }).click();

  await expect(page.getByText(slug1)).toBeVisible();
  await expect(page.getByText("ADMIN", { exact: true })).toBeVisible();
  await expect(page.getByText("Active", { exact: true })).toBeVisible();

  // Create second workspace
  await page.getByLabel(/Workspace name/i).fill("Beta Labs");
  await page.getByLabel(/Workspace slug/i).fill(slug2);
  await page.getByRole("button", { name: "Create workspace" }).click();
  await expect(page.getByText(slug2)).toBeVisible();

  await page.waitForTimeout(250);
  const workspacesAxe = await new AxeBuilder({ page }).analyze();
  expect(workspacesAxe.violations).toEqual([]);

  // Switch back to Acme Corp via the list Switch button
  await page.getByRole("button", { name: "Switch" }).first().click();
  await expect(page.getByText("Switched to Acme Corp")).toBeVisible();

  // Open Workspace settings and update Acme Corp
  await page.getByRole("link", { name: "Workspace settings" }).click();
  await expect(page).toHaveURL(/\/workspaces\/settings\/?$/);
  await expect(page.getByLabel(/Workspace name/i)).toHaveValue("Acme Corp");

  await page.waitForTimeout(250);
  const settingsAxe = await new AxeBuilder({ page }).analyze();
  expect(settingsAxe.violations).toEqual([]);

  await page.getByLabel(/Workspace name/i).fill("Acme Updated");
  await page.getByLabel(/Workspace slug/i).fill(slug1Updated);
  await page.getByRole("button", { name: "Save settings" }).click();
  await expect(page.getByText("Workspace settings updated")).toBeVisible();

  // Reload to verify HttpOnly tenant cookie persistence and updated settings
  await page.reload();
  await expect(page.getByLabel(/Workspace name/i)).toHaveValue("Acme Updated");
  await expect(page.getByLabel(/Workspace slug/i)).toHaveValue(slug1Updated);
});
