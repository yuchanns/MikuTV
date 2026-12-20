package tvui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
	"github.com/yuchanns/MikuTV/internal/theme"
	"github.com/yuchanns/MikuTV/internal/topshelf"
)

func TestFollowingHorizontalScrollGlidesAndPreservesMountedCards(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entry := app.Entry{
		ID: "sample-source", SourceID: "sample-source", Name: "SampleSource",
		Capabilities: provider.Capabilities{
			provider.BrowseCatalog, provider.BrowseFollowing,
			provider.ReadCreator, provider.SignIn,
		},
	}
	state, err := app.NewState([]app.Entry{entry}, entry.ID, pages.Routes)
	if err != nil {
		t.Fatal(err)
	}

	creators := make([]provider.FollowingCreator, 24)
	for i := range creators {
		creators[i] = provider.FollowingCreator{
			Creator: provider.Creator{ID: fmt.Sprintf("c%d", i), Name: fmt.Sprintf("Creator %d", i), Following: true},
		}
	}
	updates := make([]provider.MediaItem, 14)
	for i := range updates {
		updates[i] = provider.MediaItem{
			Ref:   provider.MediaRef{EntryID: entry.ID, Kind: provider.Video, ID: fmt.Sprintf("u%d", i)},
			Title: fmt.Sprintf("Update %d", i),
		}
	}
	sess := &uiFollowingSession{
		pagesByOwner: map[string]provider.FollowingPage{
			"acc-a": {SupportsLive: false, Creators: creators, Updates: updates},
		},
	}
	creds := newMemoryCreds()
	_ = creds.Save(entry.SourceID, entry.ID, []byte(`{"selected":"acc-a","accounts":[{"account":{"id":"acc-a","name":"Tester"},"data":{"csrf":"ok"}}]}`))

	queue := make(chan func(), 64)
	post := func(fn func()) { queue <- fn }
	drain := func() {
		for {
			select {
			case fn := <-queue:
				fn()
			default:
				return
			}
		}
	}

	var view *View
	notify := func() {
		if view != nil {
			view.Notify()
		}
	}
	catalog := app.NewCatalog(func(string) provider.Session { return sess }, post, func() {
		if view != nil {
			view.NotifyCatalog()
		}
	})
	t.Cleanup(catalog.Close)
	auth := app.NewAuth(creds, post, func() {
		if view != nil {
			view.NotifyAuth()
		}
	}, func() {
		if view != nil {
			view.SyncAccountActivity()
		}
	}, notify)
	t.Cleanup(auth.Close)
	following := app.NewFollowingFeed(post, func() {
		if view != nil {
			view.NotifyFollowing()
		}
	})
	t.Cleanup(following.Close)
	view = newTestView(t, Options{
		State: state, Catalog: catalog, Auth: auth, Following: following,
		Pages: pages, Assets: assets, Theme: theme.Default(),
	})
	view.SyncEntry()
	state.Navigate(app.Route{Page: app.Following})
	view.SyncEntry()

	tester := ui.NewTester(view.Render, 1920, 1080)
	defer tester.Close()
	tester.Frame()
	deadline := time.Now().Add(3 * time.Second)
	for !auth.Accounts().Ready || !following.Snapshot().Loaded {
		select {
		case fn := <-queue:
			fn()
		case <-time.After(5 * time.Millisecond):
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for following loaded (authReady=%v, current=%q, loaded=%v)",
					auth.Accounts().Ready, auth.Accounts().CurrentID, following.Snapshot().Loaded)
			}
		}
	}
	drain()
	tester.Frame()

	// Move from header tab -> creators strip: verify Focus.Ring-only update recolors rings live.
	tester.Key(0, ui.KeyDown)
	tester.Advance(focusScroll.Duration)
	if state.Focus != followingCreatorFocus(creators[0].Creator.ID) {
		t.Fatalf("focus = %q, want first creator avatar", state.Focus)
	}
	tint := theme.Color(0xFA04EEFF)
	oldRing := view.Theme.Colors.Focus.Ring
	nextTheme := view.Theme
	nextTheme.Colors.Focus.Ring = tint
	if deriveColors(nextTheme) != view.colorsSig.Peek() {
		t.Fatal("expected Focus.Ring-only edit to preserve derived uiColors")
	}
	countRingPixels := func(c theme.Color) int {
		px := tester.Image().Pix
		rgb := c.NRGBA()
		n := 0
		for i := 0; i+3 < len(px); i += 4 {
			if px[i] == rgb.R && px[i+1] == rgb.G && px[i+2] == rgb.B && px[i+3] == rgb.A {
				n++
			}
		}
		return n
	}
	tester.Advance(time.Second)
	if oldPx, newPx := countRingPixels(oldRing), countRingPixels(tint); oldPx == 0 || newPx != 0 {
		t.Fatalf("expected initial focus ring pixels: old=%d new=%d", oldPx, newPx)
	}
	view.SetTheme(nextTheme)
	view.NotifyAppearance()
	tester.Frame()
	tester.Advance(time.Second)
	if oldPx, newPx := countRingPixels(oldRing), countRingPixels(tint); oldPx != 0 || newPx == 0 {
		t.Fatalf("Focus.Ring live update failed on current avatar: old=%d new=%d", oldPx, newPx)
	}
	tester.Key(0, ui.KeyRight)
	tester.Advance(time.Second)
	if oldPx, newPx := countRingPixels(oldRing), countRingPixels(tint); oldPx != 0 || newPx == 0 {
		t.Fatalf("Focus.Ring live update failed after moving focus: old=%d new=%d", oldPx, newPx)
	}
	tester.Key(0, ui.KeyLeft)

	// Move from creators -> updates strip.
	tester.Key(0, ui.KeyDown)
	tester.Advance(focusScroll.Duration)
	if state.Focus != followingUpdateFocus(updates[0].Ref) {
		t.Fatalf("focus = %q, want first update card", state.Focus)
	}

	// Verify moving focus within the visible window preserves mounted card element IDs (no remount).
	u1Before := view.focus.item(followingUpdateFocus(updates[1].Ref)).elementID
	u2Before := view.focus.item(followingUpdateFocus(updates[2].Ref)).elementID
	tester.Key(0, ui.KeyRight)
	tester.Key(0, ui.KeyRight)
	if got := view.focus.item(followingUpdateFocus(updates[1].Ref)).elementID; got != u1Before {
		t.Fatalf("moving focus remounted u1: elementID %d -> %d", u1Before, got)
	}
	if got := view.focus.item(followingUpdateFocus(updates[2].Ref)).elementID; got != u2Before {
		t.Fatalf("moving focus remounted u2: elementID %d -> %d", u2Before, got)
	}

	// Unchanged NotifyArtwork / NotifyFollowing / NotifyAuth must not remake mounted cards.
	for _, step := range []struct {
		name   string
		notify func()
	}{
		{"artwork", view.NotifyArtwork},
		{"following", view.NotifyFollowing},
		{"auth", view.NotifyAuth},
	} {
		beforeRemakes := len(tester.Remakes())
		step.notify()
		tester.Frame()
		if got := view.focus.item(followingUpdateFocus(updates[2].Ref)).elementID; got != u2Before {
			t.Fatalf("%s remounted u2: elementID %d -> %d", step.name, u2Before, got)
		}
		for _, rm := range tester.Remakes()[beforeRemakes:] {
			if rm.Remade() {
				t.Fatalf("%s unexpectedly remade %s (%s, made=%d)", step.name, rm.At, rm.Cause, rm.Made)
			}
		}
	}

	// Continue moving right off-screen: horizontal scroll must glide across multiple frames
	// AND keep still-visible cards mounted in place as the window slides.
	sawMultiFrameGlide := false
	for step := 3; step <= 8; step++ {
		prevCard := view.focus.item(followingUpdateFocus(updates[step].Ref))
		var prevID uint64
		if prevCard != nil {
			prevID = prevCard.elementID
		}
		startX := view.following.updatesScrollState().X()
		tester.Key(0, ui.KeyRight)
		var samples []float32
		for range 16 {
			tester.Advance(16 * time.Millisecond)
			samples = append(samples, view.following.updatesScrollState().X())
		}
		endX := samples[len(samples)-1]
		if endX > startX+50 {
			distinct := 0
			for i := 1; i < len(samples); i++ {
				if samples[i] > samples[i-1]+1 {
					distinct++
				}
			}
			if distinct >= 3 {
				sawMultiFrameGlide = true
			}
		}
		cur := view.focus.item(state.Focus)
		if cur == nil {
			t.Fatalf("step %d: focused update %q not mounted", step, state.Focus)
		}
		if prevID != 0 && cur.elementID != prevID {
			t.Fatalf("step %d: sliding window remounted focused card %q: elementID %d -> %d", step, state.Focus, prevID, cur.elementID)
		}
		r := cur.bounds()
		if r.X < 0 || r.X+r.W > 1920.5 {
			t.Fatalf("step %d: focused update %q is off-screen (x=%.1f..%.1f, scrollX=%.1f)", step, state.Focus, r.X, r.X+r.W, endX)
		}
	}
	if !sawMultiFrameGlide {
		t.Fatalf("updates strip did not smoothly animate across multiple frames (final scrollX=%.1f)", view.following.updatesScrollState().X())
	}

	// Dynamic Resolve edge: move Up out of updates into creators, then Down back to updates.
	// It must cross the Resolve edge and land on a currently scrolled visible card (not stale card 0).
	scrolledX := view.following.updatesScrollState().X()
	for range 3 {
		if strings.HasPrefix(string(state.Focus), "following/creator/") {
			break
		}
		tester.Key(0, ui.KeyUp)
		tester.Advance(focusScroll.Duration)
	}
	if !strings.HasPrefix(string(state.Focus), "following/creator/") {
		t.Fatalf("expected focus in creators strip after KeyUp, got %q", state.Focus)
	}
	tester.Key(0, ui.KeyDown)
	tester.Advance(focusScroll.Duration)
	if state.Focus == followingUpdateFocus(updates[0].Ref) {
		t.Fatalf("re-entering scrolled updates strip (x=%.1f) jumped back to stale card 0", scrolledX)
	}

	// Avatar strip: move back Up to creators, reset to first creator, then scroll right past viewport
	// and verify multi-frame glide & on-screen bounds.
	for range 3 {
		if strings.HasPrefix(string(state.Focus), "following/creator/") {
			break
		}
		tester.Key(0, ui.KeyUp)
		tester.Advance(focusScroll.Duration)
	}
	if !strings.HasPrefix(string(state.Focus), "following/creator/") {
		t.Fatalf("expected focus in creators strip, got %q", state.Focus)
	}
	for range 6 {
		if state.Focus == followingCreatorFocus(creators[0].Creator.ID) {
			break
		}
		tester.Key(0, ui.KeyLeft)
		tester.Advance(focusScroll.Duration)
	}
	sawAvatarGlide := false
	for step := 1; step <= 18; step++ {
		startX := view.following.creatorScrollState().X()
		tester.Key(0, ui.KeyRight)
		var samples []float32
		for range 16 {
			tester.Advance(16 * time.Millisecond)
			samples = append(samples, view.following.creatorScrollState().X())
		}
		if samples[len(samples)-1] > startX+20 {
			distinct := 0
			for i := 1; i < len(samples); i++ {
				if samples[i] > samples[i-1]+1 {
					distinct++
				}
			}
			if distinct >= 3 {
				sawAvatarGlide = true
			}
		}
		cur := view.focus.item(state.Focus)
		if cur == nil {
			t.Fatalf("avatar step %d: focused creator %q not mounted", step, state.Focus)
		}
		r := cur.bounds()
		if r.X < 0 || r.X+r.W > 1920.5 {
			t.Fatalf("avatar step %d: focused creator %q is off-screen (x=%.1f..%.1f, scrollX=%.1f)", step, state.Focus, r.X, r.X+r.W, view.following.creatorScrollState().X())
		}
	}
	if !sawAvatarGlide {
		t.Fatalf("creator avatar strip did not smoothly animate across multiple frames (final scrollX=%.1f)", view.following.creatorScrollState().X())
	}
}

