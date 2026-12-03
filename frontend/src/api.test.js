import { test, afterEach } from "node:test";
import assert from "node:assert/strict";
import { request } from "./api.js";

const originalFetch = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = originalFetch;
});

test("JSON requests include session credentials and CSRF header", async () => {
  globalThis.fetch = async (url, options) => {
    assert.equal(url, "/api/v1/auth/login");
    assert.equal(options.method, "POST");
    assert.equal(options.credentials, "same-origin");
    assert.equal(options.headers["Content-Type"], "application/json");
    assert.equal(options.headers["X-Requested-With"], "OrderSys");
    assert.deepEqual(JSON.parse(options.body), {
      identifier: "alice",
      password: "a long passphrase",
    });
    return new Response(JSON.stringify({ user: { username: "alice" } }), {
      status: 200,
    });
  };
  assert.deepEqual(
    await request("/auth/login", {
      method: "POST",
      body: JSON.stringify({
        identifier: "alice",
        password: "a long passphrase",
      }),
    }),
    { user: { username: "alice" } },
  );
});
test("204 logout and password change do not attempt to decode empty JSON", async () => {
  globalThis.fetch = async () => new Response(null, { status: 204 });
  assert.equal(await request("/auth/logout", { method: "POST" }), null);
});
test("JSON errors retain the HTTP status for expired-session handling", async () => {
  globalThis.fetch = async () =>
    new Response(JSON.stringify({ message: "Sign in again." }), {
      status: 401,
    });
  await assert.rejects(
    request("/auth/me"),
    (error) => error.status === 401 && error.message === "Sign in again.",
  );
});
test("plain-text gateway or router failures become readable errors", async () => {
  globalThis.fetch = async () =>
    new Response("Backend unavailable", { status: 502 });
  await assert.rejects(
    request("/products/"),
    (error) => error.status === 502 && error.message === "Backend unavailable",
  );
});
test("network failures remain failures", async () => {
  globalThis.fetch = async () => {
    throw new TypeError("Failed to fetch");
  };
  await assert.rejects(request("/auth/me"), /Failed to fetch/);
});
