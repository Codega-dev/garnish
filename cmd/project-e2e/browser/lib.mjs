// What browser scripts share: the server under test and pages of the web app on it. The
// app is one canvas, so a script clicks at places and looks at pictures, and learns what
// happened from the server's repository, the page's address and its storage.
//
// The server is cmd/project-e2e's: PROJECT_E2E_DETAILS names the file that says where it
// is and who its people are. PLAYWRIGHT is the folder of an installed Playwright, which
// is no dependency of garnish, and CHROMIUM a browser other than the one that wants.
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { join } from 'node:path'

const need = name => {
  if (!process.env[name]) throw new Error(`${name} is not set, see docs/kb/tools/project-e2e.md`)
  return process.env[name]
}
const { chromium } = createRequire(import.meta.url)(need('PLAYWRIGHT'))

export const server = JSON.parse(readFileSync(need('PROJECT_E2E_DETAILS'), 'utf8'))
export const origin = server.endpoint.replace(/\/query$/, '')
const shots = process.env.PROJECT_E2E_SHOTS

/** control asks the test that holds the server for what no client can do (holdControl in omni). */
export async function control(method, path, query = {}, body) {
  const res = await fetch(`${server.control}${path}?${new URLSearchParams(query)}`, { method, body, headers: { Authorization: `Bearer ${server.secret}` } })
  const text = await res.text()
  if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${text}`)
  return text
}

/** plugin calls a plugin's handler as somebody, and answers its status and JSON. */
export async function plugin(who, handler, body = {}) {
  const res = await fetch(`${origin}/plugin/${handler}`, { method: 'POST', body: JSON.stringify(body),
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${server.people[who].key}` } })
  const text = await res.text()
  return { status: res.status, body: res.ok ? JSON.parse(text) : text }
}

/** git reads the server's bare repository. */
export const git = (...args) => execFileSync('git', ['--git-dir', server.origin, ...args], { encoding: 'utf8', maxBuffer: 1 << 26, stdio: ['ignore', 'pipe', 'pipe'] })
const branch = draft => draft ? `garnish-draft/${draft}` : 'main'
/** file is a file of a draft, '' for the main version, as the repository has it; null when it has none. */
export const file = (draft, path) => { try { return git('show', `${branch(draft)}:${path}`) } catch { return null } }
/** log is the last commits of a draft beyond the main version's, newest first: [author's address, subject]. */
export const log = draft => git('log', '--format=%ae%x09%s', draft ? `main..${branch(draft)}` : 'main').split('\n').filter(Boolean).map(l => l.split('\t'))
/** drafts are the ids of the repository's drafts. */
export const drafts = () => git('for-each-ref', '--format=%(refname:lstrip=3)', 'refs/heads/garnish-draft/').split('\n').filter(Boolean)

/** until waits for cond to answer something true, and answers it. */
export async function until(what, cond, limit = 30_000) {
  for (const end = Date.now() + limit; Date.now() < end; await new Promise(r => setTimeout(r, 200))) {
    const got = await cond()
    if (got) return got
  }
  throw new Error(`timed out waiting for ${what}`)
}

