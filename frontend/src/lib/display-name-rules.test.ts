import { describe, expect, it } from "vitest";
import { validateDisplayName } from "./display-name-rules";

describe("validateDisplayName", () => {
  it.each([
    ["空は不可", "", "入力してください"],
    ["空白だけは不可", " 　 ", "入力してください"],
    ["101 文字は長い", "a".repeat(101), "100 文字以内"],
    ["絵文字 101 個は長い", "😀".repeat(101), "100 文字以内"],
  ])("%s", (_, value, message) => {
    expect(validateDisplayName(value)).toContain(message);
  });

  it.each([
    ["1 文字", "a"],
    ["100 文字ちょうど", "a".repeat(100)],
    ["絵文字 100 個は UTF-16 で 200 でも通る", "😀".repeat(100)],
    ["前後の空白は数えない", ` ${"a".repeat(100)} `],
  ])("%s", (_, value) => {
    expect(validateDisplayName(value)).toBeNull();
  });
});
