// Watches one site in a real browser, as a person would. Prints a line for each
// of its states, until it was seen in all of them in this order. The password
// comes from standard input. Used by scripts/serve-test.sh.
//   node e2e/watch-site.mjs URL USER SITE STATE...
import { readFileSync } from "node:fs";
import { chromium } from "playwright-core";

const [url, user, site, ...states] = process.argv.slice(2);
const password = readFileSync(0, "utf8").trim();
const path = process.env.CHROMIUM ?? "";
const browser = await chromium.launch(path ? { executablePath: path } : { channel: "chrome" });
try {
  const page = await browser.newPage({ locale: "en-GB" });
  const problems = [];
  page.on("pageerror", (error) => problems.push(String(error)));
  page.on("console", (message) => {
    // The first question, "who am I", is answered with 401. The script restarts
    // peergate meanwhile; a question in that moment finds nobody.
    const expected = /401|net::ERR_(CONNECTION_REFUSED|CONNECTION_RESET|EMPTY_RESPONSE)/;
    if (message.type() === "error" && !expected.test(message.text())) problems.push(message.text());
  });
  await page.goto(url);
  await page.getByLabel("User name").fill(user);
  await page.getByLabel("Password").fill(password);
  await page.keyboard.press("Enter");
  await page.getByRole("link", { name: "Sites", exact: true }).click();
  const row = page.getByRole("row").filter({ hasText: site });
  // Coming back to the tab reads the data again; no need to wait for the interval.
  const back = setInterval(() => void page.evaluate(() => document.dispatchEvent(new Event("visibilitychange"))).catch(() => {}), 1000);
  for (const state of states) {
    await row.getByText(state, { exact: true }).waitFor({ timeout: 90_000 });
    console.log(state);
  }
  clearInterval(back);
  await row.getByRole("link").click();
  await page.getByRole("heading", { name: "Gateways" }).waitFor();
  if (problems.length > 0) throw new Error(problems.join("\n"));
} finally {
  await browser.close();
}
