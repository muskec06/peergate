import type { Health, HealthProblem } from "../api";
import { useI18n } from "../i18n";
import { Link } from "../router";
import { LoadError, PageTitle, State, Time } from "../ui";
import { useApi } from "../useApi";

export function HealthPage() {
  const { t } = useI18n();
  const { data, error, reload } = useApi<Health>("health");
  return (
    <>
      <PageTitle>{t("health.title")}</PageTitle>
      {error && <LoadError code={error} retry={reload} />}
      {data && (
        <>
          <p className={`headline ${data.open.length > 0 ? "headline-bad" : "headline-good"}`}>{data.open.length > 0 ? t("health.open", { n: data.open.length }) : t("health.none")}</p>
          <List problems={data.open} />
          {data.closed.length > 0 && (
            <section>
              <h2>{t("health.closed")}</h2>
              <List problems={data.closed} />
            </section>
          )}
          <p className="muted small">{t("health.about")}</p>
        </>
      )}
    </>
  );
}

function List({ problems }: { problems: HealthProblem[] }) {
  const { t, dateTime } = useI18n();
  if (problems.length === 0) return null;
  return (
    <ul className="todo">
      {problems.map((p) => {
        const href = more(p);
        const text = p.code === "netbird_unreadable" ? t(`source.${p.detail}`) : t(`problem.${p.code}`);
        return (
          <li key={p.id}>
            <p>
              {!p.closed && <State tone={p.severity === "critical" ? "bad" : "warn"}>{t(`severity.${p.severity}`)}</State>} {p.name && <strong>{p.name}: </strong>}
              {text}
            </p>
            {p.detail && p.code !== "netbird_unreadable" && <p className="mono">{p.detail}</p>}
            <p className="muted small">
              {p.closed ? t("health.lasted", { from: dateTime(p.since), to: dateTime(p.closed) }) : <Time iso={p.since} />}
              {href && !p.closed && (
                <>
                  {" · "}
                  <Link href={href}>{t("health.more")}</Link>
                </>
              )}
            </p>
          </li>
        );
      })}
    </ul>
  );
}

function more(p: HealthProblem): string {
  const id = encodeURIComponent(p.object);
  switch (p.code) {
    case "site_down":
    case "site_degraded":
      return `/sites/${id}`;
    case "device_missing":
      return `/devices/${id}`;
    case "netbird_unreadable":
    case "disk_low":
    case "relay_down":
    case "alert_failed":
      return "";
    default:
      return "/failover";
  }
}
