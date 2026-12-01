import { describe, expect, it } from "vitest";
import { insertUploadedMedia } from "./post-media";

describe("本文へのメディア挿入", () => {
  it.each([
    ["image/png", "![画像]"],
    ["video/mp4", "[動画]"],
    ["video/webm", "[動画]"],
  ])("%s は選択した文字だけを置き換える", (type, label) => {
    const selection = { body: "前選択後", start: 1, end: 3 };
    expect(insertUploadedMedia(selection.body, selection, 4, type, "https://media.example/a(1)"))
      .toBe(`前${label}(<https://media.example/a(1)>)後`);
  });

  it("アップロード中に本文が変わった場合は最新の入力を残す", () => {
    const selection = { body: "前選択後", start: 1, end: 3 };
    expect(insertUploadedMedia("追記した本文", selection, 3, "image/png", "/img.png"))
      .toBe("追記し![画像](</img.png>)た本文");
  });
});
