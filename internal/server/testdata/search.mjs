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
    if (url.pathname === "/v0/croptop/status") return route.fulfill({json:{ipfs:{running:false},imageSearch:"Indexing images…"}});
    if (url.pathname.endsWith("/"+post) && route.request().method()==="POST") {
      url.searchParams.set("render","skip");
      return route.continue({url:url.href});
    }
    return route.continue();
  });
  await page.goto(root);
  await page.getByRole("button", {name: "Sites", exact: true}).click();
  await page.locator("#sites .site-row").first().waitFor();
  assert.match(await page.locator("#node").innerText(), /Indexing images/);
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
  await page.getByRole("button",{name:"Close",exact:true}).click();
  const editor = root + "/#/site/"+site+"/post/"+post;
  const open = async () => {
    await page.goto(editor);
    await page.getByText("Image search",{exact:true}).click();
    await page.getByLabel("Topics",{exact:true}).waitFor();
  };
  const save = async () => {
    await page.getByRole("button",{name:"Save post"}).click();
    await page.waitForURL(root+"/#/site/"+site);
  };
  const topics = page.getByLabel("Topics",{exact:true}), words = page.getByLabel("Recognized text");
  await open();
  assert.equal(await topics.inputValue(),"sea");
  assert.equal(await words.inputValue(),"Dock");
  await topics.fill("boat, harbor");
  await words.fill("");
  await save();
  await open();
  assert.equal(await topics.inputValue(),"boat, harbor");
  assert.equal(await words.inputValue(),"");
  await page.getByRole("button",{name:"Use automatic"}).click();
  await save();
  await open();
  assert.equal(await topics.inputValue(),"sea");
  assert.equal(await words.inputValue(),"Dock");
} finally {
  await browser.close();
}
