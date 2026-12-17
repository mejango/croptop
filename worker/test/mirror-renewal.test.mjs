import test from "node:test";
import assert from "node:assert/strict";
import worker, { republish } from "../src/index.js";

test("mirror inventory requires the committed signed head, and includes carried files", async () => {
  const ipns = "key", cid = "bafyrenewal", prior = "bafyold";
  const reads = [], lists = [], head = { cid, sequence: 7 };
  const env = {
    DOMAIN: "crop.test",
    REGISTRY: { get() { throw Error("unexpected KV read"); } },
    SITES: {
      async get(key) {
        reads.push(key);
        if (key === "heads/key") return { json: async () => head };
        if (key === `carry/${cid}.json`) return { json: async () => ({ "post/movie.mp4": prior }) };
        return null;
      },
      async list({ prefix }) {
        lists.push(prefix);
        return { objects: [{ key: prefix + "index.html", size: 2 }] };
      },
    },
  };
  async function check(query) {
    return worker.fetch(new Request(`https://crop.test/v0/host/keys/${ipns}?${query}`), env, {});
  }
  assert.equal((await check("mirror=bafywrong&sequence=7")).status, 409);
  assert.equal((await check(`mirror=${cid}&sequence=6`)).status, 409);
  assert.deepEqual(reads, ["heads/key", "heads/key"]);
  assert.deepEqual(lists, []);
  const response = await check(`mirror=${cid}&sequence=7`);
  assert.equal(response.status, 200);
  assert.equal(response.headers.get("cache-control"), "no-store");
  assert.deepEqual(await response.json(), { ipns, cid, sequence: 7, files: ["index.html", "post/movie.mp4"] });
  head.binding = "newly-claimed";
  assert.equal((await check(`mirror=${cid}&sequence=7`)).status, 409);
  assert.deepEqual(lists, [`sites/${cid}/`]);
});

test("only the scheduled renewal to the replica hints which origin to check", async (t) => {
  const requests = [];
  t.mock.method(globalThis, "fetch", async (url, { headers }) => {
    requests.push([new URL(url).hostname, new Headers(headers).get("X-Croptop-Mirror-Origin")]);
    return new Response(null, { status: 200 });
  });
  const env = {
    NODE: "https://node.test", DOMAIN: "crop.test",
    REGISTRY: {
      list: async () => ({ keys: [{ name: "key:key" }], list_complete: true }),
      get: async () => ({ ipns: "key", record: "YQ==" }),
    },
  };
  await republish(env, "key", "YQ==");
  let completion;
  await worker.scheduled({}, env, { waitUntil: (p) => { completion = p; } });
  await completion;
  assert.deepEqual(requests, [
    ["node.test", null], ["delegated-ipfs.dev", null],
    ["node.test", "crop.test"], ["delegated-ipfs.dev", null],
  ]);
});
