import type { Device, Page } from "../api";
import { useI18n } from "../i18n";
import { useLocation } from "../router";
import { Choice, type Column, ConnectedLabel, LoadError, PageTitle, Pager, Search, SourceNote, Table, Time } from "../ui";
import { useApi } from "../useApi";
import { listQuery } from "./Sites";

const columns: Column<Device>[] = [
  { key: "name", title: "device.name", sort: "name", cell: (d) => <strong>{d.name}</strong> },
  { key: "connected", title: "device.state", sort: "state", cell: (d) => <ConnectedLabel connected={d.connected} missing={d.missing} /> },
  { key: "ip", title: "device.address", cell: (d) => <span className="mono">{d.ip}</span> },
  { key: "roles", title: "device.roles", narrow: true, cell: (d) => d.roles.join(", ") },
  { key: "gateway", title: "device.gatewayOf", narrow: true, cell: (d) => d.gateway_of.join(", ") },
  { key: "version", title: "device.version", sort: "version", narrow: true, cell: (d) => d.version },
  { key: "last_seen", title: "device.lastSeen", sort: "last_seen", narrow: true, cell: (d) => <LastSeen device={d} /> },
];

export function LastSeen({ device }: { device: Device }) {
  const { t } = useI18n();
  return device.connected ? <>{t("device.now")}</> : <Time iso={device.last_seen} />;
}

export function Devices() {
  const { t } = useI18n();
  const { searchParams } = useLocation();
  const { data, error, reload } = useApi<Page<Device>>(`devices?${listQuery(searchParams, ["state", "site", "role"])}`);
  return (
    <>
      <PageTitle extra={data && <span className="muted">{t("devices.count", { n: data.total })}</span>}>{t("devices.title")}</PageTitle>
      {data && <SourceNote source={data.source} />}
      {error && <LoadError code={error} retry={reload} />}
      <div className="filters" role="search">
        <Search label={t("devices.search")} />
        <Choice
          name="state"
          label={t("device.state")}
          options={[
            ["", t("table.all")],
            ["connected", t("state.connected")],
            ["offline", t("state.offline")],
            ["missing", t("state.missing")],
          ]}
        />
      </div>
      {(data || !error) && (
        <Table label={t("devices.title")} columns={columns} rows={data?.items} href={(d) => `/devices/${encodeURIComponent(d.id)}`} empty="devices.none" sorted={searchParams.get("sort") ?? "name"} />
      )}
      {data && <Pager total={data.total} />}
    </>
  );
}
