// Where things are in the app, in a window of 1280x800: the only file to change when a
// button moves. A place is [x, y]. To look one up: run project-e2e with -keep and -shots,
// and read it off the pictures.
export const places = {
  signIn: [640, 364], // on the app's own page to sign in
  account: [1241, 36], // opens the menu with signOut
  signOut: [1203, 134],

  // The rail.
  designer: [48, 80],
  theme: [48, 297],

  // Projects. The dialog that opens them has its list below the version.
  openProject: [192, 36], // opens it, while no project is open
  version: [640, 255],
  draftFirst: [640, 339], // the newest draft in the list of versions, below the main one
  projectBerths: [440, 303], // the first in the list of projects
  projectTides: [440, 343], // the second
  projectOpen: [876, 599],
  newProject: [414, 599],
  newProjectName: [640, 253], // its field
  newProjectCreate: [426, 670],

  // The status beside the project's name, its menu and what it asks. A menu that begins
  // with an explanation has its items further down.
  status: [180, 36],
  publish: [180, 108],
  seeFiles: [180, 172],
  publishOK: [876, 467],
  discard: [180, 172], // Discard draft…, where every file is loaded (berths)
  discardOK: [870, 448],
  discardCancel: [784, 460], // with an error above it
  settle: [180, 143], // Settle conflicts…
  conflictMine: [1190, 652], // takes one's own version of the conflict that is shown

  // The seeded projects' first page on the canvas: three widgets below each
  // other, drawn smaller than they are because a page shows at its full width.
  title: [350, 123], // "Tides today", "Free berths"
  note: [350, 134], // "High water at noon", "Two at the pier"
  button: [601, 151], // "Show the week", "Take one"
  text: [1150, 306], // the inspector's field with a label's text
  buttonText: [1150, 422], // and with a button's
}

/** at answers a place. */
export function at(name) {
  if (!places[name]) throw new Error(`places.mjs does not say where ${name} is`)
  return places[name]
}
