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
import { CLIInventoryPanel } from "./CLIInventory";
import { SkillDependencies } from "./SkillDependencies";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
const api = new Api("docs", "csrf");
test("inventory GET never triggers a command; explicit check and optional binding use admin APIs", async () => {
  const writes: { path: string; body: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method !== "GET" && init?.method) {
        writes.push({ path, body: JSON.parse(String(init.body)) });
        if (path.endsWith("/cli-checks"))
          return Response.json({
            id: "check",
            kind: "cli_check",
            status: "succeeded",
          });
        return Response.json({ id: "lark-cli", version: 1 });
      }
      if (path.endsWith("/cli-tools"))
        return Response.json({
          environment_id: "local",
          node_id: "node",
          driver: "local",
          cli_root: "/srv/tools",
          status: "checked",
          items: [
            {
              id: "lark-cli",
              name: "lark-cli",
              command: ["/srv/tools/bin/lark-cli"],
              status: "available",
              software_version: "1.2.3",
            },
          ],
        });
      return Response.json({
        items: [{ id: "local", driver: "local", version: 1 }],
      });
    }),
  );
  render(<CLIInventoryPanel api={api} onBound={() => {}} />);
  expect(await screen.findByText("1.2.3")).toBeTruthy();
  expect(writes).toHaveLength(0);
  fireEvent.click(screen.getByRole("button", { name: "检查软件" }));
  await waitFor(() =>
    expect(writes[0]?.path.endsWith("/cli-checks")).toBe(true),
  );
  fireEvent.click(screen.getByRole("button", { name: "登记与授权" }));
  fireEvent.click(screen.getByRole("button", { name: "保存绑定" }));
  await waitFor(() =>
    expect(
      writes.some(
        (w) =>
          w.path.endsWith("/cli-bindings") &&
          JSON.stringify(w.body).includes('"provides":["lark-cli"]'),
      ),
    ).toBe(true),
  );
});
test("skill dependencies show manifest requirements and save project additions with CAS", async () => {
  const writes: RequestInit[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method === "PATCH") {
        writes.push(init);
        return Response.json({ id: "guide", version: 2 });
      }
      if (path.includes("/dependencies"))
        return Response.json({
          items: [
            {
              name: "lark-cli",
              version: "^1.0.0",
              status: "not_installed",
              error_code: "CLI_DEPENDENCY_MISSING",
            },
          ],
        });
      return Response.json({ items: [{ id: "local", driver: "local" }] });
    }),
  );
  render(
    <SkillDependencies
      api={api}
      resource={{ id: "guide", version: 1 }}
      onClose={() => {}}
      onSaved={() => {}}
    />,
  );
  expect(await screen.findByText("lark-cli")).toBeTruthy();
  expect(screen.getByText("未安装")).toBeTruthy();
  fireEvent.change(screen.getByLabelText("补充 CLI 依赖"), {
    target: { value: "jq >=1.6.0" },
  });
  fireEvent.click(screen.getByRole("button", { name: "保存补充声明" }));
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(JSON.parse(String(writes[0].body))).toEqual({
    cli_requirements: [{ name: "jq", version: ">=1.6.0" }],
  });
  expect(new Headers(writes[0].headers).get("If-Match")).toBe('"v1"');
});
