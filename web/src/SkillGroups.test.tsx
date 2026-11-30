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
import { PublicResources, PublicSkillPicker } from "./PublicResources";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const members = [
  { id: "lark-doc", revision_id: "rev_doc" },
  { id: "lark-shared", revision_id: "rev_shared" },
];

test("publishes a GitHub selection as a group and retries group creation without republishing members", async () => {
  const groupWrites: { body: unknown; key: string | null }[] = [];
  const skillWrites: string[] = [];
  let created = false;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (path === "/admin/v1/skill-imports") {
        return Response.json({
          id: "import-job",
          status: "succeeded",
          result: {
            candidates: members.map(({ id }) => ({
              path: `skills/${id}`,
              name: id,
              description: id,
              files: {},
              content_version: id,
            })),
          },
        });
      }
      if (path === "/admin/v1/skill-imports/import-job/skills") {
        const body = JSON.parse(String(init?.body));
        skillWrites.push(body.id);
        return Response.json(members.find((item) => item.id === body.id));
      }
      if (path === "/admin/v1/skill-groups" && init?.method === "POST") {
        groupWrites.push({
          body: JSON.parse(String(init.body)),
          key: new Headers(init.headers).get("Idempotency-Key"),
        });
        if (groupWrites.length === 1)
          return Response.json({ detail: "连接中断，请重试" }, { status: 502 });
        created = true;
        return Response.json({
          id: "larksuite-cli",
          version: 1,
          name: "飞书 CLI",
        });
      }
      if (path.startsWith("/admin/v1/skill-groups?"))
        return Response.json({
          items: created
            ? [
                {
                  id: "larksuite-cli",
                  version: 1,
                  name: "飞书 CLI",
                  skills: members,
                },
              ]
            : [],
        });
      return Response.json({ items: [] });
    }),
  );
  render(<PublicResources api={new Api("", "csrf")} />);
  fireEvent.click(screen.getByRole("button", { name: "从 GitHub 导入" }));
  fireEvent.change(screen.getByLabelText("公开 GitHub 仓库地址"), {
    target: { value: "https://github.com/larksuite/cli" },
  });
  fireEvent.click(screen.getByRole("button", { name: "解析仓库" }));
  await screen.findByText("lark-doc", { selector: "strong" });
  fireEvent.click(screen.getByRole("checkbox", { name: "保存为 Skill 组" }));
  fireEvent.change(screen.getByLabelText("Skill 组名称"), {
    target: { value: "飞书 CLI" },
  });
  fireEvent.click(screen.getByRole("button", { name: "发布 Skill 组" }));
  await screen.findByText("连接中断，请重试");
  expect(skillWrites).toEqual(["lark-doc", "lark-shared"]);
  fireEvent.click(screen.getByRole("button", { name: "发布 Skill 组" }));
  await screen.findByText("飞书 CLI", { selector: "strong" });
  expect(groupWrites[1]).toEqual(groupWrites[0]);
  expect(groupWrites[0].body).toEqual({
    id: "larksuite-cli",
    name: "飞书 CLI",
    skills: members,
  });
  expect(skillWrites).toEqual(["lark-doc", "lark-shared"]);
});

test("selecting a group adds its pinned members and preserves a project's existing Skills", async () => {
  const attached: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (path.startsWith("/admin/v1/skill-groups?"))
        return Response.json({
          items: [
            { id: "lark", version: 1, name: "飞书 CLI", skills: members },
          ],
        });
      if (path.startsWith("/admin/v1/skills?"))
        return Response.json({
          items: members.map(({ id }) => ({
            id,
            version: 2,
            revision_id: `new_${id}`,
          })),
        });
      if (path === "/admin/v1/tenants/docs/skills" && init?.method === "POST")
        attached.push(JSON.parse(String(init.body)));
      return Response.json({});
    }),
  );
  const saved = vi.fn();
  render(
    <PublicSkillPicker
      api={new Api("docs", "csrf")}
      existing={[{ id: "lark-shared", version: 1 }]}
      onClose={() => {}}
      onSaved={saved}
    />,
  );
  fireEvent.click(
    await screen.findByRole("button", { name: "选择组 飞书 CLI" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "添加到项目" }));
  await waitFor(() => expect(saved).toHaveBeenCalled());
  expect(attached).toEqual([{ id: "lark-doc", platform_ref: members[0] }]);
});
