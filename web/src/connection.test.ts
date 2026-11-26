// @vitest-environment jsdom
import { afterEach, expect, test } from "vitest";
import { readSession, persistSession } from "./connection";
const state = {
  activeId: "a",
  connections: [
    {
      id: "a",
      name: "文档助手",
      baseUrl: "",
      tenantId: "docs",
      appKey: "app-secret",
      configKey: "config-secret",
      platformKey: "",
    },
  ],
};
afterEach(() => {
  window.sessionStorage.clear();
  window.localStorage.clear();
});
test("stores credentials only when explicitly remembering the current tab", () => {
  persistSession(state, false);
  expect(sessionStorage.length).toBe(0);
  persistSession(state, true);
  expect(readSession()).toEqual(state);
  expect(window.localStorage.length).toBe(0);
  persistSession(state, false);
  expect(readSession()).toBeNull();
});
test("treats corrupted persisted data as an unconfigured connection", () => {
  sessionStorage.setItem("cclow.connections.v1", "{broken");
  expect(readSession()).toBeNull();
});
