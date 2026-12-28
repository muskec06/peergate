import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { App } from "./App";
import type { Device, FailoverReport, Rule, Site } from "./api";
import { I18nProvider } from "./i18n";
import { SessionProvider } from "./session";

const source = { synced: new Date(Date.now() - 5000).toISOString(), problem: "" };
const site = (id: string, name: string, state: Site["state"]): Site => ({
  id,
  name,
  state,
  networks: [
    { name: "plant", address: "10.200.1.0/24", enabled: true },
    { name: "plant/inverter-1", address: "10.200.1.11/32", enabled: true },
  ],
  gateways: state === "empty" ? [] : [{ id: "p1", name: `gw-${id}`, connected: state === "up", last_seen: "2026-12-28T09:00:00Z" }],
});
const device: Device = {
  id: "p1",
  name: "gw-konya",
  hostname: "gw",
  ip: "100.92.0.7",
  os: "Linux",
  version: "0.86.0",
  connected: false,
  last_seen: "2026-12-28T09:00:00Z",
  login_expired: false,
  missing: true,
  roles: [],
  gateway_of: ["konya"],
  groups: [],
};
const rule: Rule = {
  name: "pg/access/read-inverters",
  description: "Modbus",
  enabled: true,
  drop: false,
  both_ways: false,
  from: [{ kind: "role", name: "engineers" }],
  to: [{ kind: "site", name: "konya/plant/inverter-1" }],
  protocol: "tcp",
  ports: ["502"],
};
const report: FailoverReport = {
  time: "2026-12-28T09:00:00Z",
  problems: [],
  error: "",
  domain: "netbird.example.com",
  active: true,
  backup: { newest: "2026-12-28T06:15:00Z", size: 2_500_000, count: 9, last_run: "2026-12-28T06:15:00Z", error: "" },
  standby: { name: "relay-2.example.com", last_seen: "2026-12-28T08:30:00Z", copied: "2026-12-28T06:15:00Z", cert_expires: "2027-02-20T00:00:00Z" },
  cert_expires: "2027-02-20T00:00:00Z",
};
const me = { name: "ayse", role: "viewer", version: "test", can: [] as string[] };

type Answer = [status: number, body: unknown] | "offline";

/** A server that answers from a table; what it is asked goes into calls. */
function server(answers: Record<string, Answer>) {
  const calls: string[] = [];
  const all: Record<string, Answer> = {
    "GET me": [200, me],
    "GET status": [200, { source, devices: { total: 2, connected: 1, missing: 1 }, sites: { up: 1, degraded: 0, down: 1, empty: 0 }, problems: 0 }],
    "GET sites": [200, { source, total: 2, items: [site("konya", "Konya", "down"), site("ankara", "Ankara", "up")] }],
    "GET devices": [200, { source, total: 120, items: [device] }],
    "GET sites/konya": [200, { source, site: site("konya", "Konya", "down"), access: [rule] }],
    "GET devices/p1": [200, { source, device, reaches: [rule], reached_by: [], history: [{ time: "2026-12-28T09:00:00Z", connected: false }] }],
    "GET failover": [200, { configured: true, report, run: null }],
    "GET relay": [200, { configured: true, state: { time: "2026-12-28T09:00:00Z", error: "", active: 4 }, months: [{ month: "2026-12", sent: 2.5e9, received: 1e9 }] }],
    ...answers,
  };
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const call = `${init.method} ${url.replace("/api/v1/", "")}`;
    calls.push(call);
    const answer = all[call.split("?")[0] ?? ""] ?? [404, { error: { code: "not_found" } }];
    if (answer === "offline") throw new TypeError("no network");
    return new Response(answer[0] === 204 ? null : JSON.stringify(answer[1]), { status: answer[0] });
  });
  return { calls, all };
}