type countingTopShelfStore struct {
	mu    sync.Mutex
	saves int
}

func (c *countingTopShelfStore) Load() (topshelf.Snapshot, error) { return topshelf.Snapshot{}, nil }
func (c *countingTopShelfStore) Save(topshelf.Snapshot) error {
	c.mu.Lock()
	c.saves++
	c.mu.Unlock()
	return nil
}
func (c *countingTopShelfStore) NotifyChanged() {}
func (c *countingTopShelfStore) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.saves
}

type smoothCatalogSession struct {
	page provider.CollectionPage
}

func (s smoothCatalogSession) Browse(context.Context, provider.BrowseRequest) (provider.CollectionPage, error) {
	return s.page, nil
}
func (s smoothCatalogSession) Item(context.Context, provider.MediaRef) (provider.MediaItem, error) {
	return provider.MediaItem{}, &provider.Error{Code: provider.Unsupported}
}
func (s smoothCatalogSession) Close() {}

func TestHomeScrollPreservesCardsAndSkipsTopShelfWrites(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entry := app.Entry{
		ID: "home-src", SourceID: "home-src", Name: "HomeSource",
		Capabilities: provider.Capabilities{provider.BrowseCatalog},
	}
	state, err := app.NewState([]app.Entry{entry}, entry.ID, pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	items := make([]provider.MediaItem, 48)
	for i := range items {
		items[i] = provider.MediaItem{
			Ref:      provider.MediaRef{EntryID: entry.ID, Kind: provider.Video, ID: fmt.Sprintf("v-%d", i)},
			Title:    fmt.Sprintf("Video %d", i),
			CoverURL: fmt.Sprintf("https://img.example/v-%d.jpg", i),
		}
	}
	sess := smoothCatalogSession{
		page: provider.CollectionPage{
			Shelves:     []provider.Collection{{ID: "following", Title: "Following", Items: items[:6]}},
			Collections: []provider.Collection{{ID: "rec", Title: "Recommended", Items: items}},
		},
	}
	store := &countingTopShelfStore{}
	queue := make(chan func(), 64)
	post := func(fn func()) { queue <- fn }
	var view *View
	catalog := app.NewCatalog(func(string) provider.Session { return sess }, post, func() {
		if view != nil {
			view.NotifyCatalog()
		}
	})
	t.Cleanup(catalog.Close)
	view = newTestView(t, Options{
		State: state, Catalog: catalog, TopShelf: store,
		Pages: pages, Assets: assets, Theme: theme.Default(),
	})
	view.SyncEntry()

	tester := ui.NewTester(view.Render, 1920, 1080)
	defer tester.Close()
	tester.Frame()
	deadline := time.Now().Add(3 * time.Second)
	for catalog.Snapshot().Phase != app.CatalogReady {
		select {
		case fn := <-queue:
			fn()
		case <-time.After(5 * time.Millisecond):
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for home catalog ready")
			}
		}
	}
	tester.Frame()
	view.flushTopShelf()
	savesBeforeScroll := store.count()

	// Move down into the grid row 0 (each KeyDown lets smooth focus scroll settle).
	cols := homeGridMetrics(1920).columns
	row0Card := catalogCardFocus("rec", items[0].Ref)
	for range 6 {
		if state.Focus == row0Card {
			break
		}
		tester.Key(0, ui.KeyDown)
		tester.Advance(focusScroll.Duration)
	}
	if state.Focus != row0Card {
		t.Fatalf("expected focus on grid row 0 %q, got %q", row0Card, state.Focus)
	}
	row1Card := catalogCardFocus("rec", items[cols].Ref)
	row1Item := view.focus.item(row1Card)
	if row1Item == nil {
		t.Fatalf("expected grid row 1 card %q to be mounted (cols=%d, y=%.1f)", row1Card, cols, view.activeScroll.Y())
	}
	row1ElemID := row1Item.elementID

	// Scroll down into row 1 & row 2: smooth vertical animation must advance across multiple frames,
	// row 1 card must stay mounted with the same elementID, and TopShelf must not re-save on scroll.
	sawVerticalGlide := false
	for range 3 {
		startY := view.activeScroll.Y()
		tester.Key(0, ui.KeyDown)
		var ys []float32
		for range 16 {
			tester.Advance(16 * time.Millisecond)
			ys = append(ys, view.activeScroll.Y())
		}
		if ys[len(ys)-1] > startY+40 {
			distinct := 0
			for i := 1; i < len(ys); i++ {
				if ys[i] > ys[i-1]+1 {
					distinct++
				}
			}
			if distinct >= 3 {
				sawVerticalGlide = true
			}
		}
		if cur := view.focus.item(row1Card); cur != nil && cur.elementID != row1ElemID {
			t.Fatalf("Home grid scroll remounted visible card %q: elementID %d -> %d", row1Card, row1ElemID, cur.elementID)
		}
	}
	view.flushTopShelf()
	if !sawVerticalGlide {
		t.Fatalf("Home vertical scroll did not smoothly glide across multiple frames (y=%.1f)", view.activeScroll.Y())
	}
	if after := store.count(); after != savesBeforeScroll {
		t.Fatalf("Home scrolling triggered %d extra TopShelf saves (before=%d after=%d)", after-savesBeforeScroll, savesBeforeScroll, after)
	}
}

