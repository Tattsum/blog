"use client";

import { useAdmin } from "../AdminProvider";
import { ProfileSection } from "./ProfileSection";
import { PasswordSection } from "./PasswordSection";

export function AccountSettings() {
  const admin = useAdmin();
  if (!admin) return null;

  return (
    <div>
      <h2 className="admin-page-title">アカウント設定</h2>
      {admin.authClient ? (
        <>
          {admin.meError && (
            <div role="alert" className="admin-error">
              <p>{admin.meError}</p>
              <button type="button" className="admin-btn" onClick={admin.reloadMe}>
                再読み込み
              </button>
            </div>
          )}
          <ProfileSection />
          <PasswordSection />
        </>
      ) : (
        <p>アカウント設定は、メールアドレスでログインしたときに使えます。</p>
      )}
    </div>
  );
}
