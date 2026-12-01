"use client";

import { useRef, useState, type ChangeEvent, type Dispatch, type SetStateAction } from "react";
import { uploadMedia } from "@/lib/admin-api";
import { insertUploadedMedia } from "@/lib/post-media";

export function useBodyUpload(
  auth: { adminKey: string; sessionToken: string } | null,
  setBody: Dispatch<SetStateAction<string>>,
  setError: (error: string) => void,
) {
  const bodyInputRef = useRef<HTMLTextAreaElement>(null);
  const [uploadingBody, setUploadingBody] = useState(false);

  async function handleBodyUpload(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    const input = bodyInputRef.current;
    if (!file || !auth || !input || uploadingBody) return;
    event.target.value = "";
    const selection = { body: input.value, start: input.selectionStart, end: input.selectionEnd };
    setError("");
    setUploadingBody(true);
    try {
      const { url } = await uploadMedia(file, auth);
      if (bodyInputRef.current !== input) return;
      const caret = input.selectionEnd;
      setBody((current) => insertUploadedMedia(current, selection, caret, file.type, url));
    } catch {
      setError("画像・動画のアップロードに失敗しました。");
    } finally {
      setUploadingBody(false);
    }
  }

  return { bodyInputRef, uploadingBody, handleBodyUpload };
}
