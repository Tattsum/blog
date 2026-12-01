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

export function useSessionStorage(key: string) {
  const value = useSyncExternalStore(subscribe, () => window.sessionStorage.getItem(key) ?? "", () => "");
  const setValue = useCallback((next: string) => {
    if (next) window.sessionStorage.setItem(key, next);
    else window.sessionStorage.removeItem(key);
    window.dispatchEvent(new Event("blog-session-change"));
  }, [key]);
  return [value, setValue] as const;
}
