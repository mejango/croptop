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

## Connect comments

To use a service you operate, change the comments package’s `origins` to a single entry such as `["https://comments.example.org"]` before importing. The example calls `/comments?site=<ipns>&post=<postId>`, falling back to the site ID if IPNS is absent. Keep that pair stable across gateway names and edits.

- GET returns a JSON array such as `[{"text":"Hello"}]`.
- POST accepts `{"text":"Hello"}`. A successful response means the service accepted the reply.
- Requests omit credentials. A public service must support CORS from an opaque origin and OPTIONS for JSON POST. Never treat the browser origin as proof of identity.

Croptop distributes the widget. The service stores the conversation separately. This example has no login or moderation. Before opening public writes, provide server-side validation, abuse controls and any required identity checks. A provider with its own API can replace the request logic and keep the same placement and thread identifiers.
