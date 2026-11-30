import { useEffect, useState } from "react";
import { Api, errorText } from "./api";
import type { Resource, Run } from "./types";

export interface RunTraceData {
  models: Resource[];
  tools: Resource[];
  loading: boolean;
  error: string;
  refresh: () => void;
}

export function useRunTrace(
  api: Api,
  run?: Pick<Run, "id" | "status">,
  revision?: string,
): RunTraceData {
  const [result, setResult] = useState<{
    api: Api;
    runId: string;
    models: Resource[];
    tools: Resource[];
    error: string;
  }>();
  const [generation, reload] = useState(0);
  const runId = run?.id;
  const status = run?.status;
  useEffect(() => {
    if (!runId) return;
    const controller = new AbortController();
    const { signal } = controller;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const load = async () => {
      const [models, tools] = await Promise.allSettled([
        api.all<Resource>(
          api.projectPath(`/runs/${runId}/model-attempts?limit=100`),
          signal,
        ),
        api.all<Resource>(
          api.projectPath(`/runs/${runId}/tool-invocations?limit=100`),
          signal,
        ),
      ]);
      if (signal.aborted) return;
      const errors = [models, tools].flatMap((item) =>
        item.status === "rejected" ? [errorText(item.reason)] : [],
      );
      setResult((old) => ({
        api,
        runId,
        models:
          models.status === "fulfilled"
            ? models.value
            : old?.api === api && old.runId === runId
              ? old.models
              : [],
        tools:
          tools.status === "fulfilled"
            ? tools.value
            : old?.api === api && old.runId === runId
              ? old.tools
              : [],
        error: [...new Set(errors)].join("。"),
      }));
      if (!["succeeded", "failed", "canceled"].includes(status || ""))
        timer = setTimeout(load, 1500);
    };
    void load();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [api, runId, status, revision, generation]);
  const current =
    result?.api === api && result.runId === runId ? result : undefined;
  return {
    models: current?.models || [],
    tools: current?.tools || [],
    error: current?.error || "",
    loading: !!runId && !current,
    refresh: () => reload((value) => value + 1),
  };
}
