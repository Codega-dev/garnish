// Runs the scenario in Node.js, on as much of IndexedDB and Web Locks as projectfs.js
// uses: node node.mjs <test.wasm> <projectfs.js> <wasm_exec.js>
import { readFileSync } from 'node:fs'
import { exit } from 'node:process'
import { scenario } from './scenario.mjs'

const [wasm, projectfs, wasmExec] = process.argv.slice(2)
const program = new WebAssembly.Module(readFileSync(wasm))
const scripts = [projectfs, wasmExec].map(name => readFileSync(name, 'utf8'))

const databases = new Map() // name -> Map of records by path
let full = false
globalThis.makeRoom = () => { full = false }

const answer = (request, result) => setTimeout(() => {
  request.result = result
  request.onsuccess?.()
})

class Transaction {
  constructor(records) {
    this.records = records
    this.writes = []
  }
  objectStore() {
    const { records, writes } = this
    return {
      put: record => { writes.push([record.path, structuredClone(record)]) },
      delete: path => { writes.push([path]) },
      getAll(after, count) {
        const request = {}
        const paths = [...records.keys()].sort().filter(path => after === undefined || path > after)
        answer(request, paths.slice(0, count).map(path => structuredClone(records.get(path))))
        return request
      },
    }
  }
  // The transaction outlives the tab, as in a browser.
  commit() {
    setTimeout(() => {
      if (full && this.writes.some(([, record]) => record)) {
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
    }, 1)
  }
}

const fakeDB = {
  open(name) {
    const request = {}
    setTimeout(() => {
      const isNew = !databases.has(name)
      if (isNew) databases.set(name, new Map())
      const records = databases.get(name)
      request.result = { createObjectStore() {}, transaction: () => new Transaction(records), close() {} }
      if (isNew) request.onupgradeneeded()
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
}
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

async function open({ bare = false, full: little = false } = {}) {
  full = little
  const tab = {}
  const mine = {} // the globals of this tab
  const enter = () => { for (const [name, value] of Object.entries(mine)) define(name, value) }
  Object.assign(mine, { indexedDB: bare ? undefined : fakeDB, navigator: bare ? {} : { locks: locksOf(tab) } })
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
  tab.close = async () => { for (const [name, owner] of held) if (owner === tab) held.delete(name) }
  return tab
}

await scenario(open)
console.log('=== done')
only.exit(0) // a closed tab may still try something
