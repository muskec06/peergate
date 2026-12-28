import { useCallback, useEffect, useState } from "react";
import { ApiError, get } from "./api";
import { useSession } from "./session";

export type Loaded<T> = { data: T | undefined; error: string | undefined; reload: () => void };

/**
 * Reads a path and reads it again at an interval while the page is visible. Old
 * data stays while newer is loading or if that fails.
 */
export function useApi<T>(path: string, interval = 15_000): Loaded<T> {
  const { ended } = useSession();
  const [state, setState] = useState<{ path: string; data?: T; error?: string }>({ path });
  const [round, setRound] = useState(0);
  const reload = useCallback(() => setRound((n) => n + 1), []);

  useEffect(() => {
    const abort = new AbortController();
    const load = async (poll: boolean) => {
      try {
        const data = await get<T>(path, abort.signal, poll);
        setState({ path, data });
      } catch (error) {
        if (abort.signal.aborted) return;
        const code = error instanceof ApiError ? error.code : "internal";
        if (code === "not_logged_in") return ended();
        setState((old) => (old.path === path && old.data !== undefined ? { path, data: old.data, error: code } : { path, error: code }));
      }
    };
    void load(false);
    const loadIfSeen = () => {
      if (document.visibilityState === "visible") void load(true);
    };
    const timer = setInterval(loadIfSeen, interval);
    document.addEventListener("visibilitychange", loadIfSeen);
    return () => {
      abort.abort();
      clearInterval(timer);
      document.removeEventListener("visibilitychange", loadIfSeen);
    };
  }, [path, interval, round, ended]);

  // While another list of the same page loads, the old rows stay on the screen.
  const samePage = state.path.split("?")[0] === path.split("?")[0];
  return { data: samePage ? state.data : undefined, error: state.path === path ? state.error : undefined, reload };
}
