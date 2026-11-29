import axios, { AxiosError, type Method } from "axios";
import { encryptPayload } from "../transport";

interface Envelope<T> {
  code: number;
  message: string;
  data: T;
  errorCode: string | null;
  timestamp: number;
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

export interface RequestOptions {
  method?: Method;
  body?: unknown;
  responseType?: "json" | "blob";
  skipCsrfRetry?: boolean;
}

const ENCRYPTED: { method: Method; path: string }[] = [
  { method: "POST", path: "/auth/login" },
  { method: "POST", path: "/auth/register" },
  { method: "PUT", path: "/ai/settings" },
];

const http = axios.create({
  baseURL: "/api/v1",
  withCredentials: true,
  timeout: 60_000,
});

let csrf: { token: string; headerName: string } | null = null;

export async function refreshCsrf(): Promise<void> {
  csrf = await request<{ token: string; headerName: string }>("/auth/csrf");
}

export async function request<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const method = (options.method ?? "GET").toUpperCase() as Method;
  let data = options.body;
  if (data !== undefined && !(data instanceof FormData) && typeof data !== "string")
    data = JSON.stringify(data);
  if (
    typeof data === "string" &&
    ENCRYPTED.some((item) => item.method === method && item.path === path)
  ) {
    try {
      data = await encryptPayload(`/api/v1${path}`, method, data);
    } catch {
      throw new ApiError(0, "CRYPTO_UNAVAILABLE", "请求加密失败，请刷新页面后重试");
    }
  }
  const headers: Record<string, string> = {};
  if (typeof data === "string") headers["Content-Type"] = "application/json";
  if (method !== "GET") {
    if (!csrf) await refreshCsrf();
    headers[csrf!.headerName] = csrf!.token;
  }
  try {
    const response = await http.request<Envelope<T> | Blob>({
      url: path,
      method,
      data,
      headers,
      responseType: options.responseType,
    });
    if (options.responseType === "blob") return response.data as T;
    return (response.data as Envelope<T>).data;
  } catch (cause) {
    if (!(cause instanceof AxiosError)) {
      throw new ApiError(0, "NETWORK_ERROR", "无法连接服务，请检查网络后重试");
    }
    const status = cause.response?.status ?? 0;
    if (!cause.response) {
      throw new ApiError(0, "NETWORK_ERROR", "无法连接服务，请检查网络后重试");
    }
    const envelope = cause.response.data as Partial<Envelope<unknown>> | undefined;
    const code = envelope?.errorCode ?? "HTTP_ERROR";
    const message = envelope?.message ?? "操作失败，请稍后重试";
    if (status === 403 && code === "CSRF_INVALID" && !options.skipCsrfRetry) {
      await refreshCsrf();
      return request<T>(path, { ...options, skipCsrfRetry: true });
    }
    throw new ApiError(status, code, message);
  }
}
