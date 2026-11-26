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
test("selects Responses and saves the official Sol model with its existing secret", async () => {
  const calls: RequestInit[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url, options) => {
      calls.push(options);
      return new Response("{}");
    }),
  );
  const saved = vi.fn();
  render(
    <ResourceForm
      api={new Api({ configKey: "tenant" })}
      kind="model-profiles"
      title="模型服务"
      resource={{
        id: "openai",
        version: 1,
        protocol: "openai_chat",
        endpoint: "https://api.openai.com/v1",
        model_id: "gpt-4.1-mini",
        api_key_env: "secret:existing",
        context_window: 128000,
        max_output_tokens: 16384,
        timeout_seconds: 120,
      }}
      onClose={() => {}}
      onSaved={saved}
    />,
  );
  fireEvent.change(screen.getByLabelText("接口协议"), {
    target: { value: "openai_responses" },
  });
  fireEvent.change(screen.getByLabelText("模型名称"), {
    target: { value: "gpt-6.1-sol" },
  });
  expect((screen.getByLabelText("接口协议") as HTMLSelectElement).value).toBe(
    "openai_responses",
  );
  fireEvent.click(screen.getByRole("button", { name: "保存配置" }));
  await waitFor(() => expect(saved).toHaveBeenCalledOnce());
  expect(calls).toHaveLength(1);
  expect(JSON.parse(calls[0].body as string)).toEqual({
    protocol: "openai_responses",
    model_id: "gpt-6.1-sol",
  });
  expect(new Headers(calls[0].headers).get("If-Match")).toBe('"v1"');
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

test("switches an execution environment to local without submitting container settings", async () => {
 const calls: RequestInit[]=[];
 vi.stubGlobal("fetch",vi.fn(async(_url,options)=>{calls.push(options);return new Response("{}");}));
 render(<ResourceForm api={new Api({configKey:"tenant"})} kind="environments" title="执行环境" onClose={()=>{}} onSaved={()=>{}} />);
 fireEvent.change(screen.getByLabelText("资源 ID *"),{target:{value:"host-cli"}});
 fireEvent.change(screen.getByLabelText(/^执行模式/),{target:{value:"local"}});
 expect(screen.queryByLabelText(/容器镜像/)).toBeNull();
 expect(screen.queryByLabelText(/内存（MiB）/)).toBeNull();
 expect(screen.getByText(/本机执行不提供系统级租户隔离/)).toBeTruthy();
 fireEvent.click(screen.getByRole("button",{name:"保存配置"}));
 await waitFor(()=>expect(calls.length).toBe(1));
 expect(JSON.parse(calls[0].body as string)).toEqual({id:"host-cli",driver:"local",timeout_seconds:60});
});

test("HTTP MCP configuration does not require an optional execution image", () => {
 const {container}=render(<form><SchemaFields schema={resourceSchemas["mcp-servers"]} value={{id:"remote",transport:"http",endpoint:"https://tools.example.com/mcp"}} onChange={()=>{}} /></form>);
 expect(container.querySelector("form")!.checkValidity()).toBe(true);
});
