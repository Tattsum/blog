"use client";

import { useState } from "react";
import { useAdmin } from "../AdminProvider";
import { getPasswordChangeClient } from "@/lib/admin-api";
import { toAdminErrorMessage } from "@/lib/admin-error";
import { validatePasswordChange } from "@/lib/password-rules";
import { replaceSessionAfterPasswordChange } from "@/lib/admin-session";

export function PasswordSection() {
  const admin = useAdmin();
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [changed, setChanged] = useState(false);

  if (!admin) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (submitting) return;
    setChanged(false);
    const problem = validatePasswordChange({ currentPassword, newPassword, confirmPassword });
    if (problem) {
      setError(problem);
      return;
    }
    setSubmitting(true);
    setError("");
    try {
      const res = await getPasswordChangeClient(admin.sessionToken).changePassword({
        currentPassword,
        newPassword,
      });
      if (!(await replaceSessionAfterPasswordChange(admin.sessionToken, res.sessionToken))) return;
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setChanged(true);
    } catch (err) {
      setError(
        toAdminErrorMessage(
          err,
          "パスワードを変更できませんでした。しばらくしてからもう一度お試しください。"
        )
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section className="admin-panel admin-settings-section" aria-labelledby="password-heading">
      <h3 id="password-heading" className="admin-section-title">パスワード変更</h3>
      <form onSubmit={handleSubmit}>
        <input
          type="email"
          autoComplete="username"
          value={admin.me?.email ?? ""}
          readOnly
          tabIndex={-1}
          aria-hidden="true"
          className="admin-visually-hidden"
        />
        <div className="admin-form-group">
          <label htmlFor="password-current">現在のパスワード</label>
          <input
            id="password-current"
            className="admin-input"
            type="password"
            autoComplete="current-password"
            value={currentPassword}
            readOnly={submitting}
            onChange={(e) => setCurrentPassword(e.target.value)}
          />
        </div>
        <div className="admin-form-group">
          <label htmlFor="password-new">新しいパスワード</label>
          <input
            id="password-new"
            className="admin-input"
            type="password"
            autoComplete="new-password"
            aria-describedby="password-new-hint"
            value={newPassword}
            readOnly={submitting}
            onChange={(e) => setNewPassword(e.target.value)}
          />
          <p id="password-new-hint" className="admin-muted">
            15 文字以上、72 バイト以内。文字の種類の指定はありません。
          </p>
        </div>
        <div className="admin-form-group">
          <label htmlFor="password-confirm">新しいパスワード（確認）</label>
          <input
            id="password-confirm"
            className="admin-input"
            type="password"
            autoComplete="new-password"
            value={confirmPassword}
            readOnly={submitting}
            onChange={(e) => setConfirmPassword(e.target.value)}
          />
        </div>
        <div className="admin-form-actions">
          <button type="submit" className="admin-btn" disabled={submitting}>
            {submitting ? "変更中…" : "パスワードを変更"}
          </button>
        </div>
        {error && <p role="alert" className="admin-error">{error}</p>}
        <p role="status" className="admin-success">
          {changed ? "パスワードを変更しました。ほかの端末やブラウザのログインは切れています。" : ""}
        </p>
      </form>
    </section>
  );
}
