import type { ApiErrorBody } from "./types";

export type Service = "orchestrator" | "marketdata" | "strategy" | "executor";

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export function apiUrl(service: Service, path: string): string {
  return `${window.location.origin}/api/${service}${path}`;
}

async function toApiError(res: Response): Promise<ApiError> {
  const body = (await res.json().catch(() => null)) as ApiErrorBody | null;
  return new ApiError(
    res.status,
    body?.error?.code ?? "http_error",
    body?.error?.message ?? `${res.status} ${res.statusText || "request failed"}`,
  );
}

interface RequestOptions {
  method?: "GET" | "POST" | "PUT" | "DELETE";
  body?: unknown;
  signal?: AbortSignal;
}

export async function api<T>(service: Service, path: string, opts: RequestOptions = {}): Promise<T> {
  const res = await fetch(apiUrl(service, path), {
    method: opts.method ?? (opts.body === undefined ? "GET" : "POST"),
    headers: opts.body === undefined ? undefined : { "content-type": "application/json" },
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    signal: opts.signal,
  });
  if (!res.ok) throw await toApiError(res);
  const text = await res.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

export async function apiStream(service: Service, path: string, opts: RequestOptions = {}): Promise<Response> {
  const res = await fetch(apiUrl(service, path), {
    method: opts.method ?? (opts.body === undefined ? "GET" : "POST"),
    headers: { accept: "text/event-stream", ...(opts.body === undefined ? {} : { "content-type": "application/json" }) },
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    signal: opts.signal,
  });
  if (!res.ok) throw await toApiError(res);
  return res;
}

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return "Something went wrong";
}
