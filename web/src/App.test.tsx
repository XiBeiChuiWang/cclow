// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "./App";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});
test("one administrator login loads all projects without project keys", async () => {
  window.sessionStorage.setItem(
    "cclow.connections.v1",
    "legacy-credential-cache",
  );
  let logged = false;
  const paths: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      paths.push(path);
      if (path === "/console/session") {
        if (init?.method === "POST") logged = true;
        return new Response(
          JSON.stringify(
            logged
              ? { csrf_token: "csrf", authenticated: true }
              : { code: "SESSION_REQUIRED" },
          ),
          { status: logged ? 200 : 401 },
        );
      }
      return new Response(
        JSON.stringify(
          path.includes("/tenants")
            ? {
                items: [
                  { id: "docs", name: "文档助手", enabled: true },
                  { id: "ops", name: "巡检助手", enabled: true },
                ],
                has_more: false,
              }
            : { features: [], enabled_execution_drivers: ["local"] },
        ),
      );
    }),
  );
  render(<App />);
  await waitFor(() =>
    expect(window.sessionStorage.getItem("cclow.connections.v1")).toBeNull(),
  );
  fireEvent.change(await screen.findByLabelText("管理员口令"), {
    target: { value: "test-secret" },
  });
  fireEvent.click(screen.getByRole("button", { name: "登录管理后台" }));
  expect(await screen.findByText("文档助手")).toBeTruthy();
  expect(screen.getByText("巡检助手")).toBeTruthy();
  expect(
    paths.every((p) => p === "/console/session" || p.startsWith("/admin/v1/")),
  ).toBe(true);
  expect(document.body.textContent).not.toContain("配置 Key");
  await waitFor(() =>
    expect(
      (screen.queryByLabelText("管理员口令") as HTMLInputElement | null)
        ?.value || "",
    ).toBe(""),
  );
});
