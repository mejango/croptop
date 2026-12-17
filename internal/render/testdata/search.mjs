import assert from "node:assert/strict"
import {readFile} from "node:fs/promises"
const {chromium} = await import(process.env.PLAYWRIGHT_MODULE)
const cases = JSON.parse(await readFile("../../testdata/search.json"))
const askCases = JSON.parse(await readFile("../../testdata/ask.json"))
const root = process.argv[2]
const feed = JSON.parse(await readFile(root+"/planet.json"))
const example = feed.articles[0]
feed.articles = Array.from({length:32},(_,i)=>({
  id:"post-"+i, title:"Test "+i, created:example.created+i, tags:i===2?{logo:"Logo"}:{}, attachments:[],
  content:i===31 ? "A blue moon <script>ignoreMe()</script>" : "Test post"
}))
feed.articles[0].content = askCases[0].content
feed.articles[1].content = "Keep your own copy online."
feed.articles[3].content = "Sunset at the pier."
feed.articles[4].imageTopics = ["Sunset", "blackbird"]
feed.articles[5].imageText = "ticket ".repeat(50) + "Sunset   Express <b>blackbird</b>"
feed.articles[6].imageText = ["Sunset"]
feed.articles[6].imageTopics = "Sunset"
const browser = await chromium.launch({args:["--use-mock-keychain","--password-store=basic"]})
try {
  for (const width of [375,1200]) {
    const page = await browser.newPage({viewport:{width,height:810}})
    page.setDefaultTimeout(5000)
    page.on("pageerror",e=>console.error(e))
    let requests = 0
    await page.route("**/*", async route=>{
      const url = new URL(route.request().url())
      if (url.hostname!=="fixture.test") return route.abort()
      if (url.pathname==="/planet.json") {
        requests++
        return route.fulfill({json:feed})
      }
      const path = url.pathname==="/" ? "/index.html" : url.pathname
      try {await route.fulfill({path:root+path})}catch{await route.fulfill({status:404})}
    })
    await page.goto("http://fixture.test/")
    const input=page.locator("#post-search")
    await page.waitForFunction(()=>typeof searchablePosts!=="undefined" && searchablePosts?.length===32)
    for (const row of cases) {
      assert.equal(await page.evaluate(({content,query})=>findPosts([{content}],query).length>0,row),row.match,row.query)
    }
    for (const row of askCases) {
      const snippets = await page.evaluate(({query,content})=>findPassages([{content}],query).map(hit=>hit.snippet),row)
      if (row.expected) assert(snippets[0]?.includes(row.expected),row.query)
      else assert.deepEqual(snippets,[],row.query)
    }
    const initial=requests
    await input.fill("missing")
    await page.getByText("No matching posts.").waitFor()
    const link=page.locator("#matches a")
    await input.fill("sunset")
    await page.getByText("3 matches", {exact:true}).waitFor()
    assert.deepEqual(await link.locator("strong").allTextContents(),["Test 3","Test 4","Test 5"])
    assert.match(await link.nth(1).innerText(),/Image topic/)
    assert.match(await link.nth(2).innerText(),/Text in image[\s\S]*Sunset Express <b>blackbird<\/b>/)
    await input.fill('"sunset express"')
    await page.getByText("1 match", {exact:true}).waitFor()
    assert.equal(await link.locator("strong").textContent(),"Test 5")
    await input.fill('"blue moon"')
    await link.filter({hasText:"Test 31"}).waitFor()
    assert.match(await link.innerText(),/Test 31/)
    await page.locator("#custom-tag-logo").click()
    await page.getByText(/No matches. Select all tags/).waitFor()
    await page.locator("#default-tag").click()
    await link.waitFor()
    assert.equal(requests,initial)
    assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth))
    await link.click()
    await page.waitForURL("**/post-31/")
    await page.goBack()
    assert.equal(await input.inputValue(),'"blue moon"')
    await input.fill("test")
    await page.getByText("32 matches").waitFor()
    await page.getByText("Show more matches").click()
    assert.equal(await link.count(),32)
    await input.press("Escape")
    await page.locator("#search-results").waitFor({state:"hidden"})
    const ask=page.locator("#ask-posts")
    await ask.click()
    await input.fill(askCases[0].query)
    const first=link.first()
    assert.match(await first.innerText(),/A browser visit alone.*Following makes keeping/)
    assert.equal(await first.getAttribute("href"),"./post-0/")
    assert(await first.locator("small").innerText())
    await page.locator("#custom-tag-logo").click()
    await page.getByText(/No close passage/).waitFor()
    await page.locator("#default-tag").click()
    await first.click()
    await page.waitForURL("**/post-0/")
    await page.goBack()
    assert.equal(await input.inputValue(),askCases[0].query)
    const beforeAsk=requests
    await input.fill("What is a blackbird?")
    await page.getByText(/No close passage/).waitFor()
    assert.equal(await link.count(),0)
    assert.equal(requests,beforeAsk)
    await page.close()
  }
} finally {
  await browser.close()
}
