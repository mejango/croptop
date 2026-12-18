# Croptop embeds (experimental, version 1)

A site can opt in through its public `/manifest.json`. This follows Safe's manifest discovery pattern and can coexist with the existing Safe fields:

```json
{
  "name": "Example site",
  "croptop": {
    "version": 1,
    "embed": "/",
    "origins": ["https://crop.top", "https://croptop.eth.sucks"]
  }
}
```

Serve the manifest with `Access-Control-Allow-Origin: *`. Croptop fetches it without credentials. The `embed` URL must use HTTPS and resolve to the manifest site's origin. `origins` contains exact parent origins; version 1 does not interpret wildcards. A missing or unsupported entry leaves a link preview. This is a proposed Croptop convention, not an existing web or Safe standard.

The manifest describes consent; the browser enforces it through the embedded page's HTTP response headers. Add the same parent origins to its `Content-Security-Policy: frame-ancestors` directive, preserving existing entries. For example, a site could send this directive.

```
frame-ancestors https://crop.top https://croptop.eth.sucks
```

A conflicting `X-Frame-Options` header must not be sent. A meta tag or CORS header cannot override framing restrictions. Check reverse-proxy/CDN headers as well as app configuration.

Croptop sites can have arbitrary domains. A browser cannot recognize the software behind a domain, so approving these two sites does not approve every Croptop site. Add another origin deliberately to both the manifest and the header. IPFS gateway and CID subdomains are distinct origins. The local Croptop app deliberately sandboxes post content with an opaque origin; it keeps the link fallback rather than weakening that isolation.

The example post reads the manifest on opening, with an eight-second timeout, and inserts a cross-origin sandboxed iframe only for an approved origin. An “Open site” link remains available. A manifest is not proof that the final framing headers permit the page: deployment settings or redirects can still block it. Cross-origin iframe load events cannot reliably distinguish that failure. Keep the manifest and HTTP policy together and test in a browser.

Scripts, forms, downloads and user-opened tabs are allowed; top-level navigation and access to the parent document are not.

## Validation

- Croptop example: `node --test test/embeds.test.mjs` checks version handling, exact origins, opaque origins, invalid URLs and same-origin restrictions.
- Check the fallback link in a browser with a missing or unapproved manifest. Use a site that explicitly allows framing to test the iframe.
