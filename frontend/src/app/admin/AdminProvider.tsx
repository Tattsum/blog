"use client";

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
} from "react";
import {
  createAdminClients,
  createAdminClientsWithSession,
} from "@/lib/admin-api";
import { useSessionStorage } from "@/lib/session-storage";

const SESSION_STORAGE_KEY = "blog-session-token";
const ADMIN_KEY_STORAGE_KEY = "blog-admin-key";

type SessionClients = ReturnType<typeof createAdminClientsWithSession>;
type KeyClients = ReturnType<typeof createAdminClients>;

type AdminContextValue = {
  sessionToken: string;
  setSessionToken: (token: string) => void;
  clearSession: () => void;
  adminKey: string;
  setAdminKey: (key: string) => void;
  clearAdminKey: () => void;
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

  const clearSession = useCallback(() => setSessionToken(""), [setSessionToken]);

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

  const value = useMemo<AdminContextValue>(
    () => ({
      sessionToken,
      setSessionToken,
      clearSession,
      adminKey,
      setAdminKey,
      clearAdminKey,
      isReady: !!clients,
      authClient: sessionClients?.authClient ?? null,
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
      sessionClients,
      clients,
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
