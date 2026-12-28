import { type FormEvent, type ReactNode, useEffect, useRef, useState } from "react";
import { type Action, ApiError, confirmPassword } from "./api";
import { type Key, useI18n } from "./i18n";
import { useSession } from "./session";
import { Notice, useErrorText } from "./ui";

export function useCan(action: Action): boolean {
  const { state } = useSession();
  return state.kind === "in" && state.me.can.includes(action);
}

/**
 * Asks before something is done, and for the password if it was typed too long
 * ago. The children say what will happen and to whom.
 */
export function ActionDialog(props: { title: string; submit: Key; children: ReactNode; run: () => Promise<void>; close: () => void }) {
  const { t } = useI18n();
  const { ended } = useSession();
  const errorText = useErrorText();
  const dialog = useRef<HTMLDialogElement>(null);
  const [needsPassword, setNeedsPassword] = useState(false);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  useEffect(() => dialog.current?.showModal(), []);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const field = event.currentTarget.elements.namedItem("password") as HTMLInputElement | null;
    setBusy(true);
    setError(undefined);
    try {
      if (field) await confirmPassword(field.value);
      await props.run();
      props.close();
    } catch (e) {
      const code = e instanceof ApiError ? e.code : "internal";
      if (code === "not_logged_in") return ended();
      setBusy(false);
      if (field) field.value = "";
      if (code === "confirm_password") return setNeedsPassword(true);
      if (code !== "wrong_password" && code !== "too_many_attempts") setNeedsPassword(false);
      setError(code);
    }
  };
  return (
    <dialog
      ref={dialog}
      aria-labelledby="action-title"
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) props.close();
      }}
    >
      <form className="dialog" onSubmit={submit}>
        <h2 id="action-title">{props.title}</h2>
        {props.children}
        {error && <Notice tone="bad">{errorText(error)}</Notice>}
        {needsPassword && (
          <label>
            <span>{t("action.password")}</span>
            <input className="field" name="password" type="password" autoComplete="current-password" required autoFocus />
          </label>
        )}
        <div className="dialog-buttons">
          <button type="button" className="button" disabled={busy} onClick={props.close}>
            {t("action.cancel")}
          </button>
          <button type="submit" className="button button-main" disabled={busy}>
            {t(busy ? "action.busy" : props.submit)}
          </button>
        </div>
      </form>
    </dialog>
  );
}
