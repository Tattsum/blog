import { describe, expect, it } from "vitest";
import { loginApiOrigin, relayAuthProcedure } from "./login-relay";

const apiOrigin = "https://blog-backend.example.run.app";

function browserLoginRequest(headers: Record<string, string>): Request {
  return new Request("https://tattsum.com/admin/api/blog.v1.AuthService/Login", {
    method: "POST",
    headers,
    body: JSON.stringify({ email: "admin@example.com", password: "pw" }),
  });
}

function capturingFetch(response: Response) {
  const calls: { url: string; init: RequestInit }[] = [];
  const fetchUpstream = (async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({ url: String(input), init: init ?? {} });
    return response;
  }) as typeof fetch;
  return { calls, fetchUpstream };
}

describe("relayAuthProcedure", () => {
  it("Login だけを API_ORIGIN に中継し、Access の JWT と Connect のヘッダだけを渡す", async () => {
    const { calls, fetchUpstream } = capturingFetch(new Response("{}", { status: 200 }));
    await relayAuthProcedure(
      "Login",
      browserLoginRequest({
        "content-type": "application/json",
        "connect-protocol-version": "1",
        "cf-access-jwt-assertion": "access-jwt",
        cookie: "CF_Authorization=browser-cookie",
        authorization: "Bearer session",
        "x-admin-key": "secret",
        "x-forwarded-for": "203.0.113.1",
        origin: "https://tattsum.com",
      }),
      apiOrigin,
      fetchUpstream
    );

    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe(`${apiOrigin}/blog.v1.AuthService/Login`);
    expect(calls[0].init.method).toBe("POST");
    expect(calls[0].init.redirect).toBe("manual");
    expect(Object.fromEntries(new Headers(calls[0].init.headers).entries())).toEqual({
      "cf-access-jwt-assertion": "access-jwt",
      "connect-protocol-version": "1",
      "content-type": "application/json",
    });
    expect(new TextDecoder().decode(calls[0].init.body as ArrayBuffer)).toBe(
      JSON.stringify({ email: "admin@example.com", password: "pw" })
    );
  });

  it("ChangePassword は固定の宛先に、Authorization と Access の JWT を足して中継し、Cookie と X-Admin-Key は渡さない", async () => {
    const { calls, fetchUpstream } = capturingFetch(new Response("{}", { status: 200 }));
    await relayAuthProcedure(
      "ChangePassword",
      new Request("https://tattsum.com/admin/api/blog.v1.AuthService/Login?x=1", {
        method: "POST",
        headers: {
          "content-type": "application/json",
          "connect-protocol-version": "1",
          "cf-access-jwt-assertion": "access-jwt",
          authorization: "Bearer session",
          cookie: "CF_Authorization=browser-cookie",
          "x-admin-key": "secret",
          "x-forwarded-for": "203.0.113.1",
        },
        body: "{}",
      }),
      apiOrigin,
      fetchUpstream
    );

    expect(calls).toHaveLength(1);
    expect(calls[0].url).toBe(`${apiOrigin}/blog.v1.AuthService/ChangePassword`);
    expect(Object.fromEntries(new Headers(calls[0].init.headers).entries())).toEqual({
      authorization: "Bearer session",
      "cf-access-jwt-assertion": "access-jwt",
      "connect-protocol-version": "1",
      "content-type": "application/json",
    });
  });

  it("Login は Authorization を渡さない", async () => {
    const { calls, fetchUpstream } = capturingFetch(new Response("{}", { status: 200 }));
    await relayAuthProcedure(
      "Login",
      browserLoginRequest({ authorization: "Bearer session", "cf-access-jwt-assertion": "access-jwt" }),
      apiOrigin,
      fetchUpstream
    );

    expect(new Headers(calls[0].init.headers).has("authorization")).toBe(false);
  });

  it("上流の状態コードと本文を返し、content-type 以外のヘッダは返さない", async () => {
    const { fetchUpstream } = capturingFetch(
      new Response('{"code":"permission_denied"}', {
        status: 403,
        headers: {
          "content-type": "application/json",
          "set-cookie": "upstream=1",
          "content-encoding": "gzip",
        },
      })
    );

    const res = await relayAuthProcedure("Login", browserLoginRequest({}), apiOrigin, fetchUpstream);

    expect(res.status).toBe(403);
    expect(Object.fromEntries(res.headers.entries())).toEqual({ "content-type": "application/json" });
    expect(await res.text()).toBe('{"code":"permission_denied"}');
  });

  it("上流に届かないときは Connect 形式の unavailable を 502 で返す", async () => {
    const unreachable = (async () => {
      throw new TypeError("fetch failed");
    }) as typeof fetch;

    const res = await relayAuthProcedure("Login", browserLoginRequest({}), apiOrigin, unreachable);

    expect(res.status).toBe(502);
    expect(res.headers.get("content-type")).toContain("application/json");
    expect(await res.json()).toEqual({ code: "unavailable", message: "auth API is unreachable" });
  });

  it("API_ORIGIN が無いときは上流を呼ばずに 500 を返す", async () => {
    const { calls, fetchUpstream } = capturingFetch(new Response(null));

    const res = await relayAuthProcedure("Login", browserLoginRequest({}), undefined, fetchUpstream);

    expect(res.status).toBe(500);
    expect(calls).toHaveLength(0);
  });
});

describe("loginApiOrigin", () => {
  it.each([
    ["本番では指定された API_ORIGIN を使う", { API_ORIGIN: apiOrigin, NODE_ENV: "production" }, apiOrigin],
    ["本番で API_ORIGIN が無ければ中継先を決めない", { NODE_ENV: "production" }, undefined],
    ["next dev では手元の API に中継する", { NODE_ENV: "development" }, "http://localhost:8080"],
    ["next dev でも API_ORIGIN があればそれを使う", { API_ORIGIN: apiOrigin, NODE_ENV: "development" }, apiOrigin],
  ] as const)("%s", (_, env, expected) => {
    expect(loginApiOrigin(env)).toBe(expected);
  });
});
