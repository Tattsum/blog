import type { Post } from "@/gen/blog/v1/post_pb";

type PostFields = Pick<Post, "title" | "slug" | "bodyMarkdown" | "summary" | "thumbnailUrl" | "tagIds">;
type Form = Omit<PostFields, "tagIds"> & { tagIds: string };

export function toPostForm(post: PostFields): Form {
  return {
    title: post.title ?? "",
    slug: post.slug ?? "",
    bodyMarkdown: post.bodyMarkdown ?? "",
    summary: post.summary ?? "",
    thumbnailUrl: post.thumbnailUrl ?? "",
    tagIds: (post.tagIds ?? []).join(", "),
  };
}

export function getPostChanges(post: PostFields, form: Form) {
  const changes: Partial<PostFields> & { replaceTagIds?: boolean } = {};
  const title = form.title.trim();
  const slug = form.slug.trim();
  const thumbnailUrl = form.thumbnailUrl.trim();
  if (title !== post.title) changes.title = title;
  if (slug && slug !== post.slug) changes.slug = slug;
  if (form.bodyMarkdown !== post.bodyMarkdown) changes.bodyMarkdown = form.bodyMarkdown;
  if (form.summary !== post.summary) changes.summary = form.summary;
  if (thumbnailUrl !== post.thumbnailUrl) changes.thumbnailUrl = thumbnailUrl;
  const tagIds = form.tagIds.split(",").map((value) => value.trim()).filter(Boolean).sort();
  const savedTags = [...post.tagIds].sort();
  if (tagIds.length !== savedTags.length || tagIds.some((id, index) => id !== savedTags[index])) {
    changes.tagIds = tagIds;
    changes.replaceTagIds = true;
  }
  return changes;
}
