import { useEffect, useState } from "react";
import { Api, errorText, type Purpose } from "./api";

export function useList<T>(
  api: Api,
  path: string,
  purpose: Purpose = "config",
) {
  const [items, setItems] = useState<T[]>([]),
    [loading, setLoading] = useState(true),
    [error, setError] = useState(""),
    [generation, refresh] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError("");
    setItems([]);
    void api
      .all<T>(path, controller.signal, purpose)
      .then((value) => {
        if (!controller.signal.aborted) setItems(value);
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(errorText(e));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [api, path, purpose, generation]);
  return { items, loading, error, refresh: () => refresh((v) => v + 1) };
}
