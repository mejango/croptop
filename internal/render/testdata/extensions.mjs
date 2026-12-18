import assert from "node:assert/strict"
import {createServer} from "node:http"
import {readFile} from "node:fs/promises"
const {chromium} = await import(process.env.PLAYWRIGHT_MODULE)
const root = process.argv[2]
const feed = JSON.parse(await readFile(root+"/planet.json"))
const [announcement,comments,preferences] = feed.croptopExtensions
feed.croptopExtensions.push({...announcement,slot:"post-footer",id:"temporary",storage:"memory"},
  {...announcement,slot:"post-footer",id:"independent",storage:"local"})
const message = "</script><strong>Not markup</strong>"
announcement.fields[0].value = message
for (const slot of ["site-header","above-feed","post-header","site-footer"]) {
  feed.croptopExtensions.push({...announcement,id:slot,slot})
}
const provider = "https://identity.test"
const login = feed.croptopExtensions.find(x=>x.id==="post-header")
Object.assign(login,{origins:[provider],signInOrigin:provider,signInEnabled:true})
Object.assign(preferences,{origins:[provider],signInOrigin:provider,signInPath:"/auth/start"})
Object.assign(feed.croptopExtensions.find(x=>x.id==="site-footer"),
  {origins:[provider],signInOrigin:provider,signInEnabled:true,signInPath:"//other.test"})
