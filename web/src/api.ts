import type { Page } from "./types";
export interface RequestOptions {
  method?: string;
  body?: unknown;
  version?: number | string;
  signal?: AbortSignal;
  idempotencyKey?: string;
  headers?: Record<string, string>;
}
export interface Session {
  authenticated: boolean;
  csrf_token: string;
  expires_at: string;
  idle_expires_at: string;
}
export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}
export class Api {
  constructor(
    readonly tenantId = "",
    readonly csrfToken = "",
  ) {}
  projectPath(suffix = "") {
    if (!this.tenantId) throw new Error("请先选择项目");
    return `/admin/v1/tenants/${encodeURIComponent(this.tenantId)}${suffix}`;
  }
  async response(path: string, options: RequestOptions = {}) {
    if (
      !(path === "/console/session" || path.startsWith("/admin/v1/")) ||
      path.includes("..") ||
      path.includes("\\") ||
      path.startsWith("//")
    )
      throw new Error("管理页面只允许调用同源管理接口");
    const method = options.method || "GET",
      headers = new Headers(options.headers),
      form =
        typeof FormData !== "undefined" && options.body instanceof FormData;
    // Authentication is exclusively the Web's HttpOnly session Cookie.
    headers.delete("Authorization");
    if (!["GET", "HEAD"].includes(method)) {
      headers.set("X-CSRF-Token", this.csrfToken);
      if (path !== "/console/session")
        headers.set(
          "Idempotency-Key",
          options.idempotencyKey || crypto.randomUUID(),
        );
      if (options.body !== undefined && !form)
        headers.set(
          "Content-Type",
          method === "PATCH"
            ? "application/merge-patch+json"
            : "application/json",
        );
    }
    if (options.version !== undefined)
      headers.set(
        "If-Match",
        typeof options.version === "number"
          ? `"v${options.version}"`
          : options.version,
      );
    const response = await fetch(path, {
      method,
      headers,
      body:
        options.body === undefined
          ? undefined
          : form
            ? (options.body as FormData)
            : JSON.stringify(options.body),
      signal: options.signal,
      cache: "no-store",
      credentials: "same-origin",
      redirect: "error",
    });
    if (!response.ok) {
      const problem = await response.json().catch(() => ({}));
      if (
        response.status === 401 &&
        path !== "/console/session" &&
        typeof window !== "undefined"
      )
        window.dispatchEvent(new Event("console:session-expired"));
      throw new ApiError(
        response.status,
        problem.code || "HTTP_ERROR",
        problem.detail || problem.title || `请求失败（${response.status}）`,
      );
    }
    return response;
  }
  async request<T>(path: string, options: RequestOptions = {}): Promise<T> {
    const response = await this.response(path, options);
    if (response.status === 204) return undefined as T;
    try {
      return (await response.json()) as T;
    } catch {
      throw new ApiError(
        response.status,
        "INVALID_RESPONSE",
        "接口返回了无效数据，请检查 Web 与 Core 服务连接。",
      );
    }
  }
  async all<T>(path: string, signal?: AbortSignal): Promise<T[]> {
    const items: T[] = [],
      seen = new Set<string>();
    let cursor = "";
    do {
      const page = await this.request<Page<T>>(
        path +
          (cursor
            ? `${path.includes("?") ? "&" : "?"}cursor=${encodeURIComponent(cursor)}`
            : ""),
        { signal },
      );
      items.push(...page.items);
      if (!page.has_more) break;
      if (!page.next_cursor || seen.has(page.next_cursor))
        throw new Error("分页游标异常，请刷新重试");
      cursor = page.next_cursor;
      seen.add(cursor);
    } while (!signal?.aborted);
    return items;
  }
  async download(path: string, filename: string) {
    const response = await this.response(path);
    const url = URL.createObjectURL(await response.blob());
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = filename;
    anchor.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
}
export function errorText(error: unknown) {
  if (error instanceof ApiError) {
    if (error.code === "INVALID_ADMIN_KEY")
      return "管理员口令不正确，请重新输入。";
    if (error.code === "LOGIN_RATE_LIMIT")
      return "登录失败次数过多，请一分钟后重试。";
    if (error.code === "RESOURCE_IN_USE")
      return "此配置仍被 Agent、接入或定时任务引用，请先调整关联配置。";
    if (error.code === "MODEL_REF_REQUIRED")
      return "请明确选择模型来源与模型。";
    if (error.code === "SECRET_UNAVAILABLE")
      return "所需凭证不可用，请检查模型或渠道的密钥配置。";
    if (error.status === 412)
      return "配置已被其他操作修改，草稿已保留。请关闭后重新加载再编辑。";
    if (error.status === 401) return "登录已过期，请重新登录管理后台。";
    if (error.code === "CORE_UNAVAILABLE")
      return "暂时无法连接核心服务，请检查 Core 是否已启动。";
    if (error.code === "CSRF_REJECTED")
      return "登录状态发生变化，请刷新页面后重试。";
  }
  return error instanceof Error ? error.message : "请求失败，请重试";
}
