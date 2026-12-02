import { publicConfig } from "./config";
import { ApiError, isProblemDetail } from "./errors";

export interface HttpRequestOptions {
  signal?: AbortSignal;
  timeoutMs?: number;
  headers?: HeadersInit;
}

type HttpMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

function buildUrl(path: string): string {
  const base = publicConfig.apiBaseUrl.replace(/\/+$/, "");
  const normalizedPath = path.startsWith("/") ? path : `/${path}`;
  return `${base}${normalizedPath}`;
}

async function request<T>(
  method: HttpMethod,
  path: string,
  body?: unknown,
  options: HttpRequestOptions = {},
): Promise<T> {
  const timeoutMs = options.timeoutMs ?? publicConfig.apiTimeoutMs;
  const timeoutSignal = AbortSignal.timeout(timeoutMs);
  const signal = options.signal
    ? AbortSignal.any([options.signal, timeoutSignal])
    : timeoutSignal;

  const headers: Record<string, string> = {
    Accept: "application/json",
  };
  if (method !== "GET") {
    headers["X-CSRF-Protection"] = "1";
  }
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
  }

  let response: Response;
  try {
    response = await fetch(buildUrl(path), {
      method,
      credentials: "include",
      headers: {
        ...headers,
        ...options.headers,
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
      signal,
    });
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      throw error;
    }
    throw new ApiError({
      type: "about:blank",
      title: "Network Error",
      status: 0,
      detail:
        error instanceof Error
          ? error.message
          : "Unable to reach the backend service.",
    });
  }

  if (!response.ok) {
    let payload: unknown;
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }

    if (isProblemDetail(payload)) {
      throw new ApiError(payload);
    }

    throw new ApiError({
      type: "about:blank",
      title: response.statusText || "Request Failed",
      status: response.status,
      detail: `HTTP ${response.status}`,
    });
  }

  if (response.status === 204) {
    return undefined as T;
  }

  return (await response.json()) as T;
}

export function httpGet<T>(
  path: string,
  options: HttpRequestOptions = {},
): Promise<T> {
  return request<T>("GET", path, undefined, options);
}

export function httpPost<T>(
  path: string,
  body?: unknown,
  options: HttpRequestOptions = {},
): Promise<T> {
  return request<T>("POST", path, body, options);
}

export function httpPut<T>(
  path: string,
  body?: unknown,
  options: HttpRequestOptions = {},
): Promise<T> {
  return request<T>("PUT", path, body, options);
}

export function httpPatch<T>(
  path: string,
  body?: unknown,
  options: HttpRequestOptions = {},
): Promise<T> {
  return request<T>("PATCH", path, body, options);
}

export function httpDelete<T>(
  path: string,
  options: HttpRequestOptions = {},
): Promise<T> {
  return request<T>("DELETE", path, undefined, options);
}
