"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";
import {
  createAdminClients,
  createAdminClientsWithSession,
} from "@/lib/admin-api";
import { toAdminErrorMessage } from "@/lib/admin-error";
import { readSessionStorage, useSessionStorage } from "@/lib/session-storage";
import { SESSION_STORAGE_KEY } from "@/lib/admin-session";

const ADMIN_KEY_STORAGE_KEY = "blog-admin-key";

type SessionClients = ReturnType<typeof createAdminClientsWithSession>;
type KeyClients = ReturnType<typeof createAdminClients>;

export type AdminMe = { id: string; email: string; displayName: string };

type ProfileResult = { sessionToken: string; me: AdminMe | null; error: string };

type AdminContextValue = {
  sessionToken: string;
  setSessionToken: (token: string) => void;
  adminKey: string;
  setAdminKey: (key: string) => void;
  clearAdminKey: () => void;
  me: AdminMe | null;
  setMe: (me: AdminMe) => boolean;
  meError: string;
  reloadMe: () => void;
  isReady: boolean;
  authClient: SessionClients["authClient"] | null;
  postClient: SessionClients["postClient"] | KeyClients["postClient"] | null;
  tagClient: SessionClients["tagClient"] | KeyClients["tagClient"] | null;
  aiClient: SessionClients["aiClient"] | KeyClients["aiClient"] | null;
};

const AdminContext = createContext<AdminContextValue | null>(null);

export function AdminProvider({ children }: { children: React.ReactNode }) {
  const [sessionToken, setSessionToken] = useSessionStorage(SESSION_STORAGE_KEY);
  const [adminKey, setAdminKey] = useSessionStorage(ADMIN_KEY_STORAGE_KEY);

  const [profile, setProfile] = useState<ProfileResult | null>(null);
  const [meReloadCount, setMeReloadCount] = useState(0);

  const setMe = useCallback((me: AdminMe) => {
    if (readSessionStorage(SESSION_STORAGE_KEY) !== sessionToken) return false;
    setProfile({ sessionToken, me, error: "" });
    return true;
  }, [sessionToken]);

  const reloadMe = useCallback(() => {
    setProfile(null);
    setMeReloadCount((n) => n + 1);
  }, []);

  const clearAdminKey = useCallback(() => setAdminKey(""), [setAdminKey]);

  const sessionClients = useMemo(
    () => (sessionToken ? createAdminClientsWithSession(sessionToken) : null),
    [sessionToken]
  );
  const keyClients = useMemo(
    () => (adminKey ? createAdminClients(adminKey) : null),
    [adminKey]
  );
  const clients = sessionClients ?? keyClients;

  const authClient = sessionClients?.authClient ?? null;
  const me = profile?.sessionToken === sessionToken ? profile.me : null;
  const meError = profile?.sessionToken === sessionToken ? profile.error : "";

  useEffect(() => {
    if (!authClient) return;
    const controller = new AbortController();
    authClient
      .getMe({}, { signal: controller.signal })
      .then((res) => {
        if (controller.signal.aborted) return;
        setMe({ id: res.id, email: res.email, displayName: res.displayName });
      })
      .catch((err) => {
        if (controller.signal.aborted || readSessionStorage(SESSION_STORAGE_KEY) !== sessionToken) return;
        setProfile({
          sessionToken,
          me: null,
          error: toAdminErrorMessage(err, "アカウント情報を読み込めませんでした。"),
        });
      });
    return () => controller.abort();
  }, [authClient, meReloadCount, sessionToken, setMe]);

  const value = useMemo<AdminContextValue>(
    () => ({
      sessionToken,
      setSessionToken,
      adminKey,
      setAdminKey,
      clearAdminKey,
      me,
      setMe,
      meError,
      reloadMe,
      isReady: !!clients,
      authClient,
      postClient: clients?.postClient ?? null,
      tagClient: clients?.tagClient ?? null,
      aiClient: clients?.aiClient ?? null,
    }),
    [
      sessionToken,
      setSessionToken,
      adminKey,
      setAdminKey,
      clearAdminKey,
      authClient,
      clients,
      me,
      setMe,
      meError,
      reloadMe,
    ]
  );

  return (
    <AdminContext.Provider value={value}>
      {children}
    </AdminContext.Provider>
  );
}

export function useAdmin() {
  const ctx = useContext(AdminContext);
  return ctx;
}
