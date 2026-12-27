// Runs the scenario in Node.js, on as much of IndexedDB and Web Locks as projectfs.js
// uses: node node.mjs <test.wasm> <projectfs.js> <wasm_exec.js>
import { readFileSync } from 'node:fs'
import { exit } from 'node:process'
import { scenario } from './scenario.mjs'

const [wasm, projectfs, wasmExec] = process.argv.slice(2)
const program = new WebAssembly.Module(readFileSync(wasm))
const scripts = [projectfs, wasmExec].map(name => readFileSync(name, 'utf8'))

const databases = new Map() // name -> { version, records: Map of records by path, open: Set of connections }
let full = false
globalThis.makeRoom = () => { full = false }
globalThis.stores = (database, path) => databases.get(database).records.has(path)

const answer = (request, result) => setTimeout(() => {
  request.result = result
  request.onsuccess?.()
})

class Transaction {
  constructor(records, tab) {
    this.records = records
    this.tab = tab
    this.writes = []
  }
  objectStore() {
    const { records, writes, tab } = this
    return {
      put: record => { writes.push([record.path, structuredClone(record)]) },
      delete: path => { writes.push([path]) },
      getAll(after, count) {
        const request = {}
        if (tab.broken === 'read') {
          failing(request, 'UnknownError')
          return request
        }
        const paths = [...records.keys()].sort().filter(path => after === undefined || path > after)
        answer(request, paths.slice(0, count).map(path => structuredClone(records.get(path))))
        return request
      },
    }
  }
  // The transaction outlives the tab, as in a browser.
  commit() {
    setTimeout(() => {
      if ((full || this.refused) && this.writes.some(([, record]) => record)) {
        this.error = Object.assign(new Error('no room'), { name: 'QuotaExceededError' })
        this.onabort()
        return
      }
      for (const [path, record] of this.writes) {
        if (record) this.records.set(path, record)
        else this.records.delete(path)
      }
      const state = this.records.get('/state')
      if (state) {
        const file = '/n-' + new TextDecoder().decode(state.data)
        if (!this.records.has(file) && file !== '/n--1') {
          console.log(`--- FAIL: /state is stored ahead of ${file}`)
          exit(1)
        }
      }
      this.oncomplete()
    }, this.slow ? 100 : 1)
  }
}

const failing = (request, name) => setTimeout(() => {
  request.error = Object.assign(new Error('injected ' + name), { name })
  request.onerror?.()
})

// broken is how a tab's IndexedDB fails until heal: 'open', 'read', 'home', which stores
// nothing of /home and is slow with the rest, or 'silent', which answers nothing. '' is not
// at all.
const fakeDBOf = tab => ({
  open(name, version) {
    const request = {}
    if (tab.broken === 'silent') return request
    if (tab.broken === 'open') {
      failing(request, 'UnknownError')
      return request
    }
    setTimeout(async () => {
      if (!databases.has(name)) databases.set(name, { version: 0, records: new Map(), open: new Set() })
      const db = databases.get(name)
      if (version < db.version) return failing(request, 'VersionError')
      if (version > db.version) {
        for (const other of db.open) other.onversionchange?.()
        while (db.open.size > 0) await new Promise(ok => setTimeout(ok, 5))
      }
      const connection = {
        tab,
        createObjectStore() {},
        transaction: () => {
          if (!db.open.has(connection)) throw Object.assign(new Error('closed'), { name: 'InvalidStateError' })
          const transaction = new Transaction(db.records, tab)
          transaction.refused = tab.broken === 'home' && name === 'projectfs.home'
          transaction.slow = tab.broken === 'home' && name !== 'projectfs.home'
          return transaction
        },
        close() { db.open.delete(connection) },
      }
      db.open.add(connection)
      request.result = connection
      if (db.version === 0) request.onupgradeneeded?.()
      db.version = version
      request.onsuccess()
    })
    return request
  },
  deleteDatabase(name) {
    const request = {}
    databases.delete(name)
    answer(request)
    return request
  },
})
globalThis.IDBKeyRange = { lowerBound: path => path }

const held = new Map() // name -> the tab that has the lock
const locksOf = tab => ({
  async request(name, { signal }, run) {
    while (held.has(name)) {
      if (signal.aborted) throw signal.reason
      await new Promise(ok => setTimeout(ok, 5))
    }
    held.set(name, tab)
    await run()
    held.delete(name)
  },
})

const only = globalThis.process
const define = (name, value) => Object.defineProperty(globalThis, name, { value, configurable: true, writable: true })

async function open({ bare = false, full: little = false, apart = false, broken = '' } = {}) {
  full = little
  const tab = { broken }
  const mine = {} // the globals of this tab
  const enter = () => { for (const [name, value] of Object.entries(mine)) define(name, value) }
  Object.assign(mine, {
    indexedDB: bare ? undefined : fakeDBOf(tab), navigator: bare || apart ? {} : { locks: locksOf(tab) },
    heal: () => { tab.broken = '' },
  })
  enter()
  for (const name of ['fs', 'path']) delete globalThis[name]
  for (const script of scripts) (0, eval)(script)
  for (const name of ['fs', 'process', 'path', 'projectfs', 'Go']) mine[name] = globalThis[name]
  await mine.projectfs.ready
  tab.run = async (test, phase = '') => {
    enter()
    console.log(`=== ${test} ${phase}`)
    mine.projectfs.onchange = mine.projectfs.onstatus = null
    const go = new mine.Go()
    go.argv = ['projectfs.test', `-test.run=^(${test})$`, '-test.v']
    go.env = { ...mine.projectfs.env, PHASE: phase }
    let code
    go.exit = c => { code = c }
    await go.run(await WebAssembly.instantiate(program, go.importObject))
    for (const timer of go._scheduledTimeouts.values()) clearTimeout(timer) // Go leaves them
    if (code !== 0) only.exit(1)
  }
  tab.close = async () => {
    for (const [name, owner] of held) if (owner === tab) held.delete(name)
    for (const { open } of databases.values()) for (const c of open) if (c.tab === tab) open.delete(c)
  }
  return tab
}

await scenario(open)
let tab = await open()
await tab.run('TestPhase', 'flush')
await tab.close() // as a crash does: nothing that waits is stored
tab = await open()
await tab.run('TestPhase', 'flushed')
await tab.close()
tab = await open({ broken: 'home' })
await tab.run('TestPhase', 'half')
await tab.close()
console.log('=== done')
only.exit(0) // a closed tab may still try something
