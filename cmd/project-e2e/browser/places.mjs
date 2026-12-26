// Where things are in the app, in a window of 1280x800: the only file to change when a
// button moves. A place is [x, y]; null is one that nobody has looked up yet, and the
// steps that need it are left out and say so. To look one up: run project-e2e with -keep
// and -shots, and read it off the pictures.
export const places = {
  // The rail.
  designer: [48, 80],
  account: null, // opens the menu with signOut
  signOut: null,

  // Projects.
  openProject: null, // opens the list of the server's projects
  projectBerths: null, // the first in that list
  projectTides: null, // the second
  projectOpen: null, // the button that opens the chosen one; same as the project when a click is enough
  draftFirst: null, // the newest draft in that list
  newProject: null,
  newProjectName: null, // its field
  newProjectCreate: null,

  // The status beside the project's name, its menu and what it asks.
  status: null,
  publish: null,
  publishOK: null,
  conflictMine: null, // takes one's own version of the first conflict

  // The seeded projects' first page on the canvas: three widgets below each other.
  title: null, // "Tides today", "Free berths"
  note: null, // "High water at noon", "Two at the pier"
  button: null, // "Show the week", "Take one"
  text: null, // the inspector's field with the selected widget's text
}

/** at answers a place. */
export function at(name) {
  if (!places[name]) throw new Error(`places.mjs does not say where ${name} is`)
  return places[name]
}
