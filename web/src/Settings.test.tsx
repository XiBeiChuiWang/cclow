// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { Api } from "./api";
import { ResourceForm } from "./ResourceForm";
import { scheduleETag } from "./Schedules";
import { SchemaFields } from "./SchemaFields";
import { resourceSchemas } from "./resources";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
test("keeps the edited draft visible on a version conflict", async () => {
  const calls: RequestInit[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url, options) => {
      calls.push(options);
      return new Response(
        JSON.stringify({
          detail: "resource has changed",
          code: "PRECONDITION_FAILED",
        }),
        { status: 412 },
      );
    }),
  );
  render(
    <ResourceForm
      api={new Api({ configKey: "tenant" })}
      kind="agents"
      title="Agent"
      resource={{
        id: "assistant",
        version: 3,
        model_profile_id: "m",
        system_prompt: "old",
        tenant_id: "private",
      }}
      onClose={() => {}}
      onSaved={() => {}}
    />,
  );
  fireEvent.change(screen.getByLabelText("系统提示词"), {
    target: { value: "新的系统指令" },
  });
  fireEvent.click(screen.getByRole("button", { name: "保存配置" }));
  await screen.findByText(
    "配置已被其他操作修改。草稿已保留，请重新加载后再保存。",
  );
  expect(
    (screen.getByLabelText("系统提示词") as HTMLTextAreaElement).value,
  ).toBe("新的系统指令");
  expect(new Headers(calls[0].headers).get("If-Match")).toBe('"v3"');
  expect(JSON.parse(calls[0].body as string)).toEqual({
    system_prompt: "新的系统指令",
  });
});
test("submits JSON arrays and preserves schedule generation in If-Match", async () => {
  const calls: RequestInit[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url, options) => {
      calls.push(options);
      return new Response("{}");
    }),
  );
  render(
    <ResourceForm
      api={new Api({ configKey: "tenant" })}
      kind="agents"
      title="Agent"
      resource={{ id: "assistant", version: 2, model_profile_id: "m" }}
      onClose={() => {}}
      onSaved={() => {}}
    />,
  );
  fireEvent.change(screen.getByLabelText("允许的 MCP 服务 JSON"), {
    target: { value: '["search","calendar"]' },
  });
  fireEvent.click(screen.getByRole("button", { name: "保存配置" }));
  await waitFor(() => expect(calls.length).toBe(1));
  expect(JSON.parse(calls[0].body as string)).toEqual({
    mcp_server_ids: ["search", "calendar"],
  });
  expect(scheduleETag({ version: 3, generation: 8 })).toBe('"s3-g8"');
});
test("optional Feishu fields do not block an API binding form", () => {
  const { container } = render(
    <form>
      <SchemaFields
        schema={resourceSchemas["channel-bindings"]}
        value={{ id: "web", agent_id: "assistant", kind: "api" }}
        onChange={() => {}}
      />
    </form>,
  );
  expect(container.querySelector("form")!.checkValidity()).toBe(true);
});
