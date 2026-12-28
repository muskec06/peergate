import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { ApiError, get, logout as callLogout, type Me } from "./api";

type State = { kind: "loading" } | { kind: "out"; ended: boolean } | { kind: "in"; me: Me } | { kind: "error"; code: string };

type Session = {
  state: State;
  entered: (me: Me) => void;
  ended: () => void; // the server does not know the session any more
  logout: () => Promise<void>;
  retry: () => void;
};
const Context = createContext<Session | null>(null);

export function SessionProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<State>({ kind: "loading" });
  const load = useCallback(async () => {
    try {
      setState({ kind: "in", me: await get<Me>("me") });
    } catch (error) {
      const code = error instanceof ApiError ? error.code : "internal";
      setState(code === "not_logged_in" ? { kind: "out", ended: false } : { kind: "error", code });
    }
  }, []);
  useEffect(() => void load(), [load]);
  const ended = useCallback(() => setState({ kind: "out", ended: true }), []);
  const value = useMemo<Session>(
    () => ({
      state,
      entered: (me) => setState({ kind: "in", me }),
      ended,
      logout: async () => {
        try {
          await callLogout();
          setState({ kind: "out", ended: false });
        } catch (error) {
          setState({ kind: "error", code: error instanceof ApiError ? error.code : "internal" });
        }
      },
      retry: () => {
        setState({ kind: "loading" });
        void load();
      },
    }),
    [state, ended, load],
  );
  return <Context value={value}>{children}</Context>;
}

export function useSession(): Session {
  const value = useContext(Context);
  if (!value) throw new Error("no SessionProvider");
  return value;
}
