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
Object.assign(login,{origins:[provider],signInOrigin:provider,signInEnabled:true,identityEnabled:true})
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
  for (const width of [375,768,1200]) {
    // Legacy, incomplete pair, then custom provider.
    if (width >= 768) login.bridgeReviewType = "hyperpass:review"
    if (width === 1200) login.bridgeResultType = "hyperpass:result"
    const namespace = width === 1200 ? "hyperpass" : "croptop"
    if (width === 1200) login.signInPath = "/auth/start"
    const sharing = width !== 375
    login.shareIdentity = sharing
    const providerSettings = {
      signInOrigin:provider, origins:[provider], signInEnabled:true, identityEnabled:true,
      signInPath:login.signInPath, bridgeReviewType:login.bridgeReviewType, bridgeResultType:login.bridgeResultType
    }
    const configure = (id,options) => Object.assign(feed.croptopExtensions.find(x=>x.id===id),providerSettings,options)
    configure("independent",{name:"Studio",shareIdentity:sharing})
    configure("site-header",{name:"Profile",shareIdentity:true})
    configure("above-feed",width === 1200 ? {shareIdentity:false} : {shareIdentity:true,signInPath:"/other"})
    configure("croptop.announcement",{shareIdentity:true,bridgeReviewType:"other:review",bridgeResultType:"other:result"})
    configure("temporary",{shareIdentity:true,bridgeResultType:"bad type"})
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
      if (url.origin===provider && url.search==="?bridge=1") {
        providerVisits.push(req.url())
        return route.fulfill({contentType:"text/html",body:`<body><script>
          addEventListener("message", e=>{
            if (e.source!==parent || e.origin!=="${new URL(home).origin}" || e.data.type!=="${namespace}:review") return
            window.review=e.data
            window.respond=(nonce,approved=true,type="${namespace}:result")=>parent.postMessage({type,nonce,approved,account:"Peel"},e.origin)
            document.body.textContent="Ready"
            if (e.data.action==="approve" && e.data.request==="public-request-004") {
              const confirm=document.createElement("button")
              confirm.textContent="Reserve studio time"
              confirm.onclick=()=>window.respond(e.data.nonce)
              document.body.append(confirm)
            }
          })
        </script>`})
      }
      if (url.hostname==="comments.test") {
        if (offline) return route.abort()
        const headers = {"Access-Control-Allow-Origin":"*","Access-Control-Allow-Headers":"Content-Type"}
        if (req.method()==="OPTIONS") return route.fulfill({headers,status:204})
        requests.push([req.method(),url.searchParams.get("post"),req.postData()])
        return route.fulfill({headers,json:[{text:"Hello from the service"}]})
      }
      if (url.origin+"/"!==home) return route.abort()
      if (url.pathname==="/feed.json") return route.fulfill({json:{...feed,searchVersion:"fixture"}})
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
    const header = store("post-header")
    assert.equal(await store("temporary").evaluate(()=>typeof croptopExtension.identity),"undefined")
    const profile = store("site-header")
    const studio = store("independent")
    await profile.evaluate(()=>{
      window.changes = 0
      addEventListener("croptop:identity-changed",()=>window.changes++)
    })
    const current = (frame=header) => frame.evaluate(()=>croptopExtension.identity.current())
    assert.equal(await current(),null)
    assert.equal(await store("croptop.preferences").evaluate(()=>typeof croptopExtension.identity),"undefined")
    const resize = async (height, expected) => {
      await header.evaluate((body,h)=>{
        croptopExtension.autoResize()
        body.style.height = h+"px"
      },height)
      await page.waitForFunction(value=>document.querySelector('[data-extension="post-header"]').height===String(value),expected)
    }
    await resize(337,337)
    await resize(1300,1200)
    await resize(20,32)
    await resize(96,96)
    const review = page.locator("dialog[aria-label] iframe")
    async function start(action,request,frame=header) {
      await frame.evaluate((_,[a,r])=>{
        const api = croptopExtension.identity
        window.answer = (a==="connect" ? api.connect(r) : api.approve(r)).catch(e=>e.message)
      },[action,request])
    }
    const answer = (frame=header) => frame.evaluate(()=>window.answer)
    const openReview = async () => {
      await page.getByRole("button",{name:/^(Connect|Review request) at https:\/\/identity.test/}).click()
      const inside = review.contentFrame().locator("body")
      await inside.getByText("Ready").waitFor()
      return inside
    }
    await start("approve","public-request-001")
    assert.equal(await answer(),"Invalid provider request")
    await start("connect","public-request-002")
    assert.equal(providerVisits.length,1)
    const providerBody = await openReview()
    const disclosure = await review.evaluate(el=>el.parentElement.getAttribute("aria-label"))
    assert.equal(disclosure.includes("Studio"),sharing)
    assert.equal(disclosure.includes("Profile"),sharing)
    const details = await providerBody.evaluate(()=>window.review)
    assert.deepEqual([details.site,details.extension,details.postId,details.action,details.request],
      [key,"post-header",post,"connect","public-request-002"])
    assert.equal(providerVisits[1],target.origin+target.pathname+"?bridge=1")
    const wrongType = namespace==="hyperpass" ? "croptop:result" : "hyperpass:result"
    await providerBody.evaluate((_,type)=>window.respond(window.review.nonce,true,type),wrongType)
    await review.evaluate((frame,data)=>{
      window.dispatchEvent(new MessageEvent("message",{source:frame.contentWindow,origin:"https://other.test",data}))
      window.dispatchEvent(new MessageEvent("message",{source:window,origin:"https://identity.test",data}))
    },{type:namespace+":result",nonce:details.nonce,approved:true,account:"Wrong"})
    await providerBody.evaluate(()=>window.respond("wrong"))
    assert.equal(await current(),null)
    await providerBody.evaluate(()=>window.respond(window.review.nonce))
    assert.equal(await answer(),"Peel")
    assert.equal(await current(),"Peel")
    assert.equal(await current(profile),sharing?"Peel":null)
    assert.equal(await current(studio),sharing?"Peel":null)
    assert.equal(await current(store("above-feed")),null)
    assert.equal(await current(banner.locator("body")),null)
    assert.equal(await profile.evaluate(()=>window.changes),sharing?1:0)
    await start("approve","invalid")
    assert.equal(await answer(),"Invalid provider request")
    const requester = sharing ? studio : header
    await start("approve","public-request-004",requester)
    await openReview()
    assert.deepEqual(await providerBody.evaluate(()=>[window.review.extension,window.review.account]),
      [sharing?"independent":"post-header","Peel"])
    await providerBody.evaluate((_,nonce)=>window.respond(nonce,false),details.nonce)
    await providerBody.getByRole("button",{name:"Reserve studio time"}).click()
    assert.equal(await answer(requester),true)
    await start("approve","public-request-005")
    await openReview()
    await page.getByRole("button",{name:"Cancel",exact:true}).click()
    assert.equal(await answer(),"Cancelled")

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
    await start("approve","public-request-006")
    await openReview()
    await page.goBack()
    await review.waitFor({state:"detached"})
    await page.locator('[data-extension="croptop.comments"]').waitFor({state:"detached"})
    assert.equal(await signIn.count(),0)
    await page.getByRole("button",{name:"Disconnect Peel from "+provider}).waitFor()
    await page.locator("#post-frames-container .post-frame").nth(1).click()
    assert.notEqual(await header.evaluate(()=>croptopExtension.postId),post)
    assert.equal(await current(),"Peel")
    await page.goBack()
    await page.locator('[data-extension="post-header"]').waitFor({state:"detached"})
    await card.click()
    await widget.getByRole("button",{name:"Try"}).waitFor()
    assert.equal(await widget.locator("#messages").innerText(),"")
    assert.equal(await current(),"Peel")
    if (sharing) {
      await start("approve","public-request-007",studio)
      await openReview()
      await header.evaluate(()=>croptopExtension.identity.disconnect())
      assert.equal(await answer(studio),"Cancelled")
      assert.equal(await current(profile),null)
      assert.equal(await current(studio),null)
      assert.equal(await profile.evaluate(()=>window.changes),2)
    } else {
      await page.getByRole("button",{name:"Disconnect Peel from "+provider}).click()
    }
    assert.equal(await current(),null)
    assert.equal(requests.length,0)
    await pref.getByText("Saved in this browser.",{exact:true}).waitFor()
    assert.equal(await store("temporary").evaluate(()=>croptopExtension.storage.get("size")),"small")
    await inspect()
    login.identityEnabled = false
    comments.origins=["https://comments.test"]
    await page.goto(home+post+"/")
    assert.equal(await header.evaluate(()=>typeof croptopExtension.identity),"undefined")
    assert.equal(await header.evaluate(()=>typeof croptopExtension.requestSignIn),"function")
    login.identityEnabled = true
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
