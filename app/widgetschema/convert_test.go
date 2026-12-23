package widgetschema

import "testing"

func TestElementCodec_Found(t *testing.T) {
	for _, key := range []string{"[]*inputs.TreeNode", "[]inputs.TreeColumn"} {
		if _, _, ok := ElementCodec(key); !ok {
			t.Errorf("ElementCodec(%q) not found", key)
		}
	}
	for _, f := range allSchemaFields() {
		if len(f.Element) == 0 {
			continue
		}
		if _, _, ok := ElementCodec(f.GoType); !ok {
			t.Errorf("ElementCodec(%q) not found for field %s", f.GoType, f.Name)
		}
	}
	for key := range typedElementSamples {
		if _, _, ok := ElementCodec(key); !ok {
			t.Errorf("ElementCodec(%q) not found", key)
		}
	}
}
