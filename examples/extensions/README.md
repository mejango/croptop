# Website extensions

In a site’s **Advanced** settings, open **Website extensions** on Mac or **Extensions** in the console. Choose **Add extension** and select [announcement.json](announcement.json). Change the message, save and publish. Try [comments.json](comments.json) on an individual post. Its default thread is a local demo. Closing the post discards replies.

Install only code you trust. Publishing includes the complete package and its settings in the public `planet.json`. Never enter secrets. To update a package, remove it and import the new file before saving. Reenter your settings. Removing and republishing stops inclusion in the current site. Older published copies can remain accessible.

## Share an extension

Choose **Export** beside the extension to save its settings, including unsaved edits. Check the file for private information before attaching it to a post and publishing.

If your site uses template 616 or later, readers can inspect the JSON and download the `.croptop.json` file. Opening the post doesn’t install the extension. To try it on your own site, choose **Add extension** and select the downloaded file.

## Package format

A package is a UTF-8 JSON file with these required properties. Import files up to 128 KiB. A site can have 16 packages totaling 512 KiB after JSON encoding.

| Property | Meaning |
| --- | --- |
| `id` | Unique per site, such as `studio.comments`. Start with a letter, then use ASCII letters, digits, dots, underscores or hyphens. Up to 64 characters. |
| `name`, `version` | Public display strings, up to 128 and 64 bytes respectively. |
| `slot` | One of `site-header`, `above-feed`, `post-header`, `post-footer`, `site-footer`. Packages in each position appear in settings order. |
| `height` | Integer from 32 to 1200 pixels. Width follows the page. Extra content scrolls inside the frame. |
| `html` | A body fragment up to 80 KiB with inline styles and scripts. Bundle images as data URLs. |
| `origins` | Up to eight HTTPS service origins for requests. Use lowercase hostnames without paths, ports or trailing slashes. Use `[]` for offline widgets. |
| `fields` | Up to 16 objects containing a unique `key` following the ID rules, a visible `label` and a public text `value` up to 4096 bytes. Use `[]` for no settings. |

The bundled template mounts site widgets in the page flow below the site masthead and at the end of the page. Above-feed widgets appear before the cards. Post widgets appear below the title or after the post. Opening a post in the feed creates fresh post frames. Closing it destroys those frames. A direct post link uses the same post ID. A custom template needs to implement these locations itself.

The host supplies `window.croptopExtension` before your script runs. It contains `siteId`, `ipns`, `postId` (null for site and feed widgets), `settings` keyed by field key, and `origins`. Render user text with `textContent`. Each package runs in its own sandboxed iframe with scripts enabled, without same-origin access, forms or popups. The host supplies no signing keys. The frame policy limits fetch requests to declared origins. This does not make arbitrary third-party code trustworthy.

## Offer sign-in on one site

Template 619 or later can show a link to a compatible provider. Add an optional `"signInOrigin": "https://identity.example.org"` to your package and include that exact origin in `origins`. Under the site's **Advanced** settings, enable **Allow sign-in** for this extension, save and publish. Each installation starts with sign-in off. Export omits the site's approval. Import rejects packages containing the reserved `signInEnabled` field.

On template 621 or later, add `signInPath` if the provider uses a different route. For example, these package fields send readers to `https://identity.example.org/auth/start`.

```json
{
  "origins": ["https://identity.example.org"],
  "signInOrigin": "https://identity.example.org",
  "signInPath": "/auth/start"
}
```

On template 624 or later, a provider can choose the message types for its dialog. Add both optional fields alongside `signInOrigin` and `signInPath` in the package.

```json
{
  "origins": ["https://identity.example.org"],
  "signInOrigin": "https://identity.example.org",
  "signInPath": "/auth",
  "bridgeReviewType": "hyperpass:review",
  "bridgeResultType": "hyperpass:result"
}
```

Each type must be at most 128 characters and match `^[a-z0-9][a-z0-9._-]*:[a-z0-9][a-z0-9._-]*$`. If either field is missing, Croptop uses both defaults, `croptop:review` and `croptop:result`. Invalid values fail import. With a complete pair, Croptop sends only the declared review type and accepts only the declared result type. The payload and site permissions stay the same.

