<style>.ct-download{color:inherit;font-family:var(--font-family,system-ui);margin:24px 0 48px}.ct-download *{box-sizing:border-box}.ct-download-grid{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:16px}.ct-download-card{color:#0a0a0a;background:#ffffff;border:0;border-radius:4px;padding:24px;display:flex;flex-direction:column;align-items:flex-start;min-width:0}.ct-download-card h2{font:800 clamp(22px,3.2vw,28px)/1.1 var(--font-family,system-ui)!important;margin:0 0 18px!important;white-space:nowrap;padding-right:.15em}.ct-download-photo{align-self:stretch;aspect-ratio:1.45;margin:-24px -24px 20px;overflow:hidden;border-radius:4px 4px 0 0}.ct-download-photo img{display:block;width:100%!important;max-width:none!important;height:100%!important;object-fit:cover;margin:0!important;border:0!important;border-radius:0!important;box-shadow:none!important}.ct-download-card[data-os=windows] img{object-position:center top!important}.ct-download .ct-download-note{font-size:12px!important;line-height:1.4!important;margin:6px 0 0!important;color:inherit!important;opacity:.75}.ct-download-options{margin-top:auto;min-height:90px;display:flex;flex-direction:column;justify-content:flex-end;gap:7px;width:100%}.ct-download-group{display:flex;gap:4px;flex-wrap:wrap}.ct-download button{font:500 12px/1.2 var(--font-family,system-ui)!important;color:#0a0a0a!important;background:transparent!important;border:1px solid #0a0a0a88!important;border-radius:2px!important;padding:7px 9px!important;min-height:30px;cursor:pointer}.ct-download button[aria-pressed=true]{background:#0a0a0a!important;color:#ffffff!important;border-color:#0a0a0a!important}.ct-download .ct-download-link{display:block;width:100%;text-align:center;margin-top:18px;background:#0a0a0a!important;color:#ffffff!important;text-decoration:none!important;font-size:14px!important;line-height:1.4!important;font-weight:500;padding:13px 10px;border-radius:2px}.ct-download .ct-download-link:hover{background:#3a3a38!important}.ct-download :focus-visible{outline:2px solid #3a3a38;outline-offset:3px}.ct-download-source{font:12px var(--font-family,system-ui);opacity:.55;margin-top:36px}.ct-download-source a{color:inherit!important;text-decoration:none!important;display:inline-block;padding:8px 0}@media(max-width:650px){.ct-download-grid{grid-template-columns:1fr}.ct-download-card{display:grid;grid-template-columns:1fr 110px;gap:0 12px;padding:24px}.ct-download-photo{grid-column:2;grid-row:1/3;margin:0;align-self:start;aspect-ratio:1;border-radius:2px}.ct-download-card h2{grid-column:1;margin-bottom:0!important}.ct-download-options{grid-column:1;min-height:0;margin-top:16px}.ct-download .ct-download-link{grid-column:1/-1}.ct-download-card .ct-download-note{grid-column:1}}
</style>

<section class="ct-download" aria-label="Download Croptop"><div class="ct-download-grid"><div class="ct-download-card" data-os="mac"><div class="ct-download-photo"><img src="audio.jpg" alt=""></div><h2>Mac</h2><div class="ct-download-options"><p class="ct-download-note">Apple Silicon + Intel</p></div><a class="ct-download-link" href="https://github.com/mejango/croptop/releases/latest/download/Croptop.dmg">Download</a></div><div class="ct-download-card" data-os="linux"><div class="ct-download-photo"><img src="film.jpg" alt=""></div><h2>Linux</h2><div class="ct-download-options"><div class="ct-download-group" role="group" aria-label="Linux package"><button type="button" data-format="deb" aria-pressed="true">DEB</button><button type="button" data-format="rpm" aria-pressed="false">RPM</button></div><div class="ct-download-group" role="group" aria-label="Linux processor"><button type="button" data-arch="amd64" aria-pressed="true">Intel / AMD</button><button type="button" data-arch="arm64" aria-pressed="false">ARM</button></div><p class="ct-download-note">Ubuntu / Debian</p></div><a class="ct-download-link" href="https://github.com/mejango/croptop/releases/download/v0.13.56/croptop_0.13.56_linux_amd64.deb">Download</a></div><div class="ct-download-card" data-os="windows"><div class="ct-download-photo"><img src="art.jpg" alt=""></div><h2>Windows</h2><div class="ct-download-options"><div class="ct-download-group" role="group" aria-label="Windows processor"><button type="button" data-arch="amd64" aria-pressed="true">Intel / AMD</button><button type="button" data-arch="arm64" aria-pressed="false">ARM</button></div><p class="ct-download-note"></p></div><a class="ct-download-link" href="https://github.com/mejango/croptop/releases/latest/download/croptop-setup-amd64.exe">Download</a></div></div></section>

<script src="download.js?v=26d229be19ce"></script>

Croptop runs on your own computer and publishes peer to peer. One download, no account, no server.

**macOS**: [Croptop.dmg](https://github.com/mejango/croptop/releases/latest/download/Croptop.dmg), drag it to Applications. It works on Apple Silicon and Intel. The macOS app is Developer ID signed and notarized by Apple. Open Croptop from Applications to use the native Mac app. For the command-line version and browser console, Homebrew users can `brew install mejango/tap/croptop`.

**Windows**: [croptop-setup-amd64.exe](https://github.com/mejango/croptop/releases/latest/download/croptop-setup-amd64.exe) for Intel and AMD, or [croptop-setup-arm64.exe](https://github.com/mejango/croptop/releases/latest/download/croptop-setup-arm64.exe) for ARM. Windows shows a SmartScreen notice because the installer is unsigned; choose More info, then Run anyway.

**Linux**: `.deb` and `.rpm` packages for amd64 and arm64 are on the [latest release](https://github.com/mejango/croptop/releases/latest), or use the one-liner below.

**Command-line install, macOS or Linux**:

```
curl -fsSL https://crop.top/install.sh | sh
```

**Command-line install, Windows PowerShell**:

```
irm https://crop.top/install.ps1 | iex
```

On macOS, open Croptop from Applications. The native app brings your feed, sites, and post editor into one window. On Windows, open the Croptop shortcut to start the browser console. If you installed the command-line version, run `croptop` to open the browser console.

Make a site, write a post, and press Publish. Claim a free name and your site is at crop.top/yourname; an ENS name works at yourname.crop.top.

When a Mac app update is available, choose Get the update to download the new version. Command-line installations can update with `croptop update`. If you installed through a package manager, use that package manager to update.

Source and every release: [github.com/mejango/croptop](https://github.com/mejango/croptop).


<div class="ct-download-source"><a href="source.html" download>Source</a></div>