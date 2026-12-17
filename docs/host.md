# Running a host

A host is a gateway, a pin store, and a name registry for one domain. Two
implementations speak the same protocol:

- `croptop host`, a Go process with the embedded IPFS engine, for anyone with a
  server. It also serves blocks to the IPFS network.
- `worker/`, a Cloudflare Worker with R2 and KV, which is what crop.top runs.
  No server at all; pushed sites live in R2 and anything else is fetched from a
  public gateway.

## Cloudflare (what crop.top uses)

```sh
cd worker
export CLOUDFLARE_API_TOKEN=... CLOUDFLARE_ACCOUNT_ID=...
npx -p node@22 -p wrangler wrangler kv namespace create croptop-registry   # put the id in wrangler.toml
npx -p node@22 -p wrangler wrangler r2 bucket create croptop-sites
npx -p node@22 -p wrangler wrangler deploy -c wrangler.toml
```

Always name the config with `-c`. Without it wrangler can fall back to a
no-op worker named after the directory and upload that instead, silently.

The token needs Workers Scripts, Workers Routes, KV and R2 edit on the account
and the zone. `wrangler.toml` attaches the routes `crop.top/*` and
`*.crop.top/*`, so the zone's DNS only needs proxied records for `crop.top` and
`*.crop.top` pointing anywhere. A cron trigger re-publishes every pushed IPNS
record every half hour, to crop.top's node and to delegated-ipfs.dev while it
lasts.

Local development: `wrangler dev --local` rewrites every request's host to the
zone name, so `.dev.vars` sets `SIGNING_HOST=localhost` to make signatures from
a local console verify. Never set that in production.

## Railway (or any container host)

The repo has a `Dockerfile` and `railway.toml`. On Railway:

1. New project from the GitHub repo. Add a volume mounted at `/data`.
2. Variables: `CROPTOP_DOMAIN` (e.g. `node.crop.top`), `CROPTOP_ROOT` if the
   bare domain should show a site, and `CROPTOP_ANNOUNCE` once you know the
   TCP proxy address (next step).
3. Networking: add a public HTTPS domain for port 8090 (a custom domain such
   as `node.crop.top` is one CNAME in Cloudflare), and enable a TCP proxy for
   port 4001. Railway gives it an address like `host.proxy.rlwy.net:12345`;
   set `CROPTOP_ANNOUNCE=/dns4/host.proxy.rlwy.net/tcp/12345` and redeploy.
   With an announced address the node runs as a DHT server, so other nodes
   and gateways fetch straight from it.

crop.top's Worker replicates every push to its node (`NODE` in `wrangler.toml`)
with `X-Croptop-Signed-Host` naming the domain the site signed for; the node
accepts that only for domains in `CROPTOP_TRUST`. The files travel base64-encoded
(`X-Croptop-Encoding: base64`) because the firewall in front of Railway rejects
minified JavaScript in request bodies as an attack.

The container answers `/v0/host/health`, the push and name API, the classic
`/ipfs/<cid>/...` and `/ipns/<name>/...` paths, and `<label>.<domain>` if you
give it a wildcard. The Worker can use it as an upstream in path form:
`UPSTREAMS = "https://node.crop.top,eth.sucks,eth.shop"`.

## Go (your own server)

`croptop host` turns a server into a gateway, a pin host, and a name registry
for one domain.

## What it serves

| address | what |
|---|---|
| `yoursite.crop.top` | the ENS site `yoursite.eth`, resolved through DNSLink and IPNS |
| `crop.top/yoursite/` | a free name claimed from the console |
| `k51….crop.top`, `bafy….crop.top` | any IPNS name or CID |
| `crop.top/` | the `--root` site (croptop.eth), or the directory of claimed names |
| `crop.top/directory` | the directory when a root site is set |

Sites that push to the host are served from the host's own blocks the moment a
publish finishes; everything else is fetched from the network on first request.
The host also re-announces every pushed IPNS record and root every half hour,
so a site stays fresh and reachable while its owner's computer is closed.

## Server

```sh
croptop host --domain crop.top --listen 127.0.0.1:8090 --data /var/lib/croptop --root croptop.eth
```

`--root` names the site the bare domain shows: crop.top itself is the ENS site
`croptop.eth`, and claimed names sit beside it at `crop.top/<name>/`. Without
`--root`, the bare domain shows the directory of claimed names; with it, the
directory is at `/directory`.

Run it under systemd or any supervisor. It uses the embedded engine, so no kubo
is needed. It needs an open swarm port (4001 to 4009, whichever is free, TCP and
UDP) to be a good peer; the HTTP side stays local behind your proxy.

