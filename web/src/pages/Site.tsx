import { useCan } from "../action";
import type { SiteDetails } from "../api";
import { useI18n } from "../i18n";
import { Link } from "../router";
import { ConnectedLabel, LoadError, Notice, PageTitle, SiteStateLabel, SourceNote, State, Time } from "../ui";
import { useApi } from "../useApi";
import { AccessRules } from "./Access";

export function SitePage({ id }: { id: string }) {
  const { t } = useI18n();
  const { data, error, reload } = useApi<SiteDetails>(`sites/${encodeURIComponent(id)}`);
  const can = useCan("gateway_script");
  const site = data?.site;
  return (
    <>
      <p className="crumb">
        <Link href="/sites">{t("nav.sites")}</Link>
      </p>
      <PageTitle extra={site && <SiteStateLabel state={site.state} />}>{site?.name || id}</PageTitle>
      {data && <SourceNote source={data.source} />}
      {error && <LoadError code={error} retry={reload} />}
      {site && (
        <>
          <section>
            <h2>{t("site.gateways")}</h2>
            {site.gateways.length === 0 ? (
              <Notice tone="warn">{t("site.noGateways")}</Notice>
            ) : (
              <div className="table-frame">
                <table aria-label={t("site.gateways")}>
                  <thead>
                    <tr>
                      <th scope="col">{t("device.name")}</th>
                      <th scope="col">{t("device.state")}</th>
                      <th scope="col">{t("device.lastSeen")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {site.gateways.map((g) => (
                      <tr key={g.id}>
                        <td>
                          <Link className="row-link" href={`/devices/${encodeURIComponent(g.id)}`}>
                            <strong>{g.name}</strong>
                          </Link>
                        </td>
                        <td>
                          <ConnectedLabel connected={g.connected} />
                        </td>
                        <td>{g.connected ? t("device.now") : <Time iso={g.last_seen} />}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
          <section>
            <h2>{t("site.networks")}</h2>
            {site.networks.length === 0 ? (
              <p className="empty">{t("site.noNetworks")}</p>
            ) : (
              <div className="table-frame">
                <table aria-label={t("site.networks")}>
                  <thead>
                    <tr>
                      <th scope="col">{t("site.networks")}</th>
                      <th scope="col">{t("site.address")}</th>
                      <th scope="col" className="narrow">
                        {t("site.kind")}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {site.networks.map((n) => {
                      const [lan, device] = n.name.split("/");
                      return (
                        <tr key={n.name}>
                          <td className={device ? "indent" : undefined}>
                            <strong>{device ?? lan}</strong> {!n.enabled && <State tone="idle">{t("site.disabled")}</State>}
                          </td>
                          <td className="mono">{device ? n.address.replace(/\/32$/, "") : n.address}</td>
                          <td className="narrow">{t(device ? "site.single" : "site.lan")}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </section>
          {can && (
            <section>
              <h2>{t("site.newGateway")}</h2>
              <p>{t("site.newGatewayText")}</p>
              <a className="button" href={`/api/v1/sites/${encodeURIComponent(id)}/gateway-script`} download={`gateway-${id}.sh`}>
                {t("site.script")}
              </a>
            </section>
          )}
          <AccessRules title={t("access.site")} rules={data.access} />
        </>
      )}
    </>
  );
}
