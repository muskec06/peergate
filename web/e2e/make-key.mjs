// Makes a key for the gateway of a site in a real browser and revokes it. Prints
// the key. The password comes from standard input. Used by scripts/serve-test.sh.
//   node e2e/make-key.mjs URL USER SITE
import { readFileSync } from "node:fs";
import { chromium } from "playwright-core";

const [url, user, site] = process.argv.slice(2);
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
  await page.getByRole("link", { name: "Add a device" }).click();
  await page.getByLabel("What do you add?").selectOption("gateway");
  await page.locator("select[name=id]").selectOption(site);
  await page.getByRole("button", { name: "Make the key" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByText(`Gateway of the site ${site}`).waitFor();
  await dialog.getByRole("button", { name: "Make the key" }).click();
  const secret = (await page.locator("output.secret").textContent()) ?? "";
  if (!/^[0-9A-F-]{36}$/.test(secret)) throw new Error("this is not a key");
  const kept = await page.evaluate(() => location.href + JSON.stringify(history.state) + JSON.stringify({ ...localStorage, ...sessionStorage }));
  if (kept.includes(secret)) throw new Error("the browser keeps the key");
  await page.reload();
  await page.getByRole("heading", { name: "Keys" }).waitFor();
  if ((await page.content()).includes(secret)) throw new Error("the key is shown again");
  // Of this test may be left from an earlier run that was interrupted.
  const revoke = page.getByRole("row").filter({ hasText: `by ${user}` }).getByRole("button", { name: "Revoke" });
  for (let left = await revoke.count(); left > 0; left--) {
    await revoke.first().click();
    await dialog.getByRole("button", { name: "Revoke" }).click();
    await dialog.waitFor({ state: "detached" });
    const end = Date.now() + 15_000;
    while ((await revoke.count()) >= left) {
      if (Date.now() > end) throw new Error("the key is still valid");
      await page.waitForTimeout(100);
    }
  }
  console.log(secret);
} finally {
  await browser.close();
}
