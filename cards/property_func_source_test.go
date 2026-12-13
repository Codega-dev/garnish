package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestPropertyFuncSourcePagesByParent(t *testing.T) {
	rows := []inputs.PropertyRow{
		{Key: data.Key("a")},
		{Key: data.Key("b"), HasKids: true},
		{Key: data.Key("c")},
	}
	kids := func(parent data.Key) []inputs.PropertyRow {
		if parent != data.Key("b") {
			return nil
		}
		return []inputs.PropertyRow{
			{Key: data.Key("b/1")},
			{Key: data.Key("b/2")},
		}
	}
	src := newPropertyFuncSource(func() []inputs.PropertyRow { return rows }, kids)

	var page data.Page[inputs.PropertyRow]
	doneRan := false
	src.Page("", 0, 0, func(p data.Page[inputs.PropertyRow], err error) {
		page = p
		doneRan = true
	})
	if !doneRan {
		t.Fatal("done did not run before Page returned")
	}
	if len(page.Items) != 3 || page.Total != 3 {
		t.Fatalf("top page = %d items, total %d; want 3/3", len(page.Items), page.Total)
	}

	doneRan = false
	page = data.Page[inputs.PropertyRow]{}
	src.Page("b", 0, 0, func(p data.Page[inputs.PropertyRow], err error) {
		page = p
		doneRan = true
	})
	if !doneRan {
		t.Fatal("done did not run before Page returned")
	}
	if len(page.Items) != 2 || page.Total != 2 {
		t.Fatalf("kids page = %d items, total %d; want 2/2", len(page.Items), page.Total)
	}
	if page.Items[0].Key != data.Key("b/1") || page.Items[1].Key != data.Key("b/2") {
		t.Fatalf("kids keys = %s, %s; want b/1, b/2", page.Items[0].Key, page.Items[1].Key)
	}

	doneRan = false
	page = data.Page[inputs.PropertyRow]{}
	src.Page("b", 1, 1, func(p data.Page[inputs.PropertyRow], err error) {
		page = p
		doneRan = true
	})
	if !doneRan {
		t.Fatal("done did not run before Page returned")
	}
	if len(page.Items) != 1 || page.Total != 2 {
		t.Fatalf("windowed kids page = %d items, total %d; want 1/2", len(page.Items), page.Total)
	}
	if page.Items[0].Key != data.Key("b/2") {
		t.Fatalf("windowed item key = %s; want b/2", page.Items[0].Key)
	}

	doneRan = false
	page = data.Page[inputs.PropertyRow]{}
	src.Page("zzz", 0, 0, func(p data.Page[inputs.PropertyRow], err error) {
		page = p
		doneRan = true
	})
	if !doneRan {
		t.Fatal("done did not run before Page returned")
	}
	if len(page.Items) != 0 || page.Total != 0 {
		t.Fatalf("unknown parent page = %d items, total %d; want 0/0", len(page.Items), page.Total)
	}

	srcNil := newPropertyFuncSource(func() []inputs.PropertyRow { return rows }, nil)
	var nilKidsPage data.Page[inputs.PropertyRow]
	srcNil.Page("b", 0, 0, func(p data.Page[inputs.PropertyRow], err error) {
		nilKidsPage = p
	})
	if len(nilKidsPage.Items) != 0 || nilKidsPage.Total != 0 {
		t.Fatalf("nil-kids source serves %d items for parent b; want 0", len(nilKidsPage.Items))
	}

	count := 0
	unsub := src.Changes().Subscribe(func(ch data.Change[inputs.PropertyRow]) {
		if ch.Kind == data.ChangeReload {
			count++
		}
	})
	defer unsub()
	src.Reload()
	if count != 1 {
		t.Fatalf("reload count = %d; want 1", count)
	}
	var pageData data.Page[inputs.PropertyRow]
	src.Page("b", 0, 0, func(p data.Page[inputs.PropertyRow], err error) {
		pageData = p
	})
	if count != 1 {
		t.Fatalf("page count = %d; want 1 (no reload per page)", count)
	}
	if len(pageData.Items) != 2 || pageData.Total != 2 {
		t.Fatalf("kids page = %d items, total %d; want 2/2", len(pageData.Items), pageData.Total)
	}
}
