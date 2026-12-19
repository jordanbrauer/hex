"use strict";

const assert = require("node:assert/strict");

const modulePath = process.env.CSRF_MODULE;
assert.ok(modulePath, "CSRF_MODULE env var is required");

let listeners = [];
let metaContent = "tok-123";

global.document = {
    cookie: "__Host-XSRF-TOKEN=cookie-xsrf; theme=dark",
    querySelector(selector) {
        if (selector === 'meta[name="csrf-token"]') {
            return {
                getAttribute(name) {
                    return name === "content" ? metaContent : null;
                },
            };
        }

        return null;
    },
    addEventListener(name, fn) {
        if (name === "htmx:configRequest") {
            listeners.push(fn);
        }
    },
};

global.window = global;

const fetchCalls = [];
global.fetch = (input, init) => {
    fetchCalls.push({ input, init });
    return Promise.resolve({ ok: true });
};

const csrf = require(modulePath);

assert.equal(csrf.csrfToken(), "tok-123");
assert.equal(csrf.xsrfToken(), "cookie-xsrf");
assert.ok(listeners.length >= 1, "csrf.js must install an htmx:configRequest listener");

const postHeaders = csrf.csrfHeaders({}, "POST");
assert.equal(postHeaders["X-CSRF-Token"], "tok-123");

const safeHeaders = csrf.csrfHeaders({}, "GET");
assert.equal(safeHeaders["X-CSRF-Token"], undefined);

const bearerHeaders = csrf.csrfHeaders({ Authorization: "Bearer api-token" }, "POST");
assert.equal(bearerHeaders["X-CSRF-Token"], undefined);

const xsrf = csrf.xsrfHeaders({});
assert.equal(xsrf["X-XSRF-TOKEN"], "cookie-xsrf");

metaContent = "";
const fallbackHeaders = csrf.csrfHeaders({}, "POST");
assert.equal(fallbackHeaders["X-XSRF-TOKEN"], "cookie-xsrf");
metaContent = "tok-123";

const eventDetail = { headers: {}, verb: "POST" };
for (const listener of listeners) {
    listener({ detail: eventDetail });
}
assert.equal(eventDetail.headers["X-CSRF-Token"], "tok-123");

const safeDetail = { headers: {}, verb: "GET" };
for (const listener of listeners) {
    listener({ detail: safeDetail });
}
assert.equal(safeDetail.headers["X-CSRF-Token"], undefined);

Promise.resolve()
    .then(() =>
        csrf.csrfFetch("/api/widgets", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
        }),
    )
    .then(() => {
        const call = fetchCalls[0];
        const headers = new Headers(call.init.headers);
        assert.equal(headers.get("X-CSRF-Token"), "tok-123");
        assert.equal(headers.get("Content-Type"), "application/json");

        return csrf.apiFetch("/api/bearer", {
            method: "POST",
            headers: { Authorization: "Bearer api-token" },
        });
    })
    .then(() => {
        const call = fetchCalls[1];
        const headers = new Headers(call.init.headers);
        assert.equal(headers.get("X-CSRF-Token"), null);
        console.log("csrf helpers ok");
    })
    .catch((err) => {
        console.error(err);
        process.exit(1);
    });
