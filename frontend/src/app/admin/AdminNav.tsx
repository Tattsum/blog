"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useAdmin } from "./AdminProvider";
import { AI_PROVIDER_STORAGE_KEY } from "@/lib/admin-api";
import { useSessionStorage } from "@/lib/session-storage";

export function AdminNav() {
  const admin = useAdmin();
  const router = useRouter();
  const [currentProvider, setProvider] = useSessionStorage(AI_PROVIDER_STORAGE_KEY);
  const [logoutError, setLogoutError] = useState("");
  const [loggingOut, setLoggingOut] = useState(false);

  if (!admin?.isReady) return null;

  const handleLogout = async () => {
    if (loggingOut) return;
    setLoggingOut(true);
    setLogoutError("");
    try {
      if (admin.authClient) await admin.authClient.logout({});
      setProvider("");
      admin.clearSession();
      admin.clearAdminKey();
      router.refresh();
    } catch {
      setLogoutError("ログアウトに失敗しました。もう一度お試しください。");
    } finally {
      setLoggingOut(false);
    }
  };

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
      <button type="button" disabled={loggingOut} onClick={handleLogout}>
        ログアウト
      </button>
      {logoutError && <p role="alert" className="admin-error">{logoutError}</p>}
    </nav>
  );
}
