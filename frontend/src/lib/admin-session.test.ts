import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { logoutCurrentSession, replaceSessionAfterPasswordChange, SESSION_STORAGE_KEY } from "./admin-session";
import { readSessionStorage, writeSessionStorage } from "./session-storage";

beforeEach(() => {
  const values = new Map<string, string>();
  vi.stubGlobal("window", Object.assign(new EventTarget(), {
    sessionStorage: {
      getItem: (key: string) => values.get(key) ?? null,
      setItem: (key: string, value: string) => values.set(key, value),
      removeItem: (key: string) => values.delete(key),
    },
  }));
  writeSessionStorage(SESSION_STORAGE_KEY, "original");
});

afterEach(() => vi.unstubAllGlobals());

function interceptLogout(originalResponse?: Promise<Response>) {
  const revoked: string[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    expect(new URL(url).pathname).toBe("/blog.v1.AuthService/Logout");
    const authorization = new Headers(init.headers).get("authorization")!;
    revoked.push(authorization);
    if (authorization === "Bearer original" && originalResponse) return originalResponse;
    return Response.json({});
  });
  return revoked;
}

describe("パスワード変更とログアウト", () => {
  it("パスワード変更後のログアウトは新しいトークンを失効させる", async () => {
    const revoked = interceptLogout();
    expect(await replaceSessionAfterPasswordChange("original", "replacement")).toBe(true);
    expect(await logoutCurrentSession()).toBe(true);
    expect(readSessionStorage(SESSION_STORAGE_KEY)).toBe("");
    expect(revoked).toEqual(["Bearer replacement"]);
  });

  it.each(["ログアウト中", "ログアウト後"] as const)("%sに届いたパスワード変更のトークンを失効させる", async (timing) => {
    const response = Promise.withResolvers<Response>();
    const revoked = interceptLogout(response.promise);
    const logout = logoutCurrentSession();
    if (timing === "ログアウト後") {
      response.resolve(Response.json({}));
      await logout;
    }
    const rotate = replaceSessionAfterPasswordChange("original", "replacement");
    if (timing === "ログアウト中") response.resolve(Response.json({}));

    expect(await logout).toBe(true);
    expect(await rotate).toBe(false);
    expect(readSessionStorage(SESSION_STORAGE_KEY)).toBe("");
    expect(revoked).toEqual(["Bearer original", "Bearer replacement"]);
  });

  it("前のアカウントの応答が届いても新しいログインを維持する", async () => {
    const response = Promise.withResolvers<Response>();
    const revoked = interceptLogout(response.promise);
    const logout = logoutCurrentSession();
    const rotate = replaceSessionAfterPasswordChange("original", "replacement");
    writeSessionStorage(SESSION_STORAGE_KEY, "other-account");
    response.resolve(Response.json({}));

    expect(await logout).toBe(false);
    expect(await rotate).toBe(false);
    expect(readSessionStorage(SESSION_STORAGE_KEY)).toBe("other-account");
    expect(revoked).toEqual(["Bearer original", "Bearer replacement"]);
  });

  it("ログアウトに失敗してパスワード変更が成功したら新しいトークンで続行する", async () => {
    const response = Promise.withResolvers<Response>();
    const revoked = interceptLogout(response.promise);
    const logout = logoutCurrentSession();
    const rotate = replaceSessionAfterPasswordChange("original", "replacement");
    response.resolve(Response.json({ code: "unavailable" }, { status: 503 }));

    await expect(logout).rejects.toThrow();
    expect(await rotate).toBe(true);
    expect(readSessionStorage(SESSION_STORAGE_KEY)).toBe("replacement");
    expect(revoked).toEqual(["Bearer original"]);
  });
});
