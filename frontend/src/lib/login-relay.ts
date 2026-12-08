const procedurePaths = {
  Login: "/blog.v1.AuthService/Login",
  ChangePassword: "/blog.v1.AuthService/ChangePassword",
} as const;

export type RelayedProcedure = keyof typeof procedurePaths;

const baseRequestHeaders = [
  "content-type",
  "connect-protocol-version",
  "connect-timeout-ms",
  "cf-access-jwt-assertion",
] as const;

const relayedRequestHeaders: Record<RelayedProcedure, readonly string[]> = {
  Login: baseRequestHeaders,
  ChangePassword: [...baseRequestHeaders, "authorization"],
};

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

export function loginApiOrigin(env: { API_ORIGIN?: string; NODE_ENV?: string }): string | undefined {
  if (env.API_ORIGIN) return env.API_ORIGIN;
  return env.NODE_ENV === "development" ? localApiOrigin : undefined;
}

export async function relayAuthProcedure(
  procedure: RelayedProcedure,
  request: Request,
  apiOrigin: string | undefined,
  fetchUpstream: typeof fetch = fetch
): Promise<Response> {
  if (!apiOrigin) {
    return new Response("API_ORIGIN is not configured", { status: 500 });
  }
  let upstream: Response;
  try {
    upstream = await fetchUpstream(new URL(procedurePaths[procedure], apiOrigin), {
      method: "POST",
      headers: pickHeaders(request.headers, relayedRequestHeaders[procedure]),
      body: await request.arrayBuffer(),
      redirect: "manual",
    });
  } catch {
    return Response.json(
      { code: "unavailable", message: "auth API is unreachable" },
      { status: 502 }
    );
  }
  return new Response(upstream.body, {
    status: upstream.status,
    headers: pickHeaders(upstream.headers, relayedResponseHeaders),
  });
}
