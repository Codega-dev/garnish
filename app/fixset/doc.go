// Package fixset holds the plain data types a producer of fixes uses to
// describe one gated fix: which bug it addresses, which checkout it belongs
// to, and the file contents it carries.
//
// The review loop that once consumed these types from inside garnish is gone.
// mci's fix-export path still needs the types to serialize fixes it produces,
// so they remain here as data only: no state, no persistence, no supervisor
// or relaunch machinery.
//
// **invariant:** Fix and File carry only the fields a producer records; no
// value in this package reads or writes disk.
package fixset
