// Package servedhost shows a page that an omni server serves, a plugin's or its own, as a
// screen of an application: it reads the page from its owner, asks the owner's handlers as the
// person signed in, asks the person before a command that wants it, and shows messages.
//
// app/servedpage reads the page. An application that shows one inside a screen of its own,
// as wikipage does, uses that alone; this package is for the others, whoever owns the page.
//
// **invariant:** the owner's handlers are asked with the key of the person signed in when the
// page was made; it holds no key and no right of its own.
package servedhost
