"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useId, useRef, useState } from "react";
import { useAdmin } from "./AdminProvider";
import { AI_PROVIDER_STORAGE_KEY } from "@/lib/admin-api";
import { useSessionStorage } from "@/lib/session-storage";
import { logoutCurrentSession } from "@/lib/admin-session";

function firstCharacter(text: string | undefined): string {
  return [...(text ?? "").trim()][0] ?? "";
}

export function AccountMenu() {
  const admin = useAdmin();
  const router = useRouter();
  const [, setProvider] = useSessionStorage(AI_PROVIDER_STORAGE_KEY);
  const [open, setOpen] = useState(false);
  const [logoutError, setLogoutError] = useState("");
  const [loggingOut, setLoggingOut] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const panelId = useId();

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: PointerEvent) => {
      if (!containerRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setOpen(false);
      if (containerRef.current?.contains(document.activeElement)) {
        buttonRef.current?.focus();
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  if (!admin?.isReady) return null;

  const me = admin.me;
  const initial = firstCharacter(me?.displayName) || firstCharacter(me?.email) || "?";

  const handleLogout = async () => {
    if (loggingOut) return;
    setLoggingOut(true);
    setLogoutError("");
    try {
      if (!(await logoutCurrentSession())) return;
      setProvider("");
      admin.clearAdminKey();
      router.refresh();
    } catch {
      setLogoutError("ログアウトに失敗しました。もう一度お試しください。");
    } finally {
      setLoggingOut(false);
    }
  };

  return (
    <div
      className="admin-account-menu"
      ref={containerRef}
      onBlur={(e) => {
        const next = e.relatedTarget as Node | null;
        if (next && !e.currentTarget.contains(next)) setOpen(false);
      }}
    >
      <button
        ref={buttonRef}
        type="button"
        className="admin-account-button"
        aria-label="アカウントメニュー"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((v) => !v)}
      >
        <span aria-hidden="true">{initial}</span>
      </button>
      <div id={panelId} className="admin-account-panel" hidden={!open}>
        {me && (
          <div className="admin-account-identity">
            {me.displayName && <p className="admin-account-name">{me.displayName}</p>}
            <p className="admin-muted admin-account-email">{me.email}</p>
          </div>
        )}
        {admin.authClient && (
          <Link
            href="/admin/settings"
            className="admin-account-item"
            onClick={() => setOpen(false)}
          >
            アカウント設定
          </Link>
        )}
        <button
          type="button"
          className="admin-account-item"
          disabled={loggingOut}
          onClick={handleLogout}
        >
          ログアウト
        </button>
        {logoutError && <p role="alert" className="admin-error">{logoutError}</p>}
      </div>
    </div>
  );
}
