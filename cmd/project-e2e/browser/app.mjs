// What a person does in the app, for the steps: every click goes through places.mjs.
import { click, drafts, file, press, still, until } from './lib.mjs'
import { at } from './places.mjs'

/** The seeded projects; edit's part is the name of a widget and of its place. */
export const projects = {
  tides: { place: 'projectTides', folder: 'projects/tides', page: 'projects/tides/pages/main_widget.glimmer.go',
    title: 'Tides today', note: 'High water at noon', button: 'Show the week' },
  berths: { place: 'projectBerths', folder: 'projects/berths', page: 'projects/berths/pages/main_widget.glimmer.go',
    title: 'Free berths', note: 'Two at the pier', button: 'Take one' },
}

/**
 * files are the paths of the repository's copy in this browser, relative to its root, read
 * through the file system the app itself uses; {} when none is mounted.
 */
export const files = page => page.evaluate(() => {
  const out = {}
  const now = (call, ...args) => { // its calls answer before they return
    let got
    fs[call](...args, (err, value) => { got = err ? null : value })
    return got
  }
  const read = path => {
    const st = now('stat', path)
    if (!st) return null
    const fd = now('open', path, fs.constants.O_RDONLY, 0), bytes = new Uint8Array(st.size)
    now('read', fd, bytes, 0, st.size, 0)
    now('close', fd)
    return st.size > 1 << 20 ? `${st.size} bytes` : new TextDecoder().decode(bytes)
  }
  const walk = dir => {
    for (const name of now('readdir', dir) ?? []) {
      const path = `${dir}/${name}`, st = now('stat', path)
      if (st?.isDirectory()) walk(path)
      else out[path] = read(path)
    }
  }
  walk('/repo')
  return out
})
/** local is the copy's file whose path in the repository is path, wherever below /repo the app keeps it; undefined for none. */
export const local = async (page, path) => Object.entries(await files(page)).find(([p]) => p.endsWith('/' + path))?.[1]

/** stored waits until everything the app wrote is in the browser's own storage. */
export const stored = page => until('the browser to store the files', () => page.evaluate(() => !projectfs.pending()))

/** openProject opens a project of the server, in the newest draft when draft is set. */
export async function openProject(page, project, { draft = false } = {}) {
  await click(page, at('openProject'))
  if (draft) await click(page, at('draftFirst'))
  await click(page, at(project.place))
  if (at('projectOpen') !== at(project.place)) await click(page, at('projectOpen'))
  await until(`${project.folder} in the browser`, () => local(page, project.page))
  await still(page)
}

/** edit gives a widget of the page another text, in the inspector. It does not save. */
export async function edit(page, part, text) {
  await click(page, at(part))
  await click(page, at('text'))
  await press(page, 'ControlOrMeta+a')
  await page.keyboard.type(text, { delay: 60 })
  await press(page, 'Tab')
}

/** save saves the page and waits until the browser's file has text. */
export async function save(page, project, text) {
  await press(page, 'ControlOrMeta+s')
  await until(`"${text}" in the browser's file`, async () => (await local(page, project.page))?.includes(text), 10_000)
}

/** sent waits until a draft of the server has text in the project's page, and answers the draft. */
export const sent = (project, text, limit) =>
  until(`"${text}" in a draft`, () => drafts().find(d => file(d, project.page)?.includes(text)), limit)

export async function publish(page) {
  await click(page, at('status'))
  await click(page, at('publish'))
  await click(page, at('publishOK'))
}

export async function signOut(page) {
  await click(page, at('account'))
  await click(page, at('signOut'))
}
