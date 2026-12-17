// First install trusts the script served by crop.top. Pin the exact archive
// hashes here so no downloaded executable has to authenticate itself.
import keys from "../../internal/releasemanifest/public.json" with { type: "json" };
import sh from "../../scripts/install.sh";
import ps1 from "../../scripts/install.ps1";
import { checkPQ, prefixed, unpack } from "./site-identity.js";

const repo = "mejango/croptop";
const domain = "croptop-release-manifest-v1";
const floor = [0, 13, 38];

function check(ok) {
  if (!ok) throw new Error("Invalid release");
}

async function read(url, limit, signal, redirect = false) {
  const response = await fetch(url, { headers: { "User-Agent": "croptop-host" }, signal, redirect: "manual" });
  if (redirect && response.status === 302) {
    const target = new URL(response.headers.get("location"));
    check(target.origin === "https://release-assets.githubusercontent.com");
    return read(target.href, limit, signal);
  }
  check(response.status === 200 && Number(response.headers.get("content-length")) <= limit);
  const bytes = new Uint8Array(limit);
  let used = 0;
  for await (const chunk of response.body) {
    bytes.set(chunk, used);
    used += chunk.length;
  }
  return bytes.subarray(0, used);
}

const decode = raw => new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(raw);

async function pins(publicKeys) {
  const signal = AbortSignal.timeout(12000);
  const release = JSON.parse(decode(await read("https://api.github.com/repos/" + repo + "/releases/latest", 256 << 10, signal)));
  const tag = release.tag_name;
  check(release.prerelease === false && release.draft === false && typeof tag === "string" &&
    /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/.test(tag));
  const version = tag.slice(1);
  const parts = version.split(".").map(Number);
  check(parts.every(Number.isSafeInteger) && (parts.map((n, i) => n - floor[i]).find(Boolean) ?? 0) >= 0);
  const url = "https://github.com/" + repo + "/releases/download/" + tag + "/manifest.json";
  const [raw, proof] = await Promise.all([read(url, 64 << 10, signal, true), read(url + ".sig", 8 << 10, signal, true)]);
  const sig = JSON.parse(decode(proof));
  const pq = "ml-dsa-65";
  check(JSON.stringify({ ed25519: sig.ed25519, [pq]: sig[pq] }) === decode(proof));
  const key = await crypto.subtle.importKey("raw", unpack(publicKeys.ed25519), "Ed25519", false, ["verify"]);
  check(await crypto.subtle.verify("Ed25519", key, unpack(sig.ed25519), prefixed(domain, raw)));
  checkPQ(domain, raw, unpack(sig[pq]), unpack(publicKeys[pq]));

  // Match Go's sorted map encoding, including numeric filenames.
  const { commit, sha256 } = JSON.parse(decode(raw));
  check(typeof commit === "string" && /^[a-f0-9]{40}$/.test(commit) && commit === release.target_commitish);
  const hashes = Object.keys(sha256).sort().map(name => {
    check(/^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$/.test(name) && !["manifest.json", "manifest.json.sig"].includes(name));
    check(typeof sha256[name] === "string" && /^[a-f0-9]{64}$/.test(sha256[name]));
    return JSON.stringify(name) + ":" + JSON.stringify(sha256[name]);
  });
  const prefix = JSON.stringify({ repository: repo, tag, commit }).slice(0, -1);
  check(decode(raw) === prefix + ',"sha256":{' + hashes.join(",") + "}}");
  const result = { TAG: tag };
  for (const os of ["darwin", "linux", "windows"]) {
    for (const arch of ["amd64", "arm64"]) {
      const platform = os + "_" + arch;
      const file = "croptop_" + version + "_" + platform + (os === "windows" ? ".zip" : ".tar.gz");
      check(Object.hasOwn(sha256, file));
      result[platform] = sha256[file];
    }
  }
  return result;
}

// Cache only successfully authenticated production pins. Never cache a failed
// lookup or extend the lifetime when a second platform requests the script.
let cached;
export async function installer(path, publicKeys = keys) {
  try {
    const production = publicKeys === keys;
    let current = production && cached;
    if (!current || Date.now() >= current.expires) {
      current = { values: await pins(publicKeys), expires: Date.now() + 300000 };
      if (production) cached = current;
    }
    const { values, expires } = current;
    const shell = path === "/install.sh";
    const script = (shell ? sh : ps1).replace(/@(\w+)@/g, (_, name) => {
      check(Object.hasOwn(values, name));
      return values[name];
    });
    return new Response(script, { headers: {
      "content-type": (shell ? "text/x-shellscript" : "text/plain") + "; charset=utf-8",
      "cache-control": "public, max-age=" + Math.max(0, Math.floor((expires - Date.now()) / 1000)),
    } });
  } catch {
    return new Response("Release verification failed", { status: 503, headers: { "cache-control": "no-store" } });
  }
}
