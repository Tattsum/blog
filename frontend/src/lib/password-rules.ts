export const minPasswordLength = 15;
export const maxPasswordBytes = 72;

export type PasswordInput = {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
};

export function validatePasswordChange(input: PasswordInput): string | null {
  if (!input.currentPassword || !input.newPassword || !input.confirmPassword) {
    return "すべての欄を入力してください。";
  }
  if ([...input.newPassword].length < minPasswordLength) {
    return `新しいパスワードは ${minPasswordLength} 文字以上にしてください。`;
  }
  if (new TextEncoder().encode(input.newPassword).length > maxPasswordBytes) {
    return `新しいパスワードが長すぎます。${maxPasswordBytes} バイト以内にしてください（日本語や絵文字は 1 文字で複数バイトになります）。`;
  }
  if (input.newPassword !== input.confirmPassword) {
    return "新しいパスワードと確認用の入力が一致しません。";
  }
  return null;
}
