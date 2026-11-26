import { expect, test, vi } from "vitest";
import { Api } from "./api";
import { resourceWrite, makePatch, saveModel } from "./resources";
test("filters read metadata while preserving explicit empty sources and merge removals", () => {
  expect(
    resourceWrite("agents", {
      id: "a",
      version: 3,
      model_ref: { scope: "platform", id: "m" },
      mcp_server_ids: [],
      knowledge_source_ids: null,
    }),
  ).toEqual({
    id: "a",
    model_ref: { scope: "platform", id: "m" },
    mcp_server_ids: [],
    knowledge_source_ids: null,
  });
  expect(
    makePatch(
      {
        id: "a",
        system_prompt: "old",
        context: { summary_tokens: 10, trigger_ratio: 0.8 },
      },
      { id: "a", context: { trigger_ratio: 0.7 } },
    ),
  ).toEqual({
    system_prompt: null,
    context: { summary_tokens: null, trigger_ratio: 0.7 },
  });
});
test("blank password keeps explicit secret reference without writing secrets", async () => {
  const api = new Api("a", "csrf");
  const request = vi.spyOn(api, "request").mockResolvedValue({});
  await saveModel(
    api,
    { id: "m", credential_ref: { scope: "project", id: "key" } },
    "",
    { version: 4 },
  );
  expect(request).toHaveBeenCalledTimes(1);
  expect(request).toHaveBeenCalledWith(
    "/admin/v1/tenants/a/model-profiles/m",
    expect.objectContaining({
      method: "PATCH",
      version: 4,
      body: expect.objectContaining({
        credential_ref: { scope: "project", id: "key" },
      }),
    }),
  );
});
test("model CAS failure cannot overwrite a secret shared by another model", async () => {
  const api = new Api("a", "csrf"),
    calls: { path: string; options: any }[] = [];
  vi.spyOn(api, "request").mockImplementation(async (path, options) => {
    calls.push({ path, options });
    if (path.includes("model-profiles")) throw new Error("version conflict");
    return {} as any;
  });
  const saved = vi.fn();
  await expect(
    saveModel(
      api,
      { id: "m", credential_ref: { scope: "project", id: "shared" } },
      "new-secret",
      { version: 2, onSecretSaved: saved },
    ),
  ).rejects.toThrow("模型尚未保存");
  expect(calls[0].path).toBe("/admin/v1/tenants/a/secrets");
  expect(calls[0].options.body.id).not.toBe("shared");
  expect(calls.some((c) => c.path.endsWith("/secrets/shared"))).toBe(false);
  expect(saved).toHaveBeenCalledWith({
    scope: "project",
    id: calls[0].options.body.id,
  });
  expect(calls[1].options.body.credential_ref.id).toBe(
    calls[0].options.body.id,
  );
});
test("public model and its credential use only platform resources", async () => {
  const api = new Api("a", "csrf"),
    calls: string[] = [];
  vi.spyOn(api, "request").mockImplementation(async (path) => {
    calls.push(path);
    return {} as any;
  });
  await saveModel(
    api,
    { id: "m", endpoint: "https://example.com", model_id: "x" },
    "key",
    { scope: "platform" },
  );
  expect(calls).toEqual(["/admin/v1/secrets", "/admin/v1/model-profiles"]);
});
test("a cleared optional model setting becomes merge-patch null", async () => {
  const api = new Api("a", "csrf"),
    request = vi.spyOn(api, "request").mockResolvedValue({});
  const body = { id: "m", credential_ref: { scope: "project", id: "key" } };
  await saveModel(api, body, "", {
    version: 2,
    previous: { ...body, parameters: { temperature: 0.5 } },
  });
  expect(request).toHaveBeenCalledWith(
    expect.any(String),
    expect.objectContaining({ body: { parameters: null } }),
  );
});

for (const id of ["6.1sol", "中文模型", "openai sol", "a".repeat(97)]) {
  test(`invalid model resource ID ${id.slice(0, 12)} cannot create a secret`, async () => {
    const api = new Api("a", "csrf");
    const request = vi.spyOn(api, "request").mockResolvedValue({});
    await expect(
      saveModel(api, { id, model_id: "gpt-6.1-sol" }, "provider-key", {
        scope: "platform",
      }),
    ).rejects.toThrow(/资源 ID/);
    expect(request).not.toHaveBeenCalled();
  });
}

test("correcting a model ID reuses the already encrypted credential", async () => {
  const api = new Api("a", "csrf");
  const request = vi.spyOn(api, "request").mockResolvedValue({});
  await saveModel(
    api,
    {
      id: "openai-sol",
      model_id: "gpt-6.1-sol",
      credential_ref: { scope: "platform", id: "previously-saved" },
    },
    "",
    { scope: "platform" },
  );
  expect(request).toHaveBeenCalledTimes(1);
  expect(request).toHaveBeenCalledWith(
    "/admin/v1/model-profiles",
    expect.objectContaining({
      body: expect.objectContaining({
        id: "openai-sol",
        model_id: "gpt-6.1-sol",
        credential_ref: { scope: "platform", id: "previously-saved" },
      }),
    }),
  );
});
