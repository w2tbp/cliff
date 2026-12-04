import { request } from "./http";
import type { HealthStatus } from "./types";

let pending: Promise<HealthStatus> | null = null;

export function fetchHealth(): Promise<HealthStatus> {
  if (!pending) {
    pending = request<HealthStatus>("/health").catch((cause: unknown) => {
      pending = null;
      throw cause;
    });
  }
  return pending;
}