function open(path = "/", language = "tr") {
  localStorage.setItem("language", language);
  history.replaceState(null, "", path);
  render(
    <I18nProvider>
      <SessionProvider>
        <App />
      </SessionProvider>
    </I18nProvider>,
  );
  return userEvent.setup();
}

const loggedOut: Answer = [401, { error: { code: "not_logged_in" } }];

describe("login", () => {
  it("shows why a login failed and lets the right one in", async () => {
    const { all } = server({ "GET me": loggedOut, "POST login": [401, { error: { code: "login_failed" } }] });
    const user = open();
    await user.type(await screen.findByLabelText("Kullanıcı adı"), "ayse");
    await user.type(screen.getByLabelText("Parola"), "wrong{Enter}");
    expect((await screen.findByRole("alert")).textContent).toBe("Kullanıcı adı veya parola yanlış.");
    expect(screen.getByLabelText<HTMLInputElement>("Parola").value).toBe("");
    all["POST login"] = [200, me];
    await user.type(screen.getByLabelText("Parola"), "right{Enter}");
    expect(await screen.findByRole("heading", { name: "Genel bakış" })).toBeTruthy();
  });

  it("goes back to the login when the session ends", async () => {
    server({ "GET status": loggedOut });
    open();
    expect(await screen.findByText(/Oturumunuz sona erdi/)).toBeTruthy();
  });

  it("logs out", async () => {
    server({ "POST logout": [204, null] });
    const user = open();
    await user.click(await screen.findByText("ayse"));
    await user.click(screen.getByRole("button", { name: "Çıkış yap" }));
    expect(await screen.findByLabelText("Parola")).toBeTruthy();
  });

  it("tells when peergate is away, and tries again", async () => {
    const { all } = server({ "GET me": "offline" });
    const user = open();
    expect(await screen.findByText(/peergate'e ulaşılamıyor/)).toBeTruthy();
    all["GET me"] = [200, me];
    await user.click(screen.getByRole("button", { name: "Yeniden dene" }));
    expect(await screen.findByRole("heading", { name: "Genel bakış" })).toBeTruthy();
  });
});

describe("languages", () => {
  it("changes and keeps the language", async () => {
    server({});
    const user = open();
    await user.click(await screen.findByText("ayse"));
    await user.selectOptions(screen.getByLabelText("Dil"), "en");
    expect(screen.getByRole("heading", { name: "Overview" })).toBeTruthy();
    expect(document.documentElement.lang).toBe("en");
    expect(localStorage.getItem("language")).toBe("en");
  });
});

describe("pages", () => {
  it("shows the sites that need attention first", async () => {
    server({});
    open();
    const table = await screen.findByRole("table", { name: "Dikkat isteyen sahalar" });
    expect(within(table).getByText("Konya")).toBeTruthy();
    expect(within(table).queryByText("Ankara")).toBeNull();
    expect(screen.getByText("Dikkat isteyen 1 saha var.")).toBeTruthy();
  });

  it("warns about old data", async () => {
    server({ "GET status": [200, { source: { ...source, problem: "unreachable" }, devices: { total: 0, connected: 0, missing: 0 }, sites: { up: 1, degraded: 0, down: 0, empty: 0 } }] });
    open();
    expect((await screen.findByRole("alert")).textContent).toMatch(/NetBird sunucusuna ulaşılamıyor.*eski/);
  });

  it("keeps filter, order and page in the address and asks the API for them", async () => {
    const { calls } = server({});
    const user = open("/devices?offset=50");
    await screen.findByText("51–100 / 120");
    await user.click(screen.getByRole("button", { name: "Sonraki" }));
    expect(location.search).toBe("?offset=100");
    await user.selectOptions(screen.getByLabelText("Durum"), "missing");
    expect(location.search).toBe("?state=missing");
    await user.click(screen.getByRole("button", { name: "Cihaz" }));
    expect(location.search).toBe("?state=missing&sort=-name");
    await user.type(screen.getByRole("searchbox"), "gw");
    await waitFor(() => expect(calls.at(-1)).toBe("GET devices?limit=50&state=missing&q=gw&sort=-name"));
    expect(screen.getByRole("columnheader", { name: /Cihaz/ }).getAttribute("aria-sort")).toBe("descending");
  });

  it("leads from a site to its gateway", async () => {
    server({});
    const user = open("/sites/konya", "en");
    expect(await screen.findByText("10.200.1.11")).toBeTruthy();
    const access = screen.getByRole("table", { name: "Who may reach this site" });
    expect(within(access).getByText("role engineers")).toBeTruthy();
    expect(within(access).getByText("TCP 502")).toBeTruthy();
    await user.click(screen.getByRole("link", { name: "gw-konya" }));
    expect(location.pathname).toBe("/devices/p1");
    expect(await screen.findByText("Connection history")).toBeTruthy();
    expect(screen.getByText("Missing")).toBeTruthy();
    expect(screen.getByText("No rule: there is no access.")).toBeTruthy();
    expect(screen.getByText("Lost")).toBeTruthy();
  });

  it("shows that the standby is ready", async () => {
    server({});
    open("/failover");
    expect(await screen.findByText("Yedek sunucu devralmaya hazır görünüyor.")).toBeTruthy();
    expect(screen.getByText("2,5 MB")).toBeTruthy();
    expect(screen.queryByText("Yapılması gerekenler")).toBeNull();
  });

  it("tells what to do about a failed and an old backup", async () => {
    const bad: FailoverReport = { ...report, problems: ["backup_old", "backup_failed"], backup: { ...report.backup, error: "no space left on device" } };
    server({ "GET failover": [200, { configured: true, report: bad }] });
    open("/failover", "en");
    expect(await screen.findByText("Problems to repair: 2")).toBeTruthy();
    expect(screen.getByText(/older than 13 hours/)).toBeTruthy();
    expect(screen.getByText(/The last backup failed/)).toBeTruthy();
    expect(screen.getByText("no space left on device")).toBeTruthy();
    expect(screen.getAllByText(/docs\/deploy\/backup\.md/).length).toBe(2);
  });

  it("shows what goes over the relay", async () => {
    server({});
    open("/");
    expect(await screen.findByText(/Şu an 4 cihazın/)).toBeTruthy();
    expect(screen.getByText("Aralık 2026")).toBeTruthy();
    expect(screen.getByText(/2,5 GB gönderildi, 1 GB alındı/)).toBeTruthy();
  });

  it("makes a key after the password, shows it once and revokes it", async () => {
    const key = { id: "k1", name: "peergate gateway konya by ayse", own: true, state: "valid", used: 0, limit: 1, expires: "2026-12-29T09:00:00Z", groups: [] };
    const { all, calls } = server({
      "GET me": [200, { ...me, role: "operator", can: ["keys"] }],
      "GET keys": [200, { server: "https://netbird.example.com", sites: ["konya"], roles: ["engineers"], keys: [key, { ...key, id: "k2", name: "by hand", own: false }] }],
      "POST keys": [403, { error: { code: "confirm_password" } }],
      "POST confirm": [403, { error: { code: "wrong_password" } }],
      "POST keys/k1/revoke": [200, { ...key, state: "revoked" }],
    });
    const user = open("/");
    await user.click(await screen.findByRole("link", { name: "Cihaz ekle" }));
    await user.selectOptions(await screen.findByLabelText("Ne ekleniyor?"), "gateway");
    await user.selectOptions(screen.getByLabelText("Saha"), "konya");
    await user.click(screen.getByRole("button", { name: "Anahtar oluştur" }));
    expect(calls).not.toContain("POST keys");
    const dialog = within(await screen.findByRole("dialog"));
    expect(dialog.getByText("konya sahasının ağ geçidi")).toBeTruthy();
    await user.click(dialog.getByRole("button", { name: "Anahtar oluştur" }));
    await user.type(await dialog.findByLabelText("Parolanızı yeniden yazın"), "wrong{Enter}");
    expect((await dialog.findByRole("alert")).textContent).toBe("Parola yanlış.");
    all["POST confirm"] = [204, null];
    all["POST keys"] = [201, { secret: "THE-SECRET-KEY", key }];
    await user.type(dialog.getByLabelText("Parolanızı yeniden yazın"), "right{Enter}");
    expect(await screen.findByText("THE-SECRET-KEY")).toBeTruthy();
    expect(location.href + JSON.stringify(history.state) + JSON.stringify({ ...localStorage })).not.toContain("SECRET");
    await user.click(screen.getByRole("button", { name: "Bitti" }));
    expect(screen.queryByText("THE-SECRET-KEY")).toBeNull();
    // Only the one that peergate made can be ended here.
    await user.click(screen.getByRole("button", { name: "İptal et" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "İptal et" }));
    await waitFor(() => expect(calls).toContain("POST keys/k1/revoke"));
  });

  it("offers a viewer no actions, and an operator a backup", async () => {
    const { all } = server({ "POST backup": [202, { by: "ayse", started: "2026-12-28T09:00:00Z", finished: null, failed: false }] });
    const user = open("/failover");
    expect(await screen.findByText("netbird.example.com", { exact: false })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Yedek al" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Cihaz ekle" })).toBeNull();
    cleanup();
    all["GET me"] = [200, { ...me, role: "operator", can: ["backup"] }];
    open("/failover");
    await user.click(await screen.findByRole("button", { name: "Yedek al" }));
    all["GET failover"] = [200, { configured: true, report, run: { by: "ayse", started: "2026-12-28T09:00:00Z", finished: null, failed: false } }];
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Yedek al" }));
    expect(await screen.findByText("Yedek alınıyor (ayse başlattı).")).toBeTruthy();
  });

  it("lists what is wrong and leads to it", async () => {
    const problem = { since: "2026-12-28T09:00:00Z", closed: null, detail: "" };
    const list = {
      open: [
        { ...problem, id: 1, code: "site_down", object: "konya", name: "Konya", severity: "critical" },
        { ...problem, id: 2, code: "netbird_unreadable", object: "", name: "", severity: "critical", detail: "unreachable" },
      ],
      closed: [{ ...problem, id: 3, code: "backup_old", object: "", name: "", severity: "critical", closed: "2026-12-28T10:00:00Z" }],
    };
    server({
      "GET health": [200, list],
      "GET status": [200, { source, devices: { total: 2, connected: 1, missing: 1 }, sites: { up: 1, degraded: 0, down: 1, empty: 0 }, problems: 2 }],
    });
    const user = open("/", "en");
    await user.click(await screen.findByRole("link", { name: "Show problems" }));
    expect(await screen.findByText("Open problems: 2")).toBeTruthy();
    expect(screen.getByText(/The NetBird server cannot be reached/)).toBeTruthy();
    expect(screen.getByText(/older than 13 hours/)).toBeTruthy();
    await user.click(screen.getByRole("link", { name: "Details" }));
    expect(location.pathname).toBe("/sites/konya");
  });

  it("tells how to see backups if peergate runs elsewhere", async () => {
    server({ "GET failover": [200, { configured: false, report: null }] });
    open("/failover");
    expect(await screen.findByText(/--dir/)).toBeTruthy();
  });

  it("knows what does not exist", async () => {
    server({});
    open("/devices/none");
    expect((await screen.findByRole("alert")).textContent).toMatch(/bulunamadı/);
  });

  it.each(["/nothing", "/sites/a/b"])("has no page %s", async (path) => {
    server({});
    open(path);
    expect(await screen.findByText("Böyle bir sayfa yok.")).toBeTruthy();
  });

  it("survives a mistyped address", async () => {
    server({});
    open("/sites/%E0%A4%A");
    expect(await screen.findByRole("alert")).toBeTruthy();
  });
});
