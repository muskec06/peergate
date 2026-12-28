import { type FormEvent, useState } from "react";
import { ActionDialog } from "../action";
import { type KeyKind, type Keys, makeKey, type NewKey, revokeKey, type SetupKey } from "../api";
import { type Key, useI18n } from "../i18n";
import { LoadError, Notice, PageTitle, State } from "../ui";
import { useApi } from "../useApi";

type Wish = { kind: KeyKind; id: string; days: number; uses: number };

const states: Record<string, Key> = { valid: "keys.valid", expired: "keys.expired", overused: "keys.overused", revoked: "keys.revoked" };

export function KeysPage() {
  const { t, dateTime } = useI18n();
  const { data, error, reload } = useApi<Keys>("keys");
  const [wish, setWish] = useState<Wish>();
  const [ending, setEnding] = useState<SetupKey>();
  // Only in the memory of this page: gone when it is left.
  const [made, setMade] = useState<{ wish: Wish; key: NewKey }>();
  const target = (w: Wish) => t(w.kind === "gateway" ? "keys.forGateway" : "keys.forRole", { id: w.id });

  return (
    <>
      <PageTitle>{t("keys.title")}</PageTitle>
      <p className="muted">{t("keys.about")}</p>
      {error && <LoadError code={error} retry={reload} />}
      {made && data ? <Made target={target(made.wish)} wish={made.wish} made={made.key} server={data.server} close={() => setMade(undefined)} /> : data && <KeyForm data={data} submit={setWish} />}
      {data && (
        <section>
          <h2>{t("keys.all")}</h2>
          {data.keys.length === 0 ? (
            <p className="empty">{t("keys.none")}</p>
          ) : (
            <div className="table-frame">
              <table aria-label={t("keys.all")}>
                <thead>
                  <tr>
                    <th scope="col">{t("keys.name")}</th>
                    <th scope="col">{t("device.state")}</th>
                    <th scope="col">{t("keys.used")}</th>
                    <th scope="col" className="narrow">
                      {t("keys.until")}
                    </th>
                    <th scope="col">
                      <span className="hidden">{t("keys.revoke")}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {data.keys.map((k) => (
                    <tr key={k.id}>
                      <td>{k.name}</td>
                      <td>
                        <State tone={k.state === "valid" ? "good" : "idle"}>{t(states[k.state] ?? "keys.revoked")}</State>
                      </td>
                      <td>{k.limit > 0 ? t("keys.usedOf", { n: k.used, limit: k.limit }) : k.used}</td>
                      <td className="narrow">{dateTime(k.expires)}</td>
                      <td>
                        {k.own && k.state === "valid" && (
                          <button type="button" className="button" onClick={() => setEnding(k)}>
                            {t("keys.revoke")}
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}
      {wish && (
        <ActionDialog
          title={t("keys.confirmTitle")}
          submit="keys.make"
          close={() => setWish(undefined)}
          run={async () => {
            setMade({ wish, key: await makeKey(wish) });
            reload();
          }}
        >
          <p>
            <strong>{target(wish)}</strong>
          </p>
          <p>{t("keys.confirmText", { days: wish.days, uses: wish.uses })}</p>
        </ActionDialog>
      )}
      {ending && (
        <ActionDialog
          title={t("keys.revokeTitle")}
          submit="keys.revoke"
          close={() => setEnding(undefined)}
          run={async () => {
            await revokeKey(ending.id);
            reload();
          }}
        >
          <p>
            <strong>{ending.name}</strong>
          </p>
          <p>{t("keys.revokeText")}</p>
        </ActionDialog>
      )}
    </>
  );
}

function KeyForm({ data, submit }: { data: Keys; submit: (wish: Wish) => void }) {
  const { t } = useI18n();
  const [kind, setKind] = useState<KeyKind>("role");
  const targets = kind === "gateway" ? data.sites : data.roles;
  const send = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    submit({ kind, id: String(form.get("id")), days: Number(form.get("days")), uses: Number(form.get("uses")) });
  };
  return (
    <form className="card key-form" onSubmit={send}>
      <h2>{t("keys.new")}</h2>
      <label>
        <span>{t("keys.kind")}</span>
        <select className="field" value={kind} onChange={(event) => setKind(event.target.value as KeyKind)}>
          <option value="role">{t("keys.kindRole")}</option>
          <option value="gateway">{t("keys.kindGateway")}</option>
        </select>
      </label>
      {targets.length === 0 ? (
        <Notice tone="warn">{t("keys.noTargets")}</Notice>
      ) : (
        <>
          <label>
            <span>{t(kind === "gateway" ? "keys.site" : "keys.role")}</span>
            <select key={kind} className="field" name="id" required defaultValue="">
              <option value="" disabled>
                {t("keys.choose")}
              </option>
              {targets.map((id) => (
                <option key={id}>{id}</option>
              ))}
            </select>
          </label>
          <label>
            <span>{t("keys.days")}</span>
            <input className="field" name="days" type="number" min={1} max={30} defaultValue={1} required />
          </label>
          <label>
            <span>{t("keys.uses")}</span>
            <input className="field" name="uses" type="number" min={1} max={100} defaultValue={1} required />
          </label>
          <button type="submit" className="button button-main">
            {t("keys.make")}
          </button>
        </>
      )}
    </form>
  );
}

function Made(props: { target: string; wish: Wish; made: NewKey; server: string; close: () => void }) {
  const { t, dateTime } = useI18n();
  const [copied, setCopied] = useState(false);
  const { wish, made } = props;
  return (
    <section className="card" aria-labelledby="made-title">
      <h2 id="made-title">{t("keys.madeTitle")}</h2>
      <p>
        <strong>{props.target}</strong> · {t("keys.madeText", { uses: wish.uses, until: dateTime(made.key.expires) })}
      </p>
      <output className="secret mono">{made.secret}</output>
      <Notice tone="warn">{t("keys.once")}</Notice>
      <p>{t(wish.kind === "gateway" ? "keys.howGateway" : "keys.howRole")}</p>
      <pre className="command">
        {wish.kind === "gateway" ? `sh gateway-${wish.id}.sh install` : `netbird up --management-url ${props.server} --setup-key-file <${t("keys.file")}>`}
      </pre>
      <div className="dialog-buttons">
        <button type="button" className="button" onClick={() => void navigator.clipboard.writeText(made.secret).then(() => setCopied(true))}>
          {t(copied ? "keys.copied" : "keys.copy")}
        </button>
        <button type="button" className="button button-main" onClick={props.close}>
          {t("keys.done")}
        </button>
      </div>
    </section>
  );
}
