import type { ReactNode } from "react";
import { type Key, useI18n } from "./i18n";
import type { Action } from "./api";
import { DevicePage } from "./pages/Device";
import { Devices } from "./pages/Devices";
import { FailoverPage } from "./pages/Failover";
import { HealthPage } from "./pages/Health";
import { KeysPage } from "./pages/Keys";
import { Login } from "./pages/Login";
import { Overview } from "./pages/Overview";
import { SitePage } from "./pages/Site";
import { Sites } from "./pages/Sites";
import { Link, useLocation } from "./router";
import { useSession } from "./session";
import { LanguageChoice, ThemeChoice } from "./settings";
import { LoadError, PageTitle } from "./ui";

export function App() {
  const { state, retry } = useSession();
  switch (state.kind) {
    case "loading":
      return null;
    case "out":
      return <Login ended={state.ended} />;
    case "error":
      return (
        <main className="login">
          <LoadError code={state.code} retry={retry} />
        </main>
      );
    case "in":
      return <Shell />;
  }
}

const nav: [href: string, title: Key, needs?: Action][] = [
  ["/", "nav.overview"],
  ["/health", "nav.health"],
  ["/sites", "nav.sites"],
  ["/devices", "nav.devices"],
  ["/failover", "nav.failover"],
  ["/keys", "nav.keys", "keys"],
];

function decode(text: string): string {
  try {
    return decodeURIComponent(text);
  } catch {
    return text; // a mistyped address; the API will not know it either
  }
}

function page(path: string): ReactNode {
  const [, section, id, more] = path.split("/");
  if (more !== undefined) return undefined;
  if (!section) return <Overview />;
  const name = id && decode(id);
  if (section === "health" && !id) return <HealthPage />;
  if (section === "failover" && !id) return <FailoverPage />;
  if (section === "keys" && !id) return <KeysPage />;
  if (section === "sites") return name ? <SitePage key={name} id={name} /> : <Sites />;
  if (section === "devices") return name ? <DevicePage key={name} id={name} /> : <Devices />;
  return undefined;
}

function Shell() {
  const { t } = useI18n();
  const { state, logout } = useSession();
  const { pathname } = useLocation();
  if (state.kind !== "in") return null;
  const { can } = state.me;
  const active = (href: string) => (href === "/" ? pathname === "/" : pathname === href || pathname.startsWith(`${href}/`));
  return (
    <>
      <a className="skip" href="#content">
        {t("app.skip")}
      </a>
      <header className="top">
        <Link href="/" className="brand">
          <img src="/favicon.svg" alt="" width="26" height="26" />
          <span translate="no">peergate</span>
        </Link>
        <nav aria-label={t("nav.main")}>
          {nav.filter(([, , needs]) => !needs || can.includes(needs)).map(([href, title]) => (
            <Link key={href} href={href} aria-current={active(href) ? "page" : undefined}>
              {t(title)}
            </Link>
          ))}
        </nav>
        <details className="user">
          <summary>{state.me.name}</summary>
          <div className="menu">
            <p className="muted small">
              {t(`user.role.${state.me.role}`)} · <span translate="no">{state.me.version}</span>
            </p>
            <LanguageChoice />
            <ThemeChoice />
            <button type="button" className="button" onClick={logout}>
              {t("user.logout")}
            </button>
          </div>
        </details>
      </header>
      <main id="content" tabIndex={-1}>
        {page(pathname) ?? <NotFound />}
      </main>
    </>
  );
}

function NotFound() {
  const { t } = useI18n();
  return (
    <>
      <PageTitle>{t("app.notFound")}</PageTitle>
      <Link href="/">{t("app.notFoundHome")}</Link>
    </>
  );
}
