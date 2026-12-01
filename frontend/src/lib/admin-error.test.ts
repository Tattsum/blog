import { Code, ConnectError } from "@connectrpc/connect";
import { describe, expect, it } from "vitest";
import { adminReloginMessage, toAdminErrorMessage, toLoginErrorMessage } from "./admin-error";

describe("toLoginErrorMessage", () => {
  it.each([
    [Code.PermissionDenied, "ページを再読み込み"],
    [Code.Unavailable, "しばらくしてから"],
  ] as const)("Cloudflare Access の確認に失敗した %s は日本語で再試行の仕方を案内する", (code, hint) => {
    const message = toLoginErrorMessage(new ConnectError("sign in through Cloudflare Access", code));

    expect(message).toContain("Cloudflare Access");
    expect(message).toContain(hint);
  });

  it("それ以外のログイン失敗は従来どおり元のメッセージを出す", () => {
    const err = new ConnectError("invalid email or password", Code.Unauthenticated);

    expect(toLoginErrorMessage(err)).toBe(err.message);
  });
});

describe("toAdminErrorMessage", () => {
  it.each([Code.Unauthenticated, Code.PermissionDenied])(
    "%s は再ログインを案内し、Access 有効時に使えない管理者キーは勧めない",
    (code) => {
      const message = toAdminErrorMessage(new ConnectError("denied", code), "fallback");

      expect(message).toBe(adminReloginMessage);
      expect(message).not.toContain("管理者キー");
    }
  );
});
