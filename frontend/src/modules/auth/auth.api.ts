import { refreshCsrf, request, type Account } from "../../api";

export const fetchStatus = () =>
  request<{ registrationAllowed: boolean }>("/auth/status");

export const fetchMe = () => request<Account>("/auth/me");

export const login = (username: string, password: string) =>
  request<Account>("/auth/login", {
    method: "POST",
    body: { username, password },
  });

export const register = (username: string, password: string) =>
  request<Account>("/auth/register", {
    method: "POST",
    body: { username, password },
  });

export const logout = () => request<void>("/auth/logout", { method: "POST" });

export { refreshCsrf };
