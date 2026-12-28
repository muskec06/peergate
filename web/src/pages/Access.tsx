import type { Endpoint, Rule } from "../api";
import { useI18n } from "../i18n";
import { State } from "../ui";

/** Rules in words. NetBird refuses everything that no rule allows. */
export function AccessRules({ title, rules }: { title: string; rules: Rule[] }) {
  const { t } = useI18n();
  const side = (endpoints: Endpoint[]) => (
    <span className="lines">
      {endpoints.map(({ kind, name }) => {
        // A device behind a gateway is "site/lan/device".
        const device = kind === "site" && name.includes("/");
        return <span key={kind + name}>{device ? t("access.kind.device", { name: name.split("/").join(" › ") }) : t(`access.kind.${kind}`, { name })}</span>;
      })}
    </span>
  );
  return (
    <section>
      <h2>{title}</h2>
      {rules.length === 0 ? (
        <p className="empty">{t("access.none")}</p>
      ) : (
        <div className="table-frame">
          <table aria-label={title}>
            <thead>
              <tr>
                <th scope="col">{t("access.rule")}</th>
                <th scope="col">{t("access.from")}</th>
                <th scope="col">{t("access.to")}</th>
                <th scope="col">{t("access.what")}</th>
              </tr>
            </thead>
            <tbody>
              {rules.map((r, i) => (
                <tr key={`${r.name}/${i}`} className={r.enabled ? undefined : "off"}>
                  <td>
                    <strong>{r.name.replace(/^pg\/access\//, "")}</strong>
                    {r.description && <span className="muted id">{r.description}</span>}
                    {!r.enabled && <State tone="idle">{t("access.off")}</State>}
                    {r.drop && <State tone="bad">{t("access.drop")}</State>}
                  </td>
                  <td>{side(r.from)}</td>
                  <td>{side(r.to)}</td>
                  <td>
                    <span className="mono">{r.protocol === "all" ? t("access.all") : [r.protocol.toUpperCase(), r.ports.join(", ")].join(" ").trim()}</span>
                    {r.both_ways && <span className="muted id">{t("access.bothWays")}</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
