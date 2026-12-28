import { type ReactNode, useEffect, useRef } from "react";
import type { SiteState, Source } from "./api";
import { type Key, useI18n } from "./i18n";
import { Link, setQuery, useLocation } from "./router";

type Tone = "good" | "warn" | "bad" | "idle";

/** A state is always written out; color and shape only support it. */
export function State({ tone, children }: { tone: Tone; children: ReactNode }) {
  return <span className={`state state-${tone}`}>{children}</span>;
}

const siteTone: Record<SiteState, Tone> = { up: "good", degraded: "warn", down: "bad", empty: "idle" };

export function SiteStateLabel({ state }: { state: SiteState }) {
  const { t } = useI18n();
  return <State tone={siteTone[state]}>{t(`state.${state}`)}</State>;
}

export function ConnectedLabel({ connected, missing }: { connected: boolean; missing?: boolean }) {
  const { t } = useI18n();
  if (missing) return <State tone="bad">{t("state.missing")}</State>;
  return <State tone={connected ? "good" : "idle"}>{t(connected ? "state.connected" : "state.offline")}</State>;
}

const known: Record<string, Key> = {
  login_failed: "error.login_failed",
  too_many_attempts: "error.too_many_attempts",
  offline: "error.offline",
  not_found: "error.not_found",
  forbidden: "error.forbidden",
  wrong_password: "error.wrong_password",
  netbird_failed: "error.netbird_failed",
  not_applied: "error.not_applied",
  foreign_key: "error.foreign_key",
  already_running: "error.already_running",
  not_active: "error.not_active",
};

export function useErrorText() {
  const { t } = useI18n();
  return (code: string) => t(known[code] ?? "error.other");
}

export function Notice({ tone, children }: { tone: "info" | "warn" | "bad"; children: ReactNode }) {
  return (
    <div className={`notice notice-${tone}`} role={tone === "info" ? "status" : "alert"}>
      {children}
    </div>
  );
}

export function LoadError({ code, retry }: { code: string; retry: () => void }) {
  const { t } = useI18n();
  const text = useErrorText();
  return (
    <Notice tone="bad">
      <span>{text(code)}</span>
      <button type="button" className="button" onClick={retry}>
        {t("error.retry")}
      </button>
    </Notice>
  );
}

/** Tells how old the data is, and warns if it cannot be trusted. */
export function SourceNote({ source }: { source: Source }) {
  const { t, ago, dateTime } = useI18n();
  if (source.problem === "" && source.synced) {
    return (
      <p className="muted" title={dateTime(source.synced)}>
        {t("source.synced", { ago: ago(source.synced) })}
      </p>
    );
  }
  return (
    <Notice tone="warn">
      <span>
        {source.problem !== "" && <strong>{t(`source.${source.problem}`)} </strong>}
        {source.synced ? t("source.stale", { ago: ago(source.synced) }) : source.problem !== "not_configured" && t("source.never")}
      </span>
    </Notice>
  );
}

export function PageTitle({ children, extra }: { children: string; extra?: ReactNode }) {
  useEffect(() => {
    document.title = `${children} · peergate`;
  }, [children]);
  return (
    <div className="page-title">
      <h1>{children}</h1>
      {extra}
    </div>
  );
}

export function Time({ iso }: { iso: string }) {
  const { ago, dateTime } = useI18n();
  return (
    <time dateTime={iso} title={dateTime(iso)}>
      {ago(iso)}
    </time>
  );
}

export type Column<T> = {
  key: string;
  title: Key;
  cell: (row: T) => ReactNode;
  sort?: string; // name of the order in the API
  narrow?: boolean; // hidden on a phone
};

/** A list from the API. Its filter, order and page are in the address. */
export function Table<T extends { id: string }>(props: {
  label: string;
  columns: Column<T>[];
  rows: T[] | undefined;
  href: (row: T) => string;
  empty: Key;
  sorted?: string; // the order that is used, "-" in front for descending
}) {
  const { t } = useI18n();
  const { columns, rows, sorted } = props;
  if (rows?.length === 0) return <p className="empty">{t(props.empty)}</p>;
  return (
    <div className="table-frame">
      <table aria-label={props.label} aria-busy={rows === undefined}>
        <thead>
          <tr>
            {columns.map((c) => {
              const down = sorted === `-${c.sort}`;
              const active = c.sort !== undefined && (sorted === c.sort || down);
              const title = t(c.title);
              return (
                <th key={c.key} scope="col" className={c.narrow ? "narrow" : undefined} aria-sort={active ? (down ? "descending" : "ascending") : undefined}>
                  {c.sort ? (
                    <button type="button" title={t("table.sortBy", { column: title })} onClick={() => setQuery({ sort: active && !down ? `-${c.sort}` : (c.sort ?? "") })}>
                      {title}
                      <span aria-hidden="true" className="sort">
                        {active ? (down ? "↓" : "↑") : ""}
                      </span>
                    </button>
                  ) : (
                    title
                  )}
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {rows === undefined ? (
            <tr>
              <td colSpan={columns.length} className="muted">
                {t("table.loading")}
              </td>
            </tr>
          ) : (
            rows.map((row) => (
              <tr key={row.id}>
                {columns.map((c, i) => (
                  <td key={c.key} className={c.narrow ? "narrow" : undefined}>
                    {i === 0 ? (
                      <Link className="row-link" href={props.href(row)}>
                        {c.cell(row)}
                      </Link>
                    ) : (
                      c.cell(row)
                    )}
                  </td>
                ))}
              </tr>
            ))
          )}
        </tbody>
      </table>
    </div>
  );
}

export const pageSize = 50;

export function Pager({ total }: { total: number }) {
  const { t } = useI18n();
  const offset = Number(useLocation().searchParams.get("offset")) || 0;
  if (total <= pageSize && offset === 0) return null;
  const go = (to: number) => setQuery({ offset: to > 0 ? String(to) : "" });
  return (
    <div className="pager">
      <button type="button" className="button" disabled={offset === 0} onClick={() => go(offset - pageSize)}>
        {t("table.previous")}
      </button>
      <span className="muted">{t("table.range", { from: Math.min(offset + 1, total), to: Math.min(offset + pageSize, total), total })}</span>
      <button type="button" className="button" disabled={offset + pageSize >= total} onClick={() => go(offset + pageSize)}>
        {t("table.next")}
      </button>
    </div>
  );
}

/** A search field that changes the address a moment after the last key. */
export function Search({ label }: { label: string }) {
  const value = useLocation().searchParams.get("q") ?? "";
  const input = useRef<HTMLInputElement>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => {
    // Back and forward change the address, but not while somebody types.
    if (input.current && document.activeElement !== input.current) input.current.value = value;
  }, [value]);
  useEffect(() => () => clearTimeout(timer.current), []);
  return (
    <input
      ref={input}
      type="search"
      className="field search"
      aria-label={label}
      placeholder={label}
      defaultValue={value}
      onChange={(event) => {
        const q = event.target.value.trim();
        clearTimeout(timer.current);
        timer.current = setTimeout(() => setQuery({ q }, { replace: true }), 250);
      }}
    />
  );
}

export function Choice({ name, label, options }: { name: string; label: string; options: [value: string, text: string][] }) {
  const value = useLocation().searchParams.get(name) ?? "";
  return (
    <label className="choice">
      <span>{label}</span>
      <select className="field" value={value} onChange={(event) => setQuery({ [name]: event.target.value })}>
        {options.map(([v, text]) => (
          <option key={v} value={v}>
            {text}
          </option>
        ))}
      </select>
    </label>
  );
}
