import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "../errors";
import { httpGet, httpPost } from "../http";

describe("http client", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("returns parsed JSON on 200 OK with credentials included", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(JSON.stringify({ status: "ok" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );

    const data = await httpGet<{ status: string }>("/api/v1/health");
    expect(data).toEqual({ status: "ok" });
    expect(fetchSpy.mock.calls[0]?.[1]?.credentials).toBe("include");
  });

  it("attaches X-CSRF-Protection on POST and handles 204 No Content", async () => {
    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(new Response(null, { status: 204 }));

    await expect(
      httpPost<void>("/api/v1/auth/logout"),
    ).resolves.toBeUndefined();
    const init = fetchSpy.mock.calls[0]?.[1];
    expect(init?.credentials).toBe("include");
    expect((init?.headers as Record<string, string>)["X-CSRF-Protection"]).toBe(
      "1",
    );
  });

  it("maps RFC 9457 Problem Details to ApiError", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          type: "about:blank",
          title: "Service Unavailable",
          status: 503,
          detail: "Backend starting",
        }),
        {
          status: 503,
          headers: { "Content-Type": "application/problem+json" },
        },
      ),
    );

    await expect(httpGet("/api/v1/health")).rejects.toThrow(ApiError);
  });
});
