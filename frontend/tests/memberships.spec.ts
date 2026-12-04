import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("membership management and RBAC lifecycle passes E2E and accessibility checks", async ({
  browser,
}) => {
  const suffix = Date.now();
  const adminEmail = `rbac-admin-${suffix}@example.com`;
  const memberEmail = `rbac-bob-${suffix}@example.com`;
  const wsSlug = `rbac-org-${suffix}`;

  const bobContext = await browser.newContext();
  const bobPage = await bobContext.newPage();

  // Register second user (Bob) first so he exists in users table.
  await bobPage.goto("/register/");
  await bobPage.getByLabel(/Full name/i).fill("Bob Member");
  await bobPage.getByLabel(/Email/i).fill(memberEmail);
  await bobPage.getByLabel(/Password/i).fill("password123");
  await bobPage.getByRole("button", { name: "Create account" }).click();
  await expect(bobPage).toHaveURL(/\/account\/?$/);

  const adminContext = await browser.newContext();
  const adminPage = await adminContext.newPage();

  // Register Admin and create workspace.
  await adminPage.goto("/register/");
  await adminPage.getByLabel(/Full name/i).fill("Alice Admin");
  await adminPage.getByLabel(/Email/i).fill(adminEmail);
  await adminPage.getByLabel(/Password/i).fill("password123");
  await adminPage.getByRole("button", { name: "Create account" }).click();
  await expect(adminPage).toHaveURL(/\/account\/?$/);

  await adminPage.getByRole("link", { name: "Workspaces" }).click();
  await adminPage.getByLabel(/Workspace name/i).fill("RBAC Org");
  await adminPage.getByLabel(/Workspace slug/i).fill(wsSlug);
  await adminPage.getByRole("button", { name: "Create workspace" }).click();
  await expect(adminPage.getByText(wsSlug)).toBeVisible();

  // Open Members page as ADMIN, verify initial state & axe-core compliance.
  await adminPage.getByRole("link", { name: "Members" }).click();
  await expect(adminPage).toHaveURL(/\/workspaces\/members\/?$/);
  await expect(adminPage.getByText("Alice Admin")).toBeVisible();
  await expect(
    adminPage.getByRole("button", { name: "Remove Alice Admin" }),
  ).toBeDisabled();

  await adminPage.waitForTimeout(250);
  const membersAxe = await new AxeBuilder({ page: adminPage }).analyze();
  expect(membersAxe.violations).toEqual([]);

  // Add Bob as MANAGER.
  await adminPage.getByLabel(/User email/i).fill(memberEmail);
  await adminPage.getByRole("button", { name: "Member role" }).click();
  await adminPage.getByRole("option", { name: "MANAGER" }).click();
  await adminPage.getByRole("button", { name: "Add member" }).click();

  await expect(
    adminPage.getByRole("heading", { name: "Bob Member" }),
  ).toBeVisible();
  await expect(
    adminPage.getByRole("button", { name: "Role for Bob Member" }),
  ).toContainText("MANAGER");

  // Bob selects RBAC Org and verifies read-only MANAGER access on Members page.
  await bobPage.goto("/workspaces/");
  await expect(
    bobPage.getByRole("heading", { name: "RBAC Org" }),
  ).toBeVisible();
  await bobPage.getByRole("button", { name: "Switch" }).click();
  await expect(bobPage.getByText("Switched to RBAC Org")).toBeVisible();

  await bobPage.getByRole("link", { name: "Members" }).click();
  await expect(bobPage).toHaveURL(/\/workspaces\/members\/?$/);
  await expect(
    bobPage.getByRole("heading", { name: "Alice Admin" }),
  ).toBeVisible();
  await expect(bobPage.getByText(/You have MANAGER access/)).toBeVisible();
  await expect(bobPage.getByText("Add workspace member")).not.toBeVisible();

  // Admin changes Bob's role to MEMBER; Bob sees restricted access after refresh.
  await adminPage.getByRole("button", { name: "Role for Bob Member" }).click();
  await adminPage.getByRole("option", { name: "MEMBER" }).click();
  await expect(adminPage.getByText("Bob Member is now MEMBER")).toBeVisible();

  await bobPage.reload();
  await expect(bobPage.getByText("Restricted access")).toBeVisible();

  // Admin removes Bob via confirmation dialog.
  await adminPage.getByRole("button", { name: "Remove Bob Member" }).click();
  await adminPage.getByRole("button", { name: "Confirm removal" }).click();
  await expect(adminPage.getByText("Member removed")).toBeVisible();
  await expect(
    adminPage.getByRole("heading", { name: "Bob Member" }),
  ).not.toBeVisible();

  await bobContext.close();
  await adminContext.close();
});
