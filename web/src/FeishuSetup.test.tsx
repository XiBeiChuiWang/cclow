// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Api } from "./api";
import { FeishuSetup } from "./FeishuSetup";
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
test("websocket setup omits public callback and displays actual connection/run/delivery status", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) =>
      Response.json(
        path.includes("/connection")
          ? {
              status: "connected",
              mode: "websocket",
              last_event_at: "2026-11-26T15:00:00Z",
            }
          : path.includes("/runs")
            ? {
                items: [
                  { id: "run-1", binding_id: "bot", status: "succeeded" },
                ],
                has_more: false,
              }
            : path.includes("/deliveries")
              ? {
                  items: [
                    { id: "d-1", binding_id: "bot", status: "delivered" },
                  ],
                  has_more: false,
                }
              : { public_url: "https://core.example" },
      ),
    ),
  );
  render(
    <FeishuSetup
      api={new Api("docs")}
      bindings={[
        {
          id: "bot",
          version: 1,
          kind: "feishu",
          feishu: { mode: "websocket" },
        },
      ]}
    />,
  );
  expect(await screen.findByText("已连接飞书")).toBeTruthy();
  expect(screen.getByText(/无需公网地址或内网穿透/)).toBeTruthy();
  expect(screen.queryByLabelText("核心服务公网地址")).toBeNull();
  expect(await screen.findByText("任务已完成")).toBeTruthy();
  expect(await screen.findByText("回复已送达")).toBeTruthy();
});
test("legacy webhook setup builds binding specific callback without changing deployment config", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) =>
      Response.json(
        path.includes("/connection")
          ? { status: "webhook" }
          : path.includes("/info")
            ? { public_url: "https://core.example" }
            : { items: [], has_more: false },
      ),
    ),
  );
  render(
    <FeishuSetup
      api={new Api("docs")}
      bindings={[{ id: "legacy", version: 1, kind: "feishu", feishu: {} }]}
    />,
  );
  expect(
    await screen.findByText(
      "https://core.example/ingress/v1/feishu/legacy/events",
    ),
  ).toBeTruthy();
  fireEvent.change(screen.getByLabelText("核心服务公网地址"), {
    target: { value: "https://other.example/" },
  });
  expect(
    screen.getByText("https://other.example/ingress/v1/feishu/legacy/events"),
  ).toBeTruthy();
  expect(await screen.findByText("等待第一条消息")).toBeTruthy();
});
test("processing feedback is never reported as a delivered final answer", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) =>
      Response.json(
        path.includes("/connection")
          ? { status: "connected" }
          : path.includes("/runs")
            ? { items: [{ id: "run-1", status: "running" }] }
            : path.includes("/deliveries")
              ? {
                  items: [
                    {
                      id: "receipt",
                      status: "delivered",
                      event_type: "channel.feishu.received",
                    },
                  ],
                }
              : {},
      ),
    ),
  );
  render(
    <FeishuSetup
      api={new Api("docs")}
      bindings={[
        {
          id: "bot",
          version: 1,
          kind: "feishu",
          feishu: { mode: "websocket" },
        },
      ]}
    />,
  );
  expect(await screen.findByText("任务状态：running")).toBeTruthy();
  expect(screen.queryByText("回复已送达")).toBeNull();
  expect(screen.getByText("暂无回复投递")).toBeTruthy();
});
