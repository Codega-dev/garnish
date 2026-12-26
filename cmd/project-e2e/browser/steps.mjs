// The web app on a real omni server, in numbered steps: node steps.mjs [pattern]. Each
// step has browsers and drafts of its own, so a few run at the same time.
import assert from 'node:assert/strict'
import { edit, files, local, openProject, projects, publish, save, sent, signOut, stored } from './app.mjs'
import { click, control, drafts, drawn, file, launch, log, open, origin, person, plugin, press, server, shot, signInAt, still, until } from './lib.mjs'
import { at as place, places } from './places.mjs'

const pattern = new RegExp(process.argv[2] ?? '.')
const browser = await launch()
const steps = []
// What this server refuses somebody who is no operator and has no chat, of all the app asks.
const REFUSED = ['401 /authorize', '404 /schema/fragments', '401 /schema/describe', '403 /plugin/chat.conversations.import']
/** step adds one: needs are the places it clicks at, and one that is alone runs after the others. */
const step = (name, needs, run, { alone = false } = {}) => { if (pattern.test(name)) steps.push({ name, needs, run, alone }) }
const AT_ONCE = 4 // a page takes a second of all the machine's cores to start

step('01 signing in, under the policy', [], async at => {
  const eli = await at.person()
  // The page asks for Google, which the test's server does not have; its provider is called corp.
  await eli.route('**/auth/google/login*', r => r.continue({ url: r.request().url().replace('/auth/google/', '/auth/corp/') }))
  const page = await eli.newPage()
  const asked = []
  page.on('request', r => asked.push(r.url()))
  const first = await page.goto(origin + '/')
  const policy = first.headers()['content-security-policy'] ?? ''
  assert.match(policy, /script-src 'self' 'wasm-unsafe-eval' 'sha256-/)
  await signInAt(page, 'eli')
  await drawn(page)
  await still(page, '01-signed-in')
  const key = await page.evaluate(() => localStorage.garnish_apikey)
  assert.ok(key)
  assert.ok(!page.url().includes(key), 'the key stays in the address')
  assert.ok(!asked.some(u => u.split('#')[0].includes(key)), 'the key was sent in an address')
  assert.equal(await page.evaluate(() => typeof projectfs), 'object')
  at.fine(eli)
})

step('02 a reader starts, and starts again', [], async at => {
  const rita = await at.person('rita')
  const page = await open(rita)
  await still(page, '02-reader')
  await page.reload()
  await drawn(page)
  await still(page)
  at.fine(rita)
})

// From here on the steps go through the project screens. Every text has this run's mark in
// it, so a step finds its own draft among those of the others.
const { tides, berths } = projects
const mark = Date.now().toString(36)
const TIDES = ['openProject', 'projectTides', 'projectOpen', 'text'], BERTHS = ['openProject', 'projectBerths', 'projectOpen', 'text']
const word = (at, text) => `${text} ${mark}${at.name}`

step('03 opening, editing, saving, and the commit', [...TIDES, 'title'], async at => {
  const eli = await at.person('eli')
  const page = await open(eli)
  await openProject(page, tides)
  await still(page, '03-open')
  const have = await files(page)
  assert.ok(Object.keys(have).some(p => p.endsWith(tides.folder + '/assets/pier.png')))
  assert.ok(!Object.keys(have).some(p => p.endsWith('/survey.bin')), 'a file over 5 MiB was loaded')
  const before = drafts()
  await page.waitForTimeout(5000)
  assert.deepEqual(drafts().filter(d => d.startsWith('tides') && !before.includes(d)), [], 'looking made a draft')
  const text = word(at, 'Tides now')
  await edit(page, 'title', text)
  await still(page, '03-edited')
  await save(page, tides, text)
  const draft = await sent(tides, text)
  await still(page, '03-sent')
  assert.equal(log(draft)[0][0], server.people.eli.email)
  assert.ok(!file('', tides.page).includes(text), 'the main version changed')
  assert.equal(file(draft, tides.page), file('', tides.page).replace(tides.title, text), 'more than the text changed')

  await page.reload()
  await drawn(page)
  await until('the edit after a reload', async () => (await local(page, tides.page))?.includes(text))
  await still(page, '03-reloaded')
  at.fine(eli)
})

step('04 closing the tab right after saving', [...BERTHS, 'note'], async at => {
  const eli = await at.person('eli')
  let page = await open(eli)
  await openProject(page, berths)
  const text = word(at, 'Closed')
  await edit(page, 'note', text)
  await press(page, 'ControlOrMeta+s')
  let asked = false
  page.on('dialog', d => { asked = true; return d.accept() })
  await Promise.all([page.waitForEvent('close'), page.close({ runBeforeUnload: true })])
  console.log(`      closing the tab ${asked ? 'asked first' : 'asked nothing'}`)
  page = await open(eli)
  await until('the edit in the new tab', async () => (await local(page, berths.page))?.includes(text))
  await sent(berths, text)
  await still(page, '04-again')
  at.fine(eli)
})

step('05 offline, a reload, and online again', [...TIDES, 'title', 'note'], async at => {
  const eli = await at.person('eli')
  const page = await open(eli)
  await openProject(page, tides)
  await stored(page)
  // The server is out of reach for the app, but the page itself still loads.
  const api = u => u.origin === origin && /^\/(plugin|query|schema|auth|apps|files)\b/.test(u.pathname)
  await eli.route(api, r => r.abort('internetdisconnected'))
  const first = word(at, 'Offline')
  await edit(page, 'title', first)
  await save(page, tides, first)
  await still(page, '05-offline')
  await page.reload()
  await drawn(page)
  await until('the edit after a reload', async () => (await local(page, tides.page))?.includes(first))
  await still(page, '05-reloaded')
  assert.ok(!drafts().some(d => file(d, tides.page)?.includes(first)))
  await eli.unroute(api)
  const draft = await sent(tides, first, 90_000)
  // Without any network the browser cannot load the page, and what was saved waits.
  await eli.setOffline(true)
  const second = word(at, 'Cable out')
  await edit(page, 'note', second)
  await save(page, tides, second)
  await stored(page)
  await page.reload().then(() => console.log('      the page loads without a network'), () => {})
  await eli.setOffline(false)
  await page.goto(origin + '/')
  await drawn(page)
  assert.equal(await sent(tides, second, 90_000), draft)
  assert.ok(file(draft, tides.page).includes(first))
  await still(page, '05-online')
})

step('06 two people in one draft', [...BERTHS, 'draftFirst', 'title', 'note', 'button', 'status', 'conflictMine'], async at => {
  const [eli, emma] = await Promise.all([at.person('eli'), at.person('emma')])
  const [a, b] = await Promise.all([open(eli), open(emma)])
  await openProject(a, berths)
  const [one, two, mine, theirs] = ['Eli', 'Emma', 'Mine', 'Theirs'].map(w => word(at, w))
  await edit(a, 'title', one)
  await save(a, berths, one)
  const draft = await sent(berths, one)
  await openProject(b, berths, { draft: true })
  await until("eli's edit at emma's", async () => (await local(b, berths.page))?.includes(one))
  await edit(b, 'button', two)
  await save(b, berths, two)
  assert.equal(await sent(berths, two), draft)
  await until("emma's edit at eli's", async () => (await local(a, berths.page))?.includes(two), 90_000)
  assert.ok(file(draft, berths.page).includes(one))
  await still(a, '06-eli-has-both')
  // The same text, from both: one wins the server, the other is asked.
  await Promise.all([edit(a, 'note', theirs), edit(b, 'note', mine)])
  await save(a, berths, theirs)
  assert.equal(await sent(berths, theirs), draft)
  await save(b, berths, mine)
  await b.waitForTimeout(5000)
  await still(b, '06-conflict')
  assert.ok(file(draft, berths.page).includes(theirs), 'the conflict was sent')
  assert.ok((await local(b, berths.page)).includes(mine), "emma's text is gone")
  await click(b, place('status'))
  await still(b, '06-conflict-menu')
  await click(b, place('conflictMine'))
  assert.equal(await sent(berths, mine), draft)
  await until("emma's choice at eli's", async () => (await local(a, berths.page))?.includes(mine), 90_000)
  at.fine(eli)
  at.fine(emma)
}, { alone: true }) // it opens the newest draft

step('07 a second tab', [...TIDES, 'title'], async at => {
  const eli = await at.person('eli')
  const first = await open(eli)
  await openProject(first, tides)
  const second = await open(eli)
  await second.waitForTimeout(3000)
  await still(second, '07-second-tab')
  assert.deepEqual(await files(second), {}, 'both tabs have the repository')
  const text = word(at, 'First tab')
  await edit(first, 'title', text)
  await save(first, tides, text)
  await sent(tides, text)
  await first.close()
  await second.reload()
  await drawn(second)
  await until('the repository in the tab that is left', async () => (await local(second, tides.page))?.includes(text))
  await still(second, '07-took-over')
  at.fine(eli)
})

step('08 a reader is told', [...BERTHS, 'title'], async at => {
  const rita = await at.person('rita')
  const page = await open(rita)
  await openProject(page, berths)
  const text = word(at, 'Rita')
  await edit(page, 'title', text)
  await press(page, 'ControlOrMeta+s')
  await page.waitForTimeout(5000)
  await still(page, '08-reader')
  assert.ok(!drafts().some(d => file(d, berths.page)?.includes(text)))
  at.fine(rita, '403 /plugin/git.commit')
})

step('09 publishing', [...BERTHS, 'title', 'status', 'publish', 'publishOK'], async at => {
  const emma = await at.person('emma')
  const page = await open(emma)
  await openProject(page, berths)
  const text = word(at, 'Published')
  await edit(page, 'title', text)
  await save(page, berths, text)
  const draft = await sent(berths, text)
  await publish(page)
  await until('the main version', () => file('', berths.page).includes(text))
  await until('the draft to go', () => !drafts().includes(draft))
  await still(page, '09-published')
  assert.ok((await control('GET', '/published', { path: 'guides/watch.md' })).includes('Keep the light.'), 'a page of the wiki changed')
  assert.equal((await plugin('rita', 'wiki.page', { path: 'guides/watch.md' })).status, 200)
  at.fine(emma)
})

step('10 a new project', ['newProject', 'newProjectName', 'newProjectCreate'], async at => {
  const emma = await at.person('emma')
  const page = await open(emma)
  await click(page, place('newProject'))
  await still(page, '10-dialog')
  await click(page, place('newProjectName'))
  const name = `lights${mark}`
  await page.keyboard.type(name, { delay: 60 })
  await click(page, place('newProjectCreate'))
  const draft = await until('the project in a draft', () => drafts().find(d => file(d, `projects/${name}/garnish.json`) ?? file(d, `${name}/garnish.json`)))
  await still(page, '10-new-project')
  assert.equal(log(draft).at(-1)[0], server.people.emma.email)
  at.fine(emma)
})

step('11 somebody else in the same browser', [...TIDES, 'title', 'account', 'signOut'], async at => {
  const shared = await at.person('eli')
  await shared.route('**/auth/google/login*', r => r.continue({ url: r.request().url().replace('/auth/google/', '/auth/corp/') }))
  const page = await open(shared)
  await openProject(page, tides)
  const text = word(at, 'Private')
  await edit(page, 'title', text)
  await save(page, tides, text)
  await sent(tides, text)
  await signOut(page)
  await until('the key to go', () => page.evaluate(() => !localStorage.garnish_apikey).catch(() => false))
  await shot(page, '11-signed-out')
  await shared.clearCookies() // the provider would know them again
  if (page.url().startsWith(origin)) await page.reload().catch(() => {})
  await signInAt(page, 'emma')
  await drawn(page)
  await still(page, '11-emma')
  assert.ok(!JSON.stringify(await files(page)).includes(text), "emma's browser has eli's file")
  await openProject(page, tides)
  assert.ok(!(await local(page, tides.page)).includes(text))
  at.fine(shared)
})

const began = Date.now()
const failed = [], later = []
async function carryOut({ name, needs, run }) {
  const missing = needs.filter(n => !places[n])
  if (missing.length) {
    later.push(name)
    console.log(`later ${name}: places.mjs does not say where these are: ${missing.join(', ')}`)
    return
  }
  const contexts = [], start = Date.now()
  const at = {
    name: name.slice(0, 2),
    async person(who, more) { const c = await person(browser, who, more); contexts.push(c); return c },
    /** fine fails when the program complained or a request was refused that is not in but, "status path". */
    fine(context, ...but) {
      assert.deepEqual(context.problems, [])
      assert.deepEqual(context.refused.filter(r => ![...REFUSED, ...but].includes(r)), [])
    },
  }
  try {
    await run(at)
    console.log(`ok    ${name} (${((Date.now() - start) / 1000).toFixed(1)}s)`)
  } catch (err) {
    failed.push(name)
    console.log(`FAIL  ${name}: ${err.stack}`)
    for (const [i, c] of contexts.entries()) {
      console.log(`  browser ${i + 1}: refused ${c.refused.join(', ') || 'nothing'}; ${c.problems.join('\n') || 'no problems'}`)
      for (const [j, page] of c.pages().entries()) await still(page, `${at.name}-failed-${i + 1}-${j + 1}`).catch(() => {})
    }
  } finally {
    await Promise.all(contexts.map(c => c.close().catch(() => {})))
  }
}
const together = steps.filter(s => !s.alone)
await Promise.all(Array.from({ length: AT_ONCE }, async () => { while (together.length) await carryOut(together.shift()) }))
for (const s of steps.filter(s => s.alone)) await carryOut(s)
await browser.close()
console.log(`${steps.length - failed.length - later.length} of ${steps.length} steps passed, ${failed.length} failed, ${later.length} wait for their places, in ${((Date.now() - began) / 1000).toFixed(1)}s`)
process.exitCode = failed.length ? 1 : 0
