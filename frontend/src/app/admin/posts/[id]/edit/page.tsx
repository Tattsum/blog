"use client";

import { useState, useEffect, useRef, useCallback } from "react";
import { useRouter, useParams } from "next/navigation";
import Link from "next/link";
import { Code, ConnectError } from "@connectrpc/connect";
import { useAdmin } from "../../../AdminProvider";
import { AdminGate } from "../../../AdminGate";
import { getUnpublishFlagForPublishButton } from "./publish-utils";
import { uploadMedia } from "@/lib/admin-api";
import { useBodyUpload } from "../../useBodyUpload";
import { getPostChanges, toPostForm } from "@/lib/post-changes";
import { toAdminErrorMessage } from "@/lib/admin-error";
import { buildProofreadText } from "@/lib/admin-proofread";
import { AiThinking } from "../../../AiThinking";
import type { Post } from "@/gen/blog/v1/post_pb";
import { Post_Status } from "@/gen/blog/v1/post_pb";

const conflictMessage =
  "別の画面でこの記事が更新されました。入力中の内容はこの画面に残っています。「最新版を読み込む」で確認し、「最新版で編集し直す」を選ぶと保存できます。";

export default function EditPostPage() {
  const { id } = useParams<{ id: string }>();
  return (
    <AdminGate>
      <EditPostForm key={id} id={id} />
    </AdminGate>
  );
}

