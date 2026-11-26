import type { Connection, Page } from "./types";

export type Purpose = "runtime" | "config" | "platform";
export interface RequestOptions {
  method?: string;
  purpose?: Purpose;
  body?: unknown;
  version?: number | string;
  signal?: AbortSignal;
  idempotencyKey?: string;
  headers?: Record<string, string>;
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
async function readJSON(response: Response) {
  try {
    return await response.json();
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
    throw new ApiError(
      response.status,
      "INVALID_RESPONSE",
      "接口没有返回有效的 JSON 数据，请检查服务地址或访问代理。",
    );
  }
}
export class Api {
  constructor(readonly connection: Partial<Connection>) {}
  key(purpose: Purpose = "runtime") {
    const key =
      purpose === "platform"
        ? this.connection.platformKey
        : purpose === "config"
          ? this.connection.configKey
          : this.connection.appKey || this.connection.configKey;
    if (!key)
      throw new Error(
        `请先在连接设置中填写${purpose === "platform" ? "平台" : purpose === "config" ? "配置" : "应用"} Key`,
      );
    return key;
  }
  url(path: string) {
    const base = (this.connection.baseUrl || "").replace(/\/+$/, "");
    if (base) {
      const parsed = new URL(base);
      if (
        !["http:", "https:"].includes(parsed.protocol) ||
        parsed.username ||
        parsed.password ||
        parsed.search ||
        parsed.hash
      ) {
        throw new Error(
          "服务地址必须是 HTTP / HTTPS 地址，且不能包含凭证、查询参数或片段",
        );
      }
    }
    if (!path.startsWith("/") || path.startsWith("//"))
      throw new Error("无效 API 路径");
    return base + path;
  }
  private fetch(path: string, options: RequestInit = {}) {
    const url = this.url(path);
    const target = new URL(
      url,
      globalThis.location?.href || "http://localhost",
    );
    const headers = new Headers(options.headers);
    if (
      ["ngrok-free.dev", "ngrok-free.app", "ngrok.app", "ngrok.io"].some(
        (domain) =>
          target.hostname === domain || target.hostname.endsWith(`.${domain}`),
      )
    ) {
      // ngrok's browser interstitial also applies to cookie-free API and SSE requests.
      headers.set("ngrok-skip-browser-warning", "true");
    }
    return fetch(url, {
      ...options,
      headers,
      cache: "no-store",
      credentials: "omit",
      redirect: "error",
    });
  }
  async ready(signal?: AbortSignal) {
    const response = await this.fetch("/readyz", { signal });
    if (!response.ok) return false;
    const result = await readJSON(response);
    return result?.status === "ready";
  }
  async response(path: string, options: RequestOptions = {}) {
    const method = options.method || "GET";
    const headers = new Headers(options.headers);
    headers.set("Authorization", `Bearer ${this.key(options.purpose)}`);
    if (!["GET", "HEAD"].includes(method)) {
      headers.set(
        "Idempotency-Key",
        options.idempotencyKey || crypto.randomUUID(),
      );
      if (options.body !== undefined)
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
    const response = await this.fetch(path, {
      method,
      headers,
      body:
        options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: options.signal,
    });
    if (!response.ok) {
      const problem = await response.json().catch(() => ({}));
      throw new ApiError(
        response.status,
        problem.code || "HTTP_ERROR",
        problem.detail ||
          problem.error?.message ||
          problem.title ||
          `请求失败（${response.status}）`,
      );
    }
    return response;
  }
  async request<T>(path: string, options: RequestOptions = {}): Promise<T> {
    const response = await this.response(path, options);
    return response.status === 204
      ? (undefined as T)
      : ((await readJSON(response)) as T);
  }
  async all<T>(
    path: string,
    signal?: AbortSignal,
    purpose: Purpose = "runtime",
  ): Promise<T[]> {
    const items: T[] = [];
    let cursor = "";
    const seen = new Set<string>();
    do {
      const page = await this.request<Page<T>>(
        path +
          (cursor
            ? `${path.includes("?") ? "&" : "?"}cursor=${encodeURIComponent(cursor)}`
            : ""),
        { signal, purpose },
      );
      items.push(...page.items);
      if (!page.has_more) break;
      if (!page.next_cursor || seen.has(page.next_cursor))
        throw new Error("分页游标异常，请刷新后重试");
      cursor = page.next_cursor;
      seen.add(cursor);
    } while (!signal?.aborted);
    return items;
  }
}

export function errorText(error: unknown) {
  if (error instanceof ApiError && error.status === 412)
    return "配置已被其他操作修改。草稿已保留，请重新加载后再保存。";
  if (error instanceof ApiError && error.status === 401)
    return "Key 无效或已过期，请检查连接设置。";
  if (error instanceof ApiError && error.status === 403)
    return "当前 Key 没有此操作权限，请检查 Key 用途。";
  return error instanceof Error ? error.message : "请求失败，请重试";
}
