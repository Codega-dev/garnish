// Package savefile gives a person a file: as a download of the browser's, or on the desktop in
// a folder that they choose.
//
// **invariant:** nothing is written before the person has chosen the folder, or by anything but
// the browser, and no file that is there already is written over: the new one gets another name.
// **invariant:** the file's name is what Name makes of the one asked for, which can come from a
// server.
package savefile
