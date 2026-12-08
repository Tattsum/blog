"use client";

import { useCallback, useSyncExternalStore } from "react";

function subscribe(onChange: () => void) {
  window.addEventListener("storage", onChange);
  window.addEventListener("blog-session-change", onChange);
  return () => {
    window.removeEventListener("storage", onChange);
    window.removeEventListener("blog-session-change", onChange);
  };
}

export function readSessionStorage(key: string): string {
  return window.sessionStorage.getItem(key) ?? "";
}

export function writeSessionStorage(key: string, value: string): void {
  if (value) window.sessionStorage.setItem(key, value);
  else window.sessionStorage.removeItem(key);
  window.dispatchEvent(new Event("blog-session-change"));
}

export function useSessionStorage(key: string) {
  const value = useSyncExternalStore(subscribe, () => readSessionStorage(key), () => "");
  const setValue = useCallback((next: string) => writeSessionStorage(key, next), [key]);
  return [value, setValue] as const;
}
