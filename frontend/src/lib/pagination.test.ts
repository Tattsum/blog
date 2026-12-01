import { describe, expect, it } from "vitest";
import { firstValue, pageNumber } from "./pagination";

describe("pageNumber", () => {
  it.each([
    ["1", 1],
    ["2", 2],
    ["2147483647", 2147483647],
    ["2147483648", 1],
    ["0", 1],
    ["-1", 1],
    ["01", 1],
    ["1.5", 1],
    ["abc", 1],
    ["", 1],
    [undefined, 1],
    [["3", "4"], 3],
    [[], 1],
  ] as const)("%j は %j のページ番号になる", (value, expected) => {
    expect(pageNumber(value as string | string[] | undefined)).toBe(expected);
  });
});

describe("firstValue", () => {
  it.each([
    [["a", "b"], "a"],
    ["a", "a"],
    [undefined, ""],
    [[], ""],
  ] as const)("%j は %j になる", (value, expected) => {
    expect(firstValue(value as string | string[] | undefined)).toBe(expected);
  });
});
