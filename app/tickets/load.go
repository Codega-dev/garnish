package tickets

import (
	"strings"

	"example.com/garnish/app/views"
)

// RegisterDescriptors validates each served view and registers the valid
// ones. Invalid docs are rejected with their reasons keyed by kind (variant
// issues keyed kind[state]) — nothing invalid registers, so a bad plugin
// payload falls back to the compiled views and base instead of rendering
// wrong.
func RegisterDescriptors(kinds []KindDoc) map[string][]string {
	rejected := map[string][]string{}
	for _, kd := range kinds {
		if kd.Doc == nil {
			rejected[kd.Kind] = []string{"no doc"}
			continue
		}
		if reasons := views.ValidateSpec(kd.Kind, kd.View, kd.Doc); len(reasons) > 0 {
			rejected[kd.Kind] = reasons
			continue
		}
		doc := *kd.Doc
		spec := Spec{Kind: kd.Kind, View: kd.View, Doc: &doc}
		seen := map[string]bool{}
		for _, variant := range kd.States {
			key := strings.ToLower(strings.TrimSpace(variant.State))
			if key == "" {
				rejected[kd.Kind+"[]"] = []string{"variant with no state"}
				continue
			}
			if seen[key] {
				rejected[kd.Kind+"["+key+"]"] = []string{"duplicate variant state"}
				continue
			}
			seen[key] = true
			if reasons := views.ValidateSpec(kd.Kind, kd.View, &variant.Doc); len(reasons) > 0 {
				rejected[kd.Kind+"["+key+"]"] = reasons
				continue
			}
			if spec.StateDocs == nil {
				spec.StateDocs = map[string]*views.Doc{}
			}
			variantDoc := variant.Doc
			spec.StateDocs[key] = &variantDoc
		}
		registerDescriptor(spec)
	}
	return rejected
}
