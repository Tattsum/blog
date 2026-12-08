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
import { useSessionStorage } from "@/lib/session-storage";

const SESSION_STORAGE_KEY = "blog-session-token";
const ADMIN_KEY_STORAGE_KEY = "blog-admin-key";

type SessionClients = ReturnType<typeof createAdminClientsWithSession>;
type KeyClients = ReturnType<typeof createAdminClients>;

export type AdminMe = { id: string; email: string; displayName: string };

type AdminContextValue = {
  sessionToken: string;
  setSessionToken: (token: string) => void;
  clearSession: () => void;
  adminKey: string;
  setAdminKey: (key: string) => void;
  clearAdminKey: () => void;
  me: AdminMe | null;
  setMe: (me: AdminMe) => void;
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

  const [fetchedMe, setMe] = useState<AdminMe | null>(null);

  const [fetchedMeError, setMeError] = useState("");
  const [meReloadCount, setMeReloadCount] = useState(0);

  const clearSession = useCallback(() => {
    setSessionToken("");
    setMe(null);
    setMeError("");
  }, [setSessionToken]);

  const reloadMe = useCallback(() => {
    setMeError("");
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
  const me = authClient ? fetchedMe : null;
  const meError = authClient ? fetchedMeError : "";

  useEffect(() => {
    if (!authClient) return;
    const controller = new AbortController();
    authClient
      .getMe({}, { signal: controller.signal })
      .then((res) => {
        setMe({ id: res.id, email: res.email, displayName: res.displayName });
        setMeError("");
      })
      .catch((err) => {
        if (controller.signal.aborted) return;
        setMeError(toAdminErrorMessage(err, "アカウント情報を読み込めませんでした。"));
      });
    return () => controller.abort();
  }, [authClient, meReloadCount]);

  const value = useMemo<AdminContextValue>(
    () => ({
      sessionToken,
      setSessionToken,
      clearSession,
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
      clearSession,
      adminKey,
      setAdminKey,
      clearAdminKey,
      authClient,
      clients,
      me,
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
