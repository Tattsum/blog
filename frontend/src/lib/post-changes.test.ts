import { expect, it } from "vitest";
import { getPostChanges } from "./post-changes";

const saved = {
  title: "タイトル", slug: "post", bodyMarkdown: "本文", summary: "概要",
  thumbnailUrl: "https://media.example/old.png", tagIds: ["tag-a", "tag-b"],
};
const form = { ...saved, tagIds: "tag-b, tag-a" };

it("サムネイルと最後のタグを全削除する意思を送る", () => {
  expect(getPostChanges(saved, { ...form, thumbnailUrl: "", tagIds: "" }))
    .toEqual({ thumbnailUrl: "", tagIds: [], replaceTagIds: true });
});

it("本文の編集では他の項目と並べ替えただけのタグを送らない", () => {
  expect(getPostChanges(saved, { ...form, bodyMarkdown: "新しい本文" }))
    .toEqual({ bodyMarkdown: "新しい本文" });
});
