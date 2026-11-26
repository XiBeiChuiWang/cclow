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
