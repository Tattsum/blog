"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useAdmin } from "../AdminProvider";
import type { Post } from "@/gen/blog/v1/post_pb";
import { Post_Status } from "@/gen/blog/v1/post_pb";
import { toAdminErrorMessage } from "@/lib/admin-error";
import { Pagination } from "@/components/Pagination";

const pageSize = 50;

type Props = { page: number; status: "draft" | "published" };

export function AdminPostsList({ page, status }: Props) {
  const admin = useAdmin();
  const [posts, setPosts] = useState<Post[]>([]);
  const [totalCount, setTotalCount] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const client = admin?.postClient ?? null;

  useEffect(() => {
    if (!client) return;
    const controller = new AbortController();
    client
      .listPosts({
        page,
        pageSize,
        status,
        omitBody: true,
      }, { signal: controller.signal })
      .then((res) => {
        if (!controller.signal.aborted) {
          setPosts(res.posts);
          setTotalCount(res.totalCount);
        }
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(toAdminErrorMessage(e, "一覧の取得に失敗しました"));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [client, page, status]);

  if (!admin?.isReady) return null;

  return (
    <>
      <h2 className="admin-page-title">記事一覧</h2>
      <div className="admin-filter-buttons">
        <span className="admin-muted">表示:</span>
        <Link
          href="/admin/posts"
          aria-current={status === "published" ? "page" : undefined}
        >
          公開
        </Link>
        <Link
          href="/admin/posts?status=draft"
          aria-current={status === "draft" ? "page" : undefined}
        >
          下書き
        </Link>
      </div>
      {error && <p className="admin-error">{error}</p>}
      {loading && <p className="admin-muted">読み込み中…</p>}
      {!loading && !error && posts.length === 0 && (
        <p className="admin-muted">記事がありません。</p>
      )}
      {!loading && posts.length > 0 && (
        <ul style={{ listStyle: "none", padding: 0, margin: 0 }}>
          {posts.map((post) => (
            <li key={post.id} className="admin-card">
              <div style={{ display: "flex", alignItems: "center", gap: 12, flexWrap: "wrap" }}>
                {post.thumbnailUrl && (
                  <Link href={`/admin/posts/${post.id}/edit`}>
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src={post.thumbnailUrl}
                      alt=""
                      width={48}
                      height={48}
                      className="admin-thumbnail"
                    />
                  </Link>
                )}
                <span>
                  <Link href={`/admin/posts/${post.id}/edit`} className="admin-card-link">
                    {post.title || "(無題)"}
                  </Link>
                  <span
                    className="admin-muted"
                    style={{
                      marginLeft: 8,
                      fontSize: "0.75rem",
                      color: post.status === Post_Status.PUBLISHED ? "var(--link)" : undefined,
                    }}
                  >
                    {post.status === Post_Status.PUBLISHED ? "公開" : "下書き"}
                  </span>
                </span>
              </div>
              <div className="admin-card-actions">
                {post.status === Post_Status.PUBLISHED ? (
                  <Link href={`/posts/${encodeURIComponent(post.slug)}`}>表示</Link>
                ) : null}
                <Link href={`/admin/posts/${post.id}/edit`}>編集</Link>
              </div>
            </li>
          ))}
        </ul>
      )}
      {!loading && !error && totalCount > 0 && totalCount <= pageSize && page === 1 && (
        <p className="admin-muted" style={{ marginTop: 16 }}>
          全 {totalCount} 件
        </p>
      )}
      {!loading && !error && (
        <Pagination pathname="/admin/posts" query={{ status }} page={page} pageSize={pageSize} totalCount={totalCount} />
      )}
    </>
  );
}