const filename = "hello #1.croptop.json"
const file = JSON.stringify({...announcement,html:"<strong>never render me</strong>"})
const attachments = [filename,filename,"ordinary.json"]
for (const article of feed.articles) article.attachments = attachments
const browser = await chromium.launch({args:["--use-mock-keychain","--password-store=basic"]})
// Chromium downloads bypass page.route. Serve just the file over loopback.
let reads = 0
const files = createServer((req,res) => {
  if (!req.url.endsWith("/"+encodeURIComponent(filename))) return res.writeHead(404).end()
  reads++
  res.writeHead(200, {"content-type":"application/json"}).end(file)
})
await new Promise(resolve => files.listen(0,"127.0.0.1",resolve))
const home = "http://127.0.0.1:"+files.address().port+"/"
try {
  for (const width of [375,1200]) {
    if (width === 1200) login.signInPath = "/auth/start"
    const page = await browser.newPage({viewport:{width,height:850}})
    const platform = width === 375 ? "MacIntel" : "Win32"
    await page.addInitScript(value => Object.defineProperty(navigator,"platform",{value}),platform)
    page.setDefaultTimeout(5000)
    const requests = []
    const providerVisits = []
    await page.context().route(provider+"/**", route=>{
      providerVisits.push(route.request().url())
      return route.fulfill({contentType:"text/html",body:"Provider"})
    })
    let offline = false
    reads = 0
    await page.route("**/*", async route=>{
      const req = route.request()
      const url = new URL(req.url())
      if (url.hostname==="comments.test") {
        if (offline) return route.abort()
        const headers = {"Access-Control-Allow-Origin":"*","Access-Control-Allow-Headers":"Content-Type"}
        if (req.method()==="OPTIONS") return route.fulfill({headers,status:204})
        requests.push([req.method(),url.searchParams.get("post"),req.postData()])
        return route.fulfill({headers,json:[{text:"Hello from the service"}]})
      }
      if (url.origin+"/"!==home) return route.abort()
      if (url.pathname==="/planet.json") return route.fulfill({json:feed})
      const path = url.pathname.replace(/\/$/, "/index.html")
      if (path.endsWith("/article.json")) {
        const article = JSON.parse(await readFile(root+path))
        return route.fulfill({json:{...article,attachments}})
      }
      if (path.endsWith("/"+encodeURIComponent(filename))) return offline ? route.abort() : route.continue()
      try {await route.fulfill({path:root+path})}catch{await route.fulfill({status:404})}
    })
    await page.goto(home)
    const follow = page.getByRole("button",{name:"Follow this site"})
    assert.equal((await follow.boundingBox()).width,(await page.locator("#rss-button").boundingBox()).width)
    await follow.click()
    const dialog = page.locator("#follow-dialog")
    const dismiss = dialog.getByRole("button",{name:"Close"})
    const appearance = () => dismiss.evaluate(button => {
      const {borderWidth,width,height,backgroundColor} = getComputedStyle(button)
      return [borderWidth,width,height,backgroundColor]
    })
    await page.mouse.move(0,0)
    const rest = await appearance()
    assert.deepEqual(rest.slice(0,3),["0px","36px","36px"])
    await dismiss.hover()
    assert.notEqual((await appearance())[3],rest[3])
    await dismiss.click()
    assert.equal(await dialog.isVisible(),false)
    await follow.click()
    const key = feed.ipns
    assert.match(key,/^k51[a-z0-9]{59}$/)
    assert.equal(await dialog.locator("input").inputValue(),key)
    const mac = dialog.getByRole("link",{name:"Open in Mac app",exact:true})
    if (platform === "MacIntel") assert.equal(await mac.getAttribute("href"),"croptop://follow/"+key)
    else assert.equal(await page.locator("#follow-mac").count(),0)
    assert.equal(await page.locator("#follow-console").innerText(),"Open in web")
    assert.equal(await page.locator("#follow-console").getAttribute("href"),"http://127.0.0.1:8086/#/follow/"+key)
    assert.ok(await dialog.evaluate(d=>d.scrollWidth<=d.clientWidth))
    await page.evaluate(()=>Object.defineProperty(navigator,"clipboard",{value:undefined,configurable:true}))
    await dialog.getByRole("button",{name:"Copy",exact:true}).click()
    assert.equal(await dialog.locator("input").evaluate(i=>i.value.slice(i.selectionStart,i.selectionEnd)),key)
    await page.keyboard.press("Escape")
    assert.equal(await dialog.isVisible(),false)
    assert.ok(await follow.evaluate(b=>document.activeElement===b))
    const banner = page.frameLocator('[data-extension="croptop.announcement"]')
    assert.equal(await banner.locator("p").textContent(),message)
    assert.deepEqual(await page.locator("iframe[data-extension]").evaluateAll(frames=>frames.map(f=>f.dataset.extension)),
      ["site-header","croptop.announcement","above-feed","site-footer"])
    assert.equal(await banner.locator("body").evaluate(()=>{try{return !!parent.document}catch{return false}}),false)
    const blocked = await banner.locator("body").evaluate(async () => {
      const violation = new Promise(resolve => document.addEventListener("securitypolicyviolation",
        e => resolve(e.effectiveDirective), {once:true}))
      try { await fetch("https://comments.test/undeclared") } catch { return violation }
      return "allowed"
    })
    assert.equal(blocked,"connect-src")
    const card = page.locator("#post-frames-container .post-frame").first()
    await card.click()
    const post = await card.getAttribute("id").then(id=>id.slice("frame-".length))
    const widget = page.frameLocator('[data-extension="croptop.comments"]')
    assert.equal(await widget.locator("body").evaluate(()=>window.croptopExtension.postId),post)
    assert.equal(await page.locator('[data-extension="post-header"]').count(),1)
    const pref = page.frameLocator('[data-extension="croptop.preferences"]')
    const store = id => page.frameLocator('[data-extension="'+id+'"]').locator('body')
    assert.equal(await banner.locator("body").evaluate(()=>window.croptopExtension.storage),undefined)
    assert.equal(await store("croptop.preferences").evaluate(()=>typeof croptopExtension.requestSignIn),"undefined")
    assert.equal(await page.locator('[data-extension="post-header"]').getAttribute("sandbox"),"allow-scripts")
    const signIn = page.getByRole("link",{name:/Sign in at https:\/\/identity.test/})
    await store("post-header").evaluate(()=>croptopExtension.requestSignIn("https://other.test"))
    await store("post-header").evaluate(()=>croptopExtension.requestSignIn("test-provider-request"))
    await signIn.waitFor()
    assert.equal(providerVisits.length,0)
    const target = new URL(await signIn.getAttribute("href"))
    assert.equal(target.origin,provider)
    assert.equal(target.pathname,width === 1200 ? "/auth/start" : "/croptop/sign-in")
    assert.equal(await store("site-footer").evaluate(()=>typeof croptopExtension.requestSignIn),"undefined")
    assert.deepEqual(Object.fromEntries(target.searchParams),{request:"test-provider-request",site:feed.ipns,extension:"post-header"})
    const opened = page.waitForEvent("popup")
    await signIn.click()
    const popup = await opened
    await popup.waitForLoadState()
    assert.deepEqual(providerVisits,[target.href])
    assert.ok(await popup.evaluate(()=>!window.opener && !document.referrer))
    await popup.close()
    await pref.getByRole("button",{name:"Larger text"}).click()
    await pref.getByText("Saved in this browser.",{exact:true}).waitFor()
    assert.equal(await store("independent").evaluate(()=>croptopExtension.storage.get("size")),null)
    await store("temporary").evaluate(()=>croptopExtension.storage.set("size","small"))
    await assert.rejects(store("croptop.preferences").evaluate(()=>croptopExtension.storage.set("size","🌱".repeat(16384))),/64 KiB/)
    const box = page.locator(".extension-attachment")
    const inspect = async () => {
      await box.getByText("Inspect JSON").click()
      await box.locator("pre").getByText(file,{exact:true}).waitFor()
      assert.equal(await box.locator("pre *").count(),0)
      assert(await box.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    }
    assert.equal(reads,0)
    await inspect()
    assert.equal(reads,1)
    const downloading = page.waitForEvent("download")
    await box.getByText(filename,{exact:true}).click()
    const download = await downloading
    assert.equal(download.suggestedFilename(),filename)
    assert.equal(await readFile(await download.path(),"utf8"),file)
    await widget.getByRole("textbox").fill("Test message")
    await widget.getByRole("button",{name:"Try"}).click()
    await widget.getByText("Test message",{exact:true}).waitFor()
    await page.goBack()
    await page.locator('[data-extension="croptop.comments"]').waitFor({state:"detached"})
    assert.equal(await signIn.count(),0)
    await card.click()
    await widget.getByRole("button",{name:"Try"}).waitFor()
    assert.equal(await widget.locator("#messages").innerText(),"")
    assert.equal(requests.length,0)
    await pref.getByText("Saved in this browser.",{exact:true}).waitFor()
    assert.equal(await store("temporary").evaluate(()=>croptopExtension.storage.get("size")),"small")
    await inspect()
    comments.origins=["https://comments.test"]
    await page.goto(home+post+"/")
    assert.equal((await follow.boundingBox()).width,(await page.locator("#rss-button").boundingBox()).width)
    await follow.click()
    assert.equal(await dialog.locator("input").inputValue(),key)
    await dialog.getByRole("button",{name:"Close"}).click()
    assert.equal(page.url(),home+post+"/")
    await pref.getByText("Saved in this browser.",{exact:true}).waitFor()
    assert.equal(await store("temporary").evaluate(()=>croptopExtension.storage.get("size")),null)
    await pref.getByRole("button",{name:"Reset"}).click()
    await pref.getByText("Your choice is saved in this browser.").waitFor()
    await widget.getByText("Hello from the service").waitFor()
    await inspect()
    await widget.getByRole("textbox").fill("My reply")
    await widget.getByRole("button",{name:"Post"}).click()
    await widget.getByText("My reply").waitFor()
    assert.deepEqual(requests,[["GET",post,null],["POST",post,JSON.stringify({text:"My reply"})]])
    offline=true
    await page.reload()
    await widget.getByText("Comments unavailable.").waitFor()
    await page.locator("#post-content").waitFor()
    await box.getByText("Inspect JSON").click()
    await box.getByText("Could not load the file. Reopen to retry.").waitFor()
    await box.getByText("Inspect JSON").click()
    offline=false
    await inspect()
    await pref.getByText("Your choice is saved in this browser.").waitFor()
    await store("croptop.preferences").evaluate(()=>croptopExtension.storage.set("size","large"))
    const original=feed.ipns
    feed.ipns="another-site"
    await page.reload()
    await pref.getByText("Your choice is saved in this browser.").waitFor()
    feed.ipns=original
    await page.addInitScript(()=>Object.defineProperty(window,"localStorage",{get(){throw Error("blocked")}}))
    await page.reload()
    await pref.getByText("Browser storage unavailable.").waitFor()
    comments.origins=[]
    await page.close()
  }
} finally { files.close(); await browser.close() }
