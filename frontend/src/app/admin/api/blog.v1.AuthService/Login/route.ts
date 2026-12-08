import { loginApiOrigin, relayAuthProcedure } from "@/lib/login-relay";

export async function POST(request: Request): Promise<Response> {
  return relayAuthProcedure("Login", request, loginApiOrigin(process.env));
}
