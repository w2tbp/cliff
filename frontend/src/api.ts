export interface Account {
  id: string;
  username: string;
}
export interface Book {
  id: string;
  title: string;
  author: string;
  createdAt: string;
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}

let csrf: { token: string; headerName: string } | null = null;

export async function refreshCsrf(): Promise<void> {
  csrf = await request("/auth/csrf");
}

export async function request<T>(
  path: string,
  options: RequestInit = {},
  csrfRetried = false,
): Promise<T> {
  const headers = new Headers(options.headers);
  if (options.body) headers.set("Content-Type", "application/json");
  if (options.method && options.method !== "GET") {
    if (!csrf) await refreshCsrf();
    headers.set(csrf!.headerName, csrf!.token);
  }
  let response: Response;
  try {
    response = await fetch(`/api${path}`, {
      ...options,
      headers,
      credentials: "same-origin",
      cache: "no-store",
    });
  } catch {
    throw new ApiError(0, "NETWORK_ERROR", "无法连接服务，请检查网络后重试");
  }
  if (!response.ok) {
    const error = (await response.json().catch(() => ({}))) as {
      code?: string;
      message?: string;
    };
    if (response.status === 403 && error.code === "CSRF_INVALID" && !csrfRetried) {
      await refreshCsrf();
      return request<T>(path, options, true);
    }
    throw new ApiError(
      response.status,
      error.code ?? "HTTP_ERROR",
      error.message ?? "操作失败，请稍后重试",
    );
  }
  return response.status === 204
    ? (undefined as T)
    : (response.json() as Promise<T>);
}
