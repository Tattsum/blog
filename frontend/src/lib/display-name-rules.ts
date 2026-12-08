export const maxDisplayNameCodePoints = 100;

const isNameCharacter = (character: string) => /\P{White_Space}/u.test(character);

export function validateDisplayName(displayName: string): string | null {
  const characters = [...displayName];
  const first = characters.findIndex(isNameCharacter);
  if (first === -1) {
    return "表示名を入力してください。";
  }
  const length = characters.findLastIndex(isNameCharacter) - first + 1;
  if (length > maxDisplayNameCodePoints) {
    return `表示名は ${maxDisplayNameCodePoints} 文字以内にしてください。`;
  }
  return null;
}
