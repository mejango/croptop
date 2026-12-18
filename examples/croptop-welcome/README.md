# Croptop welcome posts

Thirteen editable posts for croptop.eth. `manifest.json` maps their stable post IDs and display order. `apply.py` preserves the site's pins and settings.

`build.py` generates each `posts/<name>/post.html` and `preview.js`. `welcome.js` is a classic script so it can mount again when a feed modal reopens. CSS is scoped to `.ct-welcome`. Every post attaches its HTML, the script, and a feed preview. The playgrounds have no dependencies. Embeds reads a remote manifest and loads the approved external website; the other examples run locally.

The Custom post is a playable eight-step rhythm machine; the Embeds post loads IPFS Docs when its manifest and framing policy permit Croptop; the network is explicitly an illustration. Motion respects reduced-motion preferences and hidden tabs.

Publishing data lives in `~/Library/Application Support/croptop/sites/DFF00C4E-05B8-4DD3-8CF4-95DF628F4C95/`. The tagline and existing post URLs are preserved. Original media remains on disk, even where it is no longer the post cover.

`site-head.html` is the site’s custom head: it makes feed cards fill the width on mobile, overriding the template’s desktop percentage widths.

Preview code is embedded in each post so it updates with the content, avoiding stale cached `preview.js` modules. The downloadable preview remains attached. The playground script URL includes its content hash.

Each post ends with one Source download. `source.html` includes the post markup, scoped styles, and playground JavaScript in a standalone HTML page (external embeds require a network connection). Preview controls adjust layout, rhythm and tempo, garden generation, and peer count without opening the post. FAQ answers remain visible.

Every card and post shows one 19th-century photograph from the Cleveland Museum of Art Open Access collection (CC0), cropped by the card's top edge and credited on the post. `photo/picked.json` lists them; `python3 photos.py photo/picked.json <print-size dir>` tones them alike into `photo/` and makes the Video (Muybridge, "Dread" trotting) and Film (Marey, herons) clips in `media/`. The photograph is the interaction where a card has one: Custom's beat steps are tiles of it, Bots turns it into a kaleidoscope whose petal count the slider sets, and Peers draws every peer as a copy of it. `drawing.js` draws the peer network.

`rhythm.js` provides the shared Web Audio sequencer for the Custom preview and full post: 40–200 BPM, paired-step swing, and three tracks with drum, percussion, and melodic instrument choices. Bots offers eight copyable journey prompts through `bots.js`. Embeds' full post checks the remote opt-in before replacing a link preview with a live iframe. `download/build.py` builds the separate Get Croptop download cards. `branding/scissors.png` is the original Croptop site logo.

`content/technical.html` holds the Documents writing sample. `content/embeds.html` holds the external website example.

`embeds.js` reads the experimental Croptop entry in a remote site’s root manifest. The Embeds post uses IPFS Docs and keeps an open-site link when embedding is unavailable. See [embed-doc.md](embed-doc.md) for the opt-in format and browser policy. The Basics post also offers a copiable troubleshooting prompt for your bot.

`apply.py <data-dir>` writes the built posts into a Croptop data folder, including Start's download section and Get Croptop. It does not render or publish. Run it on a copy first.

The original commerce code and copy remain [commented out](commerce-disabled.md) outside the build.

Extensions uses the archived Seven Dials photograph and runs both bundled offline examples in sandboxed frames. Visitors can toggle each widget or swap their positions without changing the site. Bots and Extensions share the guide and package files in `../extensions`. Building the guide uses Node and the bundled Markdown renderer. The first application adds the Extensions post between Embeds and Bots without changing existing pins.
