// Run from examples/croptop-welcome with Playwright and Chromium installed.
// Pass the published site directory. Only the temporary fixture is modified.
const { chromium } = require('playwright'),
  fs = require('node:fs'),
  assert = require('node:assert/strict');
const { resolve, join } = require('node:path');
const { execFileSync } = require('node:child_process');
const pub = resolve(process.argv[2]);
const planet = JSON.parse(fs.readFileSync(join(pub, 'planet.json')));
const site = 'DFF00C4E-05B8-4DD3-8CF4-95DF628F4C95';
assert.equal(planet.id, site);
const d = fs.mkdtempSync(join(require('node:os').tmpdir(), 'welcome-test-'));
const out = process.argv[3] || d;
const local = join(d, 'sites', site, 'Articles');
function stage() {
  fs.mkdirSync(local, { recursive: true });
  fs.writeFileSync(join(local, '../templateSettings.json'), '{}');
  const download = { id: '9E6717AF-A8EF-4475-8FC8-CB3BC64E7846', title: 'Downloads', content: '' };
  for (const [i, post] of [...planet.articles, download].entries()) {
    assert.match(post.id, /^[A-F0-9-]{36}$/i);
    fs.mkdirSync(join(local, post.id), { recursive: true });
    fs.writeFileSync(join(local, post.id + '.json'), JSON.stringify({ ...post, pinned: 100 - i }));
  }
  const apply = () => execFileSync('python3', ['apply.py', d], { encoding: 'utf8' });
  apply();
  const bundle = join(local, require('../manifest.json')[0].id, 'welcome.js');
  fs.writeFileSync(bundle, 'stale');
  apply();
  assert.deepEqual(fs.readFileSync(bundle), fs.readFileSync('welcome.js'));
  assert.equal(apply(), '');
  for (const post of planet.articles) {
    post.content = JSON.parse(fs.readFileSync(join(local, post.id + '.json'))).content;
    delete post.contentRendered;
  }
  fs.writeFileSync(join(d, 'planet.json'), JSON.stringify(planet));
}
(async () => {
  const browser = await chromium.launch({ args: ['--use-mock-keychain', '--password-store=basic'] });
  try {
    stage();
    const p = await browser.newPage({
      viewport: { width: 1200, height: 880 },
      reducedMotion: 'reduce',
      hasTouch: true,
    });
    p.setDefaultTimeout(4500);
    const errors = [];
    p.on('pageerror', (e) => {
      errors.push(e.message);
      console.log(e.message.slice(0, 120));
    });
    await p.route('**/*', (r) => {
      const u = new URL(r.request().url());
      if (u.hostname !== 'crop.top') return r.abort();
      const path = decodeURIComponent(u.pathname === '/' ? '/index.html' : u.pathname);
      if (path.includes('..')) return r.abort();
      for (const file of [path === '/planet.json' ? d + path : '', local + path, pub + path]) {
        if (file && fs.existsSync(file) && fs.statSync(file).isFile()) return r.fulfill({ path: file });
      }
      return r.fulfill({ status: 404, body: '' });
    });
    await p.goto('https://crop.top/');
    const card = (k) => p.locator('#post-frames-container [data-preview="' + k + '"]').first();
    const close = async () => {
      await p.locator('#post-modal .exit-button').first().click();
      await p.locator('#post-modal').waitFor({ state: 'hidden' });
    };
    await p.waitForFunction(
      (n) => document.querySelectorAll('#post-frames-container [data-preview]').length === n,
      planet.articles.length,
    );
    assert.equal(await p.locator('#post-frames-container [data-preview]').count(), planet.articles.length);
    await card('network').scrollIntoViewIfNeeded();
    await p.waitForTimeout(300);
    await card('network').screenshot({ path: out + '/peer.png' });
    await card('studio').screenshot({ path: out + '/studio.png' });
    const modal = p.locator('#post-modal'),
      control = card('studio').locator('[data-transport]');
    await control.click();
    await p.waitForFunction(
      () => document.querySelector('[data-preview="studio"] [data-transport]').textContent === 'Stop',
    );
    await card('studio').locator('[aria-label=Tempo]').press('ArrowRight');
    await control.click();
    assert.equal(await control.innerText(), 'Play');
    assert(!(await modal.isVisible()));
    console.log('transport OK');
    const rotate = async (c) => {
      await c.scrollIntoViewIfNeeded();
      const box = await c.boundingBox(),
        x = box.x + box.width * 0.35,
        y = box.y + box.height * 0.4;
      const read = () => c.evaluate((el) => el.toDataURL());
      const a = await read();
      await p.mouse.move(x, y);
      await p.mouse.down();
      await p.mouse.move(x + 65, y + 26, { steps: 10 });
      await p.mouse.up();
      const b = await read();
      assert(a !== b, 'drag');
      await c.press('ArrowUp');
      assert(b !== (await read()), 'keyboard');
    };
    const peer = card('network');
    await rotate(peer.locator('canvas'));
    await peer.locator('[aria-label="Add peer"]').click();
    assert(!(await modal.isVisible()));
    await peer.locator('canvas').click();
    const post = p.locator('#post-modal [data-demo="network"]');
    await post.waitFor();
    for (let i = 0; i < 8; i++) await post.locator('[data-add]').click();
    await rotate(post.locator('canvas'));
    await post.locator('.ct-demo').screenshot({ path: out + '/mesh.png' });
    await close();
    console.log('peer OK');
    assert.equal(await card('allowances').count(), 0);
    for (const width of [1200, 375]) {
      await p.setViewportSize({ width, height: 1550 });
      await card('studio').locator('.ct-preview-label').click();
      const grid = modal.locator('.ct-rhythm-grid');
      await grid.waitFor();
      const instruments = grid.locator('select');
      assert.equal(await instruments.count(), 3);
      for (const select of await instruments.all()) {
        assert(await select.evaluate(el => {
          const s = getComputedStyle(el);
          return s.appearance === 'none' && s.backgroundImage !== 'none' && s.backgroundColor === 'rgba(0, 0, 0, 0)';
        }));
        for (const name of await select.locator('option').allTextContents()) {
          await select.selectOption(name);
          assert.equal(await grid.getByRole('button', {name: name + ', beat 1', exact: true}).count(), 1);
        }
      }
      await grid.screenshot({path: out + '/instruments' + width + '.png'});
      await close();
      assert.equal(await card('documents').locator('.ct-preview-writing strong').textContent(), 'How Croptop works');
      await card('documents').click();
      const doc = modal.locator('.ct-document');
      const flow = doc.locator('.ct-spec-flow');
      await flow.waitFor();
      await p.waitForTimeout(350);
      const center = async (item) => {
        await item.evaluate(n=>n.scrollIntoView({block:'center',behavior:'instant'}));
        await p.waitForTimeout(350);
      };
      await center(flow);
      assert(
        await flow.locator('li').evaluateAll((items) =>
          items.every((item) => {
            const mark = getComputedStyle(item, '::before');
            return (
              mark.boxShadow === 'none' &&
              (item.matches('.ct-spec-step,:last-child') ? mark.backgroundColor === 'rgba(0, 0, 0, 0)' : true)
            );
          }),
        ),
      );
      assert.equal(
        await doc
          .locator('pre code')
          .first()
          .evaluate((n) => getComputedStyle(n).backgroundColor),
        'rgba(0, 0, 0, 0)',
      );
      await flow.screenshot({ path: out + '/flow' + width + '.png' });
      await center(doc.locator('pre').first());
      await doc
        .locator('pre')
        .first()
        .screenshot({ path: out + '/code' + width + '.png' });
      await close();
      const poem = card('writing').locator('.ct-preview-poem');
      await center(card('writing'));
      await card('writing').screenshot({path:out+'/verse'+width+'.png'});
      const title = await poem.locator('strong').innerText();
      const verse = await poem.locator('span').innerText();
      assert.equal(title,'After rain');
      assert(await poem.evaluate(n=>{
        const box=n.getBoundingClientRect();
        const lines=n.querySelector('span').getBoundingClientRect();
        return n.querySelector('strong').getBoundingClientRect().top>=box.top &&
          lines.bottom<=box.bottom && lines.right<=box.right;
      }), 'poem fits inside the photograph');
      for (const k of ['writing', 'start']) {
        await card(k).click();
        const el = modal.locator('[data-demo="' + k + '"]');
        await el.waitFor();
        await p.waitForTimeout(300);
        const panel = el.locator(k === 'start' ? '.ct-start' : '.ct-writing');
        assert.equal(await panel.evaluate((n) => getComputedStyle(n).backgroundColor), 'rgba(0, 0, 0, 0)');
        await panel.screenshot({ path: out + '/' + k + width + '.png' });
        assert(await el.evaluate((el) => el.scrollWidth <= el.clientWidth + 1), 'overflow ' + k);
        if (k === 'writing') {
          assert.equal(await panel.locator('h2').innerText(), title);
          assert.equal(await panel.locator('p').innerText(), verse);
          await el.screenshot({ path: out + '/poem' + width + '.png' });
        }
        if (k === 'start') {
          const grid = modal.locator('.ct-download-grid');
          await grid.waitFor();
          await grid.locator('img').evaluateAll(async (images) => {
            if (images.length !== 3) throw Error('expected three platform photos');
            await Promise.all(images.map((img) => img.decode()));
          });
          await center(grid);
          await grid.screenshot({ path: out + '/downloads' + width + '.png' });
          assert(await grid.evaluate((n) => n.scrollWidth <= n.clientWidth + 1));
          await grid.locator('[data-format=rpm]').click();
          assert.match(await grid.locator('[data-os=linux] a').getAttribute('href'), /v(\d+\.\d+\.\d+)\/croptop_\1_linux_amd64\.rpm$/);
        }
        await close();
      }
    }
    assert.deepEqual(errors, []);

    const touch = await p.context().newCDPSession(p);
    await peer.scrollIntoViewIfNeeded();
    await peer.locator('canvas').scrollIntoViewIfNeeded();
    const c = peer.locator('canvas'),
      bounds = await c.boundingBox(),
      start = await c.evaluate((el) => el.toDataURL());
    for (const [type, dx] of [
      ['touchStart', 0],
      ['touchMove', 52],
      ['touchEnd', 80],
    ]) {
      await touch.send('Input.dispatchTouchEvent', {
        type,
        touchPoints: type === 'touchEnd' ? [] : [{ x: bounds.x + 80 + dx, y: bounds.y + 90 }],
      });
    }
    await p.waitForTimeout(180);
    assert(start !== (await c.evaluate((el) => el.toDataURL())));
    assert(!(await modal.isVisible()));
    await control.tap();
    await p.waitForFunction(
      () => document.querySelector('[data-preview="studio"] [data-transport]').textContent === 'Stop',
    );
    await control.tap();
    assert(!(await modal.isVisible()));

    await card('studio').locator('.ct-preview-label').tap();
    await modal.waitFor();
    await close();
    console.log('touch rotation, playback and post navigation OK');
  } finally {
    await browser.close();
    fs.rmSync(d, { recursive: true, force: true });
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
