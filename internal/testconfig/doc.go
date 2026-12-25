// Package testconfig redirects the per-user config folder for one test, on
// every platform. It is imported by test files only, so it never ships in a
// binary.
//
// **invariant:** after Redirect or RedirectTo, os.UserConfigDir answers a
// directory inside the one given, until the test ends.
package testconfig