An open TCP port reaches your kernel directly, so update Linux and reboot before
opening it. [CVE-2026-98432](https://www.cve.org/CVERecord?id=CVE-2026-98432)
affects kernels back to 4.4. Croptop turns off MPTCP, the path where remote root
was demonstrated, but plain TCP can still trigger the bug, and only a patched
kernel fixes it.

`CROPTOP_DEBUG=1` prints the engine's log lines.

## DNS

Two proxied records in Cloudflare, both pointing at the server:

- `A crop.top`
- `A *.crop.top`

Cloudflare's universal certificate covers one level of subdomain, which is all
the host uses. No API token is required.

## nginx

```nginx
server {
    listen 443 ssl;
    server_name crop.top *.crop.top;
    # your existing ssl_certificate lines (a Cloudflare origin certificate works)

    client_max_body_size 600m;   # site pushes
    proxy_read_timeout 600s;

    location / {
        proxy_pass http://127.0.0.1:8090;
        proxy_set_header Host $host;        # the host routes on this
        proxy_set_header X-Forwarded-Proto https;
        proxy_request_buffering off;
    }
}
```

Do not cache `/v0/host/` and keep any cache for the rest short: the host already
answers from local blocks.

## The app side

All sites use peer-to-peer (P2P) storage by default, including existing and
imported sites. In **Site settings → Storage**, explicitly enable **Use
crop.top** to send published content to crop.top as a reliable, fast peer
that can keep the site online while your computer is off. With hosting
enabled, each publish pushes the site in the background, signed with the
site's IPNS key. A custom Host URL sends the push there instead; an empty
Host uses crop.top. Turning hosting off stops these pushes and keeps your
saved host and gateway preferences for later. Previously uploaded copies
can remain on peers; disabling hosting does not unpublish content from IPFS.
Published content remains available for any IPFS peer to fetch.
The log line `pushed <site> to <host>` confirms the host received the version.
After enabling and saving hosting, you can optionally claim a free name.
Choosing crop.top as the site's gateway while hosting is enabled
makes `yoursite.crop.top` or
`crop.top/yoursite/` the address written into the site's absolute links.
P2P sites use a public IPFS gateway when their saved preference is crop.top.
Billing for crop.top hosting will follow separately; no payment is required
by this storage setting.

## API

The messages below are the original payloads. For bound sites apply the
[site authorization rules](design/site-identity.md#protocol-v1) before signing.
Include both signatures and the binding on every claim and push. Only unbound
sites can still use the original Ed25519 signature alone.

- `POST /v0/host/names` `{name, ipns, time, sig}`: claim a free name. `sig` is
  the site key's ed25519 signature over `croptop-name\n<domain>\n<name>\n<ipns>\n<time>`.
  First come, one name per key; claiming again with a new name releases the old.
- `POST /v0/host/push`: headers `X-Croptop-Ipns`, `X-Croptop-Cid`, `X-Croptop-Seq`,
  `X-Croptop-Time`, `X-Croptop-Sig` (over `croptop-push\n<domain>\n<ipns>\n<cid>\n<seq>\n<time>`),
  optional `X-Croptop-Record` (the signed IPNS record, base64); body is the block
  stream `croptop` produces. Refused (409) when the host already has a newer
  sequence, or, for a push without a parent, another version at the same
  sequence: two machines chose the same next one, and the later would replace
  the earlier unseen.
  Every request carries its own `X-Croptop-Time` and signature, and a host
  refuses one over 10 minutes old, so a long push signs each part as it goes.
  A `block:<cid>` part carries the new root block, which the host keeps.
  With `X-Croptop-Parent: <cid>` the push holds only what changed since that
  version (`croptop post --key`): the host adds the files on top of it, and
  refuses the push (409) unless that version is still the one it holds, so
  two posts never drop each other.
- For unchanged content, send an empty `POST /v0/host/push` with
  `X-Croptop-Record-Only: 1`. Set both the parent and CID to the current
  root. Include both push signatures, the existing binding and a co-signed
  IPNS record at a higher sequence. The host keeps the files and manifest.
  This request cannot move a site, change the root or replace either key.
  The desktop app retries missed updates on its periodic check for hosted
  sites. Deploy the host and gateway before upgrading publishers.
- `GET /v0/host/names/<name>`, `GET /v0/host/keys/<ipns>`: what the host knows;
  for a key, the version it holds (`cid`, `sequence`), `acceptsParent`
  from hosts that understand `X-Croptop-Parent`, and `acceptsManifest` from
  hosts that take manifest pushes. `croptop post --key` refuses a host without
  `acceptsParent`, which would take the post for the whole site.
- `POST /v0/host/push` with a `manifest` form field in the final part:
  `{"carry": [paths]}`, files or whole folders of `X-Croptop-Parent` to keep.
  The version is exactly the uploaded files plus the carried paths, so a
  publish can delete. A carried path the parent lacks, overlapping paths, or
  a manifest without a parent is `400`. The Go host rebuilds the version and
  checks it hashes to `X-Croptop-Cid`.
- `GET /v0/host/versions/<cid>/files`: `[{"path", "size"}]`, the files of
  `<cid>` this host already has, so a retry of a push cut short sends only the
  rest. The Go host lists what an unfinished push staged; crop.top lists every
  file it stores under the version, finished versions included.
- `GET /agents.md` (crop.top): the instructions to hand a bot (docs/agents.md).
- `GET /v0/host/blocks/<cid>`: one raw block, such as a pushed version's root.
  Clients check it against the CID.
- `GET|PUT /routing/v1/ipns/<name>`: the IPNS part of the Delegated Routing V1
  HTTP API, which delegated-ipfs.dev served until 2026-09-30. GET answers pushed
  sites from the registry and others from the node's DHT; PUT takes a signed
  record of up to 10 KiB (checked against the name) and puts it in the DHT. The
  node runs up to 32 PUTs and 32 lookups at a time and answers `429` with
  `Retry-After` beyond that; a lookup gives up after 10 s, and names over 128
  characters are refused.
- `GET /v0/host/peers`: `{"id", "addrs"}`, the node's peer ID and announced
  addresses. croptop dials them at start to join the network.
- `GET /ipfs/<cid>/<path>` on the bare domain: a file of a version the host
  holds. The Worker answers only for pushed versions.

Only the key that first pushed a version may write its files again
(`owners/<cid>` in R2): a signature proves who holds a key, not that the
files hash to the CID, which the Worker cannot check.

The Worker keeps what a push on a parent did not carry in `carry/<cid>.json`
in R2: each file's path mapped to the earlier version whose files hold it,
so it serves and mirrors the whole version. The version a key's pushes
build on is `heads/<ipns>` in R2 rather than KV, whose reads can lag across
locations; a conditional put on it makes the parent check a compare-and-swap.

Everything is signed by the site's own key, so there are no accounts.
