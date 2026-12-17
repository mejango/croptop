import assert from "node:assert/strict";
const {chromium} = await import(process.env.PLAYWRIGHT_MODULE);
const [root,site,post] = process.argv.slice(2);
const browser = await chromium.launch({args: ["--use-mock-keychain","--password-store=basic"]});
try {
  const page = await browser.newPage({viewport:{width:375,height:740}});
  page.setDefaultTimeout(5000);
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin !== root) return route.abort();
    if (url.pathname === "/v0/croptop/status") return route.fulfill({json:{ipfs:{running:false}}});
    return route.continue();
  });
  await page.goto(root);
  await page.locator("#sites a").first().waitFor();
  await page.locator("#find").click();
  await page.locator("#search select").selectOption("owned");
  const field = page.locator("#search input");
  await field.fill("lighthouse");
  const hit = page.locator("#search .item");
  assert.equal(await hit.getAttribute("href"), "#/site/"+site+"/post/"+post);
  await page.locator("#ask").click();
  await field.fill("What does the lighthouse illuminate?");
  await page.waitForResponse(r=>new URL(r.url()).searchParams.get("q")==="What does the lighthouse illuminate?");
  assert.match(await hit.locator("blockquote").innerText(),/illuminates the harbor/);
  await page.locator("#search select").selectOption("following");
  await page.getByText(/No supporting passages/).waitFor();
  assert.equal(await hit.count(),0);
  await page.locator("#ask").click();
  await field.fill("lighthouse");
  await hit.getByText(/Image topic/).waitFor();
  assert.equal(await hit.getAttribute("href"), "/f/k51photo/"+post+"/");
  await field.fill("harbor");
  await hit.getByText(/Text in image/).waitFor();
  assert.match(await hit.locator("p").innerText(),/illuminates the harbor/);
} finally {
  await browser.close();
}
