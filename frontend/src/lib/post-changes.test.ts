import { expect, it } from "vitest";
import { getPostChanges, toPostForm } from "./post-changes";

const saved = {
  title: "タイトル", slug: "post", bodyMarkdown: "本文", summary: "概要",
  thumbnailUrl: "https://media.example/old.png", tagIds: ["tag-a", "tag-b"],
};
const form = { ...saved, tagIds: "tag-b, tag-a" };

it("変更がなければ空オブジェクトを返す", () => {
  expect(getPostChanges(saved, form)).toEqual({});
});

it.each(["", "   "])("slug が %j なら slug を送らない", (slug) => {
  expect(getPostChanges(saved, { ...form, slug })).toEqual({});
});

it.each([
  ["タイトル", { title: "  タイトル  " }],
  ["slug", { slug: " post " }],
  ["サムネイル URL", { thumbnailUrl: ` ${saved.thumbnailUrl} ` }],
])("前後の空白だけが違う%sは変更とみなさない", (_name, override) => {
  expect(getPostChanges(saved, { ...form, ...override })).toEqual({});
});

it("前後に空白がある新しい slug は trim して送る", () => {
  expect(getPostChanges(saved, { ...form, slug: " new-post " })).toEqual({ slug: "new-post" });
});

it("本文と概要の前後の空白は変更として送る", () => {
  expect(getPostChanges(saved, { ...form, bodyMarkdown: "本文 ", summary: " 概要" }))
    .toEqual({ bodyMarkdown: "本文 ", summary: " 概要" });
});

it("並べ替えただけのタグは空オブジェクトを返す", () => {
  expect(getPostChanges(saved, { ...form, tagIds: "tag-b,tag-a" })).toEqual({});
});

it("タグを 1 件別のものに置き換えたら tagIds と replaceTagIds を送る", () => {
  expect(getPostChanges({ ...saved, tagIds: ["tag-a"] }, { ...form, tagIds: "tag-c" }))
    .toEqual({ tagIds: ["tag-c"], replaceTagIds: true });
});

it("サムネイルと最後のタグを全削除する意思を送る", () => {
  expect(getPostChanges(saved, { ...form, thumbnailUrl: "", tagIds: "" }))
    .toEqual({ thumbnailUrl: "", tagIds: [], replaceTagIds: true });
});

it("本文の編集では他の項目と並べ替えただけのタグを送らない", () => {
  expect(getPostChanges(saved, { ...form, bodyMarkdown: "新しい本文" }))
    .toEqual({ bodyMarkdown: "新しい本文" });
});

it("記事からフォームの値を作るとき tagIds を ', ' で結合する", () => {
  expect(toPostForm(saved)).toEqual({ ...saved, tagIds: "tag-a, tag-b" });
});

it("記事の未設定の項目はフォームの値で空文字になる", () => {
  const unset = {} as Parameters<typeof toPostForm>[0];
  expect(toPostForm(unset)).toEqual({
    title: "", slug: "", bodyMarkdown: "", summary: "", thumbnailUrl: "", tagIds: "",
  });
});

it("記事から作ったフォームの値は変更なしとみなす", () => {
  expect(getPostChanges(saved, toPostForm(saved))).toEqual({});
});
