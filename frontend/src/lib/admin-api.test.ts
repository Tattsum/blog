import { afterEach, describe, expect, it, vi } from "vitest";
import { getLoginClient } from "./admin-api";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("getLoginClient", () => {
  it("Cloudflare Access が JWT を付ける /admin 配下の中継へ Login を送る", async () => {
    const requested: string[] = [];
    vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
      requested.push(String(input));
      return Response.json({ sessionToken: "session", expiresAt: "2026-12-02T00:00:00Z" });
    });

    const res = await getLoginClient().login({ email: "admin@example.com", password: "pw" });

    expect(requested).toEqual(["/admin/api/blog.v1.AuthService/Login"]);
    expect(res.sessionToken).toBe("session");
  });
});
