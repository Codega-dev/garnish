//go:build !js

package main

import "example.com/garnish/app/fontstore"

func installFontLoader(reg *fontstore.FaceRegistry) {}
