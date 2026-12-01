import { getCloudflareContext } from "@opennextjs/cloudflare";
import { relayLogin } from "@/lib/login-relay";

declare global {
  interface CloudflareEnv {
    API_ORIGIN?: string;
  }
}

export async function POST(request: Request): Promise<Response> {
  return relayLogin(request, getCloudflareContext().env.API_ORIGIN);
}
