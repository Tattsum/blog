export function insertUploadedMedia(
  body: string,
  selection: { body: string; start: number; end: number },
  caret: number,
  contentType: string,
  url: string,
): string {
  const label = contentType.startsWith("video/") ? "[動画]" : "![画像]";
  const start = body === selection.body ? selection.start : caret;
  const end = body === selection.body ? selection.end : caret;
  return body.slice(0, start) + `${label}(<${url}>)` + body.slice(end);
}
