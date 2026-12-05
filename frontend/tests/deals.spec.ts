import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("deal pipeline CRUD, Kanban stage transitions, KPIs, history, filtering, and accessibility pass E2E", async ({
  page,
}) => {
  const suffix = Date.now();
  const email = `dl-e2e-${suffix}@example.com`;
  const slug = `dl-org-${suffix}`;

  await page.goto("/register/");
  await page.getByLabel(/Full name/i).fill("Pipeline Owner");
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Password/i).fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/account\/?$/);

  await page.getByRole("link", { name: "Workspaces" }).click();
  await page.getByLabel(/Workspace name/i).fill("Pipeline Org");
  await page.getByLabel(/Workspace slug/i).fill(slug);
  await page.getByRole("button", { name: "Create workspace" }).click();
  await expect(page.getByText(slug)).toBeVisible();

  // Create company and contact to associate with deals.
  await page.getByRole("link", { name: "Companies" }).click();
  await page.getByLabel(/Company name/i).fill("Northstar Systems");
  await page.getByRole("button", { name: "Create company" }).click();
  await expect(page.getByText("Created Northstar Systems")).toBeVisible();

  await page.getByRole("link", { name: "Contacts" }).click();
  await page.getByRole("textbox", { name: /First name/i }).fill("Grace");
  await page.getByRole("textbox", { name: /Last name/i }).fill("Hopper");
  await page.getByRole("button", { name: "Contact company" }).click();
  await page.getByRole("option", { name: "Northstar Systems" }).click();
  await page.getByRole("button", { name: "Create contact" }).click();
  await expect(page.getByText("Created Grace Hopper")).toBeVisible();

  // Navigate to Deals.
  await page.getByRole("link", { name: "Deals" }).click();
  await expect(page).toHaveURL(/\/deals\/?$/);

  // Create first deal associated with company, contact, and owner.
  await page
    .getByRole("textbox", { name: /Deal title/i })
    .fill("Enterprise License");
  await page.getByRole("textbox", { name: /Deal value/i }).fill("5000.00");
  await page.getByLabel(/Expected close date/i).fill("2026-12-31");
  await page.getByRole("button", { name: "Deal company" }).click();
  await page.getByRole("option", { name: "Northstar Systems" }).click();
  await page.getByRole("button", { name: "Deal contact" }).click();
  await page.getByRole("option", { name: "Grace Hopper" }).click();
  await page.getByRole("button", { name: "Create deal" }).click();
  await expect(page.getByText('Created "Enterprise License"')).toBeVisible();

  // Create second deal directly in LOST stage for KPI conversion validation.
  await page.getByRole("textbox", { name: /Deal title/i }).fill("Lost Trial");
  await page.getByRole("textbox", { name: /Deal value/i }).fill("1000.00");
  await page.getByRole("button", { name: "Deal pipeline stage" }).click();
  await page.getByRole("option", { name: "Lost" }).click();
  await page.getByRole("button", { name: "Create deal" }).click();
  await expect(page.getByText('Created "Lost Trial"')).toBeVisible();

  await page.waitForTimeout(250);
  const listAxe = await new AxeBuilder({ page }).analyze();
  expect(listAxe.violations).toEqual([]);

  // Switch to Kanban view, transition Enterprise License NEW -> WON, verify KPIs.
  await page.getByRole("button", { name: "Kanban view" }).click();
  await expect(page.getByLabel("Sales pipeline Kanban board")).toBeVisible();

  await page.waitForTimeout(250);
  const kanbanAxe = await new AxeBuilder({ page }).analyze();
  expect(kanbanAxe.violations).toEqual([]);

  await page
    .getByRole("button", { name: "Move Enterprise License stage" })
    .click();
  await page.getByRole("option", { name: "Won" }).click();
  await expect(
    page.getByText('Moved "Enterprise License" to WON'),
  ).toBeVisible();

  await expect(page.getByText("$6,000.00")).toBeVisible();
  await expect(page.getByText("50.0%")).toBeVisible();

  // Inspect deal detail & stage history timeline, then close detail card.
  await page.getByRole("button", { name: "View Enterprise License" }).click();
  await expect(
    page.getByRole("heading", { level: 2, name: "Enterprise License" }),
  ).toBeVisible();
  await expect(page.getByText("New -> Won")).toBeVisible();
  await page.getByText("Close", { exact: true }).click();

  // Switch back to List view, filter by WON, reset, edit Lost Trial, delete Lost Trial.
  await page.getByRole("button", { name: "List view" }).click();
  await page.getByRole("button", { name: "Filter deals by stage" }).click();
  await page.getByRole("option", { name: "Won" }).click();
  await page.getByRole("button", { name: "Apply" }).click();
  await expect(
    page.getByRole("rowheader", { name: "Enterprise License" }),
  ).toBeVisible();
  await expect(
    page.getByRole("rowheader", { name: "Lost Trial" }),
  ).not.toBeVisible();

  await page.getByRole("button", { name: "Reset" }).click();
  await expect(
    page.getByRole("rowheader", { name: "Lost Trial" }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Edit Lost Trial" }).click();
  await page.getByRole("textbox", { name: /Deal value/i }).fill("1200.00");
  await page.getByRole("button", { name: "Save deal" }).click();
  await expect(page.getByText('Updated "Lost Trial"')).toBeVisible();

  await page.getByRole("button", { name: "Delete Lost Trial" }).click();
  await page.getByRole("button", { name: "Confirm delete" }).click();
  await expect(page.getByText("Deal deleted")).toBeVisible();

  // Confirm deal events appear in Audit log.
  await page.getByRole("link", { name: "Audit log" }).click();
  await expect(page.getByText("deal.create").first()).toBeVisible();
  await expect(page.getByText("deal.stage_change").first()).toBeVisible();
  await expect(page.getByText("deal.update").first()).toBeVisible();
  await expect(page.getByText("deal.delete").first()).toBeVisible();
});