type reactiveHistoryReader struct {
	row provider.AccountRow
}

func (r *reactiveHistoryReader) ReadAccount(_ context.Context, _ provider.AccountRequest) (provider.AccountPage, error) {
	return provider.AccountPage{Rows: []provider.AccountRow{r.row}}, nil
}

func TestHomeContinueWatchingReactiveUpdatesAndLateBind(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entry := app.Entry{
		ID: "home-src", SourceID: "home-src", Name: "HomeSource",
		Capabilities: provider.Capabilities{provider.BrowseCatalog, provider.AccountHistory.Capability()},
	}
	state, err := app.NewState([]app.Entry{entry}, entry.ID, pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	progress := int64(24)
	dur := int64(120)
	mk := func(id string, prog int64) provider.MediaItem {
		p, d := prog, dur
		return provider.MediaItem{
			Ref:             provider.MediaRef{EntryID: entry.ID, Kind: provider.Video, ID: id},
			Title:           "Continue " + id,
			ProgressSeconds: &p,
			DurationSeconds: &d,
		}
	}
	sess := smoothCatalogSession{
		page: provider.CollectionPage{
			Collections: []provider.Collection{{ID: "rec", Title: "Recommended", Items: []provider.MediaItem{mk("feed", progress)}}},
		},
	}
	queue := make(chan func(), 64)
	post := func(fn func()) { queue <- fn }
	drain := func(cond func() bool) {
		deadline := time.After(3 * time.Second)
		for !cond() {
			select {
			case fn := <-queue:
				fn()
			case <-deadline:
				t.Fatal("timed out waiting for async condition")
			}
		}
	}
	var view *View
	catalog := app.NewCatalog(func(string) provider.Session { return sess }, post, func() {
		if view != nil {
			view.NotifyCatalog()
		}
	})
	defer catalog.Close()
	activity := app.NewAccountActivity(nil, post, func() {
		if view != nil {
			view.NotifyActivity()
		}
	})
	defer activity.Close()
	view = newTestView(t, Options{
		State: state, Catalog: catalog, Activity: activity,
		Pages: pages, Assets: assets, Theme: theme.Default(),
	})
	if view.focusSel != nil {
		t.Fatal("focusSel must not be created before window mount")
	}
	view.SyncEntry()
	drain(func() bool { return catalog.Snapshot().Phase == app.CatalogReady })

	// Mount Home BEFORE binding account history, then deliver history via NotifyActivity only.
	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()
	if view.focusSel == nil {
		t.Fatal("focusSel must be owned by mounted window")
	}
	a := mk("Alpha", 24)
	reader := &reactiveHistoryReader{row: provider.AccountRow{ID: "a", Title: a.Title, Item: &a}}
	activity.Bind(entry, "owner", reader)
	activity.Ensure(homeHistory)
	ready := func() bool { return activity.Snapshot(homeHistory).Phase == app.CatalogReady }
	drain(ready)
	tester.Frame()
	tester.Advance(time.Second)

	alphaFocus := catalogCardFocus("continue", a.Ref)
	alphaItem := view.focus.item(alphaFocus)
	if !tester.HasText(a.Title) || alphaItem == nil {
		t.Fatalf("late history bind did not mount Continue card Alpha (hasText=%v focus=%v)", tester.HasText(a.Title), alphaItem != nil)
	}
	alphaElemID := alphaItem.elementID

	refresh := func() {
		activity.MarkHistoryDirty()
		activity.RefreshHistoryIfDirty(homeHistory)
		tester.Frame()
		drain(ready)
		tester.Frame()
		tester.Advance(time.Second)
	}

	// Updating Alpha's progress and metadata keeps the same mounted card element ID without rebuilding Home,
	// and updates both the focused hero projection and detail seed.
	aUpdated := mk("Alpha", 60)
	aUpdated.Category = "Updated category"
	reader.row = provider.AccountRow{ID: "a", Title: aUpdated.Title, Item: &aUpdated}
	remakesBefore := len(tester.Remakes())
	refresh()
	if got := view.focus.item(alphaFocus); got == nil || got.elementID != alphaElemID {
		t.Fatalf("progress update remounted Alpha card: %v", got)
	}
	for _, rm := range tester.Remakes()[remakesBefore:] {
		if rm.Remade() {
			t.Fatalf("progress update remade %s (%s)", rm.At, rm.Cause)
		}
	}
	view.setCatalogFocus(view.activeScroll, alphaFocus, false)
	tester.Frame()
	if len(view.home.featured) == 0 || view.home.featured[view.home.selected].Category != "Updated category" || *view.home.featured[view.home.selected].ProgressSeconds != 60 {
		t.Fatalf("focused hero missed updated history metadata: %+v", view.home.featured)
	}

	// Same-length replacement (Alpha -> Beta) removes Alpha, updates Hero away from deleted Alpha,
	// and mounts Beta without rebuilding the Home page.
	b := mk("Beta", 30)
	reader.row = provider.AccountRow{ID: "b", Title: b.Title, Item: &b}
	remakesBefore = len(tester.Remakes())
	refresh()
	betaFocus := catalogCardFocus("continue", b.Ref)
	if tester.HasText(a.Title) || view.focus.item(alphaFocus) != nil {
		t.Fatal("stale Alpha card remained after same-length replacement with Beta")
	}
	if !tester.HasText(b.Title) || view.focus.item(betaFocus) == nil {
		t.Fatalf("Beta card missing after replacement (hasText=%v focus=%v)", tester.HasText(b.Title), view.focus.item(betaFocus) != nil)
	}
	for _, rm := range tester.Remakes()[remakesBefore:] {
		if rm.Remade() && strings.Contains(rm.At, "catalog_page.go") {
			t.Fatalf("same-length replacement remade Home page %s (%s)", rm.At, rm.Cause)
		}
	}

	// Marking Beta finished removes the Continue shelf and clears its focus registration.
	reader.row.Finished = true
	refresh()
	if tester.HasText(b.Title) || view.focus.item(betaFocus) != nil {
		t.Fatal("finished Beta card was not removed from Continue shelf")
	}

	if got := tester.Untracked(); len(got) != 0 {
		t.Fatalf("unexpected untracked reads: %v", got)
	}
	if got := tester.OwnedWrites(); len(got) != 0 {
		t.Fatalf("unexpected owned writes: %v", got)
	}
	if got := tester.StaticEffects(); len(got) != 0 {
		t.Fatalf("unexpected static effects: %v", got)
	}
	if got := tester.StoreWrites(); len(got) != 0 {
		t.Fatalf("unexpected store writes: %v", got)
	}
	tester.Close()
	if view.focusSel != nil {
		t.Fatal("focusSel was not cleared on Tester.Close")
	}
}

func TestThemeHotSwapSparseTokensAndZeroRingRemakes(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entries := testEntries()
	state, err := app.NewState(entries, entries[0].ID, pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	state.OpenEntries("")
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	tester := ui.NewTester(view.Render, 1920, 1080)
	defer tester.Close()

	countPx := func(c theme.Color) int {
		px := tester.Image().Pix
		rgb := c.NRGBA()
		n := 0
		for i := 0; i+3 < len(px); i += 4 {
			if px[i] == rgb.R && px[i+1] == rgb.G && px[i+2] == rgb.B && px[i+3] == rgb.A {
				n++
			}
		}
		return n
	}

	tester.Frame()
	tester.Advance(time.Second)
	oldSel := view.Theme.Colors.Selected.Background
	newSel := theme.Color(0x5B3FA6FF)
	if countPx(oldSel) == 0 {
		t.Fatal("initial Selected.Background badge missing on Entries page")
	}
	sparse := view.Theme
	sparse.ID = "twilight-sparse"
	sparse.Colors.Selected.Background = newSel
	view.SetTheme(sparse)
	view.NotifyAppearance()
	tester.Frame()
	tester.Advance(time.Second)
	if oldPx, newPx := countPx(oldSel), countPx(newSel); oldPx != 0 || newPx == 0 {
		t.Fatalf("sparse Selected.Background token did not update: old=%d new=%d", oldPx, newPx)
	}

	// Focus.Ring-only edit must not rebuild the page.
	ringOnly := sparse
	ringOnly.Colors.Focus.Ring = theme.Color(0x12FA34FF)
	remakesBefore := len(tester.Remakes())
	view.SetTheme(ringOnly)
	view.NotifyAppearance()
	tester.Frame()
	for _, rm := range tester.Remakes()[remakesBefore:] {
		if rm.Remade() {
			t.Fatalf("Focus.Ring-only edit rebuilt Entries page: %s (%s)", rm.At, rm.Cause)
		}
	}
}
