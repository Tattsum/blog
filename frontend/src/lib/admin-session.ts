"use client";

import { createAdminClientsWithSession } from "./admin-api";
import { readSessionStorage, writeSessionStorage } from "./session-storage";

export const SESSION_STORAGE_KEY = "blog-session-token";

const pendingLogouts = new Map<string, Promise<boolean>>();

function revokeSession(token: string) {
  return createAdminClientsWithSession(token).authClient.logout({});
}

export function logoutCurrentSession(): Promise<boolean> {
  const token = readSessionStorage(SESSION_STORAGE_KEY);
  if (!token) return Promise.resolve(true);
  const pending = pendingLogouts.get(token);
  if (pending) return pending;

  const request = revokeSession(token)
    .then(() => {
      if (readSessionStorage(SESSION_STORAGE_KEY) !== token) return false;
      writeSessionStorage(SESSION_STORAGE_KEY, "");
      return true;
    })
    .finally(() => pendingLogouts.delete(token));
  pendingLogouts.set(token, request);
  return request;
}

export async function replaceSessionAfterPasswordChange(previous: string, next: string): Promise<boolean> {
  const logout = pendingLogouts.get(previous);
  if (logout) await logout.catch(() => false);

  if (readSessionStorage(SESSION_STORAGE_KEY) === previous) {
    writeSessionStorage(SESSION_STORAGE_KEY, next);
    return true;
  }
  await revokeSession(next);
  return false;
}
