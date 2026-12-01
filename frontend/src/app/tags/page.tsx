import Link from "next/link";
import { tagClient } from "@/lib/api";
import type { Tag } from "@/gen/blog/v1/tag_pb";
import { Header } from "@/components/Header";
import { Pagination } from "@/components/Pagination";
import { pageNumber, type ListSearchParams } from "@/lib/pagination";

const pageSize = 100;

export const metadata = {
  title: "タグ一覧 | ブログ",
  description: "ブログのタグ一覧",
};

export default async function TagsPage({ searchParams }: { searchParams: ListSearchParams }) {
  const page = pageNumber((await searchParams).page);
  let tags: Tag[] = [];
  let totalCount = 0;
  let error: string | null = null;

  try {
    const res = await tagClient.listTags({
      page,
      pageSize,
    });
    tags = res.tags;
    totalCount = res.totalCount;
  } catch {
    error = "タグ一覧の取得に失敗しました。";
  }

  return (
    <div className="container">
      <Header />

      <h2 style={{ fontSize: "1.25rem", fontWeight: 600, marginBottom: 16 }}>
        タグ一覧
      </h2>

      {error && (
        <p style={{ color: "var(--error)", marginBottom: 16 }}>{error}</p>
      )}

      {!error && tags.length === 0 && (
        <p style={{ color: "var(--muted)" }}>まだタグがありません。</p>
      )}

      {!error && tags.length > 0 && (
        <ul style={{ listStyle: "none", padding: 0, margin: 0, display: "flex", flexWrap: "wrap", gap: 12 }}>
          {tags.map((tag) => (
            <li key={tag.id}>
              <Link
                href={`/tags/${encodeURIComponent(tag.slug)}`}
                style={{
                  display: "inline-block",
                  padding: "6px 12px",
                  backgroundColor: "var(--code-bg)",
                  borderRadius: 4,
                  color: "var(--foreground)",
                  textDecoration: "none",
                  fontSize: "0.9375rem",
                }}
              >
                {tag.name}
              </Link>
            </li>
          ))}
        </ul>
      )}

      {!error && <Pagination pathname="/tags" page={page} pageSize={pageSize} totalCount={totalCount} />}
      <p style={{ marginTop: 24 }}>
        <Link href="/" style={{ color: "var(--muted)" }}>
          ← トップに戻る
        </Link>
      </p>
    </div>
  );
}
