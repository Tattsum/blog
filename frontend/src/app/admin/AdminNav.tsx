"use client";

import Link from "next/link";
import { useAdmin } from "./AdminProvider";
import { AI_PROVIDER_STORAGE_KEY } from "@/lib/admin-api";
import { useSessionStorage } from "@/lib/session-storage";

export function AdminNav() {
  const admin = useAdmin();
  const [currentProvider, setProvider] = useSessionStorage(AI_PROVIDER_STORAGE_KEY);

  if (!admin?.isReady) return null;

  return (
    <nav className="admin-nav" aria-label="管理メニュー">
      <Link href="/admin/posts">記事一覧</Link>
      <Link href="/admin/posts/new">新規作成</Link>
      <Link href="/">サイトへ</Link>
      <label className="admin-inline-field">
        <span className="admin-inline-label">AI</span>
        <select
          className="admin-select"
          value={currentProvider}
          onChange={(e) => setProvider(e.target.value)}
        >
          <option value="">サーバーの既定</option>
          <option value="gemini">Gemini</option>
          <option value="claude">Claude</option>
        </select>
      </label>
    </nav>
  );
}
