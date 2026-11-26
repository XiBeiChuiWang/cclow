import { expect, test, vi } from "vitest";
import { Api } from "./api";
import { resourceWrite, makePatch, saveModel } from "./resources";

test("filters read metadata and builds explicit removals for merge patch", () => {
  expect(
    resourceWrite("model-profiles", {
      id: "m",
      model_id: "chat",
      endpoint: "https://api.example.com",
      version: 7,
      tenant_id: "private",
      created_at: "date",
    }),
  ).toEqual({ id: "m", model_id: "chat", endpoint: "https://api.example.com" });
  expect(
    makePatch(
      {
        id: "a",
        system_prompt: "old",
        mcp_server_ids: ["x"],
        context: { trigger_ratio: 0.8, summary_tokens: 10 },
      },
      { id: "a", mcp_server_ids: [], context: { trigger_ratio: 0.7 } },
    ),
  ).toEqual({
    system_prompt: null,
    mcp_server_ids: [],
    context: { trigger_ratio: 0.7, summary_tokens: null },
  });
});
test("leaving the model password empty preserves its secret reference without writing secrets", async () => {
  const calls: { path: string; options: any }[] = [];
  const api = {
    request: vi.fn(async (path, options) => {
      calls.push({ path, options });
      return { id: "m" };
    }),
  } as unknown as Api;
  await saveModel(
    api,
    { id: "m", api_key_env: "secret:original", model_id: "new" },
    "",
    { version: 4 },
  );
  expect(calls).toHaveLength(1);
  expect(calls[0]).toMatchObject({
    path: "/v1/config/model-profiles/m",
    options: {
      method: "PATCH",
      version: 4,
      body: { api_key_env: "secret:original" },
    },
  });
});
test("stores a model password before referencing it and reports partial saves", async () => {
  const calls: { path: string; options: any }[] = [];
  const api = {
    request: vi.fn(async (path, options) => {
      calls.push({ path, options });
      if (path.includes("model-profiles")) throw new Error("model rejected");
      return { id: options.body.id, version: 1 };
    }),
  } as unknown as Api;
  const onSecretSaved = vi.fn();
  await expect(
    saveModel(
      api,
      { id: "m", endpoint: "https://example.com", model_id: "chat" },
      "private-model-key",
      { onSecretSaved },
    ),
  ).rejects.toThrow("密钥已保存");
  expect(calls[0].path).toBe("/v1/config/secrets");
  expect(calls[0].options.body).toMatchObject({
    purpose: "model",
    value: "private-model-key",
  });
  expect(calls[1].options.body.api_key_env).toBe(
    `secret:${calls[0].options.body.id}`,
  );
  expect(onSecretSaved).toHaveBeenCalledWith(
    `secret:${calls[0].options.body.id}`,
  );
});
test("removes cleared optional model settings when editing", async () => {
  let body: unknown;
  const api = {
    request: vi.fn(async (_path, options) => {
      body = options.body;
      return {};
    }),
  } as unknown as Api;
  await saveModel(api, { id: "m", api_key_env: "secret:original" }, "", {
    version: 2,
    previous: {
      id: "m",
      api_key_env: "secret:original",
      parameters: { temperature: 0.5 },
    },
  });
  expect(body).toEqual({ parameters: null });
});

test("never overwrites a shared model secret before the model version check succeeds", async () => {
  const calls: { path: string; options: any }[] = [];
  const api = {
    request: vi.fn(async (path, options) => {
      calls.push({ path, options });
      if (path.includes("model-profiles")) throw new Error("version conflict");
      return { id: options?.body?.id || "shared", version: 3 };
    }),
  } as unknown as Api;
  await expect(
    saveModel(api, { id: "m", api_key_env: "secret:shared" }, "replacement", {
      version: 2,
    }),
  ).rejects.toThrow("密钥已保存");
  expect(calls.some((v) => v.path === "/v1/config/secrets/shared")).toBe(false);
  expect(calls[0]).toMatchObject({
    path: "/v1/config/secrets",
    options: {
      method: "POST",
      body: { purpose: "model", value: "replacement" },
    },
  });
  expect(calls.at(-1)!.options.body.api_key_env).not.toBe("secret:shared");
});
