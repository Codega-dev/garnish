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
export async function person(browser, who, { width = 1280, height = 800 } = {}) {
  const context = await browser.newContext({ viewport: { width, height }, permissions: ['clipboard-read', 'clipboard-write'] })
  if (who) await context.addInitScript(key => { if (location.protocol !== 'about:' && !localStorage.e2e) { localStorage.garnish_apikey = key; localStorage.e2e = 1 } }, server.people[who].key)
  await context.addInitScript(() => document.addEventListener('securitypolicyviolation', e => console.error(`refused by the policy: ${e.violatedDirective} ${e.blockedURI}`)))
  context.problems = []
  context.refused = []
  context.on('page', page => {
    page.on('pageerror', e => context.problems.push(`pageerror: ${e.message}`))
    page.on('console', m => { if (m.type() === 'error' && !m.text().startsWith('Failed to load resource')) context.problems.push(`console: ${m.text()}`) })
    page.on('response', r => { if (r.status() >= 400) context.refused.push(`${r.status()} ${new URL(r.url()).pathname}`) })
  })
  return context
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
export const shot = async (page, name) => { if (shots) await page.screenshot({ path: join(shots, name + '.png') }) }

// Held for some frames, as a person's: the application looks at its input once a frame,
// and a frame can be long on a busy machine.
export const hold = (page, [x, y], more = {}) => page.mouse.click(x, y, { delay: 120, ...more })
export const click = async (page, at, more) => { await hold(page, at, more); await still(page) }
export async function press(page, keys) {
  await still(page)
  await page.keyboard.press(keys, { delay: 250 })
}
export const type = (page, text) => page.keyboard.type(text, { delay: 60 })

/** signInAt fills the form of the test's sign-in provider. */
export async function signInAt(page, who) {
  await page.waitForSelector('input[name=email]')
  await page.fill('input[name=email]', server.people[who].email)
  await page.fill('input[name=password]', server.people[who].password)
  await Promise.all([page.waitForURL(u => u.origin === origin, { timeout: 30_000 }), page.click('button, input[type=submit]')])
}
