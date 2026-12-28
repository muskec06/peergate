import type { Page, Site } from "../api";
import { useI18n } from "../i18n";
import { useLocation } from "../router";
import { Choice, type Column, LoadError, PageTitle, Pager, pageSize, Search, SiteStateLabel, SourceNote, Table } from "../ui";
import { useApi } from "../useApi";

export function ConnectedCount({ connected, total }: { connected: number; total: number }) {
  const { t } = useI18n();
  return <>{t("site.gatewaysConnected", { connected, total })}</>;
}

export const siteColumns: Column<Site>[] = [
  {
    key: "name",
    title: "site.name",
    sort: "name",
    cell: (site) => (
      <>
        <strong>{site.name || site.id}</strong>
        <span className="muted id">{site.id}</span>
      </>
    ),
  },
  { key: "state", title: "site.state", sort: "state", cell: (site) => <SiteStateLabel state={site.state} /> },
  {
    key: "gateways",
    title: "site.gateways",
    narrow: true,
    cell: (site) => <ConnectedCount connected={site.gateways.filter((g) => g.connected).length} total={site.gateways.length} />,
  },
  { key: "networks", title: "site.networks", narrow: true, cell: (site) => <Addresses site={site} /> },
];

function Addresses({ site }: { site: Site }) {
  const lans = site.networks.filter((n) => !n.name.includes("/"));
  return <span className="mono">{lans.map((n) => n.address).join(", ")}</span>;
}

/** The query of a list for the API, from the address of the page. */
export function listQuery(params: URLSearchParams, names: string[]): string {
  const query = new URLSearchParams({ limit: String(pageSize) });
  for (const name of [...names, "q", "sort", "offset"]) {
    const value = params.get(name);
    if (value) query.set(name, value);
  }
  return query.toString();
}

export function Sites() {
  const { t } = useI18n();
  const { searchParams } = useLocation();
  const { data, error, reload } = useApi<Page<Site>>(`sites?${listQuery(searchParams, ["state"])}`);
  const states = (["down", "degraded", "empty", "up"] as const).map((s): [string, string] => [s, t(`state.${s}`)]);
  return (
    <>
      <PageTitle extra={data && <span className="muted">{t("sites.count", { n: data.total })}</span>}>{t("sites.title")}</PageTitle>
      {data && <SourceNote source={data.source} />}
      {error && <LoadError code={error} retry={reload} />}
      <div className="filters" role="search">
        <Search label={t("sites.search")} />
        <Choice name="state" label={t("site.state")} options={[["", t("table.all")], ...states]} />
      </div>
      {(data || !error) && (
        <Table label={t("sites.title")} columns={siteColumns} rows={data?.items} href={(site) => `/sites/${encodeURIComponent(site.id)}`} empty="sites.none" sorted={searchParams.get("sort") ?? "name"} />
      )}
      {data && <Pager total={data.total} />}
    </>
  );
}
