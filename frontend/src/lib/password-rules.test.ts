import { describe, expect, it } from "vitest";
import { validatePasswordChange } from "./password-rules";

const ascii15 = "a".repeat(15);

function input(newPassword: string, confirmPassword = newPassword, currentPassword = "current") {
  return { currentPassword, newPassword, confirmPassword };
}

describe("validatePasswordChange", () => {
  it.each([
    ["現在のパスワードが空", input(ascii15, ascii15, ""), "すべての欄"],
    ["新しいパスワードが空", input("", ""), "すべての欄"],
    ["確認欄が空", input(ascii15, ""), "すべての欄"],
    ["14 文字は短い", input("a".repeat(14)), "15 文字以上"],
    ["確認欄が一致しない", input(ascii15, `${ascii15}x`), "一致しません"],
    ["全角 14 文字はバイト数が多くても短い", input("あ".repeat(14)), "15 文字以上"],
    ["絵文字 14 個はバイト数が多くても短い", input("😀".repeat(14)), "15 文字以上"],
    ["ASCII 73 バイトは長い", input("a".repeat(73)), "72 バイト"],
    ["全角 25 文字（75 バイト）は長い", input("あ".repeat(25)), "72 バイト"],
  ])("%s", (_, value, message) => {
    expect(validatePasswordChange(value)).toContain(message);
  });

  it.each([
    ["15 文字ちょうど", input(ascii15)],
    ["ASCII 72 バイトちょうど", input("a".repeat(72))],
    ["全角 15 文字（45 バイト）", input("あ".repeat(15))],
    ["全角 24 文字（72 バイト）", input("あ".repeat(24))],
    ["絵文字 15 個（60 バイト）", input("😀".repeat(15))],
    ["文字種の指定なし", input("                ")],
  ])("%s は通る", (_, value) => {
    expect(validatePasswordChange(value)).toBeNull();
  });

  it("文字数の案内を、バイト数や一致の案内より先に出す", () => {
    expect(validatePasswordChange(input("あ", "い"))).toContain("15 文字以上");
  });
});
