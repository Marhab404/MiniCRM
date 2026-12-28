import { createRequire } from "node:module";
import fs from "node:fs";
import path from "node:path";

const require = createRequire("/Users/marhab404/Documents/Workspace/MiniCRM/frontend/package.json");
const { chromium } = require("@playwright/test");

const htmlPath = path.resolve("docs/academic/minicrm_academic_report.html");
const pdfPath = path.resolve("docs/academic/minicrm_academic_report.pdf");

const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto(`file://${htmlPath}`, { waitUntil: "networkidle" });
await page.pdf({
  path: pdfPath,
  format: "A4",
  printBackground: true,
  displayHeaderFooter: false,
  margin: { top: "12mm", right: "12mm", bottom: "13mm", left: "12mm" },
});
await browser.close();

const pdfBytes = fs.readFileSync(pdfPath);
const pageMatches = pdfBytes.toString("latin1").match(/\/Type\s*\/Page\b(?!s)/g) ?? [];
console.log(`Generated ${pdfPath} (${pdfBytes.length} bytes, pages=${pageMatches.length})`);
if (pageMatches.length > 10) {
  throw new Error(`Academic report exceeded 10-page limit: ${pageMatches.length} pages`);
}