function EditPostForm({ id }: { id: string }) {
  const admin = useAdmin();
  const router = useRouter();
  const [post, setPost] = useState<Post | null>(null);
  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [bodyMarkdown, setBodyMarkdown] = useState("");
  const [summary, setSummary] = useState("");
  const [thumbnailUrl, setThumbnailUrl] = useState("");
  const [tagIds, setTagIds] = useState("");
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [conflict, setConflict] = useState(false);
  const [latestPost, setLatestPost] = useState<Post | null>(null);
  const [loadingLatest, setLoadingLatest] = useState(false);
  const [aiKind, setAiKind] = useState<"summarize" | "draft" | "proofread" | null>(null);
  const [proofreadReport, setProofreadReport] = useState("");
  const [prompt, setPrompt] = useState("");
  const [suggestedBody, setSuggestedBody] = useState("");
  const [uploadingThumb, setUploadingThumb] = useState(false);
  const [uploadThumbError, setUploadThumbError] = useState("");
  const thumbInputRef = useRef<HTMLInputElement>(null);
  const { bodyInputRef, handleBodyUpload, uploadingBody } = useBodyUpload(admin, setBodyMarkdown, setError);
  const bodyUploadDisabled = uploadingBody || submitting;

  const client = admin?.postClient;
  const aiClient = admin?.aiClient;
  const aiUnavailableMessage =
    "AI 機能を利用するにはログイン状態を確認してください。";
  const changes = post && getPostChanges(post, { title, slug, bodyMarkdown, summary, thumbnailUrl, tagIds });
  const hasUnsavedChanges = changes !== null && Object.keys(changes).length > 0;

  const applyPost = useCallback((p: Post) => {
    const form = toPostForm(p);
    setPost(p);
    setTitle(form.title);
    setSlug(form.slug);
    setBodyMarkdown(form.bodyMarkdown);
    setSummary(form.summary);
    setThumbnailUrl(form.thumbnailUrl);
    setTagIds(form.tagIds);
  }, []);

  useEffect(() => {
    if (!client) return;
    const controller = new AbortController();
    client
      .getPost({ id }, { signal: controller.signal })
      .then((res) => {
        if (controller.signal.aborted) return;
        const p = res.post;
        if (p) {
          applyPost(p);
        }
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(toAdminErrorMessage(e, "記事の取得に失敗しました"));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [client, id, applyPost]);

  async function handleLoadLatest() {
    if (!client || loadingLatest) return;
    setError("");
    setLoadingLatest(true);
    try {
      const res = await client.getPost({ id });
      if (!res.post) throw new Error("最新版を取得できませんでした");
      setLatestPost(res.post);
      setError(conflictMessage);
    } catch (e) {
      setError(toAdminErrorMessage(e, "最新版の取得に失敗しました"));
    } finally {
      setLoadingLatest(false);
    }
  }

  function handleReplaceWithLatest() {
    if (!latestPost) return;
    if (!confirm("入力中の内容を破棄して、最新版で編集し直しますか？")) return;
    applyPost(latestPost);
    setConflict(false);
    setLatestPost(null);
    setSuggestedBody("");
    setProofreadReport("");
    setError("");
  }

  function handleMutationError(e: unknown, fallback: string) {
    if (e instanceof ConnectError && e.code === Code.Aborted) {
      setConflict(true);
      setError(conflictMessage);
      return;
    }
    setError(toAdminErrorMessage(e, fallback));
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!client || !post || !hasUnsavedChanges || mutationDisabled) return;
    setError("");
    if (!title.trim()) {
      setError("タイトルを入力してください。");
      return;
    }
    setSubmitting(true);
    try {
      const res = await client.updatePost({
        id,
        expectedUpdatedAt: post.updatedAt,
        ...changes,
      });
      if (!res.post) throw new Error("更新結果を取得できませんでした");
      setPost(res.post);
      const savedSlug = res.post.slug;
      setSlug((current) => current === slug ? savedSlug : current);
    } catch (e) {
      handleMutationError(e, "更新に失敗しました");
    } finally {
      setSubmitting(false);
    }
  }

  async function handlePublish(unpublish: boolean) {
    if (!client || !post || mutationDisabled || (!unpublish && hasUnsavedChanges)) return;
    setError("");
    setSubmitting(true);
    try {
      const res = await client.publishPost({ id, unpublish, expectedUpdatedAt: post.updatedAt });
      if (!res.post) throw new Error("公開状態の変更結果を取得できませんでした");
      setPost(res.post);
    } catch (e) {
      handleMutationError(e, "公開状態の変更に失敗しました");
    } finally {
      setSubmitting(false);
    }
  }

  async function handleDelete() {
    if (!client || mutationDisabled) return;
    if (!confirm("この記事を削除してもよろしいですか？")) return;
    setError("");
    setSubmitting(true);
    try {
      await client.deletePost({ id });
      router.push("/admin/posts");
    } catch (e) {
      setError(toAdminErrorMessage(e, "削除に失敗しました"));
      setSubmitting(false);
    }
  }

  async function handleSummarize() {
    if (!aiClient) {
      setError(aiUnavailableMessage);
      return;
    }
    if (!bodyMarkdown.trim()) {
      setError("本文が空のため要約できません。");
      return;
    }
    setError("");
    setAiKind("summarize");
    try {
      const res = await aiClient.summarize({
        text: bodyMarkdown,
        maxSentences: 3,
      });
      setSummary(res.summary ?? "");
    } catch (e) {
      setError(toAdminErrorMessage(e, "要約の生成に失敗しました"));
    } finally {
      setAiKind(null);
    }
  }

  async function handleDraftSupport() {
    if (!aiClient) {
      setError(aiUnavailableMessage);
      return;
    }
    if (!bodyMarkdown.trim()) {
      setError("本文が空のため下書き支援を実行できません。");
      return;
    }
    setError("");
    setAiKind("draft");
    try {
      const res = await aiClient.draftSupport({
        prompt,
        currentBody: bodyMarkdown,
      });
      setSuggestedBody(res.suggestedBody ?? "");
    } catch (e) {
      setError(toAdminErrorMessage(e, "下書き支援の取得に失敗しました"));
    } finally {
      setAiKind(null);
    }
  }

  async function handleProofread() {
    if (!aiClient) {
      setError(aiUnavailableMessage);
      return;
    }
    const text = buildProofreadText(title, bodyMarkdown, summary);
    if (!text) {
      setError("タイトル・本文・要約のいずれかを入力してから校正を実行してください。");
      return;
    }
    setProofreadReport("");
    setError("");
    setAiKind("proofread");
    try {
      const res = await aiClient.proofread({ text });
      setProofreadReport(res.report ?? "");
    } catch (e) {
      setError(toAdminErrorMessage(e, "校正の取得に失敗しました"));
    } finally {
      setAiKind(null);
    }
  }

  function applySuggestedBody() {
    if (!suggestedBody) return;
    setBodyMarkdown(suggestedBody);
  }

  async function handleThumbUpload(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file || !admin) return;
    e.target.value = "";
    setUploadThumbError("");
    setUploadingThumb(true);
    try {
      const { url } = await uploadMedia(file, {
        adminKey: admin.adminKey || undefined,
        sessionToken: admin.sessionToken || undefined,
      });
      setThumbnailUrl(url);
    } catch (err) {
      setUploadThumbError(toAdminErrorMessage(err, "アップロードに失敗しました"));
    } finally {
      setUploadingThumb(false);
    }
  }

  if (!admin?.isReady) return null;
  if (loading) return <p className="admin-muted">読み込み中…</p>;
  if (error && !post) return <p className="admin-error">{error}</p>;
  if (!post) return <p className="admin-muted">記事が見つかりません。</p>;

  const isPublished = post.status === Post_Status.PUBLISHED;
  const mutationDisabled = conflict || submitting || uploadingBody || uploadingThumb;

  return (
    <>
      <h2 className="admin-page-title">編集: {post.title || "(無題)"}</h2>
      <form onSubmit={handleSubmit} className="admin-form">
        <div className="admin-form-group">
          <label>タイトル *</label>
          <input
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            required
            className="admin-input"
          />
        </div>
        <div className="admin-form-group">
          <label>スラグ</label>
          <input
            type="text"
            value={slug}
            onChange={(e) => setSlug(e.target.value)}
            onBlur={() => { if (!slug.trim()) setSlug(post.slug); }}
            className="admin-input"
          />
        </div>
        <div className="admin-form-group">
          <label>本文（Markdown）</label>
          <textarea
            ref={bodyInputRef}
            value={bodyMarkdown}
            onChange={(e) => setBodyMarkdown(e.target.value)}
            rows={12}
            className="admin-textarea mono"
          />
          <div style={{ marginTop: 8 }}>
            <input
              type="file"
              accept="image/jpeg,image/png,image/gif,image/webp,video/mp4,video/webm"
              style={{ display: "none" }}
              id="body-image-upload-edit"
              disabled={bodyUploadDisabled}
              onChange={handleBodyUpload}
            />
            <label
              htmlFor="body-image-upload-edit"
              className={bodyUploadDisabled ? "admin-label-btn disabled" : "admin-label-btn"}
            >
              {uploadingBody ? "アップロード中…" : "画像・動画をアップロードして挿入"}
            </label>
          </div>
        </div>
        <div className="admin-form-group">
          <label>要約</label>
          <textarea
            value={summary}
            onChange={(e) => setSummary(e.target.value)}
            rows={3}
            className="admin-textarea"
          />
          <div style={{ marginTop: 8, display: "flex", flexWrap: "wrap", gap: 8 }}>
            <button
              type="button"
              onClick={handleSummarize}
              disabled={submitting || aiKind !== null || !aiClient}
              title={!aiClient ? "ログインまたは管理者キーが必要です" : undefined}
              className="admin-btn-secondary"
            >
              {aiKind === "summarize" ? (
                <AiThinking text="AIが考えています" />
              ) : (
                "本文から要約を生成"
              )}
            </button>
            <button
              type="button"
              onClick={handleProofread}
              disabled={submitting || aiKind !== null || !aiClient}
              title={!aiClient ? "ログインまたは管理者キーが必要です" : undefined}
              className="admin-btn-secondary"
            >
              {aiKind === "proofread" ? (
                <AiThinking text="AIが校正しています" />
              ) : (
                "タイトル・本文・要約を校正"
              )}
            </button>
          </div>
          {proofreadReport && (
            <div style={{ marginTop: 12 }}>
              <label className="admin-muted" style={{ display: "block", marginBottom: 4 }}>
                校正結果
              </label>
              <textarea
                value={proofreadReport}
                readOnly
                rows={8}
                className="admin-textarea mono"
              />
            </div>
          )}
        </div>
        <div className="admin-form-group">
          <label>サムネイル URL（任意）</label>
          <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
            <input
              type="url"
              disabled={uploadingThumb}
              value={thumbnailUrl}
              onChange={(e) => setThumbnailUrl(e.target.value)}
              placeholder="https://..."
              className="admin-input"
              style={{ flex: 1, minWidth: 200 }}
            />
            <input
              type="file"
              accept="image/jpeg,image/png,image/gif,image/webp"
              ref={thumbInputRef}
              style={{ display: "none" }}
              onChange={handleThumbUpload}
            />
            <button
              type="button"
              disabled={uploadingThumb || submitting}
              onClick={() => thumbInputRef.current?.click()}
              className="admin-btn-secondary"
            >
              {uploadingThumb ? "アップロード中…" : "ファイルを選択してアップロード"}
            </button>
          </div>
          {uploadThumbError && <p className="admin-error" style={{ fontSize: "0.875rem", marginTop: 4 }}>{uploadThumbError}</p>}
        </div>
        <div className="admin-form-group">
          <label>タグ ID（カンマ区切り）</label>
          <input
            type="text"
            value={tagIds}
            onChange={(e) => setTagIds(e.target.value)}
            className="admin-input"
          />
        </div>
        <div className="admin-form-group">
          <label>下書き支援（AI）</label>
          <input
            type="text"
            value={prompt}
            onChange={(e) => setPrompt(e.target.value)}
            placeholder="例: 結論を強くして"
            className="admin-input"
            style={{ marginBottom: 8 }}
          />
          <button
            type="button"
            onClick={handleDraftSupport}
            disabled={submitting || aiKind !== null || !aiClient}
            title={!aiClient ? "ログインまたは管理者キーが必要です" : undefined}
            className="admin-btn-secondary"
            style={{ marginBottom: 8 }}
          >
            {aiKind === "draft" ? (
              <AiThinking text="AIが下書きを考えています" />
            ) : (
              "提案本文を取得"
            )}
          </button>
          {suggestedBody && (
            <>
              <textarea
                value={suggestedBody}
                readOnly
                rows={6}
                className="admin-textarea mono"
                style={{ marginBottom: 8 }}
              />
              <button type="button" onClick={applySuggestedBody} className="admin-btn">
                提案を本文に反映
              </button>
            </>
          )}
        </div>
        {error && <p className="admin-error">{error}</p>}
        {conflict && (
          <div className="admin-form-actions">
            <button
              type="button"
              onClick={handleLoadLatest}
              disabled={loadingLatest || submitting}
              className="admin-btn admin-btn-secondary"
            >
              {loadingLatest ? "読み込み中…" : "最新版を読み込む"}
            </button>
          </div>
        )}
        {conflict && latestPost && (
          <LatestPostPanel post={latestPost} disabled={submitting || aiKind !== null || uploadingBody || uploadingThumb} onReplace={handleReplaceWithLatest} />
        )}
        {!isPublished && hasUnsavedChanges && <p className="admin-muted">変更を保存すると公開できます。</p>}
        <div className="admin-form-actions">
          <button type="submit" disabled={mutationDisabled || !hasUnsavedChanges} className="admin-btn">
            {submitting ? "保存中…" : "保存"}
          </button>
          <button
            type="button"
            onClick={() => handlePublish(getUnpublishFlagForPublishButton(isPublished))}
            disabled={mutationDisabled || (!isPublished && hasUnsavedChanges)}
            className="admin-btn admin-btn-secondary"
          >
            {isPublished ? "下書きに戻す" : "公開する"}
          </button>
          <button
            type="button"
            onClick={handleDelete}
            disabled={mutationDisabled}
            className="admin-btn admin-btn-danger"
          >
            削除
          </button>
          {isPublished && (
            <Link href={`/posts/${encodeURIComponent(post.slug)}`} className="admin-btn admin-btn-secondary">
              表示
            </Link>
          )}
          <Link href="/admin/posts" className="admin-btn admin-btn-secondary">
            一覧へ
          </Link>
        </div>
      </form>
    </>
  );
}

function LatestPostPanel({ post, disabled, onReplace }: { post: Post; disabled: boolean; onReplace: () => void }) {
  const form = toPostForm(post);
  return (
    <div className="admin-panel">
      <h3 className="admin-page-title">最新版（読み取り専用）</h3>
      <div className="admin-form-group">
        <label>タイトル</label>
        <input type="text" value={form.title} readOnly className="admin-input" />
      </div>
      <div className="admin-form-group">
        <label>スラグ</label>
        <input type="text" value={form.slug} readOnly className="admin-input" />
      </div>
      <div className="admin-form-group">
        <label>公開状態</label>
        <input
          type="text"
          value={post.status === Post_Status.PUBLISHED ? "公開" : "下書き"}
          readOnly
          className="admin-input"
        />
      </div>
      <div className="admin-form-group">
        <label>更新日時</label>
        <input type="text" value={post.updatedAt} readOnly className="admin-input" />
      </div>
      <div className="admin-form-group">
        <label>要約</label>
        <textarea value={form.summary} readOnly rows={3} className="admin-textarea" />
      </div>
      <div className="admin-form-group">
        <label>サムネイル URL</label>
        <input type="text" value={form.thumbnailUrl} readOnly className="admin-input" />
      </div>
      <div className="admin-form-group">
        <label>タグ ID</label>
        <input type="text" value={form.tagIds} readOnly className="admin-input" />
      </div>
      <div className="admin-form-group">
        <label>本文（Markdown）</label>
        <textarea value={form.bodyMarkdown} readOnly rows={12} className="admin-textarea mono" />
      </div>
      <button type="button" onClick={onReplace} disabled={disabled} className="admin-btn admin-btn-danger">
        最新版で編集し直す（入力中の内容は破棄）
      </button>
    </div>
  );
}
