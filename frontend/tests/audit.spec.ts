import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("audit log displays workspace mutations, supports filtering, and passes accessibility checks", async ({
  page,
}) => {
  const suffix = Date.now();
  const email = `audit-e2e-${suffix}@example.com`;
  const slug = `audit-org-${suffix}`;
  const updatedSlug = `${slug}-v2`;

  await page.goto("/register/");
  await page.getByLabel(/Full name/i).fill("Audit Owner");
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Password/i).fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/account\/?$/);

  await page.getByRole("link", { name: "Workspaces" }).click();
  await page.getByLabel(/Workspace name/i).fill("Audit Org");
  await page.getByLabel(/Workspace slug/i).fill(slug);
  await page.getByRole("button", { name: "Create workspace" }).click();
  await expect(page.getByText(slug)).toBeVisible();

  await page.getByRole("link", { name: "Workspace settings" }).click();
  await page.getByLabel(/Workspace slug/i).fill(updatedSlug);
  await page.getByRole("button", { name: "Save settings" }).click();
  await expect(page.getByText("Workspace settings updated")).toBeVisible();

  await page.getByRole("link", { name: "Audit log" }).click();
  await expect(page).toHaveURL(/\/workspaces\/audit\/?$/);
  await expect(page.getByText("workspace.create")).toBeVisible();
  await expect(page.getByText("workspace.update")).toBeVisible();
  // Ensure sensitive password or email never renders in the audit log table.
  await expect(page.getByText(email)).not.toBeVisible();

  await page.waitForTimeout(250);
  const auditAxe = await new AxeBuilder({ page }).analyze();
  expect(auditAxe.violations).toEqual([]);

  await page.getByLabel(/Action contains/i).fill("workspace.update");
  await page.getByRole("button", { name: "Apply filters" }).click();
  await expect(page.getByText("workspace.update")).toBeVisible();
  await expect(page.getByText("workspace.create")).not.toBeVisible();

  await page.getByRole("button", { name: "Reset" }).click();
  await expect(page.getByText("workspace.create")).toBeVisible();
});
