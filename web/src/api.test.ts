// @vitest-environment node
import { createServer, type Server } from "node:http";
import { afterAll, beforeAll, expect, test } from "vitest";
import { Api, ApiError } from "./api";

let server: Server;
let url: string;
const requests: {
  url: string;
  headers: Record<string, unknown>;
  body: string;
}[] = [];
beforeAll(async () => {
  server = createServer(async (req, res) => {
    let body = "";
    for await (const chunk of req) body += chunk;
    requests.push({ url: req.url!, headers: req.headers, body });
    res.setHeader("Content-Type", "application/json");
    if (req.url === "/problem") {
      res
        .writeHead(412)
        .end(
          JSON.stringify({
            error: { code: "PRECONDITION_FAILED", message: "changed" },
            detail: "changed",
          }),
        );
    } else if (req.url?.startsWith("/pages")) {
      res.end(
        JSON.stringify(
          req.url.includes("cursor=next")
            ? { items: [{ id: "b" }], has_more: false }
            : { items: [{ id: "a" }], has_more: true, next_cursor: "next" },
        ),
      );
    } else res.end(JSON.stringify({ ok: true }));
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  url = `http://127.0.0.1:${(server.address() as { port: number }).port}`;
});
afterAll(() => new Promise<void>((resolve) => server.close(() => resolve())));

test("uses the selected purpose key and safe versioned mutations", async () => {
  const api = new Api({
    baseUrl: url,
    appKey: "runtime",
    configKey: "tenant",
    platformKey: "platform",
  });
  await api.request("/resource", {
    method: "PATCH",
    purpose: "config",
    version: 3,
    body: { model_id: "new" },
  });
  const first = requests.at(-1)!;
  expect(first.headers.authorization).toBe("Bearer tenant");
  expect(first.headers["if-match"]).toBe('"v3"');
  expect(first.headers["content-type"]).toBe("application/merge-patch+json");
  expect(JSON.parse(first.body)).toEqual({ model_id: "new" });
  expect(first.headers["idempotency-key"]).toBeTruthy();
  await api.request("/resource", { method: "POST", body: {} });
  expect(requests.at(-1)!.headers.authorization).toBe("Bearer runtime");
  expect(requests.at(-1)!.headers["idempotency-key"]).not.toBe(
    first.headers["idempotency-key"],
  );
  await api.request("/admin", { purpose: "platform" });
  expect(requests.at(-1)!.headers.authorization).toBe("Bearer platform");
});
test("retains HTTP status for conflict UI and reads all cursor pages", async () => {
  const api = new Api({ baseUrl: url, configKey: "tenant" });
  await expect(api.request("/problem")).rejects.toMatchObject({
    status: 412,
    message: "changed",
  });
  expect(await api.all("/pages?limit=100")).toEqual([{ id: "a" }, { id: "b" }]);
  expect(new ApiError(401, "UNAUTHORIZED", "expired").status).toBe(401);
});
test("never falls back from config purpose to application or platform keys", async () => {
  const api = new Api({
    baseUrl: url,
    appKey: "app-only",
    platformKey: "platform",
  });
  const count = requests.length;
  await expect(api.request("/config", { purpose: "config" })).rejects.toThrow(
    "配置 Key",
  );
  expect(requests.length).toBe(count);
});
