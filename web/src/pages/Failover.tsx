import { type ReactNode, useState } from "react";
import { ActionDialog, useCan } from "../action";
import { type BackupRun, startBackup } from "../api";
import type { Failover, FailoverProblem, FailoverReport } from "../api";
import { useI18n } from "../i18n";
import { useSession } from "../session";
import { LoadError, Notice, PageTitle, Time } from "../ui";
import { useApi } from "../useApi";

/** Where the documentation says more about a problem. */
const files: Record<FailoverProblem, string> = {
  unreadable: "docs/console.md",
  not_active: "docs/deploy/failover.md",
  backup_none: "docs/deploy/backup.md",
  backup_old: "docs/deploy/backup.md",
  backup_failed: "docs/deploy/backup.md",
  backup_shrunk: "docs/deploy/backup.md",
  standby_none: "docs/deploy/install.md",
  standby_never_came: "docs/deploy/backup.md",
  standby_late: "docs/deploy/backup.md",
  standby_copy_old: "docs/deploy/backup.md",
  standby_unreachable: "docs/deploy/failover.md",
  standby_relay_down: "docs/deploy/failover.md",
  cert_missing: "docs/deploy/install.md",
  cert_invalid: "docs/deploy/install.md",
  cert_expiring: "docs/deploy/install.md",
  standby_cert_invalid: "docs/deploy/install.md",
  standby_cert_expiring: "docs/deploy/install.md",
};

export function FailoverPage() {
  const { t } = useI18n();
  const can = useCan("backup");
  const { state } = useSession();
  const operator = state.kind === "in" && state.me.role === "operator";
  const { data, error, reload } = useApi<Failover>("failover");
  return (
    <>
      <PageTitle>{t("failover.title")}</PageTitle>
      {error && <LoadError code={error} retry={reload} />}
      {data && !data.configured && <Notice tone="info">{t("failover.notConfigured")}</Notice>}
      {data?.configured && !data.report && <p className="muted">{t("failover.pending")}</p>}
      {data?.report && <Report r={data.report} />}
      {data?.report?.active && can && <BackupNow run={data.run} reload={reload} />}
      {data?.report?.active && operator && <Drill />}
    </>
  );
}

function BackupNow({ run, reload }: { run: BackupRun | null; reload: () => void }) {
  const { t } = useI18n();
  const [asking, setAsking] = useState(false);
  const running = run !== null && run.finished === null;
  return (
    <section>
      <h2>{t("backup.title")}</h2>
      {running && <Notice tone="info">{t("backup.running", { by: run.by })}</Notice>}
      {run?.finished && run.failed && <Notice tone="bad">{t("backup.failed")}</Notice>}
      {run?.finished && !run.failed && (
        <p>
          {t("backup.done", { by: run.by })} <Time iso={run.finished} />
        </p>
      )}
      <button type="button" className="button" disabled={running} onClick={() => setAsking(true)}>
        {t("backup.start")}
      </button>
      {asking && (
        <ActionDialog
          title={t("backup.start")}
          submit="backup.start"
          close={() => setAsking(false)}
          run={async () => {
            await startBackup();
            reload();
          }}
        >
          <p>{t("backup.text")}</p>
        </ActionDialog>
      )}
    </section>
  );
}

const verifyCommand = "peergate restore --verify --file BACKUP --key KEYFILE";

/** A drill needs people at both servers, so there is no button for it (D-006). */
function Drill() {
  const { t } = useI18n();
  return (
    <section>
      <h2>{t("drill.title")}</h2>
      <p>{t("drill.text")}</p>
      <pre className="command">{verifyCommand}</pre>
      <p className="muted small">{t("failover.readMore", { file: "docs/deploy/failover.md" })}</p>
    </section>
  );
}

function Report({ r }: { r: FailoverReport }) {
  const { t, ago, date, bytes } = useI18n();
  const n = r.problems.length;
  const time = (iso: string | null) => (iso ? <Time iso={iso} /> : t("failover.unknown"));
  const day = (iso: string | null) => (iso ? date(iso) : t("failover.unknown"));
  return (
    <>
      <p className="muted">{t("failover.checked", { ago: ago(r.time) })}</p>
      <p className={`headline ${n > 0 ? "headline-bad" : "headline-good"}`}>{n > 0 ? t("failover.notReady", { n }) : t("failover.ready")}</p>
      {n > 0 && (
        <section>
          <h2>{t("failover.problems")}</h2>
          <ul className="todo">
            {r.problems.map((problem) => {
              const detail = problem === "unreadable" ? r.error : problem === "backup_failed" ? r.backup.error : "";
              return (
                <li key={problem}>
                  <p>{t(`problem.${problem}`)}</p>
                  {detail && <p className="mono">{detail}</p>}
                  <p className="muted small">{t("failover.readMore", { file: files[problem] })}</p>
                </li>
              );
            })}
          </ul>
        </section>
      )}
      {r.active && (
        <>
          <Facts
            title={t("failover.backup")}
            facts={[
              [t("failover.newest"), time(r.backup.newest)],
              [t("failover.lastRun"), time(r.backup.last_run)],
              [t("failover.size"), r.backup.newest ? bytes(r.backup.size) : t("failover.unknown")],
              [t("failover.count"), r.backup.count],
            ]}
          />
          {r.standby.name && (
            <Facts
              title={t("failover.standby")}
              facts={[
                [t("failover.standbyName"), r.standby.name],
                [t("failover.lastSeen"), time(r.standby.last_seen)],
                [t("failover.copied"), time(r.standby.copied)],
              ]}
            />
          )}
          <Facts
            title={t("failover.certs")}
            facts={[
              [t("failover.certUntil", { domain: r.domain }), day(r.cert_expires)],
              ...(r.standby.name ? [[t("failover.certUntil", { domain: r.standby.name }), day(r.standby.cert_expires)] as Fact] : []),
            ]}
          />
          <p className="muted small">{t("failover.verify")}</p>
        </>
      )}
    </>
  );
}

type Fact = [name: string, value: ReactNode];

function Facts({ title, facts }: { title: string; facts: Fact[] }) {
  return (
    <section>
      <h2>{title}</h2>
      <dl className="facts">
        {facts.map(([name, value]) => (
          <div key={name}>
            <dt>{name}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
