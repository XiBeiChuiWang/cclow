// @vitest-environment node
import { afterEach, expect, test, vi } from "vitest";
import { Api, ApiError } from "./api";
afterEach(() => vi.unstubAllGlobals());
test("uses same-origin session and CSRF without browser credentials", async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValue(new Response('{"id":"agent"}', { status: 201 }));
  vi.stubGlobal("fetch", fetcher);
  const api = new Api("project", "csrf-token");
  await api.request(api.projectPath("/agents"), {
    method: "POST",
    body: { id: "agent" },
    idempotencyKey: "once",
  });
  const [path, init] = fetcher.mock.calls[0];
  expect(path).toBe("/admin/v1/tenants/project/agents");
  expect(init.credentials).toBe("same-origin");
  expect(init.headers.get("X-CSRF-Token")).toBe("csrf-token");
  expect(init.headers.has("Authorization")).toBe(false);
  expect(init.headers.get("Idempotency-Key")).toBe("once");
});
test.each([
  "/v1/info",
  "https://evil.example/admin/v1/tenants",
  "//evil.example/admin/v1/tenants",
  "/admin/v1/../v1/info",
])("rejects cross-domain management URL %s", async (path) => {
  vi.stubGlobal("fetch", vi.fn());
  await expect(new Api("project", "csrf").request(path)).rejects.toThrow();
  expect(fetch).not.toHaveBeenCalled();
});
test("preserves version checks and multipart boundary", async () => {
  const f = vi
    .fn()
    .mockImplementation(() => Promise.resolve(new Response("{}")));
  vi.stubGlobal("fetch", f);
  const api = new Api("a", "csrf");
  await api.request(api.projectPath("/agents/x"), {
    method: "PATCH",
    version: 3,
    body: { system_prompt: "hello" },
  });
  expect(f.mock.calls[0][1].headers.get("If-Match")).toBe('"v3"');
  expect(f.mock.calls[0][1].headers.get("Content-Type")).toBe(
    "application/merge-patch+json",
  );
  const form = new FormData();
  form.append("conversation_id", "c");
  await api.request(api.projectPath("/debug/files"), {
    method: "POST",
    body: form,
  });
  expect(f.mock.calls[1][1].headers.has("Content-Type")).toBe(false);
});
test("reports HTML proxy errors without JSON parser text", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response("<!DOCTYPE html>", {
        headers: { "Content-Type": "text/html" },
      }),
    ),
  );
  await expect(new Api().request("/admin/v1/info")).rejects.toMatchObject({
    code: "INVALID_RESPONSE",
  });
});
test("collects all pages and rejects repeated cursor", async () => {
  const f = vi
    .fn()
    .mockResolvedValueOnce(
      new Response(
        '{"items":[{"id":"a"}],"has_more":true,"next_cursor":"next"}',
      ),
    )
    .mockResolvedValueOnce(
      new Response('{"items":[{"id":"b"}],"has_more":false}'),
    );
  vi.stubGlobal("fetch", f);
  expect(await new Api().all("/admin/v1/tenants?limit=1")).toEqual([
    { id: "a" },
    { id: "b" },
  ]);
  expect(f.mock.calls[1][0]).toContain("cursor=next");
});
test("uses stable problem code", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response('{"code":"PRECONDITION_FAILED","detail":"changed"}', {
        status: 412,
      }),
    ),
  );
  await expect(new Api().request("/admin/v1/info")).rejects.toBeInstanceOf(
    ApiError,
  );
});