/** launch starts one browser, for all the contexts of a run. It ends with this program. */
export const launch = () => chromium.launch({ executablePath: process.env.CHROMIUM || undefined, args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader'] })

/**
 * person is a browser of somebody's own: storage that no other has, signed in when who is
 * given. Its pages collect what goes wrong in problems (of the program, and what the
 * Content-Security-Policy refused) and refused (requests).
 */
export async function person(browser, who, { width = 1280, height = 800, dark = false } = {}) {
  const context = await browser.newContext({ viewport: { width, height }, colorScheme: dark ? 'dark' : 'light', permissions: ['clipboard-read', 'clipboard-write'] })
  if (dark) await context.addInitScript(theme => { if (location.protocol !== 'about:') localStorage.garnish_theme = theme }, readFileSync(need('PROJECT_E2E_DARK'), 'utf8'))
  if (who) await context.addInitScript(key => { if (location.protocol !== 'about:' && !localStorage.e2e) { localStorage.garnish_apikey = key; localStorage.e2e = 1 } }, server.people[who].key)
  await context.addInitScript(() => document.addEventListener('securitypolicyviolation', e => console.error(`refused by the policy: ${e.violatedDirective} ${e.blockedURI}`)))
  context.problems = []
  context.refused = []
  context.on('page', page => {
    page.asking = new Set()
    page.on('request', r => { if (r.url().includes('/plugin/git.')) page.asking.add(r) })
    for (const end of ['requestfinished', 'requestfailed']) page.on(end, r => page.asking.delete(r))
    page.on('pageerror', e => context.problems.push(`pageerror: ${e.message}`))
    page.on('console', m => { if (m.type() === 'error' && !m.text().startsWith('Failed to load resource')) context.problems.push(`console: ${m.text()}`) })
    page.on('response', r => { if (r.status() >= 400) context.refused.push(`${r.status()} ${new URL(r.url()).pathname}`) })
  })
  return context
}

/**
 * keeps says where in a browser a text is kept: in localStorage or in a file of any
 * person's copy, as it is or within JSON, which has a file's bytes as base64.
 */
export const keeps = (page, text) => page.evaluate(async text => {
  const looks = [text, ...[0, 1, 2].map(n => btoa('x'.repeat(n) + text).slice(n ? 4 : 0, -4))]
  const has = s => looks.some(l => s.includes(l))
  const done = req => new Promise((ok, no) => { req.onsuccess = () => ok(req.result); req.onerror = () => no(req.error) })
  const found = Object.entries(localStorage).filter(e => has(e.join())).map(([k]) => `localStorage ${k}`)
  for (const { name } of await indexedDB.databases()) {
    const db = await done(indexedDB.open(name))
    for (const store of db.objectStoreNames) {
      for (const f of await done(db.transaction(store).objectStore(store).getAll())) {
        if (f.data && has(new TextDecoder().decode(f.data))) found.push(name + f.path)
      }
    }
    db.close()
  }
  return found
}, text)

/** account calls a route of a person's own account, such as their keys. */
export async function account(who, method, path) {
  const res = await fetch(origin + path, { method, headers: { Authorization: `Bearer ${server.people[who].key}` } })
  const text = await res.text()
  if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${text}`)
  return text ? JSON.parse(text) : null
}

/** open opens the app in a new tab of a person's browser and waits until it has drawn itself. */
export async function open(context, { hash = '' } = {}) {
  const page = await context.newPage()
  await page.goto(origin + '/' + hash)
  await drawn(page)
  return page
}

/** drawn waits until the application has taken the place of the loader. */
export const drawn = async page => {
  await page.waitForSelector('canvas', { state: 'attached', timeout: 120_000 })
  await page.waitForSelector('#loader', { state: 'detached', timeout: 120_000 })
}

/** still waits until the picture stays the same for a moment, and keeps it when it has a name; a blinking caret never does. */
export async function still(page, name) {
  let last, same = 0
  for (let i = 0; i < 12 && same < 2; i++) {
    const now = await page.screenshot()
    same = last && now.equals(last) ? same + 1 : 0
    last = now
    await page.waitForTimeout(250)
  }
  if (name) await shot(page, name)
  return last
}

/** answered waits until the app has what it asked the git plugin, and shows it. */
export async function answered(page) {
  let quiet = 0
  await until('the answers of the git plugin', async () => {
    quiet = page.asking.size ? 0 : quiet + 1
    return quiet > 5
  })
  await still(page)
}

export const shot = async (page, name) => { if (shots) await page.screenshot({ path: join(shots, name + '.png') }) }

// Held for some frames, as a person's: the application looks at its input once a frame,
// and a frame can be long on a busy machine. A page behind another one draws none.
const frames = page => Promise.race([page.waitForTimeout(3000), Promise.all([page.waitForTimeout(100),
  page.evaluate(() => new Promise(done => { let n = 3; const next = () => n-- ? requestAnimationFrame(next) : done(); next() })).catch(() => {})])]) // a click may load the page anew
export async function hold(page, [x, y], more) {
  await page.mouse.move(x, y)
  await page.mouse.down(more)
  await frames(page)
  await page.mouse.up(more)
}
export const click = async (page, at, more) => { await hold(page, at, more); await still(page) }
export async function press(page, keys) {
  const held = keys.split('+')
  await still(page)
  for (const k of held) { await page.keyboard.down(k); await frames(page) }
  for (const k of held.reverse()) { await page.keyboard.up(k); await frames(page) }
}
export const type = (page, text) => page.keyboard.type(text, { delay: 60 })

/** askCorp sends a browser's sign-in to the test's provider: the page asks for Google, which its server does not have. */
export const askCorp = context => context.route('**/auth/google/login*', r => r.continue({ url: r.request().url().replace('/auth/google/', '/auth/corp/') }))

/** signInAt fills the form of the test's sign-in provider. */
export async function signInAt(page, who) {
  await page.waitForSelector('input[name=email]')
  await page.fill('input[name=email]', server.people[who].email)
  await page.fill('input[name=password]', server.people[who].password)
  await Promise.all([page.waitForURL(u => u.origin === origin, { timeout: 30_000 }), page.click('button, input[type=submit]')])
}
