import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readFileSync, mkdtempSync, writeFileSync, rmSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { installer } from "../src/installer.js";
import fixture from "./testdata/installer.json" with { type: "json" };

const manifest = JSON.parse(fixture.body);
const release = { draft: false, prerelease: false, tag_name: manifest.tag, target_commitish: manifest.commit };

function mock(t, values = {}) {
  return t.mock.method(globalThis, "fetch", url => {
    if (url.endsWith("/latest")) return Response.json({ ...release, ...values.release });
    if (url.endsWith(".sig")) return new Response(values.proof ?? fixture.proof);
    if (url.startsWith("https://release-assets.githubusercontent.com/")) return new Response(values.body ?? fixture.body);
    return Response.redirect(values.redirect ?? "https://release-assets.githubusercontent.com/test");
  });
}

test("Go signatures bind all platform hashes before serving installers", async t => {
  mock(t);
  for (const path of ["/install.sh", "/install.ps1"]) {
    const result = await installer(path, fixture.keys);
    assert.equal(result.status, 200);
    const script = await result.text();
    assert.ok(script.includes(manifest.tag));
    assert.doesNotMatch(script, /@\w+@|checksums.txt|releases\/latest/);
    for (const [file, digest] of Object.entries(manifest.sha256)) {
      assert.equal(script.includes(digest), file.includes("windows") === path.endsWith(".ps1"));
    }
    if (path.endsWith(".sh")) assert.equal(spawnSync("/bin/sh", ["-n"], { input: script }).status, 0);
  }
  // The real Worker must reject the disposable test signer.
  assert.equal((await installer("/install.sh")).status, 503);
});

test("unrendered script templates refuse to install", () => {
  const sh = new URL("../../scripts/install.sh", import.meta.url);
  const result = spawnSync("/bin/sh", [sh.pathname], { encoding: "utf8" });
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /verified installer/);
  const ps = readFileSync(new URL("../../scripts/install.ps1", import.meta.url), "utf8");
  assert.ok(ps.indexOf("throw") < ps.indexOf("Invoke-WebRequest"));
  assert.ok(ps.indexOf("-cne $expected") < ps.indexOf("Expand-Archive"));
});

for (const field of ["ml-dsa-65", "ed25519"]) {
  const changed = JSON.parse(fixture.proof);
  const raw = Buffer.from(changed[field], "base64");
  raw[0] ^= 1;
  changed[field] = raw.toString("base64");
  test("reject changed " + field + " signature", async t => {
    mock(t, { proof: JSON.stringify(changed) });
    assert.equal((await installer("/install.sh", fixture.keys)).status, 503);
  });
}

for (const [label, values] of Object.entries({
  older: { release: { tag_name: "v0.13.37" } },
  draft: { release: { draft: true } },
  prerelease: { release: { prerelease: true } },
  commit: { release: { target_commitish: "b".repeat(40) } },
  mismatch: { release: { tag_name: "v0.13.39" } },
  redirect: { redirect: "https://example.org/manifest.json" },
  oversized: { body: " ".repeat(65537) },
  tampered: { body: fixture.body + " " },
  missing: { proof: "{}" },
})) {
  test("fail closed for " + label, async t => {
    const calls = mock(t, values);
    const response = await installer("/install.ps1", fixture.keys);
    assert.equal(response.status, 503);
    assert.equal(response.headers.get("cache-control"), "no-store");
    if (["older", "draft", "prerelease"].includes(label)) assert.equal(calls.mock.calls.length, 1);
  });
}

test("a changed shell archive is rejected before extraction", async t => {
  mock(t);
  const script = await (await installer("/install.sh", fixture.keys)).text();
  const dir = mkdtempSync(tmpdir() + "/installer-");
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  writeFileSync(dir + "/curl", '#!/bin/sh\nfor last do :; done\nprintf changed > "$last"\n', { mode: 0o700 });
  writeFileSync(dir + "/tar", '#!/bin/sh\ntouch "$CROPTOP_INSTALL_DIR/extracted"\n', { mode: 0o700 });
  const result = spawnSync("/bin/sh", [], {
    input: script, encoding: "utf8", env: { ...process.env, PATH: dir + ":" + process.env.PATH, CROPTOP_INSTALL_DIR: dir },
  });
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /checksum mismatch/);
  assert.equal(existsSync(dir + "/extracted"), false);
});
