// Does in the dashboard of NetBird what docs/guide.md and docs/console.md tell a
// person to do there, by the names that they give, so that a new version of the
// dashboard cannot make them wrong unnoticed. The password comes on standard input.
// Usage: node e2e/dashboard.mjs URL ADDRESS USER DIR
import { readFileSync } from "node:fs";
import { chromium } from "playwright-core";

const [url, address, user, dir] = process.argv.slice(2);
const password = readFileSync(0, "utf8").trim();
const host = new URL(url).host;
const path = process.env.CHROMIUM ?? "";
const browser = await chromium.launch({
  ...(path ? { executablePath: path } : { channel: "chrome" }),
  args: [`--host-resolver-rules=MAP ${host} ${address}`, "--no-proxy-server"],
});
// The certificate is checked by the script; here the browser does not know the test CA.
const page = await browser.newPage({ locale: "en-GB", ignoreHTTPSErrors: true, viewport: { width: 1400, height: 1000 } });
page.setDefaultTimeout(10_000);
const button = (name) => page.getByRole("button", { name, exact: true }).first();
const menu = async (name) => {
  await page.getByRole("link", { name, exact: true }).or(button(name)).first().click();
};
let doing = "";
const step = async (name, work) => {
  doing = name;
  await work();
  console.log(`dashboard: ok: ${name}`);
};

try {
  await step("log in, Skip to Dashboard", async () => {
    await page.goto(url);
    await page.locator("input[type=password]").waitFor();
    await page.locator("input").first().fill(user);
    await page.locator("input[type=password]").fill(password);
    await page.keyboard.press("Enter");
    await page.getByText("Skip to Dashboard").click();
    await page.getByRole("heading", { name: /Peers/ }).first().waitFor();
  });
  await step("guide 4.2: Settings, Networks, Network Range", async () => {
    await menu("Settings");
    await page.getByRole("tab", { name: "Networks" }).click();
    await page.getByText("Network Range", { exact: true }).first().waitFor();
  });
  await step("guide 4.3: Users, own user, Access Tokens, Create Access Token", async () => {
    await menu("Users");
    await page.getByText(user).last().click();
    await page.getByRole("tab", { name: "Access Tokens" }).click();
    await button("Create Access Token").click();
    await page.getByRole("dialog").waitFor();
    await page.keyboard.press("Escape");
  });
  await step("guide 5.4: Access Control, Policies, disable the policy Default", async () => {
    await menu("Access Control");
    await menu("Policies");
    const row = page.getByRole("row").filter({ hasText: "Default" });
    const [saved] = await Promise.all([
      page.waitForResponse((r) => r.request().method() === "PUT" && r.url().includes("/api/policies/")),
      row.getByRole("switch").first().click(),
    ]);
    if (!saved.ok()) throw new Error("the policy was not saved");
  });
  await step("console 1: Users, Service Users, a user with the role Auditor", async () => {
    await menu("Users");
    await page.getByRole("tab", { name: "Service Users" }).click();
    await button("Create Service User").click();
    const dialog = page.getByRole("dialog");
    await dialog.waitFor();
    await dialog.getByRole("button", { name: "User", exact: true }).click();
    await page.getByText("Auditor", { exact: true }).first().waitFor();
  });
} catch (e) {
  await page.screenshot({ path: `${dir}/dashboard.png` });
  console.error(`dashboard: FAILED: ${doing}: ${e.message}\nsee ${dir}/dashboard.png`);
  process.exitCode = 1;
} finally {
  await browser.close();
}
