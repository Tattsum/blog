export const maxDisplayNameCodePoints = 100;

export function validateDisplayName(displayName: string): string | null {
  const length = [...displayName.trim()].length;
  if (length < 1) {
    return "表示名を入力してください。";
  }
  if (length > maxDisplayNameCodePoints) {
    return `表示名は ${maxDisplayNameCodePoints} 文字以内にしてください。`;
  }
  return null;
}
