import type { Page, Relay, Site, Status } from "../api";
import { useI18n } from "../i18n";
import { Link } from "../router";
import { siteColumns } from "./Sites";
import { LoadError, Notice, PageTitle, SiteStateLabel, SourceNote, Table } from "../ui";
import { useApi } from "../useApi";

const shown = 10;

export function Overview() {
  const { t } = useI18n();
  const status = useApi<Status>("status");
  const worst = useApi<Page<Site>>(`sites?sort=state&limit=${shown}`);
  const s = status.data;
  const problems = s ? s.sites.down + s.sites.degraded + s.sites.empty : 0;
  const total = s ? problems + s.sites.up : 0;
  const rows = worst.data?.items.filter((site) => site.state !== "up");
  return (
    <>
      <PageTitle>{t("overview.title")}</PageTitle>
      {status.error && <LoadError code={status.error} retry={status.reload} />}
      {s && s.problems > 0 && (
        <Notice tone="warn">
          <span>{t("overview.open", { n: s.problems })}</span>
          <Link href="/health">{t("overview.openMore")}</Link>
        </Notice>
      )}
      {s && (
        <>
          <SourceNote source={s.source} />
          {s.source.synced && (
            <>
              {total === 0 ? (
                <Notice tone="info">{t("overview.noSites")}</Notice>
              ) : (
                <p className={`headline ${problems > 0 ? "headline-bad" : "headline-good"}`}>{problems > 0 ? t("overview.problems", { n: problems }) : t("overview.allUp")}</p>
              )}
              <ul className="figures">
                {(["down", "degraded", "empty", "up"] as const).map((state) => (
                  <li key={state}>
                    <Link href={`/sites?state=${state}`}>
                      <strong>{s.sites[state]}</strong>
                      <SiteStateLabel state={state} />
                    </Link>
                  </li>
                ))}
                <li>
                  <Link href="/devices?state=missing">
                    <strong>{s.devices.missing}</strong>
                    <span>{t("overview.missing")}</span>
                  </Link>
                </li>
                <li>
                  <Link href="/devices">
                    <strong>
                      {t("overview.ofDevices", { connected: s.devices.connected, total: s.devices.total })}
                    </strong>
                    <span>{t("overview.devices")}</span>
                  </Link>
                </li>
              </ul>
            </>
          )}
        </>
      )}
      {rows && rows.length > 0 && (
        <section>
          <h2>{t("overview.attention")}</h2>
          <Table label={t("overview.attention")} columns={siteColumns.map(({ sort: _, ...column }) => column)} rows={rows} href={(site) => `/sites/${encodeURIComponent(site.id)}`} empty="sites.none" />
          <p>
            <Link href="/sites?sort=state">{t("overview.showAll")}</Link>
          </p>
        </section>
      )}
      <RelayTraffic />
    </>
  );
}

function RelayTraffic() {
  const { t, bytes, month } = useI18n();
  const { data } = useApi<Relay>("relay", 60_000);
  if (!data?.configured) return null;
  return (
    <section>
      <h2>{t("relay.title")}</h2>
      {data.state && <p>{data.state.error ? t("problem.relay_down") : t("relay.active", { n: data.state.active })}</p>}
      {data.months.length > 0 && (
        <dl className="facts">
          {data.months.slice(0, 3).map((m) => (
            <div key={m.month}>
              <dt>{month(m.month)}</dt>
              <dd>{t("relay.traffic", { sent: bytes(m.sent), received: bytes(m.received) })}</dd>
            </div>
          ))}
        </dl>
      )}
      <p className="muted small">{t("relay.about")}</p>
    </section>
  );
}
