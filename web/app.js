/* Croptop console. Hash-routed, no build step. Talks to /v0. */
(() => {
  const $ = (sel, el = document) => el.querySelector(sel);
  const h = (tag, attrs = {}, ...kids) => {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (k === "class") el.className = v;
      else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
      else if (v !== null && v !== undefined) el.setAttribute(k, v);
    }
    for (const kid of kids.flat()) if (kid !== null && kid !== undefined) el.append(kid.nodeType ? kid : document.createTextNode(kid));
    return el;
  };
  function downloadBlob(blob, download) {
    const href = URL.createObjectURL(blob);
    h("a", { href, download }).click();
    setTimeout(() => URL.revokeObjectURL(href), 1000);
  }
  const APPLE = 978307200;
  const when = (apple) => apple ? new Date((apple + APPLE) * 1000) : null;
  const ago = (d) => {
    if (!d) return "never";
    const s = (Date.now() - d.getTime()) / 1000;
    if (s < 60) return "just now";
    if (s < 3600) return Math.floor(s / 60) + " min ago";
    if (s < 86400) return Math.floor(s / 3600) + " h ago";
    return d.toLocaleDateString();
  };

  let toastTimer;
  const toast = (msg, err) => {
    const t = $("#toast");
    t.textContent = msg; t.hidden = false; t.className = err ? "err" : "";
    clearTimeout(toastTimer); toastTimer = setTimeout(() => (t.hidden = true), err ? 8000 : 3000);
  };

  const consoleHeaders = { "X-Croptop-Console": "1" };
  const api = async (method, url, body, isForm, signal) => {
    const opts = { method, signal, headers: { ...consoleHeaders } };
    if (body !== undefined) {
      if (isForm) opts.body = body;
      else { opts.body = JSON.stringify(body); opts.headers["Content-Type"] = "application/json"; }
    }
    const r = await fetch(url, opts);
    const text = await r.text();
    let data; try { data = JSON.parse(text); } catch { data = { _raw: text }; }
    if (!r.ok) {
      const error = new Error(data.error || text || r.statusText);
      if (r.status === 409) error.templateChangeCID = data.templateChangeCID;
      throw error;
    }
    return data;
  };

  const state = { sites: [], following: [], status: null, template: null };

  const loadSites = async () => {
    [state.sites, state.following] = await Promise.all([api("GET", "/v0/planets/my?all=true"), api("GET", "/v0/croptop/following").catch(() => [])]);
    renderRail();
  };
  const loadStatus = async () => {
    try { state.status = await api("GET", "/v0/croptop/status"); } catch (e) { state.status = null; }
    const n = $("#node");
    n.replaceChildren();
    if (!state.status) { n.append("Console offline"); return; }
    const ipfs = state.status.ipfs;
    n.append(h("span", { class: ipfs.running ? "online" : "offline", title: ipfs.running ? "IPFS on" : "IPFS off" },
      ipfs.running ? `${ipfs.peers} peers` : "IPFS off"), h("small", {}, `Version ${state.status.version}`));
    if (state.status.imageSearch) n.append(state.status.imageSearch);
    if (state.status.update) {
      // Inside the signed Mac app, the node cannot replace itself; send people to the download.
      if (state.status.appBundle) {
        n.append(h("div", { class: "update" }, `${state.status.latest} is out. `, h("a", { href: "https://crop.top/install", target: "_blank" }, "Download")));
      } else {
        n.append(h("div", { class: "update" }, `${state.status.latest} is out. `, h("a", { href: "#", onclick: async (e) => {
          e.preventDefault(); e.target.textContent = "Updating…";
          try {
            await api("POST", "/v0/croptop/update", {});
            n.replaceChildren("Restarting…");
            // the process swaps itself out; wait for the new one and reload
            for (let i = 0; i < 60; i++) { await new Promise((r) => setTimeout(r, 1000)); try { const st = await api("GET", "/v0/croptop/status"); if (st.version !== state.status.version) { location.reload(); return; } } catch {} }
            toast("The update finished but the console did not come back. Start croptop again.", true);
          } catch (err) { toast(err.message, true); e.target.textContent = "Update"; }
        } }, "Update")));
      }
    }
    if (state.status.legacyApp) {
      // The old Planet-based Croptop app is installed; its data is read only on this click.
      n.append(h("div", { class: "update" }, h("b", {}, "The old Croptop app"), " is still installed. If it publishes any of these sites, the two apps overwrite each other. Quit it, then ",
        h("a", { href: "#", onclick: async (e) => {
          e.preventDefault(); e.target.textContent = "importing…";
          try {
            const r = await api("POST", "/v0/croptop/legacy/retire", {});
            toast(`Retired the old app from ${r.sites} site${r.sites === 1 ? "" : "s"} (${r.merged} post${r.merged === 1 ? "" : "s"} imported).`);
            await loadStatus(); await loadSites(); route();
          } catch (err) { toast(err.message, true); e.target.textContent = "import and retire"; }
        } }, "import and retire"), "."));
    }
    n.append(h("div", { class: "quit" }, h("a", { href: "#", onclick: async (e) => {
      e.preventDefault();
      if (!confirm("Quit Croptop? Your sites remain available while other peers keep a copy. Publishing needs the console.")) return;
      try { await api("POST", "/v0/croptop/quit", {}); n.replaceChildren("Croptop has quit. Close this tab."); document.title = "Croptop (quit)"; } catch (err) { toast(err.message, true); }
    } }, "Quit Croptop")));
  };
  const template = async () => state.template || (state.template = await api("GET", "/v0/croptop/template"));

  // Only fixed icon geometry goes into SVG. Labels and site data stay in text nodes.
  const paths = {
    Website: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M2 12h20M12 2c-6 5-6 15 0 20 6-5 6-15 0-20M4 6h16M4 18h16",
    Settings: "M10 2h4l1 3 2 1 3-1 2 4-2 2v2l2 2-2 4-3-1-2 1-1 3h-4l-1-3-2-1-3 1-2-4 2-2v-2L2 9l2-4 3 1 2-1zM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0",
    Single: "M3 3h18v18H3z",
    Tiles: "M2 2h8v8H2zM14 2h8v8h-8zM2 14h8v8H2zM14 14h8v8h-8z",
    More: "M4 4h.1M12 4h.1M20 4h.1M4 12h.1M12 12h.1M20 12h.1M4 20h.1M12 20h.1M20 20h.1",
    List: "M2 5h20M2 12h20M2 19h20",
    Pinned: "M3 21l7-7M5 9l10 10 1-5 5-5-6-6-5 5z",
  };
  function icon(label) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("aria-hidden", "true");
    const path = document.createElementNS(svg.namespaceURI, "path");
    path.setAttribute("d", paths[label]);
    svg.append(path);
    return svg;
  }
  function avatar(site, base = `/${site.id}`) {
    const box = h("span", { class: "avatar", "aria-hidden": "true" }, Array.from(site.name || "?")[0]);
    box.append(h("img", { src: `${base}/avatar.png?t=${site.updated || site.cid || 0}`, alt: "", loading: "lazy", onerror: e => e.target.remove() }));
    return box;
  }
  const renderRail = () => {
    const box = $("#sites");
    const current = location.hash.split("?")[0].split("/").slice(0, 3).join("/");
    const heading = (title, label, href) => h("div", { class: "rail-head" }, title,
      h("a", { href, title: label, "aria-label": label }, "+"));
    const row = (href, name, detail, picture) => h("a", { class: "site-row", href,
      "aria-current": current === href ? "page" : null },
      picture, h("span", {}, name, h("small", {}, detail)));
    box.replaceChildren(heading(h("a", { href: "#/", title: "Feed" }, "Following"), "Follow a site", "#/follow"));
    if (!state.following.length) box.append(h("small", { class: "nothing" }, "Nothing yet."));
    for (const f of state.following) {
      box.append(row("#/f/" + f.ipns, f.title || f.name || f.ipns, f.error ? "check failed" : f.movedTo ? "moved" : f.name !== f.ipns ? f.name : f.ipns.slice(0, 12) + "…", avatar(f, `/f/${f.ipns}`)));
    }
    box.append(heading("Your sites", "New site", "#/new"));
    if (!state.sites.some(s => !s.archived)) box.append(h("small", { class: "nothing" }, "Nothing yet."));
    for (const s of state.sites) {
      if (!s.archived) box.append(row("#/site/" + s.id, s.name, s.publishedElsewhere ? "published elsewhere" : s.domain || s.ipns.slice(0, 12) + "…", avatar(s)));
    }
  };
  const menu = $("#menu");
  menu.onclick = () => menu.setAttribute("aria-expanded", menu.getAttribute("aria-expanded") !== "true");

  const search = $("#search");
  const openSearch = () => {
    const input = $("input", search);
    if (search.open) { input.select(); return; }
    const [, view, id] = location.hash.split("?")[0].split("/");
    const current = id && (view === "site" || view === "f");
    const scope = $("select", search), list = $(".feed", search);
    const status = $("[role=status]", search), more = $(":scope > button", search);
    scope.options[0].hidden = !current;
    scope.value = current ? "site" : view || !state.following.length ? "owned" : "following";
    input.value = "";
    const ask = $("#ask");
    let timer, request, asking = false;
    const load = async () => {
      const controller = request = new AbortController();
      const params = new URLSearchParams({ q: input.value.trim(), scope: scope.value, limit: 50, offset: list.childElementCount });
      if (asking) params.set("ask", "1");
      else params.set("visual", "1");
      if (scope.value === "site") {
        params.set("scope", view === "f" ? "following" : "owned");
        params.set("site", id);
      }
      more.disabled = true;
      try {
        const { items, total, incomplete } = await api("GET", "/v0/search?" + params, undefined, false, controller.signal);
        if (controller.signal.aborted) return;
        for (const item of items) {
          const citation = asking ? "Source " + (list.childElementCount + 1) + " — " : "";
          // The saved post can be newer than the last rendered website.
          const href = item.siteID ? "#/site/" + encodeURIComponent(item.siteID) + "/post/" + encodeURIComponent(item.id) : item.link;
          list.append(h("a", { class: "item", href, target: "_blank", rel: "noopener" },
            !asking && item.hero && item.attachments?.includes(item.hero) && !/[\\/]/.test(item.hero)
              ? h("img", { loading: "lazy", alt: "", src: item.link + encodeURIComponent(item.hero) }) : null,
            h("small", {}, [item.site, item.siteID ? "Local copy" : "", when(item.created)?.toLocaleDateString(), item.match].filter(Boolean).join(" / ")),
            h("h2", {}, citation + (item.title || "Untitled")), h(asking ? "blockquote" : "p", {}, item.summary)));
        }
        const empty = asking ? "No supporting passages found. Try different words or a wider scope." : "No matching posts.";
        const found = asking ? "Answer from saved posts, quoted in order of relevance." : list.childElementCount + " of " + total + " results";
        status.textContent = (total ? found : empty) +
          (incomplete ? " Some saved sites are unavailable." : "");
        more.hidden = list.childElementCount >= total;
      } catch (err) {
        if (!controller.signal.aborted) status.textContent = (asking ? "Ask unavailable. " : "Search unavailable. ") + err.message;
      } finally {
        if (!controller.signal.aborted) more.disabled = false;
      }
    };
    const cancel = () => { clearTimeout(timer); request?.abort(); };
    const reset = () => {
      cancel();
      list.replaceChildren();
      more.hidden = true;
      const query = input.value.trim();
      status.textContent = query ? "Searching…" : asking ? "Ask a question to see passages from saved posts." : "Use quotes for an exact phrase.";
      if (query) timer = setTimeout(load, 180);
    };
    input.oninput = scope.onchange = reset;
    more.onclick = load;
    $(".quiet", search).onclick = () => search.close();
    const setMode = (active) => {
      asking = active;
      ask.setAttribute("aria-pressed", String(active));
      input.placeholder = active ? "Ask a question" : "Search posts";
      input.setAttribute("aria-label", input.placeholder);
      reset();
    };
    ask.onclick = () => { setMode(!asking); input.focus(); };
    search.oncancel = (e) => {
      if (input.value) { e.preventDefault(); input.value = ""; reset(); input.focus(); }
    };
    search.onclose = cancel;
    setMode(false);
    search.showModal();
  };
  $("#find").onclick = openSearch;
  window.addEventListener("keydown", (e) => {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "f") {
      e.preventDefault();
      openSearch();
    }
  });

  /* ---------- views ---------- */
  const views = {};

  // Quick post: media handed over by `croptop post` or dropped on the app's Dock icon,
  // plus a title, a few words, tags, and the site it goes to.
  const mediaKind = (name) => {
    const ext = name.toLowerCase().split(".").pop();
    if (["png", "jpg", "jpeg", "gif", "webp", "avif", "svg", "heic"].includes(ext)) return "image";
    if (["mp4", "mov", "webm", "m4v"].includes(ext)) return "video";
    if (["mp3", "m4a", "wav", "ogg", "aac", "flac"].includes(ext)) return "audio";
    return "file";
  };
  views.quick = async (id) => {
    const m = $("#main");
    const mine = state.sites.filter((s) => !s.archived);
    if (!mine.length) { m.replaceChildren(h("div", { class: "empty" }, "No site to post to yet. ", h("a", { href: "#/new" }, h("u", {}, "Start one")), ".")); return; }
    let group;
    try { group = await api("GET", `/v0/croptop/quick/${id}`); } catch { m.replaceChildren(h("div", { class: "empty" }, "These files are gone. Drop them on Croptop again.")); return; }
    const lastSite = (() => { try { return localStorage.getItem("croptop.quickSite"); } catch { return null; } })();
    const siteSel = h("select", { name: "site" }, ...mine.map((s) => h("option", { value: s.id, selected: s.id === lastSite ? "" : null }, s.name)));
    const title = h("input", { type: "text", name: "title", placeholder: "Title (optional)", autofocus: "" });
    const words = h("textarea", { name: "content", placeholder: "A few words (optional, markdown)", style: "min-height:90px" });
    const tags = h("input", { type: "text", name: "tags", placeholder: "tags, comma separated" });
    const src = (name) => `/v0/croptop/quick/${id}/${encodeURIComponent(name)}`;
    const previews = h("div", { class: "quick-media" }, ...group.files.map((name) => {
      const k = mediaKind(name);
      if (k === "image") return h("img", { src: src(name), alt: name });
      if (k === "video") return h("video", { src: src(name), controls: "", muted: "" });
      if (k === "audio") return h("audio", { src: src(name), controls: "" });
      return h("div", { class: "quick-file" }, name);
    }));
    const submit = async (publish) => {
      const btns = [...form.querySelectorAll("button")]; btns.forEach((b) => { b.disabled = true; });
      try {
        const sid = siteSel.value;
        try { localStorage.setItem("croptop.quickSite", sid); } catch {}
        const fd = new FormData();
        // Same shape the Mac app writes: media inline at the top, the first image as the hero.
        const inline = [];
        let hero = "";
        for (const name of group.files) {
          const blob = await (await fetch(src(name))).blob();
          fd.append("attachments", blob, name);
          const k = mediaKind(name), esc = name.replace(/"/g, "&quot;");
          if (k === "image") { inline.push(`<img alt="${esc}" src="${esc}">`); if (!hero) hero = name; }
          else if (k === "video") inline.push(`<video controls playsinline src="${esc}"></video>`);
          else if (k === "audio") inline.push(`<audio controls src="${esc}"></audio>`);
          else inline.push(`<a href="${esc}">${name}</a>`);
        }
        fd.set("title", title.value); fd.set("content", inline.join("\n") + "\n\n" + words.value); fd.set("tags", tags.value);
        if (hero) fd.set("heroImage", hero);
        const post = await api("POST", `/v0/planets/my/${sid}/articles`, fd, true);
        await fetch(`/v0/croptop/quick/${id}`, { headers: consoleHeaders, method: "DELETE" });
        if (publish) { toast("Posted. Publishing…"); await api("POST", `/v0/croptop/sites/${sid}/publish`, {}); toast("Published."); }
        else toast("Posted. Publish the site when you're ready.");
        location.hash = `#/site/${sid}/post/${post.id}`;
      } catch (err) { toast(err.message, true); btns.forEach((b) => { b.disabled = false; }); }
    };
    const form = h("form", { class: "sheet quick", onsubmit: (e) => { e.preventDefault(); submit(false); } },
      previews,
      h("label", {}, "Post to", siteSel),
      h("label", {}, "Title", title),
      h("label", {}, "Body", words),
      h("label", {}, "Tags", tags),
      h("div", { class: "row" }, h("button", { class: "btn hot", type: "submit" }, "Post"), h("button", { class: "btn", type: "button", onclick: () => submit(true) }, "Post and publish"), h("a", { class: "btn quiet", href: "#/", onclick: () => fetch(`/v0/croptop/quick/${id}`, { headers: consoleHeaders, method: "DELETE" }) }, "Discard")));
    form.addEventListener("keydown", (e) => { if ((e.metaKey || e.ctrlKey) && e.key === "Enter") { e.preventDefault(); submit(e.shiftKey); } });
    m.replaceChildren(h("div", { class: "head" }, h("div", {}, h("h1", {}, "Quick post"), h("p", {}, `${group.files.length} file${group.files.length === 1 ? "" : "s"}. Command Enter posts, Command Shift Enter posts and publishes.`))), form);
    title.focus();
  };

  // Home is the feed: every post from the sites this node follows, newest first.
  views.home = async () => {
    const m = $("#main");
    const list = h("div", { class: "feed" });
    const refresh = h("button", { class: "btn quiet", type: "button", onclick: async (e) => {
      e.target.disabled = true; e.target.textContent = "Checking…";
      try { for (const f of state.following) await api("POST", `/v0/croptop/following/${f.ipns}/refresh`, {}); await loadSites(); await load(); toast("Checked every site you follow."); }
      catch (err) { toast(err.message, true); } finally { e.target.disabled = false; e.target.textContent = "Check for new posts"; }
    } }, "Check for new posts");
    m.replaceChildren(h("div", { class: "head" }, h("div", {}, h("h1", {}, "Feed"), h("p", {}, "Posts from the sites you follow. Your node keeps a copy of each and helps host it.")), h("div", { class: "actions" }, refresh, h("a", { class: "btn", href: "#/follow" }, "Follow a site"))), list);
    const load = async () => {
      const items = await api("GET", "/v0/croptop/feed?limit=60");
      list.replaceChildren();
      if (!items.length) {
        const suggest = (name) => h("button", { class: "btn", type: "button", onclick: async (e) => { e.target.disabled = true; try { await api("POST", "/v0/croptop/following", { name }); await loadSites(); await load(); } catch (err) { toast(err.message, true); e.target.disabled = false; } } }, "Follow " + name);
        list.append(h("div", { class: "empty" }, state.following.length ? "Nothing yet. The sites you follow have no posts your node has fetched; try checking for new posts." : "You are not following anyone yet. A few to start with: ", ...(state.following.length ? [] : [h("div", { class: "row", style: "margin-top:10px" }, suggest("croptop.eth"), suggest("follo.eth"), suggest("jango.eth"))])));
        if (!state.sites.length) list.append(h("div", { class: "empty" }, "No sites of your own yet either. ", h("a", { href: "#/new" }, h("u", {}, "Start one")), " or ", h("a", { href: "#/adopt" }, h("u", {}, "adopt an existing site")), "."));
        return;
      }
      for (const it of items) {
        const card = h("article", { class: "item" });
        const who = h("a", { class: "who", href: "#/f/" + it.ipns }, h("img", { src: `/f/${it.ipns}/avatar.png`, alt: "", onerror: (e) => { e.target.hidden = true; } }), h("span", {}, it.site), h("small", {}, when(it.created).toLocaleString()));
        card.append(who, h("h2", {}, h("a", { href: it.link, target: "_blank", rel: "noopener" }, it.title || "Untitled")));
        if (it.preview) card.append(h("iframe", { class: "feed-preview", src: `/f/${it.ipns}/?preview=${it.id}`, sandbox: "allow-scripts allow-same-origin", loading: "lazy", title: it.title || "preview", tabindex: "-1" }));
        else if (it.summary) card.append(h("p", {}, it.summary));
        card.append(h("div", { class: "links" }, h("a", { href: it.link, target: "_blank", rel: "noopener" }, "Open here"), it.url ? h("a", { href: it.url, target: "_blank", rel: "noopener" }, it.url.replace("https://", "")) : null));
        list.append(card);
      }
    };
    await load();
  };

  views.new = async () => {
    const m = $("#main");
    const form = h("form", { class: "sheet", onsubmit: async (e) => {
      e.preventDefault();
      const fd = new FormData(form); fd.set("template", "Croptop");
      const btn = $("button[type=submit]", form); btn.disabled = true;
      try { const s = await api("POST", "/v0/planets/my", fd, true); await loadSites(); location.hash = "#/site/" + s.id; toast("Site created"); }
      catch (err) { toast(err.message, true); btn.disabled = false; }
    }},
      h("label", {}, "Name", h("input", { type: "text", name: "name", required: "", autofocus: "" })),
      h("label", {}, "About", h("input", { type: "text", name: "about" }), h("span", { class: "help" }, "Shown under the site name. Markdown works.")),
      h("label", {}, "Avatar", h("input", { type: "file", name: "avatar", accept: "image/*" })),
      h("div", { class: "row" }, h("button", { class: "btn hot", type: "submit" }, "Create site"), h("a", { class: "btn", href: "#/adopt" }, "Adopt an existing site")));
    m.replaceChildren(h("div", { class: "head" }, h("div", {}, h("h1", {}, "New site"), h("p", {}, "Croptop creates two signing keys on this machine. Back up both in site settings before you switch computers."))), form);
  };

  views.adopt = async () => {
    const m = $("#main");
    const log = h("pre", { class: "log", hidden: "" });
    const form = h("form", { class: "sheet", onsubmit: async (e) => {
      e.preventDefault();
      const btn = $("button[type=submit]", form); btn.disabled = true;
      log.hidden = false; log.textContent = "Fetching the site from IPFS. This can take a minute.";
      try {
        const request = { name: $("[name=name]", form).value.trim(), pem: $("[name=pem]", form).value };
        let r;
        try {
          r = await api("POST", "/v0/croptop/adopt", request);
        } catch (err) {
          if (!err.templateChangeCID || !form.isConnected ||
              !confirm(err.message + "\n\nAdopt with the built-in template?")) throw err;
          r = await api("POST", "/v0/croptop/adopt", { ...request, acceptTemplateChange: err.templateChangeCID });
        }
        await loadSites(); location.hash = "#/site/" + r.id; toast("Site adopted");
      } catch (err) { log.textContent = err.message; btn.disabled = false; }
    }},
      h("label", {}, "IPNS name or ENS domain", h("input", { type: "text", name: "name", required: "", placeholder: "k51… or yoursite.eth" })),
      h("label", {}, "Site key (PEM)", h("textarea", { name: "pem", class: "pem", required: "", placeholder: "-----BEGIN PRIVATE KEY-----" }), h("span", { class: "help" }, "From the other machine: site settings, then Export key.")),
      h("div", { class: "row" }, h("button", { class: "btn hot", type: "submit" }, "Adopt site")), log);
    m.replaceChildren(h("div", { class: "head" }, h("div", {}, h("h1", {}, "Adopt a site"), h("p", {}, "Adopt restores published content. Keep a separate copy of any custom template. Restore it and check Preview before publishing, or features like sign-in and comments may disappear."))), form);
  };

  views.follow = async (address = "") => {
    const m = $("#main");
    const log = h("pre", { class: "log", hidden: "" });
    const form = h("form", { class: "sheet", onsubmit: async (e) => {
      e.preventDefault();
      const btn = $("button[type=submit]", form); btn.disabled = true;
      log.hidden = false; log.textContent = "Fetching the site. This can take a minute.";
      try {
        const f = await api("POST", "/v0/croptop/following", { name: $("[name=name]", form).value.trim() });
        await loadSites(); location.hash = "#/f/" + f.ipns; toast("Following " + (f.title || f.name));
      } catch (err) { log.textContent = err.message; btn.disabled = false; }
    }},
      h("label", {}, "Site address", h("input", { type: "text", name: "name", required: "", value: /^k51[a-z0-9]{59}$/.test(address) ? address : "", placeholder: "crop.top/peel, theirsite.eth or k51…", autofocus: "" })),
      h("div", { class: "row" }, h("button", { class: "btn hot", type: "submit" }, "Follow site")), log);
    m.replaceChildren(h("div", { class: "head" }, h("div", {}, h("h1", {}, "Follow a site"), h("p", {}, "Your node keeps a copy, serves it here, and helps host it on the network. It checks for new versions every six hours."))), form);
  };

  views.followed = async (ipns) => {
    const f = state.following.find((x) => x.ipns === ipns); if (!f) return views.home();
    const m = $("#main");
    const refresh = h("button", { class: "btn quiet", onclick: async () => {
      refresh.disabled = true; refresh.textContent = "Checking…";
      try { const r = await api("POST", `/v0/croptop/following/${ipns}/refresh`); toast(r.changed ? "Updated to the newest version" : "Already current"); await loadSites(); route(); }
      catch (err) { toast(err.message, true); refresh.disabled = false; refresh.textContent = "Check now"; }
    }}, "Check now");
    m.replaceChildren(
      h("div", { class: "head" }, h("div", {}, h("h1", {}, f.title || f.name), h("p", {}, f.movedTo ? "Moved to " + f.movedTo : f.name !== f.ipns ? f.name : "")),
        h("div", { class: "actions" }, h("a", { class: "btn quiet", href: `/f/${ipns}/`, target: "_blank" }, "Open"), refresh,
          h("button", { class: "btn quiet danger", onclick: async () => {
            if (!confirm(`Stop following ${f.title || f.name}? Your copy is removed.`)) return;
            await api("DELETE", `/v0/croptop/following/${ipns}`); await loadSites(); toast("Unfollowed"); location.hash = "#/";
          }}, "Unfollow"))),
      h("div", { class: "state " + (f.error ? "elsewhere" : "live") }, h("span", { class: "dot" }),
        h("span", { class: "grow" }, f.error ? `Last check failed: ${f.error}` : `Hosting version `, f.error ? null : h("code", {}, f.cid.slice(0, 20) + "…"), f.error ? "" : `, changed ${ago(when(f.changed))}, checked ${ago(when(f.checked))}`)),
      h("iframe", { class: "preview", src: `/f/${ipns}/`, title: f.title || f.name }));
  };

  const siteById = (id) => state.sites.find((s) => s.id === id);

  const publish = async (site, force) => {
    const btn = $("#publish"); if (btn) { btn.disabled = true; btn.textContent = "Publishing…"; }
    try {
      const r = await api("POST", `/v0/croptop/sites/${site.id}/publish` + (force ? "?force=true" : ""));
      toast(`Published at sequence ${r.sequence}`);
      await loadSites(); route();
    } catch (err) {
      if (/another machine/.test(err.message) && confirm(err.message + "\n\nPublish anyway and override the other machine?")) return publish(site, true);
      if (/cannot reach/.test(err.message) && confirm(err.message + "\n\nPublish anyway?")) return publish(site, true);
      toast(err.message, true); await loadSites(); route();
    }
  };

  const sync = async (site) => {
    toast("Syncing…");
    try { const r = await api("POST", `/v0/croptop/sites/${site.id}/sync`); toast(`Synced: ${r.Added} new, ${r.Updated} updated. Published at ${r.Result.Sequence}.`); await loadSites(); route(); }
    catch (err) { toast(err.message, true); }
  };

  let gridObserver;
  function postGrid(id, posts, tagQuery, toolbar, initialMode) {
    const grid = h("div", { class: "grid" });
    const stamp = Math.floor(Date.now() / 60000);
    const tiles = posts.map(p => {
      const files = p.attachments || [];
      const cover = h("div", { class: "cover" });
      if (files.includes("preview.js") || /<script[^>]+type=["']croptop\/preview["']/i.test(p.content || "")) {
        cover.append(h("iframe", { src: `/${id}/?preview=${p.id}&t=${stamp}`, sandbox: "allow-scripts allow-same-origin", loading: "lazy", title: p.title || "preview", tabindex: "-1" }));
      } else {
        const file = p.heroImage || files.find(a => /\.(png|jpe?g|gif|webp|avif)$/i.test(a)) ||
          (p.videoFilename ? "_videoThumbnail.png" : p.audioFilename ? "_audioThumbnail.png" : "_cover.png");
        cover.append(h("img", { src: `/${id}/${p.id}/${encodeURIComponent(file)}?t=${stamp}`, loading: "lazy", decoding: "async", alt: "",
          width: p.heroImageWidth || null, height: p.heroImageHeight || null,
          onerror: e => e.target.replaceWith(h("div", { class: "excerpt" }, p.title || p.summary || p.content?.slice(0, 200) || "Untitled")) }));
      }
      if (p.videoFilename || p.audioFilename) cover.append(h("span", {}, p.videoFilename ? "Video" : "Audio"));
      return h("a", { class: "tile", href: `#/site/${id}/post/${p.id}${tagQuery}` }, cover,
        p.pinned ? h("span", { class: "pin", title: "Pinned" }, icon("Pinned")) : null,
        h("div", { class: "meta" }, p.title || "Untitled", h("small", {}, when(p.created)?.toLocaleDateString())));
    });
    // Match SitePostViewMode and SitePostColumns in the Mac app.
    const modes = { single: "Single", frames: "Tiles", more: "More", list: "List" };
    const key = "postViewMode:" + id;
    let mode = initialMode;
    try { mode = localStorage.getItem(key) || mode; } catch {}
    if (!Object.hasOwn(modes, mode)) mode = "frames";
    const layout = () => {
      const dense = mode === "more";
      const gap = dense ? 16 : 20;
      const count = mode === "single" || mode === "list" ? 1 :
        Math.max(1, Math.min(dense ? 5 : 3, Math.floor((grid.clientWidth + gap) / ((dense ? 150 : 260) + gap))));
      grid.dataset.mode = mode;
      grid.style.setProperty("--gap", gap + "px");
      if (grid.childElementCount === count) return;
      const columns = Array.from({ length: count }, () => h("div"));
      tiles.forEach((tile, i) => columns[i % count].append(tile));
      grid.replaceChildren(...columns);
    };
    const picker = h("div", { class: "modes", role: "group", "aria-label": "Post layout" });
    for (const [value, label] of Object.entries(modes)) {
      picker.append(h("button", { title: label, "aria-label": label, "aria-pressed": mode === value, onclick: e => {
        picker.querySelector('[aria-pressed=true]').setAttribute("aria-pressed", "false");
        e.currentTarget.setAttribute("aria-pressed", "true");
        mode = value;
        try { localStorage.setItem(key, mode); } catch {}
        layout();
      } }, icon(label)));
    }
    toolbar.append(picker);
    if (!tiles.length) return h("p", { class: "empty" }, tagQuery ? "No posts match these tags." : "No posts yet.");
    gridObserver = new ResizeObserver(layout);
    gridObserver.observe(grid);
    return grid;
  }

  views.site = async (id, q, viewMode) => {
    const site = siteById(id); if (!site) return views.home();
    const m = $("#main");
    const routeAtStart = location.hash;
    const [posts, initialMode] = await Promise.all([api("GET", `/v0/planets/my/${id}/articles`), viewMode]);
    if (location.hash !== routeAtStart) return;
    // Match Model.loadPosts before filtering or distributing posts across columns.
    posts.sort((a, b) => ((b.pinned ?? 0) - (a.pinned ?? 0)) || (b.created - a.created));
    // Tag filter: the site's tags plus any others posts carry. Selected tags live in the URL so
    // they survive editing and come back with you; a new post created while filtering gets them.
    const selected = (q.get("tags") || "").split(",").filter(Boolean);
    const tagQuery = selected.length ? `?tags=${selected.map(encodeURIComponent).join(",")}` : "";
    const tags = { ...(site.tags || {}) };
    for (const p of posts) for (const t of Object.keys(p.tags || {})) tags[t] ??= p.tags[t] || t;
    const tagbar = h("div", { class: "tags" });
    // A vertical mouse wheel can reach offscreen tags on desktop.
    tagbar.onwheel = e => {
      if (e.deltaX || e.ctrlKey || e.shiftKey) return;
      const before = tagbar.scrollLeft;
      tagbar.scrollLeft += e.deltaY * (e.deltaMode === 1 ? 16 : 1);
      if (tagbar.scrollLeft !== before) e.preventDefault();
    };
    if (Object.keys(tags).length) {
      const link = (t, label, on) => h("a", { class: "tag" + (on ? " on" : ""), href: `#/site/${id}` + (t === null ? "" : (() => { const next = on ? selected.filter((x) => x !== t) : [...selected, t]; return next.length ? `?tags=${next.map(encodeURIComponent).join(",")}` : ""; })()) }, label);
      tagbar.append(link(null, "all", !selected.length));
      for (const [t, label] of Object.entries(tags)) tagbar.append(link(t, label, selected.includes(t)));
    }
    // previews are iframes that take the mouse; a click inside one arrives as a message
    window.onmessage = (e) => { if (e.data && e.data.type === "croptop-preview-click" && e.data.post) location.hash = `#/site/${id}/post/${e.data.post}${tagQuery}`; };
    const toolbar = h("div", { class: "toolbar" }, tagbar,
      h("button", { class: "magnifier", title: "Search posts", "aria-label": "Search posts", "aria-haspopup": "dialog", onclick: openSearch }, $("#find svg").cloneNode(true)));
    const filtered = posts.filter(p => selected.every(t => p.tags && t in p.tags));
    const grid = postGrid(id, filtered, tagQuery, toolbar, initialMode);
    const links = h("div", { class: "site-links" });
    for (const p of posts.filter(p => p.isIncludedInNavigation).sort((a,b) => (a.navigationWeight ?? 1) - (b.navigationWeight ?? 1))) {
      const href = p.externalLink || `/${id}/${p.id}/`;
      if (p.title && /^(https?:\/\/|mailto:|\/(?!\/))/i.test(href)) links.append(h("a", { href, target: "_blank", rel: "noopener" }, p.title));
    }
    const action = (label, href, external = false) => h("a", { href, title: label, "aria-label": label,
      target: external ? "_blank" : null, rel: external ? "noopener" : null }, icon(label));
    const changed = !site.lastPublished || site.updated > site.lastPublished ||
      posts.some(p => Math.max(p.created, p.modified ?? 0) > site.lastPublished);
    const warning = site.publishedElsewhere ? h("div", { class: "state elsewhere" },
      h("span", { class: "grow" }, "Another machine published this site. Sync to retry importing its posts and publish from this machine."),
      h("button", { class: "btn", onclick: () => sync(site) }, "Sync")) : null;
    m.replaceChildren(
      h("header", { class: "profile" }, avatar(site), h("h1", {}, site.name),
        h("div", { class: "actions" },
          site.croptopURL ? action("Website", site.croptopURL, true) : null, action("Settings", `#/site/${id}/settings`),
          h("button", { class: changed ? "btn" : "btn quiet", id: "publish", title: changed ? "Unpublished changes" : "Up to date", onclick: () => publish(site) }, "Publish"),
          h("a", { class: "btn hot", href: `#/site/${id}/post/new${tagQuery}` }, "New post")),
        site.about ? h("p", {}, site.about) : null, links), toolbar, grid);
    if (warning) m.insertBefore(warning, toolbar);
    const lastTag = Array.from(tagbar.querySelectorAll(".on")).pop();
    if (lastTag) tagbar.scrollLeft = Math.max(0, lastTag.offsetLeft + lastTag.offsetWidth - tagbar.clientWidth);
    if (site.croptopTemplate && site.croptopTemplate.forked) {
      api("GET", `/v0/croptop/sites/${id}/template/upstream`).then((st) => {
        if (!st.changed || !st.changed.length) return;
        m.insertBefore(h("div", { class: "state elsewhere" }, h("span", { class: "dot" }),
          h("span", { class: "grow" }, `Your forked template is behind ${st.upstream === "built-in" ? "the built-in template" : st.upstream} by ${st.changed.length} file${st.changed.length === 1 ? "" : "s"}.`),
          h("a", { class: "btn quiet", href: `#/site/${id}/template` }, "Review updates")), grid);
      }).catch(() => {});
    }
  };

  function bindSaveShortcut(form, save, send) {
    form.addEventListener("keydown", e => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        if (!save.disabled) form.requestSubmit(e.shiftKey ? send : save);
      }
    });
  }

  views.post = async (id, pid, q = new URLSearchParams()) => {
    let site = siteById(id); if (!site) return views.home();
    const m = $("#main");
    const isNew = pid === "new";
    const filterTags = (q.get("tags") || "").split(",").filter(Boolean);
    const back = () => `#/site/${id}` + (filterTags.length ? `?tags=${filterTags.map(encodeURIComponent).join(",")}` : "");
    const post = isNew ? { title: "", content: "", tags: Object.fromEntries(filterTags.map((t) => [t, (site.tags || {})[t] || t])), attachments: [] } : await api("GET", `/v0/planets/my/${id}/articles/${pid}`);
    const files = h("div", { class: "post-files" });
    const edits = new Map(Object.entries(post.imageSearchOverrides || {}));
    let editsChanged = false;
    const imageSearch = (name) => {
      const summary = h("summary", {}, "Image search");
      const panel = h("details", { class: "image-search" }, summary);
      panel.ontoggle = async () => {
        if (!panel.open) return;
        const loading = h("small", {}, "Checking image…");
        panel.replaceChildren(summary, loading);
        try {
          const { automatic, digest, ready } = await api("GET", `/v0/planets/my/${id}/articles/${pid}/image-search?name=${encodeURIComponent(name)}`);
          if (!loading.isConnected) return;
          const topics = h("input", { type: "text", placeholder: "Separate topics with commas" });
          const text = h("textarea");
          const status = h("small");
          const reset = h("button", { type: "button", class: "btn quiet" }, "Use automatic");
          const update = (custom) => {
            status.textContent = custom ? "Edited" : !ready ? "No analysis available yet" :
              (automatic.labels?.length || automatic.text) ? "Automatic" : "No topics or text detected";
            reset.hidden = !custom;
          };
          const show = (edit) => {
            topics.value = (edit || automatic).labels?.join(", ") || "";
            text.value = (edit || automatic).text || "";
            update(!!edit);
          };
          topics.oninput = text.oninput = () => {
            edits.set(name, { digest, labels: topics.value.split(",").map(v => v.trim()).filter(Boolean), text: text.value });
            editsChanged = true;
            update(true);
          };
          reset.onclick = () => { edits.delete(name); editsChanged = true; show(); };
          const saved = edits.get(name);
          show(saved?.digest === digest ? saved : null);
          loading.replaceWith(status, h("label", {}, "Topics", topics), h("label", {}, "Recognized text", text),
            h("span", { class: "help" }, "Published with this post for search."), reset);
        } catch (err) { loading.textContent = err.message; }
      };
      return panel;
    };
    const queued = new Map();
    const removed = new Set();
    const isImage = name => /\.(png|jpe?g|gif|webp|avif|heic)$/i.test(name);
    const existing = () => (post.attachments || []).filter(name => !name.startsWith("_") && !removed.has(name) && !queued.has(name));
    let hero = post.heroImage || "";
    const selectedHero = () => hero || [...existing(), ...queued.keys()].find(isImage) || "";
    const button = (label, onclick, kind = "quiet") => h("button", { type: "button", class: "btn " + kind, onclick }, label);
    const listFiles = () => {
      files.replaceChildren();
      for (const name of [...existing(), ...queued.keys()]) {
        const image = isImage(name);
        const pending = queued.get(name);
        const src = pending?.url || `/${id}/${pid}/${encodeURIComponent(name)}`;
        const isHero = name === selectedHero();
        const show = () => {
          const dialog = h("dialog", { class: "post-image" }, button("Close", () => dialog.close()), h("img", { src, alt: name }));
          dialog.onclose = () => dialog.remove();
          form.append(dialog);
          dialog.showModal();
        };
        files.append(h("div", { class: "post-file" },
          image ? h("button", { type: "button", title: "Preview " + name, onclick: show }, h("img", { src, alt: name })) :
            h("span", {}, name.split(".").pop().toUpperCase().slice(0, 5)),
          h("div", {}, name, h("div", { class: "row" },
            image ? button("Preview", show) : null,
            image ? button(isHero ? "Hero" : "Set as hero", () => { hero = name; listFiles(); }, isHero ? "hot" : "quiet") : null,
            button("Remove", () => {
              if (pending) {
                URL.revokeObjectURL(pending.url);
                queued.delete(name);
              } else {
                removed.add(name);
                edits.delete(name);
              }
              if (hero === name) hero = "";
              listFiles();
              renderPreview();
            })))));
        if (image && !pending) files.append(imageSearch(name));
      }
      if (!files.childElementCount) files.append(h("span", { class: "help" }, "None yet."));
    };
    const created = when(post.created) || new Date();
    const local = new Date(created.getTime() - created.getTimezoneOffset() * 60000).toISOString().slice(0, 16);

    const content = h("textarea", { name: "content" }, post.content);
    const preview = h("div", { class: "md-preview" });
    let previewTimer;
    const renderPreview = () => {
      clearTimeout(previewTimer);
      previewTimer = setTimeout(async () => {
        if (!isNew && /<script[\s>]/i.test(content.value)) {
          // scripts only run on the real post page: show the rendered post as saved
          preview.replaceChildren(h("p", { class: "help" }, "This post runs a script. The preview shows the last saved version of the real page; save to update it."),
            h("iframe", { class: "post-frame", src: `/${id}/${pid}/?t=${Date.now()}`, sandbox: "allow-scripts allow-same-origin", title: "Post" }));
          return;
        }
        const r = await fetch("/v0/croptop/markdown", { headers: consoleHeaders, method: "POST", body: content.value });
        preview.innerHTML = await r.text();
        for (const img of preview.querySelectorAll("img")) {
          const src = img.getAttribute("src") || "";
          if (!/^(https?:|data:|blob:)/.test(src)) {
            const q = queued.get(src);
            img.src = q ? q.url : `/${id}/${pid}/${encodeURIComponent(src)}`;
          }
        }
      }, 250);
    };
    content.addEventListener("input", renderPreview);
    const insertAtCursor = (text) => {
      const [a, b] = [content.selectionStart, content.selectionEnd];
      content.value = content.value.slice(0, a) + text + content.value.slice(b);
      content.selectionStart = content.selectionEnd = a + text.length;
      content.dispatchEvent(new Event("input"));
    };
    const addFiles = (fileList, inline = false) => {
      for (const file of fileList) {
        if (queued.has(file.name)) URL.revokeObjectURL(queued.get(file.name).url);
        queued.set(file.name, { file, url: URL.createObjectURL(file) });
        if (inline && isImage(file.name)) insertAtCursor(`\n![](${file.name})\n`);
      }
      listFiles();
      renderPreview();
    };
    window.addEventListener("hashchange", () => {
      clearTimeout(previewTimer);
      for (const {url} of queued.values()) URL.revokeObjectURL(url);
    }, { once: true });
    for (const ev of ["dragenter", "dragover"]) content.addEventListener(ev, (e) => { e.preventDefault(); content.classList.add("drop"); });
    content.addEventListener("dragleave", () => content.classList.remove("drop"));
    content.addEventListener("drop", (e) => { e.preventDefault(); content.classList.remove("drop"); if (e.dataTransfer.files.length) addFiles(e.dataTransfer.files, true); });
    content.addEventListener("paste", (e) => {
      const imgs = [...(e.clipboardData.files || [])].filter((f) => /^image\//.test(f.type));
      if (imgs.length) { e.preventDefault(); addFiles(imgs.map((f, i) => new File([f], f.name && f.name !== "image.png" ? f.name : `pasted-${Date.now()}-${i}.png`, { type: f.type })), true); }
    });
    const fileInput = h("input", { id: "attachments", type: "file", name: "attachments", multiple: "", onchange: (e) => { addFiles(e.target.files); e.target.value = ""; } });
    const snippets = {
      "Script from attachment": () => { const js = existing().concat([...queued.keys()]).find((n) => /\.m?js$/i.test(n)); return js ? `\n<script type="module" src="${js}"></script>\n` : `\n<script type="module" src="widget.js"></script>\n`; },
      "Countdown": () => `\n<p>Opens in <span id="countdown" data-until="${new Date(Date.now() + 7 * 86400000).toISOString()}"></span>.</p>\n<script type="module">\nconst el = document.getElementById("countdown"); const t = new Date(el.dataset.until);\nconst tick = () => { const s = Math.max(0, Math.floor((t - Date.now()) / 1000)); el.textContent = \`\${Math.floor(s/86400)}d \${Math.floor(s%86400/3600)}h \${Math.floor(s%3600/60)}m \${s%60}s\`; };\ntick(); setInterval(tick, 1000);\n</script>\n`,
      "Collectors count": () => `\n<p id="collectors">Loading…</p>\n<script type="module">\ncroptop.ready(async () => { const el = document.getElementById("collectors"); const chain = croptop.chains.byKey("ethereumMainnet"); const address = croptop.chains.collectionAddress(chain);\n  if (!address) { el.textContent = "No collection on Ethereum yet."; return; }\n  const total = await croptop.wallet.call(chain.id, address, ["function totalSupply() view returns (uint256)"], "totalSupply"); el.textContent = \`\${total} collected so far\`; });\n</script>\n`,
      "Poll": () => `\n<div id="poll"><button data-opt="Yes"></button> <button data-opt="No"></button></div>\n<script type="module">\nconst box = document.getElementById("poll"), key = "poll:" + croptop.postId;\nconst render = () => { const v = JSON.parse(localStorage.getItem(key) || "{}"); box.querySelectorAll("button").forEach((b) => { b.textContent = \`\${b.dataset.opt} (\${v[b.dataset.opt] || 0})\`; }); };\nbox.querySelectorAll("button").forEach((b) => b.addEventListener("click", () => { const v = JSON.parse(localStorage.getItem(key) || "{}"); v[b.dataset.opt] = (v[b.dataset.opt] || 0) + 1; localStorage.setItem(key, JSON.stringify(v)); render(); }));\nrender();\n</script>\n`,
    };
    const palette = h("div", { class: "row palette" }, h("span", { class: "help" }, "Widgets:"), ...Object.entries(snippets).map(([name, fn]) => h("button", { type: "button", class: "btn quiet small", onclick: () => insertAtCursor(fn()) }, name)), h("a", { class: "help", href: "https://github.com/mejango/croptop/blob/main/docs/widgets.md", target: "_blank" }, "how widgets work"));

    const drop = h("div", { class: "file-drop",
      ondragover: e => { e.preventDefault(); drop.classList.add("over"); },
      ondragleave: () => drop.classList.remove("over"),
      ondrop: e => { e.preventDefault(); drop.classList.remove("over"); addFiles(e.dataTransfer.files); }
    }, files, fileInput, button("Add files…", () => fileInput.click()));
    fileInput.hidden = true;
    listFiles();

    const tags = new Set(Object.keys(post.tags || {}));
    const selected = h("div", { class: "post-chips" });
    const available = h("div", { class: "post-chips" });
    const drawTags = () => {
      const label = key => site.tags?.[key] || key;
      const chip = key => h("button", { type: "button", onclick: () => {
        if (tags.has(key)) tags.delete(key); else tags.add(key);
        drawTags();
      } }, label(key) + (tags.has(key) ? " ×" : ""));
      selected.replaceChildren(...Array.from(tags, chip));
      const choices = Object.keys(site.tags || {}).filter(key => !tags.has(key)).sort((a,b) => label(a).localeCompare(label(b), undefined, {numeric:true}));
      available.replaceChildren(...(choices.length ? [h("span", {class:"help"}, "Available"), ...choices.map(chip)] : []));
    };
    const addTag = () => {
      tagInput.value.split(",").map(t => t.trim()).filter(Boolean).forEach(t => tags.add(t));
      tagInput.value = "";
      drawTags();
    };
    const tagInput = h("input", { type: "text", placeholder: "Add a tag", onkeydown: e => {
      if (e.key === "Enter") { e.preventDefault(); addTag(); }
    } });
    drawTags();

    const panes = h("div", { class: "editor" }, content, preview);
    const modes = ["Write", "Split", "Preview"].map(mode => button(mode, () => {
      panes.dataset.mode = mode;
      modes.forEach(b => b.setAttribute("aria-pressed", String(b.textContent === mode)));
    }));
    modes[1].click();
    const expand = button("Expand preview", () => {
      const dialog = h("dialog", {class:"expanded-preview"}, button("Close", () => dialog.close()), preview);
      dialog.onclose = () => { panes.append(preview); dialog.remove(); renderPreview(); };
      form.append(dialog);
      dialog.showModal();
      renderPreview();
    }, "plain");
    const save = h("button", { type: "submit", class:"plain", title:"Save", "aria-label":"Save post" }, "✓");
    const savePublish = h("button", { type: "submit", class:"btn hot" }, "Save & publish");
    const form = h("form", { class: "mac-sheet post-editor", onsubmit: async (e) => {
      e.preventDefault();
      if (save.disabled) return;
      const publishing = e.submitter === savePublish;
      const fd = new FormData();
      fd.set("title", $("[name=title]", form).value);
      fd.set("content", content.value);
      addTag(); fd.set("tags", [...tags].join(", "));
      if ($("[name=date]", form).value !== local) fd.set("date", new Date($("[name=date]", form).value).toISOString());
      fd.set("pinned", $("[name=pinned]", form).checked ? "true" : "false");
      fd.set("includeInNavigation", $("[name=includeInNavigation]", form).checked ? "true" : "false");
      fd.set("navigationWeight", $("[name=navigationWeight]", form).value || "1");
      fd.set("heroImage", hero);
      if (editsChanged) fd.set("imageSearchOverrides", JSON.stringify(Object.fromEntries(edits)));
      if (!isNew) { fd.set("slug", $("[name=slug]", form).value); fd.set("externalLink", $("[name=externalLink]", form).value); }
      for (const {file} of queued.values()) fd.append("attachments", file);
      const destination = $("select[name=postSite]", form);
      if (destination) destination.disabled = true;
      save.disabled = savePublish.disabled = true;
      const btn = publishing ? savePublish : save;
      const previous = btn.textContent;
      btn.textContent = publishing ? "Publishing…" : "Saving…";
      try {
        for (const name of removed) {
          await api("DELETE", `/v0/planets/my/${id}/articles/${pid}/attachments/${encodeURIComponent(name)}`);
          post.attachments = post.attachments.filter(a => a !== name);
          removed.delete(name);
        }
        const url = isNew ? `/v0/planets/my/${id}/articles` : `/v0/planets/my/${id}/articles/${pid}?attachmentMode=append`;
        await api("POST", url, fd, true);
        toast(publishing ? "Publishing…" : "Saved. Publish the site when you're ready.");
        location.hash = back();
        if (publishing) await publish(site);
      } catch (err) {
        toast(err.message, true);
        if (destination) destination.disabled = false;
        save.disabled = savePublish.disabled = false;
        btn.textContent = previous;
      }
    }},
      h("div", { class: "post-head" },
        h("div", {}, h("h1", {}, isNew ? "New post" : "Edit post"), isNew ? null : h("span", {}, site.name)),
        h("div", { class: "row" }, h("a", { class:"plain", title:"Cancel", "aria-label":"Cancel", href: back() }, "×"), save, savePublish)),
      h("section", {},
        isNew && state.sites.length > 1 ? h("label", {}, "Post to", h("select", { name:"postSite", onchange:e => {
          id = e.target.value; site = siteById(id); drawTags();
        } }, ...state.sites.filter(s => !s.archived || s.id === id).map(s => h("option", {value:s.id, selected:s.id === id ? "" : null}, s.name)))) : null,
        h("label", {}, "Title", h("input", { type:"text", name:"title", value:post.title, placeholder:"Title (optional)" })),
        h("div", { class:"row" },
          h("label", { class:"inline" }, h("input", { type:"checkbox", name:"includeInNavigation", checked:post.isIncludedInNavigation ? "" : null }), "Include in navigation"),
          h("label", { class:"inline" }, h("input", { type:"checkbox", name:"pinned", checked:post.pinned ? "" : null }), "Pin to the top"))),
      h("section", {}, h("div", {class:"row"}, modes, expand), panes,
        h("span", {class:"help"}, "Markdown and HTML. Use an attachment’s file name to include it.")),
      h("section", {}, h("strong", {}, "Attachments"), drop, h("span", {class:"help"}, "Drop files here, or add them.")),
      h("section", {}, h("strong", {}, "Post tags"), selected, h("div", {class:"row"}, tagInput, button("Add", addTag)), available),
      h("details", {}, h("summary", {}, "More"), palette,
        h("label", {}, "Navigation weight", h("input", { type:"number", name:"navigationWeight", value:post.navigationWeight ?? 1 })),
        h("label", {}, "Date", h("input", { type:"datetime-local", name:"date", value:local, required:"" })),
        isNew ? null : [
          h("label", {}, "Slug", h("input", { type:"text", name:"slug", value:post.slug || "" })),
          h("label", {}, "External link", h("input", { type:"text", name:"externalLink", value:post.externalLink || "" })),
          h("a", { href:`/${id}/${pid}/`, target:"_blank" }, "Preview saved post")]),
      isNew ? null : h("section", {class:"post-danger"}, h("strong", {}, "Danger zone"),
        h("span", {class:"help"}, "Remove this post from this site."),
        button("Delete post", async () => {
          if (save.disabled || !confirm("Delete this post? The page disappears on the next publish.")) return;
          await api("DELETE", `/v0/planets/my/${id}/articles/${pid}`); toast("Post deleted"); location.hash = back();
        })));
    bindSaveShortcut(form, save, savePublish);
    m.replaceChildren(form);
    renderPreview();
  };

  // Only render metadata as text in the console. Package HTML belongs on the published site.
  function extensionEditor(installed) {
    const slots = new Map([["site-header", "Site header"], ["above-feed", "Above feed"], ["post-header", "Post header"], ["post-footer", "Post footer"], ["site-footer", "Site footer"]]);
    const initial = JSON.stringify(installed ?? []);
    const items = JSON.parse(initial);
    const list = h("div", { class: "extension-list" });
    const maxBytes = 128 * 1024;
    function exportPackage(item) {
      const { signInEnabled, identityEnabled, shareIdentity, ...portable } = item;
      const file = new Blob([JSON.stringify(portable)], { type: "application/json" });
      if (file.size > maxBytes) return toast("Reduce the extension to 128 KB before exporting.", true);
      downloadBlob(file, item.id.replace(/[^a-zA-Z0-9_.-]/g, "_") + ".croptop.json");
    }
    function render() {
      list.replaceChildren(...items.map((item, i) => {
        const move = delta => {
          items.splice(i, 1);
          items.splice(i + delta, 0, item);
          render();
        };
        const sharing = h("input", {type: "checkbox", checked: item.shareIdentity ? "" : null,
          disabled: item.identityEnabled ? null : "",
          onchange: e => { if (e.target.checked) item.shareIdentity = true; else delete item.shareIdentity; }});
        function setIdentity(enabled) {
          sharing.disabled = !enabled;
          if (enabled) item.identityEnabled = true;
          else {
            delete item.identityEnabled;
            delete item.shareIdentity;
            sharing.checked = false;
          }
        }
        const identity = h("input", {type: "checkbox", checked: item.identityEnabled ? "" : null,
          disabled: item.signInEnabled ? null : "",
          onchange: e => setIdentity(e.target.checked)});
        return h("fieldset", {},
          h("legend", {}, item.name + " " + item.version),
          h("span", {}, slots.get(item.slot)),
          h("span", { class: "help" }, item.origins.length ? "Declared connections to " + item.origins.join(", ") : "No external connections declared"),
          item.signInOrigin ? h("label", {}, h("input", {type: "checkbox", checked: item.signInEnabled ? "" : null,
            onchange: e => {
              identity.disabled = !e.target.checked;
              if (e.target.checked) item.signInEnabled = true;
              else {
                delete item.signInEnabled;
                setIdentity(false);
                identity.checked = false;
              }
            }}),
            "Allow sign-in on this site via " + item.signInOrigin + (item.signInPath ?? "/croptop/sign-in"),
            h("span", {class:"help"}, "Visitors choose whether to open the provider in a new tab. Publish to apply changes.")) : null,
          item.signInOrigin ? h("label", {}, identity, "Allow the provider dialog for identity and approvals",
            h("span", {class:"help"}, "Croptop remembers the public account across posts until reload. Visitors review each action with the provider.")) : null,
          item.signInOrigin ? h("label", {}, sharing, "Share the public account",
            h("span", {class:"help"}, "Only the public account is shared with other extensions on this site that have sharing enabled and use the same provider URL and message types.")) : null,
          item.storage ? h("span", { class: "help" }, item.storage === "local" ? "Saves data in visitors’ browsers across visits. Site scripts can read it." : "Remembers data until the page reloads.") : null,
          item.fields.map(field => h("label", {}, field.label, h("textarea", { rows: 2, oninput: e => { field.value = e.target.value; } }, field.value))),
          h("div", { class: "row" },
            h("button", { type: "button", class: "btn", disabled: i ? null : "", onclick: () => move(-1) }, "Up"),
            h("button", { type: "button", class: "btn", disabled: i + 1 < items.length ? null : "", onclick: () => move(1) }, "Down"),
            h("button", { type: "button", class: "btn", onclick: () => exportPackage(item) }, "Export"),
            h("button", { type: "button", class: "btn quiet danger", onclick: () => { items.splice(i, 1); render(); } }, "Remove")));
      }));
    }
    render();
    const picker = h("input", { type: "file", accept: ".json,application/json", onchange: async () => {
      const file = picker.files[0];
      if (!file) return;
      picker.disabled = true;
      try {
        if (file.size > maxBytes) throw new Error("Choose an extension file up to 128 KB.");
        const item = JSON.parse(await file.text());
        const text = value => typeof value === "string";
        if (!item || ![item.id, item.name, item.version, item.html].every(text) ||
            (item.storage !== undefined && !["memory", "local"].includes(item.storage)) || !slots.has(item.slot) || !Number.isInteger(item.height) ||
            !Array.isArray(item.origins) || !item.origins.every(text) ||
            Object.keys(item).some(key => !["id", "name", "version", "slot", "height", "html", "origins", "storage", "fields", "signInOrigin", "signInPath", "bridgeReviewType", "bridgeResultType"].includes(key)) ||
            (item.signInOrigin !== undefined && (!text(item.signInOrigin) || !item.signInOrigin.startsWith("https://") || !item.origins.includes(item.signInOrigin))) ||
            !Array.isArray(item.fields) || !item.fields.every(f => f && [f.key, f.label, f.value].every(text)))
          throw new Error("Choose a Croptop extension JSON file.");
        for (const name of [item.bridgeReviewType, item.bridgeResultType]) {
          if (name !== undefined && (!text(name) || name.length > 128 || !/^[a-z0-9][a-z0-9._-]*:[a-z0-9][a-z0-9._-]*$/.test(name)))
            throw new Error("Choose a provider message type like example:review.");
        }
        if (item.signInPath !== undefined) {
          const path = item.signInPath;
          if (!item.signInOrigin || !text(path) || path.length > 256 || !path.startsWith("/") ||
              /[^A-Za-z0-9._~/-]/.test(path) || path.includes("//") || path.split("/").some(part => part === "." || part === ".."))
            throw new Error("Choose a provider and a fixed sign-in path like /auth/start.");
        }
        if (items.some(other => other.id === item.id)) throw new Error("Remove the existing extension before adding it again.");
        items.push(item);
        render();
      } catch (error) {
        toast(error instanceof SyntaxError ? "Invalid extension JSON." : error.message, true);
      } finally {
        picker.disabled = false;
        picker.value = "";
      }
    }});
    return {
      panel: h("fieldset", { class: "extensions" }, h("legend", {}, "Extensions"),
        h("span", { class: "help" }, "Only install extensions you trust. The code and all settings become public when you publish. Never enter secrets."),
        list, h("label", {}, "Add extension", picker)),
      changes() {
        if (picker.disabled) throw new Error("Wait for the extension to finish loading.");
        return JSON.stringify(items) === initial ? {} : { croptopExtensions: items };
      },
    };
  }

  views.settings = async (id) => {
    const site = siteById(id); if (!site) return views.home();
    const m = $("#main");
    const [tmpl, settings, gateways] = await Promise.all([template(), api("GET", `/v0/croptop/sites/${id}/settings`), api("GET", "/v0/croptop/gateways")]);
    const extensions = extensionEditor(site.croptopExtensions);
    const appearance = h("div", {class:"site-colors"});
    // Pause Money settings without changing saved shop values.
    const showMoney = false;
    const basic = h("fieldset", {}, h("legend", {}, "Shop"));
    basic.append(h("button", { type: "button", class: "btn", onclick: async (e) => {
      e.target.disabled = true;
      const popup = window.open("about:blank", "_blank");
      if (popup) popup.opener = null;
      try {
        const response = await fetch(`/v0/croptop/sites/${id}/shop`, { method: "POST", headers: { "X-Croptop-Shop": "1" } });
        if (!response.ok) throw new Error(await response.text());
        const result = await response.json();
        if (!result.url.startsWith("/shop#")) throw new Error("Invalid shop URL");
        if (popup) popup.location = result.url;
        else toast("Allow popups, then open shop creation again.", true);
      } catch (error) { popup?.close(); toast(error.message, true); }
      finally { e.target.disabled = false; }
    }}, "Create shop"), h("p", { class: "help" }, "Or enter an existing shop and set up its posting permissions below."));
    const advanced = h("fieldset", {}, h("legend", {}, "Advanced"));
    const colors = ["backgroundColor", "foregroundColor", "highlightColor"];
    const keys = Object.keys(tmpl.settings || {}).filter(k =>
      showMoney || !(k === "curatorAddress" || k === "collectionCategory" || k.endsWith("CollectionAddress"))
    ).sort((a, b) => {
      const ai = colors.indexOf(a), bi = colors.indexOf(b);
      if (ai >= 0 || bi >= 0) return (ai < 0 ? colors.length : ai) - (bi < 0 ? colors.length : bi);
      return a.localeCompare(b);
    });
    for (const k of keys) {
      const s = tmpl.settings[k];
      if (colors.includes(k)) {
        const label = {backgroundColor:"Background color", foregroundColor:"Foreground color", highlightColor:"Link color"}[k];
        const fallback = k === "backgroundColor" ? "#ffffff" : k === "foregroundColor" ? "#000000" : "#f056c1";
        const expand = value => /^#[0-9a-f]{3}$/i.test(value) ? "#" + value.slice(1).split("").map(c => c + c).join("") : value;
        const text = h("input", { type: "text", name: "ts:" + k, value: settings[k] ?? "", placeholder: "Light or dark", pattern: "#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?", "aria-label": label + " hex value" });
        const picker = h("input", { type: "color", value: expand(settings[k] || fallback), "aria-label": label, oninput: e => { text.value = e.target.value; } });
        text.addEventListener("input", () => { if (text.validity.valid) picker.value = expand(text.value || fallback); });
        appearance.append(h("label", {}, label, h("span", { class: "row" }, picker, text), k === "backgroundColor" ? h("span", { class: "help" }, "Leave background and foreground blank to use the template’s light and dark themes. Your site opens in light, and visitors can switch to dark with the theme button.") : null));
      } else {
        (s.advanced || !showMoney ? advanced : basic).append(h("label", {}, s.name || k, h("input", { type: "text", name: "ts:" + k, value: settings[k] ?? "" }), s.description ? h("span", { class: "help" }, s.description) : null));

      }
    }
    const setupFamily = h("select", {"aria-label":"Posting setup networks"}, h("option", {value:"production"}, "Production"), h("option", {value:"testnet"}, "Testnets"));
    basic.append(setupFamily, h("button", {type:"button",class:"btn",onclick:async e => {
      const targets = {};
      for (const k of keys.filter(k => k.endsWith("CollectionAddress") && /sepolia|testnet/i.test(k) === (setupFamily.value === "testnet"))) {
        const hook = (basic.querySelector(`[name="ts:${k}"]`) || advanced.querySelector(`[name="ts:${k}"]`))?.value.trim();
        if (hook) targets[k] = hook;
      }
      const category = basic.querySelector('[name="ts:collectionCategory"]')?.value.trim() || String(settings.collectionCategory || "1");
      const popup = window.open("about:blank", "_blank"); if (popup) popup.opener = null;
      e.target.disabled = true;
      try {
        const response = await fetch(`/v0/croptop/sites/${id}/shop-setup`, {method:"POST",headers:{"Content-Type":"application/json","X-Croptop-Shop":"1"},body:JSON.stringify({targets,category})});
        if (!response.ok) throw new Error(await response.text());
        const result = await response.json();
        if (!result.url.startsWith("/shop-setup#") && !result.url.startsWith("/shop-connect#")) throw new Error("Invalid shop URL");
        if (popup) popup.location = result.url; else toast("Allow popups, then open shop setup again.",true);
      } catch(error) {popup?.close();toast(error.message,true);} finally {e.target.disabled=false;}
    }}, "Set up posting"));
    if (keys.includes("backgroundColor") || keys.includes("foregroundColor")) {
      const preview = h("div", { class: "color-previews" });
      const swatch = (title, bg, fg, hot) => {
        const link = h("span", {}, "Link");
        link.style.color = hot || "#f056c1";
        const sample = h("div", { "aria-label": title + " color preview" }, title, link);
        sample.style.backgroundColor = bg;
        sample.style.color = fg;
        return sample;
      };
      const contrast = hex => {
        const [r,g,b] = hex.slice(1).match(/.{2}/g).map(c => {
          const v = parseInt(c, 16) / 255;
          return v <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4;
        });
        return .2126*r + .7152*g + .0722*b > .179 ? "#000000" : "#ffffff";
      };
      const repaint = () => {
        const [bg, fg, hot] = colors.map(key => {
          const field = $(`[name="ts:${key}"]`, appearance);
          return field?.value && field.validity.valid ? $("input[type=color]", field.parentNode).value : "";
        });
        if (bg || fg) preview.replaceChildren(swatch("Your site", bg || contrast(fg), fg || contrast(bg), hot));
        else preview.replaceChildren(swatch("Light", "#faf9f6", "#1c1b18", hot), swatch("Dark", "#161615", "#e6e3dc", hot));
      };
      appearance.append(preview);
      appearance.addEventListener("input", repaint);
      repaint();
    }
    const panels = {};
    const tabButtons = {};
    const selectTab = (name, focus = false) => {
      for (const [key, panel] of Object.entries(panels)) {
        panel.hidden = key !== name;
        tabButtons[key].setAttribute("aria-selected", key === name ? "true" : "false");
        tabButtons[key].tabIndex = key === name ? 0 : -1;
      }
      if (name === "Contributors" && !panels.Contributors.childElementCount) loadContributors();
      if (focus) tabButtons[name].focus();
    };
    const tabs = h("div", { class: "settings-tabs", role: "tablist", "aria-label": "Site settings" });
    for (const name of ["Site", "Access", "Mobile", "Money", "Contributors", "Advanced"]) {
      if (name === "Money" && !showMoney) continue;
      panels[name] = h("div", { class: "settings-panel", role: "tabpanel", id: `settings-${name.toLowerCase()}`, "aria-labelledby": `tab-${name.toLowerCase()}`, hidden: name === "Site" ? null : "" });
      tabButtons[name] = h("button", { type: "button", role: "tab", id: `tab-${name.toLowerCase()}`, "aria-controls": panels[name].id, "aria-selected": name === "Site" ? "true" : "false", tabindex: name === "Site" ? "0" : "-1", onclick: () => selectTab(name), onkeydown: e => {
        const names = Object.keys(panels), index = names.indexOf(name);
        const next = e.key === "ArrowRight" ? names[(index + 1) % names.length] : e.key === "ArrowLeft" ? names[(index + names.length - 1) % names.length] : e.key === "Home" ? names[0] : e.key === "End" ? names[names.length - 1] : null;
        if (next) { e.preventDefault(); selectTab(next, true); }
      } }, name);
      tabs.append(tabButtons[name]);
    }
    const useHost = h("input", { type: "checkbox", name: "storage", checked: site.croptopStorage === "hosted" ? "" : null, style: "width:auto" });
    const hostInput = h("input", { type: "text", name: "host", value: site.croptopHost || "", placeholder: "https://crop.top" });
    const storageLabel = h("span");
    const storageHelp = h("p", { class: "help" });
    const nameHelp = h("span", { class: "help" });
    const claim = h("button", { class: "btn", type: "button", onclick: async (e) => {
      const btn = e.target; btn.disabled = true;
      try {
        if (site.croptopStorage !== "hosted" || !useHost.checked || hostInput.value !== (site.croptopHost || "")) throw new Error("Save your hosting choice before claiming a name.");
        const r = await api("POST", `/v0/croptop/sites/${id}/name`, { name: $("[name=cropname]", form).value });
        await loadSites(); toast(`Claimed ${r.croptopName}. Publish to push the site there.`);
      } catch (err) { toast(err.message, true); } finally { updateStorage(); }
    } }, "Claim");
    const updateStorage = () => {
      const host = hostInput.value.trim();
      let customHost = !!host;
      try { customHost = new URL(host || "https://crop.top").hostname !== "crop.top"; } catch { /* Show the typed custom address; the API validates it when saved. */ }
      storageLabel.textContent = customHost ? "Use a reliable host" : "Use crop.top";
      storageHelp.textContent = customHost ? `Publishing sends a copy to ${host} instead of crop.top. Your chosen host can keep your site online while this computer is off and serve your content on the web.` : "Opt in to crop.top as a reliable, fast peer. Publishing sends it a copy so your site can stay online while this computer is off, and crop.top can serve your content on the web.";
      const ready = site.croptopStorage === "hosted" && useHost.checked && hostInput.value === (site.croptopHost || "");
      claim.disabled = !ready;
      nameHelp.replaceChildren(ready ? "First come, one name per site. Save and publish to update the site's links." : "To claim a name, enable hosting above and save settings.");
    };
    useHost.addEventListener("change", updateStorage);
    hostInput.addEventListener("input", updateStorage);
    updateStorage();
    const save = h("button", { class: "settings-icon", type: "submit", "aria-label": "Save settings", title: "Save settings" }, "✓");
    const send = h("button", { class: "btn hot", type: "submit" }, "Save & publish");
    const close = h("a", { class: "settings-icon", href: `#/site/${id}`, "aria-label": "Cancel", title: "Cancel" }, "×");
    const form = h("form", { class: "mac-sheet site-settings", onsubmit: async (e) => {
      e.preventDefault();
      if (save.disabled) return;
      save.disabled = send.disabled = true;
      try {
        const tags = {}; for (const t of $("[name=tags]", form).value.split(",").map((x) => x.trim()).filter(Boolean)) tags[t] = site.tags?.[t] || t;
        await api("PUT", `/v0/croptop/sites/${id}`, {
          name: $("[name=name]", form).value, about: $("[name=about]", form).value, domain: $("[name=domain]", form).value, tags,
          gateway: $("[name=gateway]", form).value,
          storage: useHost.checked ? "hosted" : "p2p",
          host: $("[name=host]", form).value,
          custom: { ...extensions.changes(), customCodeHead: $("[name=customCodeHead]", form).value, customCodeHeadEnabled: !!$("[name=customCodeHead]", form).value.trim(),
                    customCodeBodyEnd: $("[name=customCodeBodyEnd]", form).value, customCodeBodyEndEnabled: !!$("[name=customCodeBodyEnd]", form).value.trim(),
                    doNotIndex: $("[name=doNotIndex]", form).checked },
        });
        const ts = {}; for (const k of keys) { const value = $(`[name="ts:${k}"]`, form).value; if (value !== String(settings[k] ?? "")) ts[k] = value; }
        await api("PATCH", `/v0/croptop/sites/${id}/settings`, ts);
        const avatar = $("[name=avatar]", form).files[0];
        if (avatar) { const fd = new FormData(); fd.set("avatar", avatar); await api("POST", `/v0/planets/my/${id}`, fd, true); }
        await loadSites();
        if (e.submitter === send) await publish(siteById(id));
        else toast("Settings saved. Publish to apply them on IPFS.");
        location.hash = `#/site/${id}`;
      } catch (err) { toast(err.message, true); save.disabled = send.disabled = false; }
    }},
      h("div", {class:"settings-top"},
        h("div", {}, h("h2", {}, "Site settings"), h("div", {class:"help"}, site.name)),
        h("div", {class:"row"}, close, save, send)),
      tabs, ...Object.values(panels));
    const logo = h("div", {class:"settings-logo"}, avatar(site));
    const file = h("input", {type:"file", hidden:"", name:"avatar", accept:"image/png,image/jpeg,image/gif"});
    const remove = h("button", {type:"button", class:"settings-link", hidden:"", onclick: () => {
      file.value = "";
      logo.replaceChildren(avatar(site));
      remove.hidden = true;
    }}, "Remove selection");
    file.addEventListener("change", () => {
      const image = file.files[0];
      if (!image) return remove.click();
      const url = URL.createObjectURL(image);
      const release = () => URL.revokeObjectURL(url);
      logo.replaceChildren(h("img", {src:url, alt:"Selected logo", onload: release, onerror: release}));
      remove.hidden = false;
    });
    panels.Site.append(
      h("label", {}, "Site name", h("input", { type:"text", name:"name", value:site.name, placeholder:"Your site’s name" })),
      h("label", {}, "About", h("textarea", {name:"about"}, site.about || ""), h("span", {class:"help"}, "A short introduction to your site.")),
      h("div", {class:"logo-picker"}, h("strong", {}, "Logo"), h("div", {class:"row"}, logo,
        h("div", {}, file, h("button", {type:"button", class:"btn", onclick: () => file.click()}, "Choose image…"), remove, h("div", {class:"help"}, "PNG, JPEG or GIF. Optional.")))),
      appearance);
    panels.Mobile.append(h("div", {}, h("a", { class:"btn", href:`/mobile-connect#${id}`, target:"_blank", rel:"noopener" }, "Connect phone")));
    const sourceURL = `/v0/croptop/sites/${id}/collaboration`;
    const sources = h("textarea", {rows:4});
    const addSites = h("button", {type:"button", class:"btn", disabled:"", onclick: () => loadContributors("/sources")}, "Add sites");
    sources.oninput = () => { addSites.disabled = !sources.value.trim(); };
    const addForm = h("div", {hidden:""},
      h("label", {}, "Sites", sources, h("span", {class:"help"}, "One ENS name or IPNS address per line.")),
      h("div", {class:"row"}, addSites, h("button", {type:"button", class:"btn", onclick: () => { addForm.hidden = true; sourceActions.hidden = false; }}, "Cancel")));
    const refresh = h("button", {type:"button", class:"btn", onclick: () => loadContributors("/refresh")}, "Refresh");
    const sourceActions = h("div", {class:"row"}, h("button", {type:"button", class:"btn", onclick: () => {
      sourceActions.hidden = true; addForm.hidden = false; sources.focus();
    }}, "Add sites"), refresh);
    async function loadContributors(path = "") {
      const panel = panels.Contributors;
      if (panel.inert) return;
      panel.inert = true;
      try {
        const names = sources.value.split("\n").map(s => s.trim()).filter(Boolean);
        const result = await api(path ? "POST" : "GET", sourceURL + path, path === "/sources" ? {names} : undefined);
        const rows = (result.contributors || []).map(c => h("div", {class:"row"},
          h("img", {width:40, height:40, alt:"", src:sourceURL + "/sources/" + encodeURIComponent(c.ipns) + "/avatar", onerror:e => e.target.remove()}),
          c.name && c.name !== c.ipns ? c.name : c.ipns.slice(0,14) + "…",
          result.errors?.[c.ipns] ? h("span", {class:"help"}, "Couldn’t refresh this source. Its previous posts are still here.") : null));
        refresh.hidden = !rows.length;
        addForm.hidden = true; sourceActions.hidden = false;
        sources.value = ""; addSites.disabled = true;
        panel.replaceChildren(...rows, rows.length ? "" : h("span", {class:"help"}, "Nothing yet."), sourceActions, addForm);
      } catch (error) { toast(error.message, true); }
      finally { panel.inert = false; }
    }
    panels.Access.append(h("div", {class:"access-fields"},
        h("div", {}, h("strong", {}, "Site address"), h("div", {}, h("code", {}, "ipns://" + site.ipns))),
        h("strong", {}, "Peer-to-peer storage"),
        h("p", { class: "help" }, "All sites start with peer-to-peer (P2P) storage. This computer stores and shares your content on IPFS. How fast your site loads online, and whether it loads at all, depends on how reliable its peers are. With no other reliable peer, visitors can reach it only while Croptop is running and this computer is online, and it may load slowly."),
        h("label", { class: "row" }, useHost, storageLabel), storageHelp,
        h("details", {}, h("summary", {}, "Use a custom host"),
          h("label", {}, "Host", hostInput, h("span", { class: "help" }, "Optional. With hosting enabled, a custom host receives your content instead of crop.top. Leave empty to use crop.top. This address is remembered when you switch back to P2P."))),
        h("label", {}, "Free name on the host", h("div", { class: "row" }, h("input", { type: "text", name: "cropname", value: site.croptopName || "", placeholder: "yoursite", style: "flex:1" }),
          claim), nameHelp),
        h("label", {}, "Gateway", h("select", { name: "gateway" }, ...gateways.map((g) => h("option", { value: g.Key, selected: (site.croptopGateway || "crop.top") === g.Key ? "" : null }, g.Name))), h("span", { class: "help" }, "Where links to your site point, written into its absolute links. crop.top is used only while hosting is enabled above; P2P sites use a public IPFS gateway instead.")),
        h("label", {}, "ENS domain", h("input", { type: "text", name: "domain", value: site.domain || "", placeholder: "yoursite.eth" }), h("span", { class: "help" }, "Point the domain's content hash at ", h("code", {}, "ipns://" + site.ipns), " once, then every publish updates it."))));
    if (showMoney) panels.Money.append(basic);
    panels.Advanced.append(
      h("div", {}, h("label", { class: "row" }, h("input", { type: "checkbox", name: "doNotIndex", checked: site.doNotIndex ? "" : null }), "Ask search engines not to list this site"),
        h("span", {class:"help"}, "This is a request to search engines. It does not make the site private.")),
      extensions.panel,
      h("details", {}, h("summary", {}, "Custom website code"),
        h("label", {}, "Page head", h("textarea", { name: "customCodeHead" }, site.customCodeHead || "")),
        h("label", {}, "End of page", h("textarea", { name: "customCodeBodyEnd" }, site.customCodeBodyEnd || ""),
          h("span", {class:"help"}, "Runs once per page load. Posts open without a new page load, so for anything per post, listen for the croptop:navigate event and fill event.detail.container."))),
      h("div", {class:"row"}, h("a", {class:"btn", href:`#/site/${id}/template`}, "Template"), h("a", {class:"btn", href:`/${id}/`, target:"_blank", rel:"noopener"}, "Preview")),
      h("label", {}, "Tags", h("input", { type: "text", name: "tags", value: Object.keys(site.tags || {}).join(", ") }), h("span", { class: "help" }, "Tags offered in the site's filter bar.")), advanced);
    bindSaveShortcut(form, save, send);
    form.addEventListener("invalid", e => {
      const panel = e.target.closest(".settings-panel");
      if (panel) selectTab(Object.keys(panels).find(name => panels[name] === panel));
    }, true);

    const refreshShop = async () => {
      if (!form.isConnected) return;
      try {
        const remote = await api("GET", `/v0/croptop/sites/${id}/settings`);
        let changed = false;
        for (const key of keys.filter(k => k.endsWith("CollectionAddress") || k === "collectionCategory")) {
          if (String(remote[key] ?? "") === String(settings[key] ?? "")) continue;
          const input = $(`[name="ts:${key}"]`, form);
          if (input.value === String(settings[key] ?? "")) input.value = remote[key] ?? "";
          settings[key] = remote[key]; changed = true;
        }
        if (changed) { await loadSites(); toast("Shop settings updated. Publish when you’re ready."); }
      } catch { /* Keep unsaved edits during a temporary node outage. */ }
      if (form.isConnected) setTimeout(refreshShop, 5000);
    };
    if (showMoney) setTimeout(refreshShop, 5000);

    const keyBox = h("textarea", { class: "pem", readonly: "", hidden: "" });
    const exportKey = async download => {
      try {
        const response = await fetch(`/v0/croptop/sites/${id}/key`, { headers: consoleHeaders });
        if (!response.ok) throw new Error((await response.json()).error);
        if (download) {
          downloadBlob(await response.blob(), `${site.name}.pem`);
        } else {
          keyBox.value = await response.text();
          keyBox.hidden = false;
          keyBox.select();
        }
      } catch (err) { toast(err.message, true); }
    };
    const keySection = h("fieldset", {}, h("legend", {}, "Move to another machine"),
      h("p", { style: "margin:0" }, "This file contains both private keys in plain text. Anyone with it can publish. Save an encrypted copy. If you lose either key, you cannot move the site. On another computer, choose Adopt a site and paste the full file with ", h("code", {}, site.ipns), "."),
      h("div", { class: "row" },
        h("button", { class: "btn", type: "button", onclick: () => exportKey(false) }, "Show key"),
        h("button", { class: "btn quiet", type: "button", onclick: async () => { if (!keyBox.value) return; await navigator.clipboard.writeText(keyBox.value); toast("Key copied"); } }, "Copy"),
        h("button", { class: "btn quiet", type: "button", onclick: () => exportKey(true) }, "Download")),
      keyBox,
      h("div", { class: "row" }, h("button", { class: "btn quiet", type: "button", onclick: () => sync(site) }, "Sync from network"), h("span", { class: "help" }, "Posts published from another machine come in by themselves; this pulls them now, then publishes from here.")));

    const danger = h("fieldset", {class:"settings-danger"}, h("legend", {}, "Danger zone"),
      h("div", { class: "row" }, h("button", { class: "btn quiet danger", type: "button", onclick: async () => {
        if (prompt(`Type the site name to delete it from this machine:\n${site.name}`) !== site.name) return;
        await api("DELETE", `/v0/planets/my/${id}`); await loadSites(); toast("Site deleted from this machine"); location.hash = "#/";
      }}, "Delete site from this machine"), h("span", { class: "help" }, "Copies on IPFS stay reachable until they expire. The key is deleted too, so export it first.")));

    const destination = h("select", {}, h("option", {value: ""}, "Choose an existing published site"),
      state.sites.filter(s => s.ipns && s.ipns !== site.ipns && !s.archived)
        .map(s => h("option", {value: s.ipns}, s.name + " (" + s.ipns + ")")));
    const prepareENS = h("input", {type: "checkbox"});
    const moveResult = h("div", {class: "help"});
    const move = h("fieldset", {}, h("legend", {}, "Move this site"),
      h("p", {class: "help"}, "This permanently redirects the old address. Publish both sites first. Posts are not copied. Save encrypted copies of both sites’ key backups before moving."),
      destination,
      /\.eth$/i.test(site.domain || "") ? h("label", {}, prepareENS, " Prepare an unsigned ENS update for review in your wallet") : "",
      moveResult,
      h("button", {class: "btn danger", type: "button", onclick: async event => {
        const to = destination.value;
        if (!to || !confirm(`Permanently move ${site.name} to ipns://${to}? Only continue if you have backed up both key pairs. This cannot be undone.`)) return;
        const button = event.currentTarget;
        button.disabled = true;
        try {
          const result = await api("POST", `/v0/croptop/sites/${id}/move`, { from: site.ipns, to, backedUp: true, prepareENS: prepareENS.checked });
          if (result.ens) moveResult.replaceChildren("Review the resolver address and calldata before signing. No transaction has been submitted.", h("textarea", {readonly: true, rows: 8}, JSON.stringify(result.ens, null, 2)));
          if (result.ensError) moveResult.textContent = "Site moved. ENS preparation failed. " + result.ensError;
          toast("Site moved. Update any ENS contenthash in your wallet.");
          await loadSites();
        } catch (e) { button.disabled = false; toast(e.message, true); }
      }}, "Move this site"));
    panels.Advanced.append(keySection, move, danger);
    m.replaceChildren(form);
  };

  views.template = async (id) => {
    const site = siteById(id); if (!site) return views.home();
    const m = $("#main");
    const [info, installed] = await Promise.all([api("GET", `/v0/croptop/sites/${id}/template`), api("GET", "/v0/croptop/templates")]);
    const forked = info.choice.forked;
    const preview = h("iframe", { class: "preview", src: `/${id}/?t=${Date.now()}`, title: "Preview" });
    const reload = () => { preview.src = `/${id}/?t=${Date.now()}`; };
    const editor = h("textarea", { class: "code", spellcheck: "false", disabled: forked ? null : "" });
    let current = "";
    const fileList = h("div", { class: "filelist" });
    const openFile = async (p) => {
      current = p;
      for (const a of fileList.querySelectorAll("a")) a.classList.toggle("current", a.dataset.p === p);
      const r = await fetch(`/v0/croptop/sites/${id}/template/file?path=${encodeURIComponent(p)}`);
      editor.value = await r.text();
    };
    for (const f of info.editable) fileList.append(h("a", { href: "#", "data-p": f, onclick: (e) => { e.preventDefault(); openFile(f); } }, f));
    const save = h("button", { class: "btn hot", disabled: forked ? null : "", onclick: async () => {
      if (!current) return;
      save.disabled = true; save.textContent = "Saving…";
      try {
        const r = await fetch(`/v0/croptop/sites/${id}/template/file?path=${encodeURIComponent(current)}`, { headers: consoleHeaders, method: "PUT", body: editor.value });
        if (!r.ok) throw new Error((await r.json()).error);
        toast("Saved and re-rendered"); reload();
      } catch (err) { toast(err.message, true); }
      save.disabled = false; save.textContent = "Save";
    }}, "Save");
    editor.addEventListener("keydown", (e) => { if ((e.metaKey || e.ctrlKey) && e.key === "s") { e.preventDefault(); save.click(); } });

    const sourceText = info.source === "missing-fork" ? "Your fork is missing. Restore the template folder or reset the fork to resume publishing" : info.source === "fork" ? "Forked copy, edits are yours" : info.source === "default" ? "Built-in Croptop template" : "Installed template " + info.choice.cid.slice(0, 16) + "…";
    const actions = h("div", { class: "actions" });
    const updates = h("div", { class: "updates", hidden: "" });
    if (!forked) {
      actions.append(h("button", { class: "btn", onclick: async () => {
        await api("POST", `/v0/croptop/sites/${id}/template/fork`); toast("Forked. Edit any file and save."); route();
      }}, "Fork to edit"));
    } else {
      actions.append(h("button", { class: "btn quiet danger", onclick: async () => {
        if (!confirm("Discard your edits and go back to the original template?")) return;
        await api("POST", `/v0/croptop/sites/${id}/template/reset`); toast("Reset"); route();
      }}, "Reset to original"));
      // ask what upstream (the built-in template or the ENS/IPNS source) has changed since the fork
      api("GET", `/v0/croptop/sites/${id}/template/upstream`).then((st) => {
        if (!st.changed || !st.changed.length) return;
        const take = async (paths) => {
          for (const p of paths) await api("POST", `/v0/croptop/sites/${id}/template/upstream/take?path=${encodeURIComponent(p)}`);
          toast(`Updated ${paths.length} file${paths.length === 1 ? "" : "s"}`); route();
        };
        const safe = st.changed.filter((p) => !st.edited.includes(p));
        const rows = st.changed.map((p) => h("div", { class: "row upd" },
          h("code", {}, p),
          st.edited.includes(p) ? h("span", { class: "help warn" }, "you edited this file; taking theirs replaces your version") : h("span", { class: "help" }, "not edited by you"),
          h("button", { class: "btn quiet small", onclick: () => take([p]) }, "Take theirs")));
        updates.replaceChildren(
          h("b", {}, `${st.upstream === "built-in" ? "The built-in template" : st.upstream} has ${st.changed.length} updated file${st.changed.length === 1 ? "" : "s"} since you forked.`),
          ...rows,
          h("div", { class: "row" }, safe.length ? h("button", { class: "btn", onclick: () => take(safe) }, `Take all ${safe.length} you did not edit`) : null));
        updates.hidden = false;
      }).catch(() => {});
    }
    const choose = h("select", { onchange: async (e) => {
      await api("PUT", `/v0/croptop/sites/${id}/template`, { cid: e.target.value }); toast("Template changed"); route();
    }}, ...installed.map((t) => h("option", { value: t.cid, selected: (info.choice.cid || "") === t.cid ? "" : null }, `${t.name} ${t.version}` + (t.default ? " (built in)" : ` ${t.cid.slice(0, 10)}…`))));
    const installBox = h("input", { type: "text", placeholder: "Install by CID or ENS name" });
    const installBtn = h("button", { class: "btn quiet", onclick: async () => {
      installBtn.disabled = true;
      try { const t = await api("POST", "/v0/croptop/templates", { name: installBox.value.trim() }); toast(`Installed ${t.name} ${t.version}`); route(); }
      catch (err) { toast(err.message, true); installBtn.disabled = false; }
    }}, "Install");

    m.replaceChildren(...[
      h("div", { class: "head" }, h("div", {}, h("h1", {}, "Template"), h("p", {}, `${site.name}. ${sourceText}.`)), actions),
      h("div", { class: "row", style: "margin-bottom:14px" }, h("label", { class: "inline" }, "Using ", choose), installBox, installBtn),
      updates,
      forked ? null : h("p", { class: "help" }, "Fork to edit any file. The preview updates on every save. Reset brings the original back."),
      h("div", { class: "tpl" }, fileList, h("div", {}, editor, h("div", { class: "row", style: "margin-top:8px" }, save, h("span", { class: "help" }, "Cmd/Ctrl+S saves"))), preview),
    ].filter(Boolean));
    if (info.editable.length) openFile(info.editable.includes("assets/style.css") ? "assets/style.css" : info.editable[0]);
  };

  /* ---------- router ---------- */
  // The main pane wears the site's own colors; everything else keeps the app palette.
  const paint = async (siteId) => {
    let bg = "", fg = "", postViewMode;
    if (siteId) try { ({ backgroundColor: bg = "", foregroundColor: fg = "", postViewMode } = await api("GET", `/v0/croptop/sites/${siteId}/settings`)); } catch (e) {}
    if (siteId && location.hash.split("?")[0] !== "#/site/" + siteId) return;
    $("#app").style.setProperty("--paper", bg || "");
    $("#app").style.setProperty("--ink", fg || "");
    return postViewMode;
  };
  const route = async () => {
    const [path, query = ""] = location.hash.replace(/^#\/?/, "").split("?");
    const parts = path.split("/").filter(Boolean);
    const q = new URLSearchParams(query);
    renderRail();
    gridObserver?.disconnect();
    window.onmessage = null;
    const viewMode = paint(parts[0] === "site" && !parts[2] && parts[1]);
    try {
      if (!parts.length) return views.home();
      if (parts[0] === "new") return views.new();
      if (parts[0] === "adopt") return views.adopt();
      if (parts[0] === "follow") return views.follow(parts.length === 2 ? parts[1] : "");
      if (parts[0] === "quick" && parts[1]) return views.quick(parts[1]);
      if (parts[0] === "f" && parts[1]) return views.followed(parts[1]);
      if (parts[0] === "site" && parts[1]) {
        if (parts[2] === "post" && parts[3]) return views.post(parts[1], parts[3], q);
        if (parts[2] === "settings") return views.settings(parts[1]);
        if (parts[2] === "template") return views.template(parts[1]);
        return views.site(parts[1], q, viewMode);
      }
      return views.home();
    } catch (err) { toast(err.message, true); }
  };
  window.addEventListener("hashchange", () => {
    menu.setAttribute("aria-expanded", "false");
    window.scrollTo(0, 0);
    route();
  });
  (async () => { await loadStatus(); await loadSites(); route(); setInterval(loadStatus, 15000); })();
})();
