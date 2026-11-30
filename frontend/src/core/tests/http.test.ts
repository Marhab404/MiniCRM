import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "../errors";
import { httpGet } from "../http";

describe("httpGet", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("returns parsed JSON on 200 OK", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(JSON.stringify({ status: "ok" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );

    const data = await httpGet<{ status: string }>("/api/v1/health");
    expect(data).toEqual({ status: "ok" });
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
