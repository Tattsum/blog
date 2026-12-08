import { readFile } from "node:fs/promises";
import { parseEnv } from "node:util";
import { afterEach, expect, it, vi } from "vitest";
import { createTestHarness } from "wrangler";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
});

const procedures = ["Login", "ChangePassword"] as const;

it.each(procedures.flatMap((procedure) => [
  { procedure, environment: "トップレベル", env: "" },
  { procedure, environment: "production", env: "production" },
]))("Wrangler の $environment 環境で $procedure を .env.production の Cloud Run に中継する", async ({ procedure, env }) => {
  const { API_ORIGIN } = parseEnv(await readFile(".env.production", "utf8"));
  const loginUrl = new URL(`/blog.v1.AuthService/${procedure}`, API_ORIGIN);
  expect(loginUrl.protocol).toBe("https:");
  expect(loginUrl.hostname).toMatch(/\.run\.app$/);

  vi.stubEnv("CLOUDFLARE_LOAD_DEV_VARS_FROM_DOT_ENV", "false");
  const server = createTestHarness({ workers: [{ configPath: "wrangler.jsonc", env }] });
  try {
    await server.listen();
    const worker = server.getWorker();
    expect("API_ORIGIN" in await worker.getEnv()).toBe(false);
    const upstream = vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const request = new Request(input, init);
      if (request.method !== "POST" || request.url !== loginUrl.href) {
        throw new Error(`Unexpected upstream request: ${request.method} ${request.url}`);
      }
      return new Response(null, { status: 204 });
    });

    const response = await worker.fetch(`/admin/api/blog.v1.AuthService/${procedure}`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: "{}",
    });

    expect(response.status).toBe(204);
    expect(upstream).toHaveBeenCalledTimes(1);
  } finally {
    await server.close();
  }
}, 30_000);
