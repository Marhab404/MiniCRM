import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("contact CRUD, company association, filtering, detail view, and accessibility checks pass E2E", async ({
  page,
}) => {
  const suffix = Date.now();
  const email = `ct-e2e-${suffix}@example.com`;
  const slug = `ct-org-${suffix}`;

  await page.goto("/register/");
  await page.getByLabel(/Full name/i).fill("Contact Owner");
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Password/i).fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/account\/?$/);

  await page.getByRole("link", { name: "Workspaces" }).click();
  await page.getByLabel(/Workspace name/i).fill("Contact Org");
  await page.getByLabel(/Workspace slug/i).fill(slug);
  await page.getByRole("button", { name: "Create workspace" }).click();
  await expect(page.getByText(slug)).toBeVisible();

  // Create a company first so contacts can associate with it.
  await page.getByRole("link", { name: "Companies" }).click();
  await page.getByLabel(/Company name/i).fill("Orbit Labs");
  await page.getByRole("button", { name: "Create company" }).click();
  await expect(page.getByText("Created Orbit Labs")).toBeVisible();

  // Navigate to Contacts.
  await page.getByRole("link", { name: "Contacts" }).click();
  await expect(page).toHaveURL(/\/contacts\/?$/);

  // Create contact associated with Orbit Labs.
  await page.getByRole("textbox", { name: /First name/i }).fill("Ada");
  await page.getByRole("textbox", { name: /Last name/i }).fill("Lovelace");
  await page
    .getByRole("textbox", { name: /Email/i })
    .fill("ada@orbit.example.com");
  await page.getByRole("textbox", { name: /Phone/i }).fill("+1-555-0142");
  await page.getByRole("textbox", { name: /Job title/i }).fill("CTO");
  await page.getByRole("button", { name: "Contact company" }).click();
  await page.getByRole("option", { name: "Orbit Labs" }).click();
  await page.getByRole("button", { name: "Create contact" }).click();
  await expect(page.getByText("Created Ada Lovelace")).toBeVisible();

  // Create second standalone contact.
  await page.getByRole("textbox", { name: /First name/i }).fill("Grace");
  await page.getByRole("textbox", { name: /Last name/i }).fill("Hopper");
  await page.getByRole("button", { name: "Create contact" }).click();
  await expect(page.getByText("Created Grace Hopper")).toBeVisible();

  await page.waitForTimeout(250);
  const contactsAxe = await new AxeBuilder({ page }).analyze();
  expect(contactsAxe.violations).toEqual([]);

  // View details of Ada Lovelace, then close detail card cleanly.
  await page.getByRole("button", { name: "View Ada Lovelace" }).click();
  await expect(
    page.getByRole("heading", { level: 2, name: "Ada Lovelace" }),
  ).toBeVisible();
  await expect(
    page.getByRole("definition").filter({ hasText: "+1-555-0142" }),
  ).toBeVisible();
  await page.getByText("Close", { exact: true }).click();

  // Filter by company Orbit Labs -> shows Ada Lovelace only.
  await page
    .getByRole("button", { name: "Filter contacts by company" })
    .click();
  await page.getByRole("option", { name: "Orbit Labs" }).click();
  await page.getByRole("button", { name: "Apply" }).click();
  await expect(
    page.getByRole("rowheader", { name: "Ada Lovelace" }),
  ).toBeVisible();
  await expect(
    page.getByRole("rowheader", { name: "Grace Hopper" }),
  ).not.toBeVisible();

  // Reset filters, edit Ada Lovelace, and delete Grace Hopper.
  await page.getByRole("button", { name: "Reset" }).click();
  await expect(
    page.getByRole("rowheader", { name: "Grace Hopper" }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Edit Ada Lovelace" }).click();
  await page
    .getByRole("textbox", { name: /Job title/i })
    .fill("Chief Scientist");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Updated Ada Lovelace")).toBeVisible();

  await page.getByRole("button", { name: "Delete Grace Hopper" }).click();
  await page.getByRole("button", { name: "Confirm delete" }).click();
  await expect(page.getByText("Contact deleted")).toBeVisible();
  await expect(
    page.getByRole("rowheader", { name: "Grace Hopper" }),
  ).not.toBeVisible();

  // Confirm contact events appear in Audit log.
  await page.getByRole("link", { name: "Audit log" }).click();
  await expect(page.getByText("contact.create").first()).toBeVisible();
  await expect(page.getByText("contact.update").first()).toBeVisible();
  await expect(page.getByText("contact.delete").first()).toBeVisible();
});
