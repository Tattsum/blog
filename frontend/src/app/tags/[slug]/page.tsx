import Link from "next/link";
import { notFound } from "next/navigation";
import { Header } from "@/components/Header";
import { postClient, tagClient } from "@/lib/api";
import { Pagination } from "@/components/Pagination";
import { pageNumber, type ListSearchParams } from "@/lib/pagination";

type Props = { params: Promise<{ slug: string }>; searchParams: ListSearchParams };
const pageSize = 20;

export async function generateMetadata({ params }: Props) {
  const { slug } = await params;
  return { title: `タグ: ${decodeURIComponent(slug)} | ブログ` };
}

export default async function TagPostsPage({ params, searchParams }: Props) {
  const { slug } = await params;
  const slugDecoded = decodeURIComponent(slug);
  const page = pageNumber((await searchParams).page);
  const tagRes = await tagClient.listTags({ slug: slugDecoded });
  const tag = tagRes.tags.find((candidate) => candidate.slug === slugDecoded);
  if (!tag) {
    notFound();
  }

  const listRes = await postClient.listPosts({
    status: "published",
    page,
    pageSize,
    omitBody: true,
    tagId: tag.id,
  });

  return (
    <main className="container">
      <Header />
      <h1 style={{ fontSize: "1.5rem", fontWeight: 700, marginBottom: 8 }}>
        タグ: {tag.name}
      </h1>
      <p style={{ fontSize: "0.875rem", color: "var(--muted)", marginBottom: 24 }}>
        <Link href="/tags" style={{ color: "var(--muted)" }}>
          ← タグ一覧
        </Link>
      </p>
      {listRes.posts.length === 0 ? (
        <p style={{ color: "var(--muted)" }}>このタグの記事はまだありません。</p>
      ) : (
        <ul className="article-list">
          {listRes.posts.map((post) => (
            <li key={post.id}>
              {post.thumbnailUrl && (
                <Link
                  href={`/posts/${post.slug}`}
                  className="card-thumbnail"
                >
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={post.thumbnailUrl}
                    alt=""
                    width={640}
                    height={360}
                    loading="lazy"
                    decoding="async"
                  />
                </Link>
              )}
              <Link href={`/posts/${post.slug}`} className="title">
                {post.title}
              </Link>
              {post.summary && (
                <p style={{ marginTop: 4, fontSize: "0.875rem", color: "var(--muted)" }}>
                  {post.summary}
                </p>
              )}
            </li>
          ))}
        </ul>
      )}
      <Pagination pathname={`/tags/${encodeURIComponent(tag.slug)}`} page={page} pageSize={pageSize} totalCount={listRes.totalCount} />
    </main>
  );
}
