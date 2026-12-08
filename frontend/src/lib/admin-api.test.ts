import { afterEach, describe, expect, it, vi } from "vitest";
import { getLoginClient, getPasswordChangeClient } from "./admin-api";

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

describe("getPasswordChangeClient", () => {
  it("/admin 配下の中継へ ChangePassword を Authorization 付きで送り、X-AI-Provider は付けない", async () => {
    const requested: { url: string; headers: Headers }[] = [];
    vi.stubGlobal("sessionStorage", { getItem: () => "gemini" });
    vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = new Request(new URL(String(input), "https://tattsum.com"), init);
      requested.push({ url: String(input), headers: request.headers });
      return Response.json({ sessionToken: "new-session", expiresAt: "2026-12-09T00:00:00Z" });
    });

    const res = await getPasswordChangeClient("old-session").changePassword({
      currentPassword: "current",
      newPassword: "new",
    });

    expect(requested.map((r) => r.url)).toEqual(["/admin/api/blog.v1.AuthService/ChangePassword"]);
    expect(requested[0].headers.get("authorization")).toBe("Bearer old-session");
    expect(requested[0].headers.has("x-ai-provider")).toBe(false);
    expect(res.sessionToken).toBe("new-session");
  });
});
