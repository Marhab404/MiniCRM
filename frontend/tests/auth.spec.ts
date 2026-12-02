import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("full authentication and account management flow passes E2E and accessibility checks", async ({
  page,
}) => {
  const email = `e2e-${Date.now()}@example.com`;

  // Unauthenticated access to /account redirects to /login
  await page.goto("/account/");
  await expect(page).toHaveURL(/\/login\/?$/);
  await expect(
    page.getByRole("heading", { level: 1, name: "Sign in" }),
  ).toBeVisible();
  await page.waitForTimeout(250);

  const loginAxe = await new AxeBuilder({ page }).analyze();
  expect(loginAxe.violations).toEqual([]);

  // Navigate to registration and create an account
  await page.getByRole("link", { name: "Create an account" }).click();
  await expect(page).toHaveURL(/\/register\/?$/);
  await expect(
    page.getByRole("heading", { level: 1, name: "Create account" }),
  ).toBeVisible();
  await page.waitForTimeout(250);

  const registerAxe = await new AxeBuilder({ page }).analyze();
  expect(registerAxe.violations).toEqual([]);

  await page.getByLabel(/Full name/i).fill("E2E User");
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Password/i).fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();

  // Redirects to protected /account
  await expect(page).toHaveURL(/\/account\/?$/);
  await expect(page.getByRole("heading", { name: "Account" })).toBeVisible();
  await expect(page.getByLabel(/Full name/i)).toHaveValue("E2E User");
  await page.waitForTimeout(250);

  const accountAxe = await new AxeBuilder({ page }).analyze();
  expect(accountAxe.violations).toEqual([]);

  // Update profile
  await page.getByLabel(/Full name/i).fill("E2E Updated");
  await page.getByRole("button", { name: "Save profile" }).click();
  await expect(page.getByText("Profile updated")).toBeVisible();

  // Reload to verify persisted server state & HttpOnly session cookie
  await page.reload();
  await expect(page.getByLabel(/Full name/i)).toHaveValue("E2E Updated");

  // Change password
  await page.getByLabel(/Current password/i).fill("password123");
  await page.getByLabel(/New password/i).fill("newpassword456");
  await page.getByRole("button", { name: "Update password" }).click();
  await expect(page.getByText("Password updated")).toBeVisible();

  // Sign out
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/login\/?$/);

  // Sign in with the new password
  await page.getByRole("textbox", { name: /Email/i }).fill(email);
  await page.getByRole("textbox", { name: /Password/i }).fill("newpassword456");
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(page).toHaveURL(/\/account\/?$/);
  await expect(page.getByLabel(/Full name/i)).toHaveValue("E2E Updated");
});
