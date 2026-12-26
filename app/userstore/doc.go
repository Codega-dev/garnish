// Package userstore keeps an application's few small values for the person using
// it: who is signed in, which theme they chose. In the browser they are in the
// page's localStorage, natively in one file of the person's configuration folder
// (app/userconfig) that only they can read.
//
// **invariant:** applications never share a value: each has its own prefix or
// folder.
package userstore
