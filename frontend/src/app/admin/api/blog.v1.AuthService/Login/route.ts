import { loginApiOrigin, relayLogin } from "@/lib/login-relay";

export async function POST(request: Request): Promise<Response> {
  return relayLogin(request, loginApiOrigin(process.env));
}
