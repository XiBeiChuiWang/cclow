// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { Api } from "./api";
import { ResourceForm } from "./ResourceForm";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
function mockOptions() {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async (path: string) =>
        new Response(
          JSON.stringify({
            items: path.includes("available-models")
              ? [
                  { id: "same", scope: "platform", model_id: "shared" },
                  { id: "same", scope: "project", model_id: "private" },
                ]
              : path.includes("/environments")
                ? [{ id: "host", driver: "local" }]
                : [],
            has_more: false,
          }),
        ),
    ),
  );
}
test("Agent chooses explicitly scoped shared/project models and environment", async () => {
  mockOptions();
  render(
    <ResourceForm
      api={new Api("a", "csrf")}
      kind="agents"
      title="Agent"
      onClose={() => {}}
      onSaved={() => {}}
    />,
  );
  const model = await screen.findByLabelText("模型 *");
  await waitFor(() => expect(model.querySelectorAll("option").length).toBe(3));
  expect(model.textContent).toContain("公共 · shared");
  expect(model.textContent).toContain("项目 · private");
  expect(await screen.findByText("host · local")).toBeTruthy();
});
test("local environment presents host behavior without container-only fields", async () => {
  mockOptions();
  render(
    <ResourceForm
      api={new Api("a", "csrf")}
      kind="environments"
      title="执行环境"
      onClose={() => {}}
      onSaved={() => {}}
    />,
  );
  fireEvent.change(screen.getByLabelText(/执行模式/), {
    target: { value: "local" },
  });
  expect(screen.getByText(/不提供系统级租户隔离/)).toBeTruthy();
  expect(screen.queryByLabelText(/容器镜像/)).toBeNull();
});

test("resource ID rejects dots while vendor model name accepts them", () => {
  render(
    <ResourceForm
      api={new Api("a", "csrf")}
      kind="model-profiles"
      title="模型"
      scope="platform"
      onClose={() => {}}
      onSaved={() => {}}
    />,
  );
  const id = screen.getByLabelText(/资源 ID \*/) as HTMLInputElement;
  fireEvent.change(id, { target: { value: "6.1sol" } });
  expect(id.checkValidity()).toBe(false);
  fireEvent.change(id, { target: { value: "openai-sol" } });
  expect(id.checkValidity()).toBe(true);
  const model = screen.getByLabelText(/模型名称 \*/) as HTMLInputElement;
  fireEvent.change(model, { target: { value: "gpt-6.1-sol" } });
  expect(model.checkValidity()).toBe(true);
});

test("new Feishu channel defaults to websocket without callback token fields", async () => {
  mockOptions();
  render(
    <ResourceForm
      api={new Api("a", "csrf")}
      kind="channel-bindings"
      title="接入"
      onClose={() => {}}
      onSaved={() => {}}
    />,
  );
  fireEvent.change(screen.getByLabelText("接入类型"), {
    target: { value: "feishu" },
  });
  expect(
    (screen.getByLabelText("消息接收方式") as HTMLSelectElement).value,
  ).toBe("websocket");
  expect(screen.queryByLabelText(/Verification Token/)).toBeNull();
  expect(
    (screen.getByLabelText(/机器人 Open ID/) as HTMLInputElement).required,
  ).toBe(false);
  fireEvent.change(screen.getByLabelText("消息接收方式"), {
    target: { value: "webhook" },
  });
  expect(screen.getByLabelText(/Verification Token/)).toBeTruthy();
  expect(
    (screen.getByLabelText(/机器人 Open ID/) as HTMLInputElement).required,
  ).toBe(true);
});

test("CLI edit switches trusted credential selection and preserves installed binary metadata", async () => {
  const writes: { body: any; headers: Headers }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method === "PATCH") {
        writes.push({
          body: JSON.parse(String(init.body)),
          headers: new Headers(init.headers),
        });
        return Response.json({ id: "cli" });
      }
      return Response.json({
        items: path.includes("cli-auth-providers")
          ? [{ id: "feishu", kind: "feishu_oauth", label: "飞书个人授权" }]
          : path.includes("cli-connections")
            ? [
                {
                  id: "project-account",
                  provider_id: "feishu",
                  mode: "project",
                  status: "active",
                },
              ]
            : path.includes("environments")
              ? [{ id: "host", driver: "local" }]
              : [],
        has_more: false,
      });
    }),
  );
  const saved = vi.fn();
  render(
    <ResourceForm
      api={new Api("a", "csrf")}
      kind="cli-bindings"
      title="CLI"
      resource={{
        id: "cli",
        version: 4,
        command: ["/managed/bin/lark-cli"],
        environment_id: "host",
        installation_id: "installation-1",
        auth: {
          mode: "project",
          provider_id: "feishu",
          connection_id: "project-account",
        },
      }}
      onClose={() => {}}
      onSaved={saved}
    />,
  );
  await screen.findByRole("option", { name: "飞书个人授权" });
  fireEvent.change(screen.getByLabelText("执行时使用的账号"), {
    target: { value: "user" },
  });
  fireEvent.change(screen.getByLabelText("授权适配方式"), {
    target: { value: "feishu" },
  });
  fireEvent.submit(
    screen.getByRole("button", { name: /保存/ }).closest("form")!,
  );
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
  expect(writes[0].body).toEqual({
    auth: { mode: "user", connection_id: null },
  });
  expect(writes[0].headers.get("If-Match")).toBe('"v4"');
  expect(writes[0].body).not.toHaveProperty("installation_id");
});