Omit `signInPath` to use `/croptop/sign-in`. Use a fixed path starting with one slash, up to 256 characters. Each segment can contain ASCII letters, digits, dots, underscores, hyphens and tildes. A trailing slash is allowed. Omit empty interior segments, `.` and `..` segments, URL escapes, query strings and fragments. Review the full address before enabling sign-in. Export preserves the path.

Croptop always adds `request`, `site` and `extension`. If your identity service expects other parameters or an OAuth callback, point `signInPath` to a provider route that translates the request and handles the callback. The widget can only supply the public request ID.

Check for `window.croptopExtension.requestSignIn` before offering sign-in. After a reader asks to connect, obtain a short-lived, single-use public request ID from your provider. Use 16–128 ASCII letters, digits, underscores or hyphens.

```js
window.croptopExtension.requestSignIn?.(requestId)
```

Croptop displays the provider and extension name below the widget. Only a reader clicking the link opens a separate tab. The provider must serve the configured path and accept the query parameters `request`, `site` (IPNS name or site ID) and `extension` (package ID). Treat all three as public, untrusted input. Never put credentials in the link.

The provider must verify the pending request, show the requested actions and handle consent. The new tab has no opener. Check completion through the provider's API using a separate proof held in memory by the requesting widget. A public request ID alone must never grant access. Call `requestSignIn(null)` on the extension object to remove the link when done or on expiry. Disabling sign-in and republishing removes the host feature for new page loads. Revoke existing sessions with the provider.

## Fit the frame to its contents

On template 623 and later, call `window.croptopExtension.autoResize?.()` once from your widget. Croptop follows the body height as content grows or shrinks, between 32 and 1200 pixels. Use normal document flow and body padding. Avoid heights based on the iframe viewport. The package height remains the initial size and the fallback on older templates.

## Keep an account across posts

Template 623 adds an optional provider dialog. In **Advanced**, enable **Allow sign-in** and **Allow the provider dialog for identity and approvals** for this installation. Save and publish. All site permissions start off and stay out of exports. Imported packages must omit `signInEnabled`, `identityEnabled` and `shareIdentity`.

The provider needs to support the dialog protocol below. Use the separate-tab flow above if it cannot run embedded. When the dialog is available, the extension can show a public account identifier across posts in the same page. Reloading, opening a new page or clicking **Disconnect** clears that display state. Each extension has its own account state by default. The provider controls authentication, session expiry and revocation.

```js
const identity = window.croptopExtension.identity
if (identity) {
  const account = await identity.current() // public string or null
}
```

For each reader action, first create a pending request with your provider. Use a fresh public request ID as described above. Call one of these methods from the corresponding UI handler and handle rejected promises.

```js
await identity.connect(connectRequestId) // returns the public account
await identity.approve(requestId) // returns true on approval
await identity.disconnect() // forget the account on this page
```

Your provider defines the actions. The extension passes only a public request ID. Croptop names the provider and extension on a review button. Clicking it opens the provider, where the reader can inspect the exact request and approve or decline it. Navigation, cancellation or a two-minute timeout ends the local request. Check the provider for the final outcome before retrying.

### Share an account between extensions

On template 624 or later, turn on **Share the public account** in Advanced for each extension you want to connect together. Save and publish. For example, a profile in the site header and a booking widget below a post can show the same account. Both must use the same HTTPS provider origin, path and effective review and result message types. Turning off the provider dialog clears the sharing permission.

Before connecting, readers see which extensions will receive the public account label. Each approval still names the requesting extension and requires its own provider review. Disconnecting clears the label for the whole group and cancels its pending review. Storage stays separate. The provider manages the authenticated session.

For widgets that stay mounted, refresh the display when the host signals a change. Read the initial value on mount too.

```js
async function refreshAccount() {
  const label = await identity.current()
  document.querySelector("#account").textContent = label || "Signed out"
}
if (identity) {
  window.addEventListener("croptop:identity-changed", refreshAccount)
  refreshAccount()
}
```

### Provider protocol

The examples below use the default message types. Substitute the declared pair when configured.

