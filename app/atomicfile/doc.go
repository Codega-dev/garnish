// Package atomicfile writes a file so that it is never left half-written.
//
// On native builds Write puts the data in a temporary file in the target's
// directory, syncs and closes it, sets its mode, and renames it over the
// target; on any error it removes the temporary file and returns the error.
// The js build delegates to os.WriteFile: its file system (app/projectfs) never
// stores a file halfway through what Go does without waiting.
//
// **invariant:** on native builds, after Write returns the file at path holds
// either its previous contents or all of the new data, never a truncated mix.
package atomicfile
