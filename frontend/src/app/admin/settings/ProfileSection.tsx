"use client";

import { useState } from "react";
import { useAdmin } from "../AdminProvider";
import { toAdminErrorMessage } from "@/lib/admin-error";
import { validateDisplayName } from "@/lib/display-name-rules";

export function ProfileSection() {
  const admin = useAdmin();
  const me = admin?.me ?? null;
  const [draft, setDraft] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  if (!admin?.authClient) return null;
  const authClient = admin.authClient;
  const displayName = draft ?? me?.displayName ?? "";

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (saving || !me) return;
    setSaved(false);
    const problem = validateDisplayName(displayName);
    if (problem) {
      setError(problem);
      return;
    }
    setSaving(true);
    setError("");
    try {
      const res = await authClient.updateProfile({ displayName });
      if (!admin.setMe({ id: res.id, email: res.email, displayName: res.displayName })) return;
      setDraft(null);
      setSaved(true);
    } catch (err) {
      setError(toAdminErrorMessage(err, "表示名を保存できませんでした。"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <section className="admin-panel admin-settings-section" aria-labelledby="profile-heading">
      <h3 id="profile-heading" className="admin-section-title">基本情報</h3>
      <form onSubmit={handleSubmit}>
        <div className="admin-form-group">
          <label htmlFor="profile-display-name">表示名</label>
          <input
            id="profile-display-name"
            className="admin-input"
            type="text"
            value={displayName}
            readOnly={saving}
            onChange={(e) => {
              setDraft(e.target.value);
              setSaved(false);
            }}
          />
        </div>
        <div className="admin-form-group">
          <label htmlFor="profile-email">メールアドレス</label>
          <input
            id="profile-email"
            className="admin-input"
            type="email"
            value={me?.email ?? ""}
            readOnly
          />
          <p className="admin-muted">メールアドレスは変更できません。</p>
        </div>
        <div className="admin-form-actions">
          <button type="submit" className="admin-btn" disabled={saving || !me}>
            {saving ? "保存中…" : "保存"}
          </button>
        </div>
        {error && <p role="alert" className="admin-error">{error}</p>}
        <p role="status" className="admin-success">{saved ? "保存しました。" : ""}</p>
      </form>
    </section>
  );
}
