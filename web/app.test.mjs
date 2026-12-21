// The console's DOM and requests are real; IPFS and hosting APIs are fixtures.
import {test} from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import {readFile} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
const {chromium} = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const root = fileURLToPath(new URL('../', import.meta.url));
const id = '11111111-1111-1111-1111-111111111111';

test('Storage requires saved opt-in and preserves settings across tabs and P2P switches', async () => {
  const server = http.createServer(async (req, res) => {
    const path = req.url === '/' ? 'web/index.html' : req.url.startsWith('/fonts/') ? 'templates/croptop/assets/' + req.url.slice(7) : 'web' + req.url;
    try {
      const body = await readFile(root + path);
      res.setHeader('Content-Type', path.endsWith('.js') ? 'text/javascript' : path.endsWith('.css') ? 'text/css' : path.endsWith('.woff2') ? 'font/woff2' : 'text/html');
      res.end(body);
    } catch { res.statusCode = 404; res.end(); }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  let browser;
  try {
    browser = await chromium.launch({headless: true});
    for (const fixture of [{storage: undefined, host: '', gateway: 'crop.top'}, {storage: 'invalid', host: 'https://peer.example', gateway: 'crop.top'}, {storage: 'p2p', host: 'https://peer.example', gateway: 'sucks'}]) {
      const {storage, host, gateway} = fixture;
      const context = await browser.newContext({viewport: {width: 1100, height: 850}});
      const page = await context.newPage();
      const errors = [], mutations = [];
      const site = {id, name: 'Legacy site', about: 'About this site', ipns: 'k51-test', tags: {art: 'art'}, croptopHost: host, croptopGateway: gateway, croptopName: 'legacy', lastPublishedCID: 'bafy-test', croptopURL: 'https://k51-test.eth.sucks/'};
      if (storage !== undefined) site.croptopStorage = storage;
      const settings = {backgroundColor: '', foregroundColor: '', highlightColor: '#f056c1', collectionCategory: '1', curatorAddress: 'saved', baseMainnetCollectionAddress: 'saved', advancedOption: 'kept'};
      page.on('pageerror', error => errors.push(error.message));
      page.setDefaultTimeout(10000);
      await page.route('**/v0/**', async route => {
        const request = route.request(), path = new URL(request.url()).pathname;
        if (request.method() !== 'GET' || path.endsWith('/key')) assert.equal(request.headers()['x-croptop-console'], '1');
        if (path === `/v0/croptop/sites/${id}/key`) return route.fulfill({body: 'fixture key'});
        let result;
        if (request.method() !== 'GET') mutations.push({method: request.method(), path, body: request.postDataJSON()});
        if (path === '/v0/croptop/status') result = {version: 'test', ipfs: {running: true, peers: 1}};
        else if (path === '/v0/planets/my') result = [site];
        else if (path === '/v0/croptop/following') result = [];
        else if (path === '/v0/croptop/template') result = {settings: {highlightColor: {name: 'Link and button color'}, foregroundColor: {name: 'Foreground color'}, backgroundColor: {name: 'Background color'}, collectionCategory: {name: 'Category'}, curatorAddress: {}, baseMainnetCollectionAddress: {}, advancedOption: {name: 'Advanced option', advanced: true}}};
        else if (path === '/v0/croptop/gateways') result = [{Key: 'crop.top', Name: 'crop.top'}, {Key: 'sucks', Name: 'eth.sucks'}];
        else if (path === `/v0/croptop/sites/${id}/settings`) {
          if (request.method() === 'PATCH') Object.assign(settings, request.postDataJSON());
          result = settings;
        } else if (path === `/v0/croptop/sites/${id}`) {
          const body = request.postDataJSON();
          Object.assign(site, {name: body.name, about: body.about, domain: body.domain, tags: body.tags, croptopStorage: body.storage, croptopHost: body.host, croptopGateway: body.gateway, ...body.custom});
          site.croptopURL = body.storage === 'hosted' ? 'https://crop.top/legacy/' : 'https://k51-test.eth.sucks/';
          result = site;
        } else if (path === `/v0/croptop/sites/${id}/name`) result = {croptopName: 'legacy'};
        else if (path === `/v0/planets/my/${id}/articles`) result = [];
        else if (path === `/v0/croptop/sites/${id}/collaboration`) result = {contributors: []};
        else { errors.push('Unexpected API: ' + path); result = {}; }
        await route.fulfill({json: result});
      });
      const base = `http://127.0.0.1:${server.address().port}`;
      const tab = name => page.getByRole('tab', {name, exact: true});
      await page.goto(`${base}/#/site/${id}/settings`);
      await tab('Access').waitFor();
      assert.deepEqual(await page.getByRole('tab').allTextContents(), ['Site', 'Access', 'Mobile', 'Contributors', 'Advanced']);
      assert.deepEqual(await page.locator('#settings-site [name^="ts:"]').evaluateAll(inputs => inputs.map(input => ({name: input.name, label: input.closest('label').firstChild.textContent}))), [
        {name: 'ts:backgroundColor', label: 'Background color'},
        {name: 'ts:foregroundColor', label: 'Foreground color'},
        {name: 'ts:highlightColor', label: 'Link color'},
      ]);
      assert.equal(await page.getByRole('textbox', {name: 'Link color hex value', exact: true}).count(), 1);
      assert.equal(await page.locator('input[type=color][aria-label="Link color"]').count(), 1);
      assert.equal(await page.getByRole('button', {name: 'Use automatic colors'}).count(), 0);
      if (storage === undefined) await page.screenshot({path: '/tmp/croptop-colors-desktop.png', fullPage: true});
      await tab('Access').click();
      assert.equal(await page.getByRole('button', {name: 'Claim', exact: true}).isDisabled(), true);
      assert.equal(await page.locator('[name=storage]').isChecked(), false);
      assert.equal(await page.getByText(host ? 'Use a reliable host' : 'Use crop.top', {exact: true}).count(), 1);
      if (host) assert.equal(await page.getByText(`Publishing sends a copy to ${host} instead of crop.top.`, {exact: false}).isVisible(), true);
      if (storage === undefined) await page.screenshot({path: '/tmp/croptop-storage-desktop.png', fullPage: true});
      await page.locator('[name=storage]').check();
      await tab('Access').click();
      assert.equal(await page.getByRole('button', {name: 'Claim', exact: true}).isDisabled(), true);
      assert.equal(mutations.length, 0, 'Checking an unsaved option must not enable hosting');
      await tab('Site').click();
      await page.locator('[name=about]').fill('Edited on the Site tab');
      await page.locator('[name="ts:highlightColor"]').fill('#abc');
      await tab('Mobile').click();
      assert.equal(await page.getByRole('link', {name:'Connect phone'}).getAttribute('href'), `/mobile-connect#${id}`);
      await tab('Contributors').click();
      await page.getByRole('button', {name:'Add sites'}).click();
      await page.locator('#settings-contributors textarea').waitFor();
      await page.locator('#settings-contributors button', {hasText:'Cancel'}).click();
      for (const key of ['collectionCategory', 'curatorAddress', 'baseMainnetCollectionAddress']) {
        assert.equal(await page.locator(`[name="ts:${key}"]`).count(), 0);
      }
      await tab('Advanced').click();
      assert.equal(await page.getByRole('link', {name:'Template', exact:true}).getAttribute('href'), `#/site/${id}/template`);
      await page.getByRole('button', {name: 'Show key'}).click();
      await page.locator('textarea.pem').waitFor();
      assert.equal(await page.locator('textarea.pem').inputValue(), 'fixture key');
      const downloaded = page.waitForEvent('download');
      await page.getByRole('button', {name: 'Download', exact: true}).click();
      const download = await downloaded;
      assert.equal(download.suggestedFilename(), 'Legacy site.pem');
      assert.equal(await readFile(await download.path(), 'utf8'), 'fixture key');
      await page.getByText('Custom website code', {exact:true}).click();
      await page.locator('[name=customCodeHead]').fill('<meta name="example" content="kept">');
      await page.getByRole('button', {name: 'Save settings', exact: true}).click();
      await page.getByRole('heading', {name: 'Legacy site', exact: true}).waitFor();
      assert.equal(mutations[0].body.storage, 'hosted');
      assert.equal(mutations[0].body.host, host);
      assert.equal(mutations[0].body.gateway, gateway);
      assert.equal(mutations[0].body.about, 'Edited on the Site tab');
      assert.equal(mutations[0].body.custom.customCodeHeadEnabled, true);
      assert.ok(!('croptopExtensions' in mutations[0].body.custom));
      assert.deepEqual(mutations[1].body, {highlightColor: '#abc'});
      assert.equal(await page.locator('.profile [aria-label=Website]').getAttribute('href'), site.croptopURL, 'Use the canonical URL returned by the server');
      await page.getByRole('link', {name: 'Settings', exact: true}).click();
      await tab('Access').click();
      assert.equal(await page.getByRole('button', {name: 'Claim', exact: true}).isEnabled(), true);
      await tab('Access').click();
      await page.getByText('Use a custom host', {exact: true}).click();
      await page.locator('[name=host]').fill('https://unsaved.example');
      await tab('Access').click();
      assert.equal(await page.getByRole('button', {name: 'Claim', exact: true}).isDisabled(), true);
      await tab('Access').click();
      await page.locator('[name=host]').fill(host);
      await tab('Access').click();
      const beforeClaim = mutations.length;
      await page.getByRole('button', {name: 'Claim', exact: true}).click();
      await page.getByText('Claimed legacy. Publish to push the site there.', {exact: true}).waitFor();
      assert.equal(mutations.length, beforeClaim + 1);
      assert.equal(mutations.at(-1).path, `/v0/croptop/sites/${id}/name`, 'Claim must not perform an implicit storage or host save');
      await tab('Access').click();
      await page.locator('[name=storage]').uncheck();
      await page.getByRole('button', {name: 'Save settings', exact: true}).click();
      await page.getByRole('heading', {name: 'Legacy site', exact: true}).waitFor();
      const saved = mutations.filter(mutation => mutation.method === 'PUT').at(-1).body;
      assert.equal(saved.storage, 'p2p');
      assert.equal(saved.host, host);
      assert.equal(saved.gateway, gateway);
      assert.equal(await page.locator('.profile [aria-label=Website]').getAttribute('href'), 'https://k51-test.eth.sucks/');
      await page.getByRole('link', {name: 'Settings', exact: true}).click();
      await tab('Access').click();
      assert.equal(await page.locator('[name=storage]').isChecked(), false);
      await tab('Site').click();
      await page.locator('[name="ts:backgroundColor"]').fill('invalid');
      await tab('Advanced').click();
      const beforeInvalid = mutations.length;
      await page.getByRole('button', {name: 'Save settings', exact: true}).click();
      assert.equal(await tab('Site').getAttribute('aria-selected'), 'true', 'Invalid color in a hidden tab is made visible');
      assert.equal(mutations.length, beforeInvalid);
      await page.locator('[name="ts:backgroundColor"]').fill('');
      await tab('Access').click();
      await page.setViewportSize({width: 390, height: 844});
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
      if (storage === undefined) {
        await page.locator('#toast').waitFor({state: 'hidden'});
        await page.screenshot({path: '/tmp/croptop-storage-mobile.png', fullPage: true});
        await tab('Site').click();
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
        await page.screenshot({path: '/tmp/croptop-colors-mobile.png', fullPage: true});
        await tab('Advanced').click();
        const panel = page.getByRole('group', {name: 'Extensions', exact: true});
        const add = item => panel.getByLabel('Add extension').setInputFiles({
          name: 'extension.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(item)),
        });
        const first = {id: 'notice', name: 'Notice', version: '1', slot: 'site-header', height: 80,
          html: '<script>window.ranPackage = true</script>', origins: [], fields: [], bridgeReviewType: 'demo:review'};
        const second = {...first, id: 'links', name: 'Links', signInOrigin: 'https://example.org', signInPath: '/auth/start', storage: 'local', origins: ['https://example.org'],
          bridgeReviewType: 'example.v1:request_review', bridgeResultType: 'x:' + 'y'.repeat(126),
          fields: [{key: 'message', label: 'Message', value: 'Original'}]};
        for (const invalid of [{bridgeReviewType: null}, {bridgeResultType: 'X:reply'}, {bridgeReviewType: 'x:' + 'y'.repeat(127)}]) {
          await add({...second, ...invalid});
          await page.getByText('Choose a provider message type like example:review.').waitFor();
          assert.equal(await panel.getByText('Links 1').count(), 0);
        }
        await add({...second, signInPath: '//other.test'});
        await page.getByText('Choose a provider and a fixed sign-in path like /auth/start.').waitFor();
        await add({...second, shareIdentity: true});
        await page.getByText('Choose a Croptop extension JSON file.').waitFor();
        assert.equal(await panel.getByText('Links 1').count(), 0);
        await add({...second, identityEnabled: true});
        await page.getByText('Choose a Croptop extension JSON file.').waitFor();
        assert.equal(await panel.getByText('Links 1').count(), 0);
        await add({...second, signInEnabled: true});
        await page.getByText('Choose a Croptop extension JSON file.').waitFor();
        assert.equal(await panel.getByText('Links 1').count(), 0);
        await add({id: 'broken'});
        await page.getByText('Choose a Croptop extension JSON file.').waitFor();
        await add(first);
        await panel.getByText('Notice 1').waitFor();
        await add(first);
        await page.getByText('Remove the existing extension before adding it again.').waitFor();
        await add(second);
        await panel.getByText(/Saves data in visitors/).waitFor();
        await panel.getByText('Declared connections to https://example.org').waitFor();
        const permission = panel.getByRole('checkbox', {name: /Allow sign-in on this site/});
        await panel.getByText("Allow sign-in on this site via https://example.org/auth/start").waitFor();
        assert.equal(await permission.isChecked(), false);
        const identity = panel.getByRole('checkbox', {name: /Allow the provider dialog/});
        assert.equal(await identity.isDisabled(), true);
        await permission.check();
        assert.equal(await identity.isChecked(), false);
        const sharing = panel.getByRole('checkbox', {name: /Share the public account/});
        assert.equal(await sharing.isDisabled(), true);
        await identity.check();
        assert.equal(await sharing.isChecked(), false);
        await sharing.check();
        await identity.uncheck();
        assert.equal(await sharing.isChecked(), false);
        assert.equal(await sharing.isDisabled(), true);
        await identity.check();
        await sharing.check();
        await panel.getByRole('textbox', {name: 'Message'}).fill('Edited');
        await panel.getByRole('button', {name: 'Up'}).last().click();
        assert.equal(await panel.locator('legend').nth(1).innerText(), 'Links 1');
        assert.equal(await page.evaluate(() => window.ranPackage), undefined);
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
        const save = async () => {
          await page.getByRole('button', {name: 'Save settings'}).click();
          await page.getByRole('heading', {name: 'Legacy site', exact: true}).waitFor();
          await page.getByRole('link', {name: 'Settings', exact: true}).click();
          await tab('Advanced').click();
          return mutations.filter(m => m.method === 'PUT').at(-1).body.custom;
        };
        second.fields[0].value = 'Edited';
        const pendingDownload = page.waitForEvent('download');
        await panel.getByRole('button', {name: 'Export'}).first().click();
        const download = await pendingDownload;
        assert.equal(download.suggestedFilename(), 'links.croptop.json');
        const buffer = await readFile(await download.path());
        assert.deepEqual(JSON.parse(buffer.toString()), second);
        await panel.getByRole('button', {name: 'Remove'}).first().click();
        await panel.getByLabel('Add extension').setInputFiles({
          name: download.suggestedFilename(), mimeType: 'application/json', buffer,
        });
        await panel.getByRole('button', {name: 'Up'}).last().click();
        assert.equal(await panel.getByRole('textbox', {name: 'Message'}).inputValue(), 'Edited');
        assert.equal(await page.evaluate(() => window.ranPackage), undefined);
        assert.equal(await permission.isChecked(), false);
        await permission.check();
        assert.equal(await identity.isChecked(), false);
        await identity.check();
        assert.equal(await sharing.isChecked(), false);
        await sharing.check();
        assert.deepEqual((await save()).croptopExtensions, [{...second, signInEnabled:true, identityEnabled:true, shareIdentity:true}, first]);
        assert.equal(await sharing.isChecked(), true);
        assert.equal(await identity.isChecked(), true);
        assert.equal(await permission.isChecked(), true);
        await permission.uncheck();
        assert.deepEqual((await save()).croptopExtensions, [second, first]);
        assert.equal(await panel.getByRole('textbox', {name: 'Message'}).inputValue(), 'Edited');
        assert.ok(!('croptopExtensions' in await save()));
        await panel.getByRole('button', {name: 'Remove'}).first().click();
        await panel.getByRole('button', {name: 'Remove'}).click();
        assert.deepEqual((await save()).croptopExtensions, []);
      }
      assert.deepEqual(errors, []);
      await context.close();
    }
  } finally {
    await browser?.close();
    await new Promise(resolve => server.close(resolve));
  }
});

test('Search keeps the console in place, scopes local results and cancels stale queries', async () => {
  const browser = await chromium.launch({headless: true});
  try {
    const page = await browser.newPage({viewport: {width: 375, height: 730}});
    page.setDefaultTimeout(4000);
    const site = {id, ipns: 'mine', name: 'My site'};
    const requests = [];
    await page.route('**/*', async route => {
      const {pathname, searchParams} = new URL(route.request().url());
      if (['/', '/app.js', '/style.css'].includes(pathname))
        return route.fulfill({path: root + 'web' + (pathname === '/' ? '/index.html' : pathname)});
      if (pathname === '/v0/search') {
        assert.equal(route.request().headers()['x-croptop-console'], '1');
        requests.push(Object.fromEntries(searchParams));
        const q = searchParams.get('q');
        if (q === 'old') await new Promise(resolve => setTimeout(resolve, 550));
        if (q === 'fail') return route.fulfill({status: 503, json: {error: 'Try again'}});
        const items = q === 'nothing' ? [] : [{link: '/f/peer/post/', site: 'Peer', title: q, summary: '<b>text</b>', match: searchParams.has('ask') ? 'Source passage' : 'Body'}];
        return route.fulfill({json: {items, total: items.length * 2, incomplete: true}});
      }
      const data = {
        '/v0/croptop/status': {ipfs: {running: false}},
        '/v0/croptop/following': [{ipns: 'peer', title: 'Peer', name: 'peer'}],
        '/v0/planets/my': [site],
        '/v0/croptop/feed': [],
      };
      return route.fulfill({json: data[pathname] || {}});
    });
    const key = 'k51' + 'a'.repeat(59);
    let submissions = 0;
    page.on('request', req => {
      if (req.method() === 'POST' && req.url().endsWith('/following')) submissions++;
    });
    await page.goto('http://localhost/#/follow/' + key);
    const address = page.getByRole('textbox', {name: 'Site address'});
    assert.equal(await address.inputValue(), key);
    assert.equal(submissions, 0);
    await page.goto('http://localhost/#/follow/invalid');
    await page.waitForFunction(() => document.querySelector('[name=name]')?.value === '');
    await page.goto('http://localhost/');
    await page.locator("#menu").click();
    await page.locator('#sites .site-row').first().waitFor();
    await page.keyboard.press('Control+f');
    const field = page.getByRole('textbox', {name: 'Search posts'});
    const scope = page.getByRole('combobox', {name: 'Search scope'});
    const list = page.locator('#search .item');
    assert.equal(await scope.inputValue(), 'following');
    assert.equal(await field.evaluate(el => el === document.activeElement), true);
    const sent = page.waitForRequest('**/v0/search?*');
    await field.fill('old');
    await sent;
    await scope.selectOption('all');
    await field.fill('"a & b"');
    await list.first().waitFor();
    await page.getByRole('button', {name: 'Show more'}).click();
    await list.nth(1).waitFor();
    assert.deepEqual(requests.at(-1), {q: '"a & b"', scope: 'all', limit: '50', offset: '1', visual: '1'});
    assert.equal(await list.first().getAttribute('href'), '/f/peer/post/');
    assert.equal(await list.first().getAttribute('target'), '_blank');
    assert.match(await list.first().textContent(), /"a & b"<b>text<\/b>/);
    assert.equal(await page.locator('#search').evaluate(d => d.scrollWidth <= d.clientWidth), true);
    await field.fill('nothing');
    await page.getByText(/No matching posts.*unavailable/).waitFor();
    await field.fill('fail');
    await page.getByText(/Search unavailable.*Try again/).waitFor();
    await page.keyboard.press('Escape');
    assert.equal(await field.inputValue(), '');
    await page.keyboard.press('Escape');
    await page.locator('#search').waitFor({state: 'hidden'});
    await page.locator('#sites a[href="#/f/peer"]').click();
    await page.locator('#find').click();
    assert.equal(await scope.inputValue(), 'site');
    await field.fill('moon');
    await list.first().waitFor();
    assert.equal(requests.at(-1).site, 'peer');
    assert.equal(requests.at(-1).scope, 'following');

    const ask = page.getByRole('button', {name: 'Ask', exact: true});
    await ask.click();
    const question = page.getByRole('textbox', {name: 'Ask a question'});
    await question.fill('How does hosting work?');
    await page.getByText('Source 1 — How does hosting work?').waitFor();
    assert.equal(requests.at(-1).ask, '1');
    assert.equal(requests.at(-1).site, 'peer');
    assert.equal(await list.first().locator('blockquote').textContent(), '<b>text</b>');
    assert.equal(await list.first().getAttribute('href'), '/f/peer/post/');
    await page.getByRole('button', {name: 'Show more'}).click();
    await page.getByText('Source 2 — How does hosting work?').waitFor();
    await question.fill('nothing');
    await page.getByText(/No supporting passages.*unavailable/).waitFor();
    await question.fill('fail');
    await page.getByText(/Ask unavailable.*Try again/).waitFor();
    await ask.click();
    await page.getByText(/Search unavailable.*Try again/).waitFor();
    assert.equal(requests.at(-1).ask, undefined);
  } finally { await browser.close(); }
});

test('Site console preserves image proportions, layout choice and filtered editing across widths', async () => {
  const browser = await chromium.launch({headless: true});
  try {
    const page = await browser.newPage({viewport: {width: 1400, height: 850}});
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    const site = {id, name: 'Gallery', ipns: 'mine', lastPublishedCID: 'cid', croptopURL: 'https://gallery.crop.top/', tags: {art: 'Art'}};
    const posts = Array.from({length: 6}, (_, i) => ({
      id: String(i), title: 'Post ' + i, created: [9, 1, 2, 3, 4, 5][i], pinned: [null, 42.2, 42.1, 42.1, null, null][i], tags: i ? {} : site.tags,
      attachments: ['other.png', 'wide.png'], heroImage: 'wide.png', heroImageWidth: 400, heroImageHeight: 100,
    }));
    const data = {
      '/v0/croptop/status': {version: 'test', ipfs: {running: true, peers: 1}},
      '/v0/croptop/following': [],
      '/v0/planets/my': [site],
      [`/v0/planets/my/${id}/articles`]: posts,
      [`/v0/planets/my/${id}/articles/0`]: {...posts[0], content: 'Test post'},
      '/v0/croptop/markdown': {},
      [`/v0/croptop/sites/${id}/settings`]: {postViewMode: 'single'},
    };
    await page.route('**/*', route => {
      const {pathname} = new URL(route.request().url());
      if (['/', '/app.js', '/style.css'].includes(pathname))
        return route.fulfill({path: root + 'web' + (pathname === '/' ? '/index.html' : pathname)});
      if (pathname.endsWith('/wide.png')) return route.fulfill({contentType: 'image/svg+xml',
        body: '<svg xmlns="http://www.w3.org/2000/svg" width="400" height="100"/>'});
      return data[pathname] ? route.fulfill({json: data[pathname]}) : route.abort();
    });
    await page.goto('http://localhost/#/site/' + id);
    const mode = name => page.getByRole('button', {name, exact: true});
    const columns = n => page.waitForFunction(count => document.querySelector('.grid')?.childElementCount === count, n);
    await columns(1);
    const order = () => page.locator('.grid > div').evaluateAll(columns =>
      columns.map(col => Array.from(col.children, tile => tile.hash.split('/').pop())));
    assert.deepEqual(await order(), [['1','3','2','0','5','4']]);
    assert.equal(await page.locator('.state, .hosts, #rail [href="#/adopt"]').count(), 0);
    assert.deepEqual(await page.locator('.profile .actions a[aria-label]').evaluateAll(
      links => links.map(link => link.ariaLabel)), ['Website', 'Settings']);
    assert.equal(await mode('Tiles').locator('svg').evaluate(svg => getComputedStyle(svg).fill), 'none');
    assert.equal(await mode('Single').getAttribute('aria-pressed'), 'true');
    await mode('Tiles').click();
    await columns(3);
    assert.deepEqual(await order(), [['1','0'],['3','5'],['2','4']]);
    const image = page.locator('.tile img').first();
    await image.evaluate(img => img.decode());
    const {width, height} = await image.boundingBox();
    assert.ok(Math.abs(width / height - 4) < .01);
    await mode('More').click();
    await columns(5);
    assert.deepEqual(await order(), [['1','4'],['3'],['2'],['0'],['5']]);
    await mode('List').click();
    await columns(1);
    await mode('Tiles').click();
    await page.locator('.tag', {hasText: 'Art'}).click();
    await page.locator('.tag.on', {hasText: 'Art'}).waitFor();
    await columns(3);
    assert.equal(await page.locator('.tile').getAttribute('href'), `#/site/${id}/post/0?tags=art`);
    assert.equal(await page.getByRole('link', {name: 'New post'}).getAttribute('href'), `#/site/${id}/post/new?tags=art`);
    await mode('Search posts').click();
    assert.equal(await page.locator('#search select').inputValue(), 'site');
    await page.keyboard.press('Escape');
    await page.setViewportSize({width: 375, height: 730});
    await columns(1);
    assert.equal(await page.evaluate(() => document.body.scrollWidth), 375);
    await mode('Sites').click();
    await page.locator('#sites [aria-current=page]').waitFor();
    await mode('Sites').click();
    await page.locator('.tile').click();
    await mode('Split').waitFor();
    assert.equal(await mode('Split').getAttribute('aria-pressed'), 'true');
    await mode('Write').click();
    assert.equal(await page.locator('.md-preview').isVisible(), false);
    await page.locator('[aria-pressed]', {hasText: /^Preview$/}).click();
    assert.equal(await page.locator('[name=content]').isVisible(), false);
    await mode('Split').click();
    await page.locator('.post-file').first().getByRole('button', {name:'Set as hero'}).click();
    assert.equal(await page.locator('.post-file').first().getByRole('button', {name:'Hero'}).count(), 1);
    await page.getByPlaceholder('Add a tag').fill('Photo');
    await mode('Add').click();
    await page.getByRole('button', {name:'Photo ×'}).click();
    await mode('Delete post').waitFor();
    assert.equal(await page.evaluate(() => document.body.scrollWidth), 375);
    await page.getByRole('link', {name:'Cancel'}).click();
    await page.locator('.tag.on', {hasText:'Art'}).waitFor();
    await page.setViewportSize({width: 1280, height: 900});
    await page.locator('#rail [href="#/new"]').click();
    await page.getByRole('link', {name: 'Adopt an existing site'}).click();
    await page.getByRole('button', {name: 'Adopt site'}).waitFor();
    assert.match(await page.locator('#main').innerText(), /custom template/);
    const attempts = [];
    await page.route('**/v0/croptop/adopt', route => {
      const request = route.request().postDataJSON();
      attempts.push(request.acceptTemplateChange);
      return request.acceptTemplateChange === 'fixture-cid'
        ? route.fulfill({json: {id}})
        : route.fulfill({status: 409, json: {error: 'Missing template', templateChangeCID: 'fixture-cid'}});
    });
    await page.locator('[name=name]').fill('example.eth');
    await page.locator('[name=pem]').fill('fixture');
    page.once('dialog', dialog => dialog.dismiss());
    await mode('Adopt site').click();
    await page.locator('.log', {hasText: 'Missing template'}).waitFor();
    assert.deepEqual(attempts, [undefined]);
    page.once('dialog', dialog => dialog.accept());
    await mode('Adopt site').click();
    await page.waitForURL('**/#/site/' + id);
    assert.deepEqual(attempts, [undefined, undefined, 'fixture-cid']);
    assert.deepEqual(errors, []);
  } finally { await browser.close(); }
});
