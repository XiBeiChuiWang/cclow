import { useEffect, useState } from "react";
import { Api, errorText } from "./api";
import type { Page } from "./types";

export function useList<T>(
  api: Api,
  path: string,
  { firstPageOnly = false } = {},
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
    const { signal } = controller;
    const request = firstPageOnly
      ? api.request<Page<T>>(path, { signal }).then((page) => {
          if (!Array.isArray(page?.items))
            throw new Error("列表接口返回了无效数据。");
          return page.items;
        })
      : api.all<T>(path, signal);
    void request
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
  }, [api, path, generation, firstPageOnly]);
  return { items, loading, error, refresh: () => refresh((v) => v + 1) };
}
