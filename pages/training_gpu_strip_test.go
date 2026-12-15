package pages

import (
	"errors"
	"fmt"
	"testing"

	"example.com/garnish/app/gpuqueue"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestTrainingGPUStripStamps proves the GPU strip is stamped, not composed:
// renderGPU only feeds the slice source behind TrainingGpuCardsDataset, and
// the container bound in bindData materialises one designed card per row —
// visibility flips, card order, titles and bar values included — with no
// widget construction left in the page code.
func TestTrainingGPUStripStamps(t *testing.T) {
	tr := NewTraining()
	cards := tr.gpuCards
	if cards == nil {
		t.Fatal("the page resolved no gpu-cards container")
	}
	none, ok := core.FindByID(tr, "gpu-none").(*inputs.Label)
	if !ok {
		t.Fatal("the page resolved no gpu-none label")
	}
	if cards.IsVisible() {
		t.Fatal("gpu-cards is visible before any render")
	}
	if !none.IsVisible() {
		t.Fatal("gpu-none is hidden before any render")
	}

	view := gpuqueue.View{GPUs: []gpuqueue.GPUInfo{
		{Index: 0, Name: "H100-0", UtilPct: 42},
		{Index: 1, Name: "H100-1", UtilPct: 7},
		{Index: 2, Name: "A100", UtilPct: 100},
	}}
	tr.renderGPU(view, nil)
	cards.Update()
	if !cards.IsVisible() {
		t.Fatal("gpu-cards is hidden after a good view")
	}
	if none.IsVisible() {
		t.Fatal("gpu-none is visible after a good view")
	}
	kids := cards.Children()
	if len(kids) != 3 {
		t.Fatalf("gpu-cards stamped %d children for 3 GPUs, want 3", len(kids))
	}
	for i, g := range view.GPUs {
		card, ok := kids[i].(*inputs.Container)
		if !ok {
			t.Fatalf("child %d is %T, want the stamped card container", i, kids[i])
		}
		title := fmt.Sprintf("GPU %d · %s", g.Index, g.Name)
		var bar *inputs.ProgressBar
		titleFound := false
		for _, ch := range card.Children() {
			if l, ok := ch.(*inputs.Label); ok && l.Text == title {
				titleFound = true
			}
			if p, ok := ch.(*inputs.ProgressBar); ok {
				bar = p
			}
		}
		if !titleFound {
			t.Fatalf("card %d holds no label reading %q", i, title)
		}
		if bar == nil {
			t.Fatalf("card %d holds no progress bar", i)
		}
		if want := float64(g.UtilPct) / 100; bar.Value != want {
			t.Fatalf("card %d's bar sits at %v, want %v", i, bar.Value, want)
		}
	}

	tr.renderGPU(gpuqueue.View{GPUs: view.GPUs[:1]}, nil)
	cards.Update()
	if kids := cards.Children(); len(kids) != 1 {
		t.Fatalf("a 1-GPU view stamped %d children, want 1", len(kids))
	}

	tr.renderGPU(gpuqueue.View{}, errors.New("down"))
	cards.Update()
	if kids := cards.Children(); len(kids) != 0 {
		t.Fatalf("a failed probe stamped %d children, want 0", len(kids))
	}
	if cards.IsVisible() {
		t.Fatal("gpu-cards is visible after a failed probe")
	}
	if !none.IsVisible() {
		t.Fatal("gpu-none is hidden after a failed probe")
	}
	if want := "GPU probe unavailable: down"; none.Text != want {
		t.Fatalf("gpu-none reads %q, want %q", none.Text, want)
	}
}
