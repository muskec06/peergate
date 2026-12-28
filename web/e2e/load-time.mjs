// Measures how long the console takes to show its lists. The password comes from
// standard input. Used by scripts/load-test.sh.
//   node e2e/load-time.mjs URL USER DEVICE
import { readFileSync } from "node:fs";
import { chromium } from "playwright-core";

const [url, user, device] = process.argv.slice(2);
const password = readFileSync(0, "utf8").trim();
const path = process.env.CHROMIUM ?? "";
const browser = await chromium.launch(path ? { executablePath: path } : { channel: "chrome" });
try {
  const page = await browser.newPage({ locale: "en-GB" });
  const measure = async (what, act, seen) => {
    const start = performance.now();
    await act();
    await seen.waitFor({ timeout: 30_000 });
    console.log(`console  ${what.padEnd(34)} ${(performance.now() - start).toFixed(0).padStart(6)} ms`);
  };
  await measure("first page", () => page.goto(url), page.getByLabel("User name"));
  await page.getByLabel("User name").fill(user);
  await page.getByLabel("Password").fill(password);
  await measure("login and overview", () => page.keyboard.press("Enter"), page.getByRole("link", { name: "Sites", exact: true }));
  const rows = page.locator("tbody tr");
  await measure("sites", () => page.getByRole("link", { name: "Sites", exact: true }).click(), rows.filter({ hasText: "Plant 001" }));
  await measure("devices", () => page.getByRole("link", { name: "Devices", exact: true }).click(), rows.filter({ hasText: "load-1" }).first());
  await measure("a search for one device", () => page.getByRole("searchbox").fill(device), page.locator("tbody:has(tr:only-child)"));
  await measure("a device", () => rows.first().getByRole("link").first().click(), page.getByRole("heading", { name: device }));
} finally {
  await browser.close();
}
