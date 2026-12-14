package tvui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/theme"
)

func TestNoticePillDismissesAfterToastHold(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	page := app.Route{Page: "test-page"}
	pages, err := NewPages(assets,
		Registration{Policy: app.RouteSpec{Route: page, Transient: true}, Component: ComponentFunc(func(*PageContext) {})},
	)
	if err != nil {
		t.Fatal(err)
	}
	state, err := app.NewState(testEntries(), "test-source", pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	tester := ui.NewTester(view.Render, 1920, 1080)
	if !state.Push(page) {
		t.Fatal("could not open the empty page")
	}
	tester.Frame()
	shown := func() bool {
		_, ok := tester.Find("notice text")
		return ok
	}
	notify := func() {
		view.dispatch(func() { view.setNotice("notice text") })
		tester.Frame()
	}

	notify()
	if !shown() {
		t.Fatal("notice pill did not show")
	}
	tester.Advance(videoToastHold - 300*time.Millisecond)
	if !shown() {
		t.Fatal("notice pill left before the toast hold")
	}

	// A new notice, even with the same text, gets its full hold.
	notify()
	tester.Advance(videoToastHold - 300*time.Millisecond)
	if !shown() {
		t.Fatal("a replacing notice kept the earlier notice's timer")
	}
	tester.Advance(600 * time.Millisecond)
	if shown() || view.notice != "" {
		t.Fatalf("notice pill did not dismiss itself after the toast hold (notice=%q)", view.notice)
	}

	// A move still clears it at once.
	notify()
	view.dispatchMove(app.Down)
	tester.Frame()
	if shown() || view.notice != "" {
		t.Fatal("a move did not clear the notice pill")
	}
}
