// Package fontstore fetches the Google Fonts variable-font catalog and
// manages downloaded font files on disk.
//
// Typical call sequence:
//
//  1. Call Load to fetch the catalog from the Google Fonts API.
//  2. Pass catalog.Source() to an Autocomplete to let the user pick a family.
//  3. Call catalog.Download to fetch the font bytes and write them to a Cache.
//  4. Load the returned bytes into Ebiten via opentype.Parse + opentype.NewFace.
//
// **invariant:** a Catalog's entries slice is immutable after Load returns;
// callers may read it from any goroutine without holding a lock.
package fontstore
