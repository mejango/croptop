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
Object.assign(feed.articles[3], {content:"Sunset at the pier.", attachments:["cover.png","pier.jpg"],
  heroImageFilename:"cover.png",imageText:"Sunset",imageMatches:[{filename:"pier.jpg",text:"Sunset"}]})
feed.articles[4].imageTopics = ["Sunset", "blackbird"]
Object.assign(feed.articles[4], {attachments:["first.png","red sky.png"], heroImageFilename:"first.png", heroThumbnailFilename:"small.png",
  imageMatches:[{filename:"../private.png",topics:["Sunset"]},{filename:"missing.png",topics:["Sunset"]},{filename:"red sky.png",topics:["Sunset"]}]})
feed.articles[5].attachments=["only.png"]
feed.articles[5].imageText = "ticket ".repeat(50) + "Sunset   Express <b>blackbird</b>"
feed.articles[6].imageText = ["Sunset"]
feed.articles[6].imageTopics = "Sunset"
const browser = await chromium.launch({args:["--use-mock-keychain","--password-store=basic"]})
try {
  for (const width of [320,375,601,1200]) {
    const page = await browser.newPage({viewport:{width,height:810}})
    page.setDefaultTimeout(5000)
    page.on("pageerror",e=>console.error(e))
    let requests = 0, searches = 0, details = 0
    const legacy = width === 320, stale = width === 601
    await page.route("**/*", async route=>{
      const url = new URL(route.request().url())
      if (url.hostname!=="fixture.test") return route.abort()
      if (url.pathname==="/feed.json") {
        if (legacy) return route.fulfill({status:404})
        const articles = feed.articles.map(({content,imageMatches,imageTopics,imageText,...card})=>({...card,content:"Excerpt"}))
        return route.fulfill({json:{...feed,articles,searchVersion:"v1"}})
      }
      if (url.pathname==="/search.json") {
        searches++
        return route.fulfill({json:{version:stale ? "older" : "v1",documents:Object.fromEntries(feed.articles.map(p=>[p.id,p]))}})
      }
      if (url.pathname.endsWith("/article.json")) {
        details++
        return route.fulfill({json:feed.articles.find(p=>p.id===url.pathname.split("/")[1])})
      }
      if (url.pathname==="/planet.json") {
        requests++
        return route.fulfill({json:feed})
      }
      const path = url.pathname==="/" ? "/index.html" : url.pathname
      try {await route.fulfill({path:root+path})}catch{await route.fulfill({status:404})}
    })
    await page.goto("http://fixture.test/")
    if (width === 1200) {
      const attempts = {recover:0, persistent:0, removed:0}
      await page.route("**/probe/*.svg", route=>{
        const key = new URL(route.request().url()).pathname.split("/").pop().split(".")[0]
        attempts[key]++
        if (key === "recover" && attempts[key] === 2)
          return route.fulfill({contentType:"image/svg+xml",body:'<svg xmlns="http://www.w3.org/2000/svg" width="5" height="5"/>'})
        return route.fulfill({status:504})
      })
      await page.evaluate(keys=>{
        for (const key of keys) {
          const img = document.body.appendChild(new Image())
          img.id = key
          if (key === "removed") img.onerror = ()=>img.remove()
          loadFeedImage(img, "./probe/"+key+".svg")
        }
      }, Object.keys(attempts))
      await page.waitForFunction(()=>document.querySelector("#recover").naturalWidth===5)
      await page.waitForTimeout(1500)
      assert.deepEqual(attempts,{recover:2,persistent:2,removed:1})
      await page.evaluate(()=>document.querySelectorAll("#recover,#persistent").forEach(img=>img.remove()))
    }
    const create = page.getByRole("button",{name:"Make your own site"})
    const dialog = page.locator("#fork-modal")
    for (const method of ["click","Escape"]) {
      await create.click()
      await dialog.waitFor({state:"visible"})
      assert.equal(await dialog.locator(".fork-title").innerText(),"Make your own site")
      assert.equal((await dialog.locator("#fork-header").innerText()).replace(/\s+/g," "),
        "Make your own site Get your own site like this one and learn how to start posting at https://crop.top.")
      assert.equal(await dialog.getByRole("link").getAttribute("href"),"https://crop.top/")
      assert.equal(await dialog.locator("input, form, #fork-form").count(),0)
      if (method==="click") await dialog.getByRole("button",{name:"Close"}).click()
      else await page.keyboard.press("Escape")
      await dialog.waitFor({state:"hidden"})
    }
    const input=page.getByRole("searchbox", {includeHidden:true})
    assert.equal(await input.getAttribute("type"), "text")
    await page.waitForFunction(()=>typeof searchablePosts!=="undefined" && searchablePosts?.length===32)
    for (const row of cases) {
      assert.equal(await page.evaluate(({content,query})=>findPosts([{content}],query).length>0,row),row.match,row.query)
    }
    for (const row of askCases) {
      const snippets = await page.evaluate(({query,content})=>findPassages([{content}],query).map(hit=>hit.snippet),row)
      if (row.expected) assert(snippets[0]?.includes(row.expected),row.query)
      else assert.deepEqual(snippets,[],row.query)
    }
    const toggle=page.locator("#search-toggle")
    const tags=page.locator("#tags-container")
    const modes=page.locator("#post-mode-button")
    const mobile=width<=600
    const header=page.locator("#body-header")
    assert(await input.isHidden())
    for(const display of ["none","block"]) {
      await tags.evaluate((el,d)=>el.style.display=d,display)
      const button=await toggle.boundingBox(), views=await modes.boundingBox()
      assert.equal(button.width,button.height)
      assert.equal(button.height,views.height)
      assert.equal(button.y,views.y)
      assert(button.x+button.width<views.x && views.x-button.x-button.width<20)
      const before=await header.boundingBox()
      await toggle.click()
      assert.deepEqual(await header.boundingBox(),before)
      assert.equal(await toggle.getAttribute("aria-expanded"),"true")
      assert(await input.evaluate(el=>el===document.activeElement))
      assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth))
      if(mobile) {
        assert(await modes.isHidden())
        assert(await tags.isHidden())
        assert.equal((await input.boundingBox()).x,8)
        assert.equal((await toggle.boundingBox()).x+button.width,width-8)
      } else assert.deepEqual(await modes.boundingBox(),views)
      await toggle.click()
      assert.deepEqual(await toggle.boundingBox(),button)
      assert.deepEqual(await modes.boundingBox(),views)
      assert(await input.isHidden())
    }
    await tags.evaluate(el=>{
      const row=el.firstElementChild
      for(let i=0;i<35;i++) row.append(row.lastElementChild.cloneNode(true))
    })
    assert(await tags.evaluate(el=>el.scrollWidth>el.clientWidth && el.clientWidth>0))
    await toggle.click()
    const field=await input.boundingBox(), views=await modes.boundingBox()
    const askBox=await page.locator("#ask-posts").boundingBox(), close=await toggle.boundingBox()
    assert.equal(field.x+field.width,askBox.x)
    assert.equal(await input.evaluate(el=>getComputedStyle(el).borderRightWidth),"0px")
    const divider=await page.locator("#ask-posts").evaluate(el=>{
      const rule=getComputedStyle(el,"::before")
      return {height:parseFloat(rule.height),width:parseFloat(rule.width)}
    })
    assert(divider.width>0 && divider.height>askBox.height/2 && divider.height<askBox.height*0.8)
    assert.equal(askBox.x+askBox.width,close.x)
    assert.equal(askBox.width,close.width)
    assert.equal(askBox.y,close.y)
    assert(await page.getByRole("button",{name:"Ask this site"}).locator("use").isVisible())
    assert.equal(askBox.height,close.height)
    assert.equal(await toggle.evaluate(el=>getComputedStyle(el).borderLeftWidth),"0px")
    assert(field.width>120)
    assert(mobile ? field.y===(await header.boundingBox()).y : field.x+field.width<views.x)
    assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth))
    await tags.evaluate(el=>{
      const row=el.firstElementChild
      for(let i=0;i<35;i++) row.lastElementChild.remove()
    })
    await toggle.click()
    await toggle.press("Enter")
    assert.equal(requests,legacy ? 1 : 0)
    assert.equal(searches,0)
    assert.equal(details,0)
    await input.fill("missing")
    await page.getByText("No matching posts.").waitFor()
    const initial=requests
    assert.equal(initial,legacy || stale ? 1 : 0)
    const cards=page.locator("#post-frames-container .post-frame")
    const link=page.locator("#matches a")
    assert.equal(await cards.count(),0)
    assert.equal(await page.locator("#search-controls").evaluate(el=>getComputedStyle(el).outlineOffset),"-2px")
    await input.fill("sunset")
    await page.getByText("3 matches", {exact:true}).waitFor()
    assert.deepEqual(await cards.locator(".post-frame-title").allTextContents(),["Test 3","Test 4","Test 5"])
    assert.equal(await cards.first().locator("img").getAttribute("src"),"./post-3/pier.jpg")
    assert.match(await cards.nth(1).innerText(),/Image topic/)
    assert.match(await cards.nth(2).innerText(),/Text in image[\s\S]*Sunset Express <b>blackbird<\/b>/)
    assert.equal(await cards.nth(1).locator("img").getAttribute("src"),"./post-4/red%20sky.png")
    assert.equal(await cards.nth(2).locator("img").getAttribute("src"),"./post-5/only.png")
    if (!mobile) {
      await page.click("#list-post-mode-button")
      assert.equal(await page.locator("#row-post-4 img").getAttribute("src"),"./post-4/red%20sky.png")
      await page.click("#grid-post-mode-button")
    }
    await input.fill('"sunset express"')
    await page.getByText("1 match", {exact:true}).waitFor()
    assert.equal(await cards.locator(".post-frame-title").textContent(),"Test 5")
    await input.fill('"blue moon"')
    await page.locator("#frame-post-31").waitFor()
    assert.match(await cards.innerText(),/Test 31/)
    if (!mobile) {
      await page.locator("#custom-tag-logo").click()
      await page.getByText(/No matches. Select all tags/).waitFor()
      await page.locator("#default-tag").click()
    }
    await cards.waitFor()
    assert.equal(requests,initial)
    assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth))
    await cards.click()
    await page.waitForURL("**/post-31/")
    await page.locator("#post-content").waitFor()
    await page.waitForFunction(()=>document.querySelector("#post-content").innerText.includes("blue moon"))
    await page.goBack()
    assert.equal(await input.inputValue(),'"blue moon"')
    await input.fill("test")
    await page.getByText("32 matches").waitFor()
    assert.equal(await cards.count(),24)
    await page.evaluate(()=>window.scrollTo(0,document.documentElement.scrollHeight))
    await page.waitForFunction(()=>document.querySelectorAll("#post-frames-container .post-frame").length===32)
    await input.press("Escape")
    await page.locator("#search-results").waitFor({state:"hidden"})
    assert(await input.isHidden())
    assert(await toggle.evaluate(el=>el===document.activeElement))
    await toggle.click()
    const ask=page.locator("#ask-posts")
    for (const blank of ["", "   "]) {
      await input.fill(blank)
      await ask.click()
      assert(await input.evaluate(el=>el===document.activeElement))
      assert.equal(await ask.getAttribute("aria-pressed"),"false")
      assert.equal(await input.getAttribute("placeholder"),"Search posts")
    }
    await input.fill("moon")
    await ask.click()
    assert.equal(await ask.getAttribute("aria-pressed"),"true")
    await input.fill("")
    assert.equal(await ask.getAttribute("aria-pressed"),"false")
    await input.fill(askCases[0].query)
    await ask.click()
    const first=link.first()
    assert.match(await first.innerText(),/A browser visit alone.*Following makes keeping/)
    assert.equal(await first.getAttribute("href"),"./post-0/")
    assert(await first.locator("small").innerText())
    if (!mobile) {
      await page.locator("#custom-tag-logo").click()
      await page.getByText(/No close passage/).waitFor()
      await page.locator("#default-tag").click()
    }
    await first.click()
    await page.waitForURL("**/post-0/")
    await page.waitForFunction(()=>document.querySelector("#post-content").innerText.includes("A browser visit alone"))
    assert.equal(searches,legacy ? 0 : 1)
    assert.equal(details,legacy ? 0 : 2)
    assert.equal(requests,initial)
    await page.goBack()
    assert.equal(await input.inputValue(),askCases[0].query)
    const beforeAsk=requests
    await input.fill("What is a blackbird?")
    await page.getByText(/No close passage/).waitFor()
    assert.equal(await link.count(),0)
    assert.equal(requests,beforeAsk)
    await toggle.click()
    await toggle.click()
    assert.equal(await ask.getAttribute("aria-pressed"),"false")
    await page.close()
  }
} finally {
  await browser.close()
}
