// Package main is the widget-shots screenshot harness: it renders garnish's
// design-time widgets to PNGs for visual review. The shot fixtures and the
// tool itself are built only under the `shots` build tag, so a default build
// sees this package's identity only and the production binary never links it.
package main
