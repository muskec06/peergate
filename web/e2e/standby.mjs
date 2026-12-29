// Opens the page "Backups" of the console in a real browser and waits until it says
// that the standby is ready. The password comes from standard input. Used by
// scripts/standby-test.sh.
//   node e2e/standby.mjs URL USER
import { readFileSync } from "node:fs";
import { chromium } from "playwright-core";

const [url, user] = process.argv.slice(2);
const password = readFileSync(0, "utf8").trim();
const path = process.env.CHROMIUM ?? "";
const browser = await chromium.launch(path ? { executablePath: path } : { channel: "chrome" });
try {
  const page = await browser.newPage({ locale: "en-GB" });
  page.setDefaultTimeout(15_000);
  await page.goto(url);
  await page.getByLabel("User name").fill(user);
  await page.getByLabel("Password").fill(password);
  await page.keyboard.press("Enter");
  await page.getByRole("link", { name: "Backups", exact: true }).click();
  await page.getByText("The standby looks ready to take over.").waitFor();
} finally {
  await browser.close();
}
