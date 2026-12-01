const loginProcedurePath = "/blog.v1.AuthService/Login";

const relayedRequestHeaders = [
  "content-type",
  "connect-protocol-version",
  "connect-timeout-ms",
  "cf-access-jwt-assertion",
] as const;

const relayedResponseHeaders = ["content-type"] as const;

function pickHeaders(source: Headers, names: readonly string[]): Headers {
  const picked = new Headers();
  for (const name of names) {
    const value = source.get(name);
    if (value !== null) picked.set(name, value);
  }
  return picked;
}

const localApiOrigin = "http://localhost:8080";

// wrangler の vars に置くと、本番の Worker にはトップレベルの localhost が入り、中継が Cloudflare の error 1003 で失敗した。
export function loginApiOrigin(env: { API_ORIGIN?: string; NODE_ENV?: string }): string | undefined {
  if (env.API_ORIGIN) return env.API_ORIGIN;
  return env.NODE_ENV === "development" ? localApiOrigin : undefined;
}

export async function relayLogin(
  request: Request,
  apiOrigin: string | undefined,
  fetchUpstream: typeof fetch = fetch
): Promise<Response> {
  if (!apiOrigin) {
    return new Response("API_ORIGIN is not configured", { status: 500 });
  }
  let upstream: Response;
  try {
    upstream = await fetchUpstream(new URL(loginProcedurePath, apiOrigin), {
      method: "POST",
      headers: pickHeaders(request.headers, relayedRequestHeaders),
      body: await request.arrayBuffer(),
      redirect: "manual",
    });
  } catch {
    return Response.json(
      { code: "unavailable", message: "login API is unreachable" },
      { status: 502 }
    );
  }
  return new Response(upstream.body, {
    status: upstream.status,
    headers: pickHeaders(upstream.headers, relayedResponseHeaders),
  });
}
