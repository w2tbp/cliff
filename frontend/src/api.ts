export interface Account {
  id: string;
  username: string;
}
export interface Book {
  id: string;
  title: string;
  author: string;
  createdAt: string;
  status: "empty" | "imported" | "ready";
}
export interface Source {
  id: string;
  bookId: string;
  filename: string;
  encoding: string;
  byteSize: number;
  charCount: number;
  cleaned: boolean;
  split: boolean;
  createdAt: string;
  preview: string;
}
export interface Chapter {
  id: string;
  title: string;
  position: number;
  startOffset: number;
  endOffset: number;
  charCount: number;
  confidence: "high" | "medium" | "low" | "manual";
  abnormal: "" | "TOO_SHORT" | "TOO_LONG";
  updatedAt: string;
}
export interface ChapterContent {
  chapter: Chapter;
  content: string;
}
export interface CleaningPreview {
  rules: { id: string; description: string }[];
  matches: { line: number; offset: number; text: string; ruleId: string }[];
}
export interface SearchResult {
  query: string;
  total: number;
  hits: {
    chapterId: string;
    chapterTitle: string;
    offset: number;
    snippet: string;
    matchStart: number;
    matchEnd: number;
  }[];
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
  if (options.body && !(options.body instanceof FormData))
    headers.set("Content-Type", "application/json");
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
    if (
      response.status === 403 &&
      error.code === "CSRF_INVALID" &&
      !csrfRetried
    ) {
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
