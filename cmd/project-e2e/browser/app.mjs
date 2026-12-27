// What a person does in the app, for the steps: every click goes through places.mjs.
import { answered, click, drafts, drawn, file, git, hold, plugin, press, signInAt, still, until } from './lib.mjs'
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

/** openProject opens a project of the server, in the newest draft when draft is set. shot names a picture of the dialog. */
export async function openProject(page, project, { draft = false, shot = '' } = {}) {
  await still(page) // the bar has another button in that place until the app knows the server's projects
  await click(page, at('openProject'))
  await answered(page) // the dialog grows with the lists
  if (draft) {
    await click(page, at('version'))
    await click(page, at('draftFirst'))
    await answered(page)
  }
  if (shot) await still(page, shot)
  await click(page, at(project.place))
  await click(page, at('projectOpen'))
  await until(`${project.folder} in the browser`, () => local(page, project.page))
  await still(page)
}

/** edit gives a widget of the page another text, in the inspector. It does not save. */
export async function edit(page, part, text) {
  await click(page, at(part))
  await click(page, at(part === 'button' ? 'buttonText' : 'text'))
  await press(page, 'ControlOrMeta+a')
  await page.keyboard.type(text, { delay: 60 })
  await press(page, 'Tab')
}

export const saveKey = page => press(page, 'ControlOrMeta+s')

/** save saves the page and waits until the browser's file has text. */
export async function save(page, project, text) {
  await saveKey(page)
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

/** published publishes a draft as somebody at another computer. */
export async function published(who, draft) {
  const res = await plugin(who, 'git.publish', { worktree: draft, expect_head: git('rev-parse', `garnish-draft/${draft}`).trim() })
  if (res.body?.status !== 'published') throw new Error(`git.publish: ${res.status} ${JSON.stringify(res.body)}`)
}

/** signedIn says whether the browser has a sign-in. */
export const signedIn = page => page.evaluate(() => !!localStorage.garnish_apikey)

export async function signOut(page) {
  await click(page, at('account'))
  const loaded = await reload(page)
  await hold(page, at('signOut'))
  await loaded('the end of the sign-in')
}

/** reload is called before what has the app load its page anew, and what it returns waits for the new one. */
export async function reload(page) {
  await page.evaluate(() => { window.before = true })
  return async what => {
    await until(what, () => page.evaluate(() => !window.before).catch(() => false), 90_000)
    await drawn(page)
  }
}

/** signIn signs somebody in from the app's own page for it, in a browser that went through askCorp. */
export async function signIn(page, who) {
  await answered(page)
  await page.context().clearCookies() // the provider would know the one before
  await hold(page, at('signIn'))
  await signInAt(page, who)
  await drawn(page)
  await still(page)
}
