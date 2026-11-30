import { publicConfig } from "./config";
import { ApiError, isProblemDetail } from "./errors";

export interface HttpRequestOptions {
  signal?: AbortSignal;
  timeoutMs?: number;
  headers?: HeadersInit;
}

function buildUrl(path: string): string {
  const base = publicConfig.apiBaseUrl.replace(/\/+$/, "");
  const normalizedPath = path.startsWith("/") ? path : `/${path}`;
  return `${base}${normalizedPath}`;
}

export async function httpGet<T>(
  path: string,
  options: HttpRequestOptions = {},
): Promise<T> {
  const timeoutMs = options.timeoutMs ?? publicConfig.apiTimeoutMs;
  const timeoutSignal = AbortSignal.timeout(timeoutMs);
  const signal = options.signal
    ? AbortSignal.any([options.signal, timeoutSignal])
    : timeoutSignal;

  let response: Response;
  try {
    response = await fetch(buildUrl(path), {
      method: "GET",
      headers: {
        Accept: "application/json",
        ...options.headers,
      },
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
    let body: unknown;
    try {
      body = await response.json();
    } catch {
      body = null;
    }

    if (isProblemDetail(body)) {
      throw new ApiError(body);
    }

    throw new ApiError({
      type: "about:blank",
      title: response.statusText || "Request Failed",
      status: response.status,
      detail: `HTTP ${response.status}`,
    });
  }

  return (await response.json()) as T;
}
