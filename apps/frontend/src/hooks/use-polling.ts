import { useCallback, useEffect, useState } from "react";
import { describeError, useRemoteResource, type ResourceError } from "@/hooks/use-remote-resource";

export const POLL_MS = 10000;

/**
 * A resource that is read again every few seconds while the page is visible.
 * The next read is timed from when the last one finished, so reads never
 * overlap. Earlier data stays on screen while reading and after a failure.
 *
 * `load` must be stable for a given `key` (wrap it in useCallback).
 */
export function usePolling<T>(
  key: string,
  load: (signal: AbortSignal) => Promise<T>,
  scope?: string
) {
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null);
  // Kept here so that it does not blink away while the next read is in flight.
  const [error, setError] = useState<ResourceError | undefined>();

  const tracked = useCallback(
    async (signal: AbortSignal) => {
      try {
        const data = await load(signal);
        if (!signal.aborted) {
          setUpdatedAt(new Date());
          setError(undefined);
        }
        return data;
      } catch (err) {
        if (!signal.aborted) setError(describeError(err));
        throw err;
      }
    },
    [load]
  );

  const { data, loading, reload } = useRemoteResource(key, tracked, scope);

  useEffect(() => {
    if (loading) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const schedule = () => {
      clearTimeout(timer);
      if (document.visibilityState !== "hidden") timer = setTimeout(reload, POLL_MS);
    };
    const handleVisibility = () => {
      if (document.visibilityState === "hidden") clearTimeout(timer);
      else reload();
    };
    schedule();
    document.addEventListener("visibilitychange", handleVisibility);
    return () => {
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", handleVisibility);
    };
  }, [loading, reload]);

  return { data, error, loading, reload, updatedAt };
}
