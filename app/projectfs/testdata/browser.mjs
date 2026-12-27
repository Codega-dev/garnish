// Runs the scenario, and what only a browser can show, in Chromium: PLAYWRIGHT=<folder
// of an installed Playwright> node browser.mjs <test.wasm> <projectfs.js> <wasm_exec.js>
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { createServer } from 'node:http'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { scenario } from './scenario.mjs'

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT)
const [wasm, projectfs, wasmExec] = process.argv.slice(2)

// run is what the page does for tab.run.
const runScript = `"use strict"
const program = WebAssembly.compileStreaming(fetch("test.wasm"))
async function run(test, phase, env) {
  await projectfs.ready
  projectfs.onchange = projectfs.onstatus = null
  const go = new Go()
  go.argv = ["projectfs.test", "-test.run=^(" + test + ")$", "-test.v"]
  go.env = { ...projectfs.env, PHASE: phase, ...env }
  let code
  go.exit = c => { code = c }
  await go.run(await WebAssembly.instantiate(await program, go.importObject))
  for (const timer of go._scheduledTimeouts.values()) clearTimeout(timer) // Go leaves them
  return code
}`
const page = `<!DOCTYPE html><title>projectfs</title><link rel="icon" href="data:,">
<script src="projectfs.js"></script><script src="wasm_exec.js"></script><script src="run.js"></script>`
const served = {
  '/': ['text/html', page],
  '/run.js': ['text/javascript', runScript],
  '/projectfs.js': ['text/javascript', readFileSync(projectfs)],
  '/wasm_exec.js': ['text/javascript', readFileSync(wasmExec)],
  '/test.wasm': ['application/wasm', readFileSync(wasm)],
}
const server = createServer((req, res) => {
  const [type, body] = served[req.url] ?? ['text/plain', '']
  // As omni serves the web app.
  res.setHeader('Content-Security-Policy', "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; img-src data:; object-src 'none'")
  res.setHeader('Content-Type', type)
  res.end(body)
})
await new Promise(ok => server.listen(0, 'localhost', ok))
const origin = `http://localhost:${server.address().port}`

// The browser has its profile on the disk; one without keeps its databases in memory.
const profile = mkdtempSync(join(tmpdir(), 'projectfs-'))
const executablePath = process.env.CHROMIUM || undefined
const launch = () => chromium.launchPersistentContext(profile, { executablePath })
let browser = await launch()
// Chromium goes by the room it saw for half a minute, so little room needs a new browser
// each time. A limit does not hold in one with a profile.
const small = await chromium.launch({ executablePath })

const check = (ok, what) => {
  console.log(`--- ${ok ? 'PASS' : 'FAIL'}: ${what}`)
  if (!ok) throw new Error(what)
}

async function open({ bare = false, full = false, apart = false, broken = '' } = {}) {
  const page = await (full ? await small.newContext() : browser).newPage()
  if (full) {
    const cdp = await page.context().newCDPSession(page)
    await cdp.send('Storage.overrideQuotaForOrigin', { origin, quotaSize: 1_000_000 })
    await page.exposeFunction('makeRoom', () => cdp.send('Storage.overrideQuotaForOrigin', { origin }))
  }
  page.on('console', m => console.log(m.text()))
  page.on('pageerror', e => { console.log(`--- FAIL: page error: ${e.stack}`); process.exitCode = 1 })
  if (bare) {
    await page.addInitScript(() => {
      Object.defineProperty(globalThis, 'indexedDB', { value: undefined })
      Object.defineProperty(navigator, 'locks', { value: undefined })
    })
  }
  if (apart) await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }))
  if (broken) {
    await page.addInitScript(broken => {
      const { open } = IDBFactory.prototype, { getAll } = IDBObjectStore.prototype
      const failing = () => {
        const request = { error: new DOMException('injected', 'UnknownError') }
        if (broken !== 'silent') setTimeout(() => request.onerror())
        return request
      }
      if (broken === 'read') IDBObjectStore.prototype.getAll = failing
      else IDBFactory.prototype.open = failing
      globalThis.heal = () => {
        IDBFactory.prototype.open = open
        IDBObjectStore.prototype.getAll = getAll
      }
    }, broken)
  }
  await page.goto(origin)
  return {
    page,
    async run(test, phase = '', env = {}) {
      console.log(`=== ${test} ${phase}`)
      const code = await page.evaluate(([test, phase, env]) => run(test, phase, env), [test, phase, env])
      if (code !== 0) throw new Error(`${test} ${phase}: exit code ${code}`)
    },
    close: () => page.close(),
  }
}

// leaving closes the tab as a person does, and answers whether the browser asked first.
async function leaving({ page }) {
  let asked = false
  page.on('dialog', d => { asked = d.type() === 'beforeunload'; return d.accept() })
  await page.mouse.click(5, 5) // the browser asks nobody who has not touched the page
  await Promise.all([page.waitForEvent('close'), page.close({ runBeforeUnload: true })])
  return asked
}

try {
  await scenario(open)

  let tab = await open()
  await tab.run('TestPhase', 'write')
  await tab.page.reload()
  await tab.run('TestPhase', 'rename')
  await tab.page.reload()
  await tab.run('TestPhase', 'renamed')

  tab.run('TestPhase', 'leave').catch(() => {}) // the page is gone before it can answer
  await tab.page.waitForURL('about:blank')
  await tab.page.goto(origin)
  await tab.run('TestPhase', 'left')
  tab.run('TestPhase', 'flush').catch(() => {})
  await tab.page.waitForURL('about:blank')
  await tab.page.goto(origin)
  await tab.run('TestPhase', 'flushed')
  await browser.close()
  browser = await launch()
  tab = await open()
  await tab.run('TestPhase', 'left')
  check(!await leaving(tab), 'closing the tab asks nothing when everything is stored')

  tab = await open({ full: true })
  await tab.run('TestPhase', 'unsaved')
  check(await leaving(tab), 'closing the tab asks when something is not stored')

  tab = await open({ bare: true })
  await tab.run('TestPhase', 'memory')
  check(!await leaving(tab), 'closing a tab with everything in memory asks nothing')
  tab = await open({ bare: true })
  await tab.run('TestPhase', 'memory', { UNSENT: '1' })
  check(await leaving(tab), 'closing a tab with unsent changes in memory asks')
  for (const unsaved of ['1', '']) {
    tab = await open()
    await tab.run('TestPhase', 'edits', { UNSAVED: unsaved })
    check(await leaving(tab) === (unsaved === '1'), `edits in no file: closing the tab asks: ${unsaved === '1'}`)
  }
  if (!process.exitCode) console.log('=== done')
} catch (e) {
  console.log(e)
  process.exitCode = 1
} finally {
  await browser.close()
  await small.close()
  rmSync(profile, { recursive: true, force: true })
  server.close()
}
