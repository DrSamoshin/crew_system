import { beforeEach, expect, test, vi } from "vitest";

// The session keeps its token in module state, so each test imports a fresh copy of the
// module and of the client it stubs.
async function load() {
  vi.resetModules();
  const { client } = await import("./client");
  const session = await import("./session");
  return { client, session };
}

const issued = (accessToken: string) =>
  ({
    data: { access_token: accessToken, token_type: "Bearer", expires_in: 3600 },
    error: undefined,
    response: new Response(),
  }) as never;

const refused = {
  data: undefined,
  error: { code: "unauthorized" },
  response: new Response(null, { status: 401 }),
} as never;

beforeEach(() => {
  vi.useRealTimers();
});

test("the access token comes from the refresh endpoint and is kept in memory", async () => {
  const { client, session } = await load();
  const post = vi.spyOn(client, "POST").mockResolvedValue(issued("t1"));

  expect(await session.token()).toBe("t1");
  expect(await session.token()).toBe("t1");
  expect(post).toHaveBeenCalledTimes(1);
  expect(post).toHaveBeenCalledWith("/v1/auth/refresh");
});

test("a token about to run out is renewed through the refresh cookie", async () => {
  vi.useFakeTimers();
  const { client, session } = await load();
  const post = vi
    .spyOn(client, "POST")
    .mockResolvedValueOnce(issued("t1"))
    .mockResolvedValueOnce(issued("t2"));

  expect(await session.token()).toBe("t1");
  vi.advanceTimersByTime(3600 * 1000);
  expect(await session.token()).toBe("t2");
  expect(post).toHaveBeenCalledTimes(2);
});

test("with no session the refresh is refused and there is no token", async () => {
  const { client, session } = await load();
  vi.spyOn(client, "POST").mockResolvedValue(refused);

  expect(await session.token()).toBeNull();
});

test("signing out revokes the session and forgets the token", async () => {
  const { client, session } = await load();
  const post = vi
    .spyOn(client, "POST")
    .mockResolvedValueOnce(issued("t1"))
    .mockResolvedValueOnce(refused);
  const del = vi.spyOn(client, "DELETE").mockResolvedValue({
    response: new Response(null, { status: 204 }),
  } as never);

  expect(await session.token()).toBe("t1");
  await session.signOut();
  expect(del).toHaveBeenCalledWith("/v1/auth/refresh");
  expect(await session.token()).toBeNull();
  expect(post).toHaveBeenCalledTimes(2);
});

test("two requests at once share one refresh", async () => {
  const { client, session } = await load();
  const post = vi.spyOn(client, "POST").mockResolvedValue(issued("t1"));

  expect(await Promise.all([session.token(), session.token()])).toEqual([
    "t1",
    "t1",
  ]);
  expect(post).toHaveBeenCalledTimes(1);
});

test("requests carry the access token; the refresh endpoint's own do not", async () => {
  const { client, session } = await load();
  const post = vi.spyOn(client, "POST").mockResolvedValue(issued("t1"));
  const onRequest = session.withToken.onRequest;
  if (onRequest === undefined) {
    throw new Error("no onRequest");
  }

  const request = new Request("http://localhost/v1/me/organisations");
  const sent = await onRequest({
    request,
    schemaPath: "/v1/me/organisations",
  } as never);
  expect((sent as Request).headers.get("Authorization")).toBe("Bearer t1");

  const own = await onRequest({
    request: new Request("http://localhost/v1/auth/refresh", {
      method: "POST",
    }),
    schemaPath: "/v1/auth/refresh",
  } as never);
  expect(own).toBeUndefined();
  expect(post).toHaveBeenCalledTimes(1);
});

test("the user's id is the subject of the access token; none when signed out", async () => {
  const { client, session } = await load();
  // A JWT's payload is base64url with no padding.
  const payload = btoa(JSON.stringify({ sub: "u1", exp: 1 }))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
  vi.spyOn(client, "POST")
    .mockResolvedValueOnce(issued(`h.${payload}.s`))
    .mockResolvedValueOnce(refused);
  vi.spyOn(client, "DELETE").mockResolvedValue({
    response: new Response(null, { status: 204 }),
  } as never);

  expect(await session.userId()).toBe("u1");
  await session.signOut();
  expect(await session.userId()).toBeNull();
});
