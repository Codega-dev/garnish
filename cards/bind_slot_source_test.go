package cards

import (
	"reflect"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

func TestComboSlotCarriesASource(t *testing.T) {
	c := inputs.NewComboBox("c", nil)
	s := NewComboSlot(c, false)
	if !c.HasSource() {
		t.Fatal("combo has no data source after NewComboSlot")
	}
	s.Rebuild("b", []string{"a"}, nil)
	if got, want := c.Options(), []string{"", "a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
	if got := c.Value(); got != "b" {
		t.Fatalf("value = %q, want %q", got, "b")
	}
}
