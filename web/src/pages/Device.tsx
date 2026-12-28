import type { ReactNode } from "react";
import type { DeviceDetails } from "../api";
import { type Key, useI18n } from "../i18n";
import { Link } from "../router";
import { ConnectedLabel, LoadError, Notice, PageTitle, SourceNote, State, Time } from "../ui";
import { useApi } from "../useApi";
import { AccessRules } from "./Access";
import { LastSeen } from "./Devices";

export function DevicePage({ id }: { id: string }) {
  const { t, dateTime } = useI18n();
  const { data, error, reload } = useApi<DeviceDetails>(`devices/${encodeURIComponent(id)}`);
  const d = data?.device;
  const none = t("common.none");
  const facts: [Key, ReactNode][] = d
    ? [
        ["device.address", <span className="mono">{d.ip}</span>],
        ["device.lastSeen", <LastSeen device={d} />],
        ["device.roles", d.roles.join(", ") || none],
        [
          "device.gatewayOf",
          d.gateway_of.length > 0
            ? d.gateway_of.map((site) => (
                <Link key={site} className="spaced" href={`/sites/${encodeURIComponent(site)}`}>
                  {site}
                </Link>
              ))
            : none,
        ],
        ["device.groups", d.groups.join(", ") || none],
        ["device.hostname", d.hostname],
        ["device.system", d.os],
        ["device.version", d.version],
      ]
    : [];
  return (
    <>
      <p className="crumb">
        <Link href="/devices">{t("nav.devices")}</Link>
      </p>
      <PageTitle extra={d && <ConnectedLabel connected={d.connected} missing={d.missing} />}>{d?.name ?? t("device.name")}</PageTitle>
      {data && <SourceNote source={data.source} />}
      {error && <LoadError code={error} retry={reload} />}
      {d && data && (
        <>
          {d.login_expired && <Notice tone="warn">{t("device.loginExpired")}</Notice>}
          {d.missing && <Notice tone="warn">{t("device.missing")}</Notice>}
          <dl className="facts">
            {facts.map(([title, value]) => (
              <div key={title}>
                <dt>{t(title)}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
          <AccessRules title={t("access.reaches")} rules={data.reaches} />
          <AccessRules title={t("access.reachedBy")} rules={data.reached_by} />
          <section>
            <h2>{t("device.history")}</h2>
            {data.history.length === 0 ? (
              <p className="empty">{t("device.historyNone")}</p>
            ) : (
              <ol className="history">
                {data.history.map((h) => (
                  <li key={h.time}>
                    <State tone={h.connected ? "good" : "idle"}>{t(h.connected ? "device.historyConnected" : "device.historyLost")}</State>
                    <span>{dateTime(h.time)}</span>
                    <span className="muted">
                      <Time iso={h.time} />
                    </span>
                  </li>
                ))}
              </ol>
            )}
            <p className="muted small">{t("device.about")}</p>
          </section>
        </>
      )}
    </>
  );
}
