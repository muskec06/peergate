import { type FormEvent, useState } from "react";
import { ApiError, login } from "../api";
import { useI18n } from "../i18n";
import { useSession } from "../session";
import { LanguageChoice } from "../settings";
import { Notice, useErrorText } from "../ui";

export function Login({ ended }: { ended: boolean }) {
  const { t } = useI18n();
  const errorText = useErrorText();
  const { entered } = useSession();
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    setBusy(true);
    setError(undefined);
    try {
      entered(await login(String(data.get("name")), String(data.get("password"))));
    } catch (e) {
      setError(e instanceof ApiError ? e.code : "internal");
      setBusy(false);
      const password = form.elements.namedItem("password") as HTMLInputElement;
      password.value = "";
      password.focus();
    }
  };
  return (
    <main className="login">
      <div className="login-brand">
        <img src="/favicon.svg" alt="" width="40" height="40" />
        <div>
          <strong translate="no">peergate</strong>
          <p className="muted">{t("app.tagline")}</p>
        </div>
      </div>
      <form className="card" onSubmit={submit}>
        <h1>{t("login.title")}</h1>
        {error ? <Notice tone="bad">{errorText(error)}</Notice> : ended && <Notice tone="info">{t("login.ended")}</Notice>}
        <label>
          <span>{t("login.name")}</span>
          <input className="field" name="name" autoComplete="username" autoCapitalize="none" spellCheck={false} required autoFocus />
        </label>
        <label>
          <span>{t("login.password")}</span>
          <input className="field" name="password" type="password" autoComplete="current-password" required />
        </label>
        <button type="submit" className="button button-main" disabled={busy}>
          {t(busy ? "login.busy" : "login.submit")}
        </button>
        <p className="muted small">{t("login.help")}</p>
      </form>
      <LanguageChoice />
    </main>
  );
}
