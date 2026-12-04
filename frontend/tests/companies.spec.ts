import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("company CRUD, filtering, detail view, and accessibility checks pass E2E", async ({
  page,
}) => {
  const suffix = Date.now();
  const email = `comp-e2e-${suffix}@example.com`;
  const slug = `comp-org-${suffix}`;

  await page.goto("/register/");
  await page.getByLabel(/Full name/i).fill("Company Owner");
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Password/i).fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/account\/?$/);

  await page.getByRole("link", { name: "Workspaces" }).click();
  await page.getByLabel(/Workspace name/i).fill("Company Org");
  await page.getByLabel(/Workspace slug/i).fill(slug);
  await page.getByRole("button", { name: "Create workspace" }).click();
  await expect(page.getByText(slug)).toBeVisible();

  // Navigate to Companies.
  await page.getByRole("link", { name: "Companies" }).click();
  await expect(page).toHaveURL(/\/companies\/?$/);

  // Create two companies.
  await page.getByLabel(/Company name/i).fill("Acme Cloud");
  await page.getByLabel("Industry", { exact: true }).fill("Software");
  await page.getByLabel(/Website/i).fill("https://acme-cloud.example.com");
  await page.getByLabel(/Contact email/i).fill("info@acme-cloud.example.com");
  await page.getByLabel(/Phone/i).fill("+1-555-0101");
  await page.getByLabel(/Address/i).fill("100 Cloud Ave");
  await page.getByRole("button", { name: "Create company" }).click();
  await expect(page.getByText("Created Acme Cloud")).toBeVisible();

  await page.getByLabel(/Company name/i).fill("Beta Foods");
  await page.getByLabel("Industry", { exact: true }).fill("Retail");
  await page.getByRole("button", { name: "Create company" }).click();
  await expect(page.getByText("Created Beta Foods")).toBeVisible();

  await page.waitForTimeout(250);
  const companiesAxe = await new AxeBuilder({ page }).analyze();
  expect(companiesAxe.violations).toEqual([]);

  // View details of Acme Cloud, then close the detail card.
  await page.getByRole("button", { name: "View Acme Cloud" }).click();
  await expect(page.getByText("100 Cloud Ave")).toBeVisible();
  await page.getByText("Close", { exact: true }).click();

  // Search and filter by industry.
  await page.getByLabel(/Search companies/i).fill("Beta");
  await page.getByLabel(/Industry filter/i).fill("Retail");
  await page.getByRole("button", { name: "Apply" }).click();
  await expect(
    page.getByRole("rowheader", { name: "Beta Foods" }),
  ).toBeVisible();
  await expect(
    page.getByRole("rowheader", { name: "Acme Cloud" }),
  ).not.toBeVisible();

  // Reset filters and edit Beta Foods -> Beta Retail Group.
  await page.getByRole("button", { name: "Reset" }).click();
  await expect(
    page.getByRole("rowheader", { name: "Acme Cloud" }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Edit Beta Foods" }).click();
  await page.getByLabel(/Company name/i).fill("Beta Retail Group");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Updated Beta Retail Group")).toBeVisible();
  await expect(
    page.getByRole("rowheader", { name: "Beta Retail Group" }),
  ).toBeVisible();

  // Delete Acme Cloud via confirmation dialog.
  await page.getByRole("button", { name: "Delete Acme Cloud" }).click();
  await page.getByRole("button", { name: "Confirm delete" }).click();
  await expect(page.getByText("Company deleted")).toBeVisible();
  await expect(
    page.getByRole("rowheader", { name: "Acme Cloud" }),
  ).not.toBeVisible();

  // Confirm company events appear on Audit log.
  await page.getByRole("link", { name: "Audit log" }).click();
  await expect(page.getByText("company.create").first()).toBeVisible();
  await expect(page.getByText("company.update").first()).toBeVisible();
  await expect(page.getByText("company.delete").first()).toBeVisible();
});