Serve the configured HTTPS path with `?bridge=1` on a separate origin. Permit framing only by trusted sites. The dialog allows scripts, forms and the provider's own origin. Some browsers restrict embedded cookies or passkeys. Test your actual authentication flow.

1. Listen for a message from `window.parent` on an exact, approved site origin. Croptop sends `{type:"croptop:review", nonce, action, request, site, extension, postId, account}` after the frame loads. The `action` field identifies the bridge operation, either `connect` or `approve`. For `approve`, look up the pending action on your service using `request`. Site widgets have a null post ID. Treat all fields as untrusted. Multiple sites can share a gateway origin.
2. Verify the authenticated reader and bind the single-use request to the intended site, extension, action, post and exact content. Show the full details and require explicit consent on the provider. Keep all keys and signing operations there. Reject expired, mismatched and used requests.
3. Reply to the validated parent origin with `{type:"croptop:result", nonce, approved:true, account}`. Echo the nonce. Use a stable public account string of 1–128 characters, identical on connection and subsequent approvals. Return `approved:false` to decline. Send no credentials or signatures.
4. Verify completion on your service. The account label and browser result are display hints. Neither authorizes a write.

## Remember a preference

Storage API v1 requires template 617. Install [Text size](preferences.json), publish a test site, open a post and choose **Larger text**. Close and reopen it, then reload its direct link. The sample text stays large. **Reset** removes the preference.

Add one optional top-level property to the package. The publisher sees the request in Advanced settings before saving.

- `"storage": "memory"` keeps state while the page stays open, including when readers switch posts. Reloading or opening a direct link in a new page starts fresh.
- `"storage": "local"` keeps state across visits in the same browser on the same origin. Readers can clear it with their browser’s site data.
- Omit `storage` for no access. Older templates also leave the API undefined.

```js
async function tryStorage() {
  const prefs = window.croptopExtension.storage
  if (!prefs) return
  try {
    await prefs.set("size", "large")
    const size = await prefs.get("size")
    await prefs.delete("size")
  } catch {
    // Keep the widget usable without storage.
  }
}
```

The API exposes `mode`, `get`, `set` and `delete`. Keys are nonempty strings up to 128 UTF-16 code units. Values are strings. Missing keys return `null`. Invalid requests, blocked storage and writes exceeding 64 KiB of UTF-8 JSON per extension reject the promise. Await writes before closing the post.

The template groups data by site IPNS name (or site ID) and extension ID. Include the post ID in your key for per-post data. An update or reinstall with the same ID can read earlier preferences. Changing gateway origins starts a separate store.

**Use only for non-sensitive preferences.** Scripts on the same origin can read or change persistent data, even across different site paths. Never store signing keys, login tokens or private drafts. Ask readers before remembering their preferences. Storage cannot prove identity or enforce one vote per person.

## Follow post navigation from custom site code

Template scripts and custom header or footer code can listen on the page window. This hook shipped in Croptop 0.13.32. Packaged extensions already receive `window.croptopExtension.postId` in a fresh frame on each post.

```js
let pending
window.addEventListener("croptop:navigate", ({ detail }) => {
  pending?.abort()
  const { postId, container } = detail
  if (!postId) return
  pending = new AbortController()
  mountComments(container, postId, pending.signal)
})
```

Provide your own `mountComments` function. Register the listener before the first post opens, including on direct links. Croptop clears the container between posts and sends null for both fields on close. Cancel pending requests and unsubscribe from updates when navigating away.

## Connect comments

To use a service you operate, change the comments package’s `origins` to a single entry such as `["https://comments.example.org"]` before importing. The example calls `/comments?site=<ipns>&post=<postId>`, falling back to the site ID if IPNS is absent. Keep that pair stable across gateway names and edits.

- GET returns a JSON array such as `[{"text":"Hello"}]`.
- POST accepts `{"text":"Hello"}`. A successful response means the service accepted the reply.
- Requests omit credentials. A public service must support CORS from an opaque origin and OPTIONS for JSON POST. Never treat the browser origin as proof of identity.

Croptop distributes the widget. The service stores the conversation separately. This example has no login or moderation. Before opening public writes, provide server-side validation, abuse controls and any required identity checks. A provider with its own API can replace the request logic and keep the same placement and thread identifiers.
