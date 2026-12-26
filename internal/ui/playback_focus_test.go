package tvui

import (
	"context"
	"fmt"
	"image"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/player"
	"github.com/yuchanns/MikuTV/internal/provider"
	"github.com/yuchanns/MikuTV/internal/theme"
)

func TestPlaybackPopoverColors(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	state, err := app.NewState(testEntries(), "test-source", pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	view.player.panel = playerQuality
	density := 60
	tester := ui.NewTester(func() {
		view.focus.begin()
		page := view.context(state.Location, nil, true, 320, 160)
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			page.playbackOption(playbackOptionID(playerQuality, "hdr"), "HDR",
				page.playbackLimitLabel(provider.PlaybackMembership, false), false, func() {})
			page.playbackSlider("density", "Density", density, 10, func(next int) { density = next })
		})
	}, 320, 160)
	requireColor := func(frame *image.RGBA, area image.Rectangle, color theme.Color) {
		t.Helper()
		ink := color.NRGBA()
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				got := frame.RGBAAt(x, y)
				if closeColorChannel(got.R, ink.R) && closeColorChannel(got.G, ink.G) && closeColorChannel(got.B, ink.B) {
					return
				}
			}
		}
		t.Fatalf("color %08x missing in %v", uint32(color), area)
	}
	tester.Frame()
	frame := tester.Image()
	derived := deriveColors(view.Theme)
	lock := image.Rect(278, 0, 306, 55)
	requireColor(frame, lock, view.Theme.Colors.Accent.Primary)
	requireColor(frame, image.Rect(35, 60, 135, 128), view.Theme.Colors.Accent.Soft)
	requireColor(frame, image.Rect(35, 60, 135, 128), derived.sliderFillEdge)
	requireColor(frame, image.Rect(210, 60, 285, 128), derived.sliderTrack)
	requireColor(frame, image.Rect(210, 60, 285, 128), derived.sliderEdge)

	updated := view.Theme
	updated.Colors.Accent.Primary = 0xEC6EA6FF
	view.SetTheme(updated)
	tester.Frame()
	requireColor(tester.Image(), lock, view.Theme.Colors.Accent.Primary)
}

func closeColorChannel(a, b uint8) bool {
	return max(a, b)-min(a, b) <= 10
}

func TestSubtitleKeepsPlayerControlFocus(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entries := testEntries()
	entries[0].Capabilities = append(entries[0].Capabilities, provider.ReadSubtitles)
	state, err := app.NewState(entries, "test-source", pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	view.Playback = app.NewPlayback(view.Catalog, player.Engine{}, nil, func(func()) {}, func() {})
	view.player.visible = true
	state.Focus = playerSubtitles
	clock := app.PlaybackState{
		Clock: player.Status{HasFrame: true}, Position: 5, Duration: 60,
		Resolution: provider.Playback{Plan: provider.PlaybackPlan{
			Subtitles: []provider.PlaybackTrack{{ID: "zh", Label: "ZH"}},
		}},
	}

	tester := ui.NewTester(func() {
		view.focus.begin()
		page := view.context(state.Location, view.focus.currentScope(), true, 1920, 1080)
		ui.Dynamic(func() {
			view.pbOverlaySig.Get()
			page.playbackTextLayers(clock)
		})
		page.playbackControls(clock, playbackItem{})
	}, 1920, 1080)
	tester.Frame()
	if focus := view.FocusedID(); focus != playerSubtitles {
		t.Fatalf("focus before the cue = %q", focus)
	}
	control := view.focus.item(playerSubtitles).elementID

	view.player.content.cues = []provider.SubtitleCue{{Start: 2, End: 8, Text: "Subtitle preview"}}
	view.NotifyPlaybackText()
	tester.Frame()
	if focus := view.FocusedID(); focus != playerSubtitles {
		t.Fatalf("focus while showing the cue = %q", focus)
	}
	if got := view.focus.item(playerSubtitles).elementID; got != control {
		t.Fatalf("subtitle remounted the player's control: %d to %d", control, got)
	}
}

func TestDanmakuSchedulePreventsLeftEdgeStarvationAndOverlap(t *testing.T) {
	items := make([]provider.Danmaku, 0, 60)
	for i := range 60 {
		items = append(items, provider.Danmaku{
			Seconds: float64(i) * 0.25, // 4 items/sec for 15 seconds (dense stream)
			Mode:    provider.DanmakuScroll,
			Text:    fmt.Sprintf("\u5f39\u5e55\u6d4b\u8bd5\u6d88\u606f%02d", i),
		})
	}
	const width float32 = 1920
	scheduled := scheduleDanmaku(items, 60, width)
	if len(scheduled) < 15 {
		t.Fatalf("expected continuous scheduling under dense load, got only %d items", len(scheduled))
	}

	// At t=10s (after initial items reached the left edge at t=8s), new items must
	// actively be entering from the right half of the screen (not starved at x<=0).
	const pos = 10.0
	var rightHalf, visible int
	for _, item := range scheduled {
		if item.start <= pos && pos < item.end {
			visible++
			x := width - (width+item.width)*float32((pos-item.start)/danmakuMovingTime)
			if x > width*0.5 {
				rightHalf++
			}
		}
	}
	if visible < 8 || rightHalf == 0 {
		t.Fatalf("danmaku starved at t=%.1f: visible=%d rightHalf=%d", pos, visible, rightHalf)
	}

	// Verify zero horizontal overlap on any scroll lane across their full lifetimes.
	byLane := make(map[int][]scheduledDanmaku)
	for _, item := range scheduled {
		byLane[item.lane] = append(byLane[item.lane], item)
	}
	for lane, list := range byLane {
		for i := 1; i < len(list); i++ {
			prev, curr := list[i-1], list[i]
			for _, checkAt := range []float64{curr.start, prev.end} {
				prevLeft := float64(width) - (float64(width)+float64(prev.width))*((checkAt-prev.start)/danmakuMovingTime)
				prevRight := prevLeft + float64(prev.width)
				currLeft := float64(width) - (float64(width)+float64(curr.width))*((checkAt-curr.start)/danmakuMovingTime)
				if prevRight > currLeft+1e-3 {
					t.Fatalf("lane %d overlap at t=%.3f: prevRight=%.1f > currLeft=%.1f", lane, checkAt, prevRight, currLeft)
				}
			}
		}
	}

	// Higher density schedules more items than lower density on a heavy burst.
	burst := make([]provider.Danmaku, 0, 120)
	for i := range 120 {
		burst = append(burst, provider.Danmaku{
			Seconds: float64(i) * 0.05,
			Mode:    provider.DanmakuScroll,
			Text:    fmt.Sprintf("\u9ad8\u5bc6\u5ea6\u6d4b\u8bd5\u5f39\u5e55%03d", i),
		})
	}
	sparse := scheduleDanmaku(burst, 10, width)
	medium := scheduleDanmaku(burst, 60, width)
	dense := scheduleDanmaku(burst, 100, width)
	if len(sparse) >= len(medium) || len(medium) >= len(dense) {
		t.Fatalf("density did not scale monotonically: 10%%=%d, 60%%=%d, 100%%=%d", len(sparse), len(medium), len(dense))
	}
}

func TestDanmakuSmoothClockAndAnimationFrame(t *testing.T) {
	var content playbackContent
	base := time.Unix(1000, 0)
	frame := time.Second / 60

	// Small sampling jitter in AVPlayer.currentTime should produce smooth monotonic steps.
	state := app.PlaybackState{
		Revision: 1, Playing: true, Position: 10.0,
		Clock: player.Status{HasFrame: true},
	}
	prev := content.danmakuPosition(base, state, 1.0)
	for i := 1; i <= 10; i++ {
		now := base.Add(time.Duration(i) * frame)
		jitter := 0.004
		if i%2 == 0 {
			jitter = -0.004
		}
		state.Position = 10.0 + float64(i)/60.0 + jitter
		got := content.danmakuPosition(now, state, 1.0)
		step := got - prev
		if step <= 0 || math.Abs(step-1.0/60.0) > 0.003 {
			t.Fatalf("frame %d step=%.5f not smooth (want ~%.5f)", i, step, 1.0/60.0)
		}
		prev = got
	}

	// Seek (>0.12s jump) snaps immediately.
	state.Position = 42.5
	if got := content.danmakuPosition(base.Add(11*frame), state, 1.0); math.Abs(got-42.5) > 1e-6 {
		t.Fatalf("seek did not snap: got %.4f, want 42.5", got)
	}

	// Pause freezes cleanly on exact position.
	state.Playing = false
	state.Position = 42.5
	if got := content.danmakuPosition(base.Add(12*frame), state, 1.0); got != 42.5 {
		t.Fatalf("paused position = %.4f, want 42.5", got)
	}
}

type autoNextPlaybackSession struct {
	plans chan provider.PlaybackPlan
}

func (s *autoNextPlaybackSession) Close() {}
func (s *autoNextPlaybackSession) Browse(context.Context, provider.BrowseRequest) (provider.CollectionPage, error) {
	return provider.CollectionPage{}, nil
}
func (s *autoNextPlaybackSession) Item(context.Context, provider.MediaRef) (provider.MediaItem, error) {
	return provider.MediaItem{}, nil
}
func (s *autoNextPlaybackSession) ResolvePlayback(ctx context.Context, req provider.PlaybackRequest) (provider.Playback, error) {
	select {
	case plan := <-s.plans:
		if plan.PartID == "" {
			plan.PartID = req.PartID
		}
		plan.Streams = []provider.PlaybackStream{{Format: provider.PlaybackDirect}}
		return provider.Playback{Plan: plan, Transport: autoNextTransport{}}, nil
	case <-ctx.Done():
		return provider.Playback{}, ctx.Err()
	}
}

type autoNextTransport struct{}

func (autoNextTransport) OpenResource(context.Context, provider.PlaybackResource, string, string) (*http.Response, error) {
	return nil, fmt.Errorf("unused")
}

func TestPlaybackAutoAdvancesNextEpisodeAndStopsOnLastAndPreview(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entries := testEntries()
	entries[0].Capabilities = append(entries[0].Capabilities, provider.GetCatalogItem, provider.ResolvePlayback, provider.ReadSubtitles)
	state, err := app.NewState(entries, entries[0].ID, pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	deliveries := make(chan func(), 8)
	deliver := func() {
		t.Helper()
		select {
		case fn := <-deliveries:
			fn()
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for playback resolution")
		}
	}
	source := &autoNextPlaybackSession{plans: make(chan provider.PlaybackPlan, 8)}
	clock := player.Status{HasFrame: true, Duration: 100}
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	catalogEvents := make(chan func(), 8)
	view.Catalog = app.NewCatalog(func(string) provider.Session {
		return source
	}, func(fn func()) { catalogEvents <- fn }, func() {})
	view.Catalog.Select(entries[0])
	select {
	case fn := <-catalogEvents:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for initial catalog browse")
	}
	view.Playback = app.NewPlayback(view.Catalog, player.Engine{
		Open:     func(string, float64) bool { return true },
		Snapshot: func() player.Status { return clock },
	}, nil, func(fn func()) { deliveries <- fn }, func() { view.NotifyPlayback() })
	defer view.Playback.Close()

	ref := provider.MediaRef{EntryID: entries[0].ID, Kind: provider.Video, ID: "BV1multi"}
	item := provider.MediaItem{
		Ref: ref, Title: "Multi Part Video",
		VideoDetails: &provider.VideoDetails{
			SegmentKind: provider.VideoParts,
			Segments: []provider.VideoSegment{
				{PartID: "p1", Title: "Episode 1"},
				{PartID: "p2", Title: "Episode 2"},
			},
		},
	}
	view.videoDetail.item = item
	view.videoDetail.part = 0
	pageCtx := view.context(state.Location, nil, true, 1920, 1080)
	source.plans <- provider.PlaybackPlan{PartID: "p1", Duration: 100, Access: provider.VideoAccessGranted}
	pageCtx.startDetailPlayback(item, nil)
	deliver()

	tester := ui.NewTester(func() {
		view.focus.begin()
		p := view.context(state.Location, view.focus.currentScope(), true, 1920, 1080)
		playbackPage{}.Render(p)
	}, 1920, 1080)

	// Part 1 ends while a modal overlay is open: must defer until overlay closes.
	view.player.content.chooser = &playerFavoriteChooser{}
	clock.Ended, clock.Position = true, 100
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 0 {
		t.Fatalf("advanced while favorite overlay was open: index=%d", view.player.index)
	}

	// Closing overlay lets part 1 auto-advance to part 2 and syncs detail part.
	view.player.content.chooser = nil
	view.player.panel = playerInfo
	source.plans <- provider.PlaybackPlan{PartID: "p2", Duration: 120, Access: provider.VideoAccessGranted}
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 1 || view.player.panel != "" || view.videoDetail.part != 1 {
		t.Fatalf("did not auto-advance to episode 2 cleanly: index=%d panel=%q detailPart=%d",
			view.player.index, view.player.panel, view.videoDetail.part)
	}
	if got := view.Playback.State().Target.PartID; got != "p2" {
		t.Fatalf("auto-advanced target part = %q, want p2", got)
	}
	clock.Ended, clock.Position, clock.Duration = false, 0, 120
	deliver()

	// Last episode ending must stop on ended feedback instead of advancing.
	clock.Ended, clock.Position = true, 120
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 1 || view.player.feedback != playbackFeedbackEnded {
		t.Fatalf("last episode did not stay on ended screen: index=%d feedback=%v", view.player.index, view.player.feedback)
	}

	// Trial preview ending on a non-last episode must NOT skip to next episode.
	source.plans <- provider.PlaybackPlan{PartID: "p1", Duration: 180, Access: provider.VideoAccessPreview}
	clock.Ended, clock.Position = false, 0
	view.startPlaybackItem(0, nil)
	deliver()
	view.Playback.StartPreview()
	clock.Ended, clock.Position = true, 180
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 0 || !playbackPreviewEnded(view.Playback.State()) {
		t.Fatalf("trial preview end skipped episode: index=%d ended=%t", view.player.index, playbackPreviewEnded(view.Playback.State()))
	}
}

func TestPlaybackNetworkSpeedFormattingAndTopRightRender(t *testing.T) {
	cases := []struct {
		bps  float64
		want string
	}{
		{0, "0 KB/s"},
		{128 * 1024, "128 KB/s"},
		{1023 * 1024, "1023 KB/s"},
		{1023.6 * 1024, "1.0 MB/s"},
		{8.6 * 1024 * 1024, "8.6 MB/s"},
		{120 * 1024 * 1024, "120 MB/s"},
	}
	for _, tc := range cases {
		if got := formatNetworkSpeed(tc.bps); got != tc.want {
			t.Fatalf("formatNetworkSpeed(%v) = %q, want %q", tc.bps, got, tc.want)
		}
	}

	// Stall grace & throttle semantics.
	var pv playbackView
	t0 := time.Unix(2000, 0)
	if bps, low := pv.displayNetworkSpeed(t0, app.PlaybackState{BytesPerSecond: 0}); bps != 0 || low {
		t.Fatalf("initial zero speed should not warn immediately: bps=%v low=%t", bps, low)
	}
	if bps, low := pv.displayNetworkSpeed(t0.Add(1600*time.Millisecond), app.PlaybackState{BytesPerSecond: 0}); bps != 0 || !low {
		t.Fatalf("persistent zero speed after 1.5s should warn: bps=%v low=%t", bps, low)
	}
	// Instant recovery from 0 to >0 bypasses 400ms throttle and clears warning.
	if bps, low := pv.displayNetworkSpeed(t0.Add(1700*time.Millisecond), app.PlaybackState{BytesPerSecond: 4 * 1024 * 1024}); bps != 4*1024*1024 || low {
		t.Fatalf("recovery did not immediately clear warning: bps=%v low=%t", bps, low)
	}

	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	state, err := app.NewState(testEntries(), "test-source", pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	view.Playback = app.NewPlayback(view.Catalog, player.Engine{}, nil, func(func()) {}, func() {})

	hasColor := func(frame *image.RGBA, area image.Rectangle, color theme.Color) bool {
		ink := color.NRGBA()
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				got := frame.RGBAAt(x, y)
				if closeColorChannel(got.R, ink.R) && closeColorChannel(got.G, ink.G) && closeColorChannel(got.B, ink.B) {
					return true
				}
			}
		}
		return false
	}

	topRight := image.Rect(1600, 55, 1850, 115)
	pbState := app.PlaybackState{Loading: true, BytesPerSecond: 8.6 * 1024 * 1024}
	tester := ui.NewTester(func() {
		view.focus.begin()
		ui.Dynamic(func() {
			view.pbPulseSig.Get()
			p := view.context(state.Location, nil, true, 1920, 1080)
			p.playbackFeedbackScreen(playbackFeedbackBuffering, pbState, "")
		})
	}, 1920, 1080)
	tester.Frame()
	wantNormal := theme.Over(view.Theme.Colors.Accent.Soft.WithAlpha(0xe6), view.Theme.Colors.Surface.Canvas)
	if !hasColor(tester.Image(), topRight, wantNormal) {
		t.Fatal("top-right wifi speed indicator did not render with Accent.Soft during normal buffering")
	}

	// Simulate prolonged stall -> warning amber color in top-right.
	view.player.speedSince = view.player.speedSince.Add(-3 * time.Second)
	view.player.speedSampleAt = time.Time{}
	pbState.BytesPerSecond = 0
	view.NotifyPlayback()
	tester.Frame()
	wantWarn := theme.Over(view.Theme.Colors.Status.Warning.Foreground.WithAlpha(0xe6), view.Theme.Colors.Surface.Canvas)
	if !hasColor(tester.Image(), topRight, wantWarn) {
		t.Fatal("top-right wifi speed indicator did not switch to Warning.Foreground during stall")
	}
}

func TestPlaybackQualityMenuAutoVsLockedAndPreloadNextTrigger(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entries := testEntries()
	entries[0].Capabilities = append(entries[0].Capabilities, provider.GetCatalogItem, provider.ResolvePlayback, provider.ReadSubtitles)
	state, err := app.NewState(entries, entries[0].ID, pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	deliveries := make(chan func(), 8)
	deliver := func() {
		t.Helper()
		select {
		case fn := <-deliveries:
			fn()
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for playback delivery")
		}
	}
	source := &autoNextPlaybackSession{plans: make(chan provider.PlaybackPlan, 8)}
	clock := player.Status{HasFrame: true, Duration: 100, Position: 10}
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	catalogEvents := make(chan func(), 8)
	view.Catalog = app.NewCatalog(func(string) provider.Session {
		return source
	}, func(fn func()) { catalogEvents <- fn }, func() {})
	view.Catalog.Select(entries[0])
	select {
	case fn := <-catalogEvents:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for catalog browse")
	}
	view.Playback = app.NewPlayback(view.Catalog, player.Engine{
		Open:     func(string, float64) bool { return true },
		Snapshot: func() player.Status { return clock },
		SetRate:  func(float64) {},
	}, nil, func(fn func()) { deliveries <- fn }, func() { view.NotifyPlayback() })
	defer view.Playback.Close()

	plan4K := provider.PlaybackPlan{
		PartID: "p1", Quality: "120", Duration: 100, Access: provider.VideoAccessGranted,
		Qualities: []provider.PlaybackQuality{
			{ID: "120", Label: "4K", Badge: "4K", Bandwidth: 12_000_000},
			{ID: "80", Label: "1080P", Bandwidth: 4_000_000},
		},
	}
	plan1080 := plan4K
	plan1080.Quality = "80"
	planEp2 := provider.PlaybackPlan{PartID: "p2", Quality: "120", Duration: 100, Access: provider.VideoAccessGranted}

	ref := provider.MediaRef{EntryID: entries[0].ID, Kind: provider.Video, ID: "BV1qual"}
	item := provider.MediaItem{
		Ref: ref, Title: "Quality Test",
		VideoDetails: &provider.VideoDetails{
			SegmentKind: provider.VideoParts,
			Segments: []provider.VideoSegment{
				{PartID: "p1", Title: "Episode 1"},
				{PartID: "p2", Title: "Episode 2"},
			},
		},
	}
	source.plans <- plan4K
	view.context(state.Location, nil, true, 1920, 1080).startDetailPlayback(item, nil)
	deliver()

	// Auto mode: openPanel focuses Auto ("player/quality/").
	view.player.openPanel(view, playerQuality)
	if got := view.State.Focus; got != playbackOptionID(playerQuality, "") {
		t.Fatalf("Auto quality panel focus = %q, want %q", got, playbackOptionID(playerQuality, ""))
	}
	tester := ui.NewTester(func() {
		view.focus.begin()
		p := view.context(state.Location, view.focus.currentScope(), true, 1920, 1080)
		playbackPage{}.Render(p)
	}, 1920, 1080)
	tester.Frame()
	if !tester.Focused(assets.Text.Playback.Auto) {
		t.Fatalf("expected Auto option %q to be focused in Auto mode", assets.Text.Playback.Auto)
	}

	// Lock concrete 1080P ("80"): openPanel focuses "80".
	source.plans <- plan1080
	view.Playback.ChooseQuality("80")
	deliver()
	view.player.openPanel(view, playerQuality)
	view.NotifyPlayback()
	if got := view.State.Focus; got != playbackOptionID(playerQuality, "80") {
		t.Fatalf("Locked quality panel focus = %q, want %q", got, playbackOptionID(playerQuality, "80"))
	}
	tester.Frame()
	if !tester.Focused("1080P") {
		t.Fatal("expected 1080P option to be focused in Locked mode")
	}
	view.player.closePanel(view)
	view.NotifyPlayback()

	// Near end of Episode 1 (15s remaining), Render triggers PreloadNext for Episode 2.
	source.plans <- planEp2
	clock.Position = 85
	view.NotifyPlayback()
	tester.Frame()
	deliver() // delivers PreloadNext completion for p2

	// When Episode 1 finishes naturally, auto-advance consumes preloaded p2 synchronously with no extra resolve.
	clock.Ended, clock.Position = true, 100
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 1 || view.Playback.State().Target.PartID != "p2" || view.Playback.State().Loading {
		t.Fatalf("auto-advance did not immediately consume preloaded episode 2: index=%d state=%+v",
			view.player.index, view.Playback.State())
	}
}

func TestPlaybackQualityButtonAutoSizesSingleLineForLongLabels(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	state, err := app.NewState(testEntries(), "test-source", pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	view.Playback = app.NewPlayback(view.Catalog, player.Engine{}, nil, func(func()) {}, func() {})
	view.player.visible = true
	state.Focus = playerQuality
	longLabel := "1080p \u00b7 Original / Auto"
	clock := app.PlaybackState{
		Clock: player.Status{HasFrame: true}, Position: 12, Duration: 120,
		Resolution: provider.Playback{Plan: provider.PlaybackPlan{
			Quality: "auto",
			Qualities: []provider.PlaybackQuality{
				{ID: "auto", Label: longLabel, Badge: "1080p"},
			},
		}},
	}

	tester := ui.NewTester(func() {
		view.focus.begin()
		page := view.context(state.Location, view.focus.currentScope(), true, 1920, 1080)
		page.playbackControls(clock, playbackItem{})
	}, 1920, 1080)
	tester.Frame()

	bounds := view.focus.item(playerQuality).bounds()
	if bounds.W <= 110 || bounds.W > 260 {
		t.Fatalf("quality button width = %.1f, expected auto-sized width in (110, 260]", bounds.W)
	}
	if bounds.H != 54 {
		t.Fatalf("quality button height = %.1f, want 54", bounds.H)
	}
}

func TestPlaybackSourceUnavailableDialogDoesNotShowQualityMessage(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	state, err := app.NewState(testEntries(), "test-source", pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	page := view.context(state.Location, nil, true, 1920, 1080)

	dialog := page.playbackAccessDialogFor(app.PlaybackState{
		Limit: provider.PlaybackSource,
		Resolution: provider.Playback{
			Plan: provider.PlaybackPlan{
				Access: provider.VideoAccessRestricted,
			},
		},
	}, playbackItem{})
	if dialog.title != assets.Text.Playback.Access.SourceUnavailableTitle {
		t.Fatalf("title = %q, want %q", dialog.title, assets.Text.Playback.Access.SourceUnavailableTitle)
	}
	if dialog.body != assets.Text.Playback.Access.SourceUnavailableBody {
		t.Fatalf("body = %q, want %q", dialog.body, assets.Text.Playback.Access.SourceUnavailableBody)
	}
	if len(dialog.actions) != 1 || dialog.actions[0].label != assets.Text.Playback.Access.Return {
		t.Fatalf("actions = %+v, want single return action", dialog.actions)
	}
}

func TestPlaybackQuickSkipAndMultiSpeedTrickPlay(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entries := testEntries()
	entries[0].Capabilities = append(entries[0].Capabilities, provider.GetCatalogItem, provider.ResolvePlayback, provider.ReadSubtitles)
	state, err := app.NewState(entries, entries[0].ID, pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	deliveries := make(chan func(), 8)
	deliver := func() {
		t.Helper()
		select {
		case fn := <-deliveries:
			fn()
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for playback delivery")
		}
	}
	source := &autoNextPlaybackSession{plans: make(chan provider.PlaybackPlan, 8)}
	clock := player.Status{HasFrame: true, Duration: 300, Position: 60, BufferEnd: 120}
	var engineRate float64
	var rateLog []float64
	var seeks []float64
	var lastNowPlaying player.NowPlayingInfo
	var remoteHandlers player.RemoteHandlers
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	catalogEvents := make(chan func(), 8)
	view.Catalog = app.NewCatalog(func(string) provider.Session { return source }, func(fn func()) { catalogEvents <- fn }, func() {})
	view.Catalog.Select(entries[0])
	(<-catalogEvents)()
	view.Playback = app.NewPlayback(view.Catalog, player.Engine{
		Open:     func(string, float64) bool { return true },
		Snapshot: func() player.Status { return clock },
		SetRate: func(r float64) {
			engineRate = r
			rateLog = append(rateLog, r)
		},
		Seek: func(sec float64) {
			seeks = append(seeks, sec)
			clock.Position = sec
		},
		SetNowPlaying:     func(info player.NowPlayingInfo) { lastNowPlaying = info },
		SetRemoteHandlers: func(h player.RemoteHandlers) { remoteHandlers = h },
	}, nil, func(fn func()) { deliveries <- fn }, func() {})
	view.Playback.SetRemoteHandlers(view.RemoteHandlers(nil, view.NotifyPlayback))
	defer view.Playback.Close()

	item := provider.MediaItem{
		Ref:   provider.MediaRef{EntryID: entries[0].ID, Kind: provider.Video, ID: "BV1trick"},
		Title: "Trick Play Test",
	}
	source.plans <- provider.PlaybackPlan{
		PartID:   "p1",
		Duration: 300,
		Access:   provider.VideoAccessGranted,
		Chapters: []provider.PlaybackChapter{
			{Title: "Opening", Start: 0},
			{Title: "Main", Start: 120},
		},
	}
	startAt := 60.0
	view.context(state.Location, nil, true, 1920, 1080).openPlayback([]playbackItem{{item: item, partID: "p1"}}, 0, true, &startAt)
	deliver()
	view.Playback.SetRate(1.25)

	// Hide controls so focus is on playerWake.
	view.player.visible = false
	state.Focus, view.reveal = playerWake, true

	var frame *ui.Context
	tester := ui.NewTester(func() { frame = ui.Current(); view.Render() }, 1920, 1080)
	tester.Frame()

	// 1. Single tap Right -> immediate +10s quick skip (70s), controls remain hidden.
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if view.player.visible || view.player.trick.rate != 0 || math.Abs(clock.Position-70) > 0.1 {
		t.Fatalf("single Right tap failed: visible=%t trick=%.1f pos=%.1f", view.player.visible, view.player.trick.rate, clock.Position)
	}
	if !view.player.trick.hudVisible(frame.Now()) {
		t.Fatal("expected quick-skip HUD to be visible right after single tap")
	}

	// 2. Wait >1.5s -> quick-skip HUD fades; next Right tap is another single +10s (80s), not 2x.
	tester.Advance(1600 * time.Millisecond)
	if view.player.trick.hudVisible(frame.Now()) {
		t.Fatal("expected quick-skip HUD to auto-hide after 1.5s")
	}
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if view.player.trick.rate != 0 || math.Abs(clock.Position-80) > 0.1 {
		t.Fatalf("second spaced Right tap should quick-skip to 80s: trick=%.1f pos=%.1f", view.player.trick.rate, clock.Position)
	}

	// 3. Rapid second Right tap within 800ms -> enters +2x native trick play, preserving user 1.25x.
	tester.Advance(250 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if view.player.trick.rate != 2 || engineRate != 2 || view.Playback.Rate() != 1.25 || view.player.visible {
		t.Fatalf("double-tap Right did not enter +2x: trick=%.1f engine=%.2f user=%.2f visible=%t",
			view.player.trick.rate, engineRate, view.Playback.Rate(), view.player.visible)
	}

	// 4. Subsequent Right taps step 2x -> 4x -> 8x -> 16x (clamped at 16x).
	for _, want := range []float64{4, 8, 16, 16} {
		tester.Key(0, ui.KeyRight)
		tester.Frame()
		if view.player.trick.rate != want || engineRate != 0 {
			t.Fatalf("step-up Right = %.1f (engine=%.2f), want %.1f (engine=0)", view.player.trick.rate, engineRate, want)
		}
	}

	// 5. Advance 600ms at +16x -> virtual position advances ~9.6s and dispatches throttled seeks.
	seeksBefore := len(seeks)
	tester.Advance(600 * time.Millisecond)
	if view.player.trick.position < 88 || len(seeks) <= seeksBefore {
		t.Fatalf("+16x scan did not advance & seek: pos=%.2f seeksDelta=%d", view.player.trick.position, len(seeks)-seeksBefore)
	}

	// 6. Opposite-direction Left taps step down 16x -> 8x -> 4x -> 2x -> exit to 1.25x.
	for _, want := range []float64{8, 4, 2} {
		tester.Key(0, ui.KeyLeft)
		tester.Frame()
		if view.player.trick.rate != want {
			t.Fatalf("step-down Left = %.1f, want %.1f", view.player.trick.rate, want)
		}
	}
	if engineRate != 2 {
		t.Fatalf("stepping down to +2x did not restore native 2x rate: got %.2f", engineRate)
	}
	tester.Key(0, ui.KeyLeft)
	tester.Frame()
	if view.player.trick.rate != 0 || engineRate != 1.25 {
		t.Fatalf("stepping down past +2x did not exit to 1.25x: trick=%.1f engine=%.2f", view.player.trick.rate, engineRate)
	}

	// 7. Rewind via double-tap Left -> -2x -> -4x, scan backward, then Select resumes normal 1.25x.
	tester.Advance(1600 * time.Millisecond)
	posBeforeRew := clock.Position
	tester.Key(0, ui.KeyLeft)
	tester.Frame()
	if math.Abs(clock.Position-(posBeforeRew-10)) > 0.2 {
		t.Fatalf("single Left did not skip -10s: pos=%.2f before=%.2f", clock.Position, posBeforeRew)
	}
	tester.Advance(200 * time.Millisecond)
	tester.Key(0, ui.KeyLeft)
	tester.Frame()
	if view.player.trick.rate != -2 || engineRate != 0 {
		t.Fatalf("double-tap Left did not enter -2x: trick=%.1f engine=%.2f", view.player.trick.rate, engineRate)
	}
	tester.Key(0, ui.KeyLeft)
	tester.Frame()
	if view.player.trick.rate != -4 {
		t.Fatalf("third Left did not enter -4x: trick=%.1f", view.player.trick.rate)
	}
	posAtMinus4 := view.player.trick.position
	tester.Advance(500 * time.Millisecond)
	if view.player.trick.position >= posAtMinus4-1.0 {
		t.Fatalf("-4x did not rewind virtual playhead: before=%.2f after=%.2f", posAtMinus4, view.player.trick.position)
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if view.player.trick.rate != 0 || engineRate != 1.25 || view.player.visible {
		t.Fatalf("Enter did not exit trick play cleanly: trick=%.1f engine=%.2f visible=%t",
			view.player.trick.rate, engineRate, view.player.visible)
	}

	// 8. Escape during trick play exits trick play without leaving app.Player.
	tester.Key(0, ui.KeyRight)
	tester.Advance(150 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if view.player.trick.rate != 2 {
		t.Fatalf("expected +2x before Escape, got %.1f", view.player.trick.rate)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if state.Page != app.Player || view.player.trick.rate != 0 || engineRate != 1.25 {
		t.Fatalf("Escape during trick play should stay in Player at 1.25x: page=%s trick=%.1f engine=%.2f",
			state.Page, view.player.trick.rate, engineRate)
	}

	// 9. Long-press (Repeat) from hidden controls enters slow timeline scrub instead of 2x.
	tester.Advance(1600 * time.Millisecond)
	posBeforeHold := clock.Position
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if !view.handlePlaybackTrickKey(ui.KeyEvent{Key: ui.KeyRight, Repeat: true}) {
		t.Fatal("expected hidden hold Right repeat to be handled")
	}
	tester.Frame()
	if !view.player.visible || !view.player.scrubbing || state.Focus != playerTimeline || view.player.trick.rate != 0 || engineRate != 0 {
		t.Fatalf("hidden hold Right should enter slow scrub on timeline: visible=%t scrubbing=%t focus=%s trick=%.1f engine=%.2f",
			view.player.visible, view.player.scrubbing, state.Focus, view.player.trick.rate, engineRate)
	}
	if math.Abs(view.player.scrubPosition-(posBeforeHold+20)) > 0.2 {
		t.Fatalf("hidden hold Right scrub position = %.1f, want %.1f", view.player.scrubPosition, posBeforeHold+20)
	}
	// Further repeat keeps scrubbing slowly without triggering 2x.
	if !view.handlePlaybackTrickKey(ui.KeyEvent{Key: ui.KeyRight, Repeat: true}) {
		t.Fatal("expected timeline hold Right repeat to be handled")
	}
	tester.Frame()
	if view.player.trick.rate != 0 || !view.player.scrubbing || math.Abs(view.player.scrubPosition-(posBeforeHold+30)) > 0.2 {
		t.Fatalf("timeline hold Right should stay in slow scrub: trick=%.1f scrubbing=%t scrubPos=%.1f",
			view.player.trick.rate, view.player.scrubbing, view.player.scrubPosition)
	}
	// A single tap immediately after releasing a hold does not falsely trigger 2x.
	tester.Advance(150 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if view.player.trick.rate != 0 || !view.player.scrubbing {
		t.Fatalf("single tap right after hold should not enter 2x: trick=%.1f scrubbing=%t",
			view.player.trick.rate, view.player.scrubbing)
	}
	// Space confirms slow scrub and resumes normal 1.25x playback.
	tester.Key(0, ui.KeySpace)
	tester.Frame()
	if view.player.scrubbing || !view.Playback.State().Playing || engineRate != 1.25 {
		t.Fatalf("Space should commit slow scrub and resume 1.25x: scrubbing=%t playing=%t engine=%.2f",
			view.player.scrubbing, view.Playback.State().Playing, engineRate)
	}

	// 10. Spaced taps (>550ms) on visible playerTimeline stay in slow scrub (no 2x).
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if !view.player.scrubbing || view.player.trick.rate != 0 {
		t.Fatalf("spaced taps on timeline should stay in slow scrub: scrubbing=%t trick=%.1f",
			view.player.scrubbing, view.player.trick.rate)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()

	// 11. Double-tap Right on visible playerTimeline cancels scrub, hides full controls, enters +2x -> +4x, Escape resumes 1.25x.
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if !view.player.scrubbing || view.player.trick.rate != 0 {
		t.Fatalf("first timeline Right tap should start scrub: scrubbing=%t trick=%.1f", view.player.scrubbing, view.player.trick.rate)
	}
	tester.Advance(200 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if view.player.visible || view.player.scrubbing || state.Focus != playerWake || view.player.trick.rate != 2 || engineRate != 2 {
		t.Fatalf("double-tap Right on timeline should enter +2x with hidden controls: visible=%t scrubbing=%t focus=%s trick=%.1f engine=%.2f",
			view.player.visible, view.player.scrubbing, state.Focus, view.player.trick.rate, engineRate)
	}
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if view.player.trick.rate != 4 || engineRate != 0 {
		t.Fatalf("third Right tap from timeline +2x should step to +4x: trick=%.1f engine=%.2f", view.player.trick.rate, engineRate)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if view.player.trick.rate != 0 || !view.Playback.State().Playing || engineRate != 1.25 {
		t.Fatalf("Escape after timeline +4x should resume 1.25x: trick=%.1f playing=%t engine=%.2f",
			view.player.trick.rate, view.Playback.State().Playing, engineRate)
	}

	// 12. KeyUp from hidden controls jumps directly to playerTimeline (exposing chapters);
	//     a second KeyUp enters chapter selection, Escape returns to timeline, and double-tap Left enters -2x rewind.
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if !view.player.visible || state.Focus != playerTimeline {
		t.Fatalf("KeyUp from hidden controls should focus playerTimeline: visible=%t focus=%s", view.player.visible, state.Focus)
	}
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if !view.player.selectingChapter {
		t.Fatalf("second KeyUp from playerTimeline should enter chapter selection: focus=%s", state.Focus)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if view.player.selectingChapter || state.Focus != playerTimeline {
		t.Fatalf("Escape from chapters should return to playerTimeline: selecting=%t focus=%s", view.player.selectingChapter, state.Focus)
	}
	// Scrub -> Up into chapter selection -> Space commits scrub AND clears selectingChapter so timeline double-tap works immediately.
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if !view.player.scrubbing || !view.player.selectingChapter {
		t.Fatalf("expected scrubbing + selectingChapter before Space: scrubbing=%t selecting=%t", view.player.scrubbing, view.player.selectingChapter)
	}
	tester.Key(0, ui.KeySpace)
	tester.Frame()
	if view.player.scrubbing || view.player.selectingChapter || state.Focus != playerTimeline || !view.Playback.State().Playing {
		t.Fatalf("Space during scrub+chapters should clear both and resume on timeline: scrubbing=%t selecting=%t focus=%s playing=%t",
			view.player.scrubbing, view.player.selectingChapter, state.Focus, view.Playback.State().Playing)
	}
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyLeft)
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	tester.Key(0, ui.KeyLeft)
	tester.Frame()
	if view.player.visible || view.player.scrubbing || state.Focus != playerWake || view.player.trick.rate != -2 || engineRate != 0 {
		t.Fatalf("double-tap Left on timeline should enter -2x rewind: visible=%t scrubbing=%t focus=%s trick=%.1f engine=%.2f",
			view.player.visible, view.player.scrubbing, state.Focus, view.player.trick.rate, engineRate)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if view.player.trick.rate != 0 || !view.Playback.State().Playing || engineRate != 1.25 {
		t.Fatalf("Escape after timeline -2x rewind should resume 1.25x: trick=%.1f playing=%t engine=%.2f",
			view.player.trick.rate, view.Playback.State().Playing, engineRate)
	}

	// 13. RemoteHandlers during trick play (+4x, +2x, paused +2x) and chapter selection:
	//     must reset Playback.TrickRate(0), restore user's 1.25x or paused target state,
	//     and return focus to playerTimeline when exiting chapter selection.
	enterHidden4x := func() {
		view.player.visible = false
		state.Focus, view.reveal = playerWake, true
		view.NotifyPlayback()
		tester.Frame()
		tester.Advance(1600 * time.Millisecond)
		tester.Key(0, ui.KeyRight)
		tester.Frame()
		tester.Advance(150 * time.Millisecond)
		tester.Key(0, ui.KeyRight)
		tester.Frame()
		tester.Key(0, ui.KeyRight)
		tester.Frame()
		if view.player.trick.rate != 4 || view.Playback.TrickRate() != 4 || engineRate != 0 {
			t.Fatalf("expected +4x scan setup, got uiTrick=%.1f pbTrick=%.1f engine=%.2f",
				view.player.trick.rate, view.Playback.TrickRate(), engineRate)
		}
	}

	// 13a. +4x scan -> Remote Seek(136) exits trick and resumes 1.25x.
	enterHidden4x()
	remoteHandlers.Seek(136)
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || !view.Playback.State().Playing ||
		engineRate != 1.25 || lastNowPlaying.Rate != 1.25 || math.Abs(view.Playback.State().Position-136) > 0.1 {
		t.Fatalf("+4x -> Remote Seek(136) failed: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f pos=%.1f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate, view.Playback.State().Position)
	}

	// 13b. +4x scan -> Remote Skip(+10) exits trick and resumes 1.25x from scan position + 10.
	enterHidden4x()
	scanPos := view.player.trick.position
	remoteHandlers.Skip(10)
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || !view.Playback.State().Playing ||
		engineRate != 1.25 || lastNowPlaying.Rate != 1.25 || math.Abs(view.Playback.State().Position-(scanPos+10)) > 0.2 {
		t.Fatalf("+4x -> Remote Skip(+10) failed: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f pos=%.1f want=%.1f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate, view.Playback.State().Position, scanPos+10)
	}

	// 13c. +2x scan -> Remote Seek(140) exits trick back to user's 1.25x (not stuck at 2x).
	tester.Advance(1600 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	tester.Advance(150 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if view.player.trick.rate != 2 || view.Playback.TrickRate() != 2 || engineRate != 2 {
		t.Fatalf("expected +2x setup, got uiTrick=%.1f pbTrick=%.1f engine=%.2f", view.player.trick.rate, view.Playback.TrickRate(), engineRate)
	}
	remoteHandlers.Seek(140)
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || !view.Playback.State().Playing ||
		engineRate != 1.25 || lastNowPlaying.Rate != 1.25 {
		t.Fatalf("+2x -> Remote Seek(140) should restore 1.25x: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate)
	}

	// 13d. +4x scan -> Remote Play exits scan back to 1.25x (not blocked by Playing=true).
	enterHidden4x()
	remoteHandlers.Play()
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || !view.Playback.State().Playing ||
		engineRate != 1.25 || lastNowPlaying.Rate != 1.25 {
		t.Fatalf("+4x -> Remote Play failed: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate)
	}

	// 13e. +4x scan -> Remote Pause exits scan to paused without flashing 1.25x.
	enterHidden4x()
	rateLog = rateLog[:0]
	remoteHandlers.Pause()
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || view.Playback.State().Playing ||
		engineRate != 0 || lastNowPlaying.Rate != 0 {
		t.Fatalf("+4x -> Remote Pause failed: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate)
	}
	for _, r := range rateLog {
		if r != 0 {
			t.Fatalf("+4x -> Remote Pause flashed non-zero engine rate: %v", rateLog)
		}
	}

	// 13f. Paused + hidden double-tap Right enters +2x (Playing=false, engineRate=2);
	//      Remote Pause must exit +2x to paused (rate=0) instead of being ignored.
	tester.Advance(1600 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	tester.Advance(150 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if view.Playback.State().Playing || view.Playback.TrickRate() != 2 || engineRate != 2 || lastNowPlaying.Rate != 2 {
		t.Fatalf("expected paused +2x setup, got playing=%t pbTrick=%.1f engine=%.2f npRate=%.2f",
			view.Playback.State().Playing, view.Playback.TrickRate(), engineRate, lastNowPlaying.Rate)
	}
	remoteHandlers.Pause()
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || view.Playback.State().Playing ||
		engineRate != 0 || lastNowPlaying.Rate != 0 {
		t.Fatalf("paused +2x -> Remote Pause failed: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate)
	}

	// 13g. Resume via Remote Play, enter +4x, Remote Toggle exits scan back to 1.25x.
	remoteHandlers.Play()
	tester.Frame()
	enterHidden4x()
	remoteHandlers.Toggle()
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || !view.Playback.State().Playing ||
		engineRate != 1.25 || lastNowPlaying.Rate != 1.25 {
		t.Fatalf("+4x -> Remote Toggle failed: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate)
	}

	// 13h. Hidden -> Up -> Up (chapter selection) -> Remote Seek(136) exits chapters
	//      and restores focus to playerTimeline so Right enters timeline scrub immediately.
	view.player.visible = false
	state.Focus, view.reveal = playerWake, true
	view.NotifyPlayback()
	tester.Frame()
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if !view.player.selectingChapter || state.Focus == playerTimeline {
		t.Fatalf("expected chapter selection focus before Remote Seek, selecting=%t focus=%s", view.player.selectingChapter, state.Focus)
	}
	remoteHandlers.Seek(136)
	tester.Frame()
	if view.player.selectingChapter || state.Focus != playerTimeline || view.FocusedID() != playerTimeline {
		t.Fatalf("Remote Seek during chapter selection should restore playerTimeline focus: selecting=%t stateFocus=%s focusedID=%s",
			view.player.selectingChapter, state.Focus, view.FocusedID())
	}
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if !view.player.scrubbing {
		t.Fatalf("expected Right on restored playerTimeline to enter scrubbing, focus=%s", view.FocusedID())
	}

	// 13i. Timeline scrub / scrub+chapters / timeline -2x rewind preserve prior playing vs paused intent on Remote Seek/Skip.
	// Playing 1.25x -> timeline single Right (scrub) -> Remote Seek(136) resumes 1.25x.
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !view.Playback.State().Playing || engineRate != 1.25 {
		t.Fatalf("expected playing 1.25x before 13i, playing=%t engine=%.2f", view.Playback.State().Playing, engineRate)
	}
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if !view.player.scrubbing || view.Playback.State().Playing {
		t.Fatalf("expected timeline scrub temporary pause, scrubbing=%t playing=%t", view.player.scrubbing, view.Playback.State().Playing)
	}
	remoteHandlers.Seek(136)
	tester.Frame()
	if view.player.scrubbing || !view.Playback.State().Playing || engineRate != 1.25 || lastNowPlaying.Rate != 1.25 || math.Abs(view.Playback.State().Position-136) > 0.1 {
		t.Fatalf("scrub -> Remote Seek(136) should resume 1.25x: scrubbing=%t playing=%t engine=%.2f npRate=%.2f pos=%.1f",
			view.player.scrubbing, view.Playback.State().Playing, engineRate, lastNowPlaying.Rate, view.Playback.State().Position)
	}

	// Playing 1.25x -> timeline single Right (scrub) -> Up (chapters) -> Remote Skip(+10) restores playerTimeline focus and resumes 1.25x.
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if !view.player.scrubbing || !view.player.selectingChapter || view.Playback.State().Playing {
		t.Fatalf("expected scrub+chapters paused state, scrubbing=%t chapters=%t playing=%t",
			view.player.scrubbing, view.player.selectingChapter, view.Playback.State().Playing)
	}
	remoteHandlers.Skip(10)
	tester.Frame()
	if view.player.scrubbing || view.player.selectingChapter || !view.Playback.State().Playing ||
		engineRate != 1.25 || lastNowPlaying.Rate != 1.25 || state.Focus != playerTimeline || view.FocusedID() != playerTimeline {
		t.Fatalf("scrub+chapters -> Remote Skip(+10) failed: scrubbing=%t chapters=%t playing=%t engine=%.2f npRate=%.2f focus=%s focused=%s",
			view.player.scrubbing, view.player.selectingChapter, view.Playback.State().Playing, engineRate, lastNowPlaying.Rate, state.Focus, view.FocusedID())
	}

	// Playing 1.25x -> timeline scrub (and scrub+chapters) -> explicit Remote Pause -> Remote Seek/Skip must stay paused (0x).
	for _, withChapters := range []bool{false, true} {
		for _, useSkip := range []bool{false, true} {
			if !view.Playback.State().Playing {
				remoteHandlers.Play()
				tester.Frame()
			}
			view.player.visible = true
			state.Focus, view.reveal = playerTimeline, true
			view.NotifyPlayback()
			tester.Frame()
			tester.Advance(700 * time.Millisecond)
			tester.Key(0, ui.KeyRight)
			tester.Frame()
			if withChapters {
				tester.Key(0, ui.KeyUp)
				tester.Frame()
			}
			if !view.player.scrubbing || view.player.selectingChapter != withChapters || view.Playback.State().Playing {
				t.Fatalf("pause-after-scrub setup failed (chapters=%t skip=%t): scrubbing=%t chapters=%t playing=%t",
					withChapters, useSkip, view.player.scrubbing, view.player.selectingChapter, view.Playback.State().Playing)
			}
			remoteHandlers.Pause()
			tester.Frame()
			if view.player.scrubbing || view.player.selectingChapter || view.Playback.State().Playing || engineRate != 0 || lastNowPlaying.Rate != 0 {
				t.Fatalf("Remote Pause during scrub failed (chapters=%t skip=%t): scrubbing=%t chapters=%t playing=%t engine=%.2f npRate=%.2f",
					withChapters, useSkip, view.player.scrubbing, view.player.selectingChapter, view.Playback.State().Playing, engineRate, lastNowPlaying.Rate)
			}
			if withChapters && (state.Focus != playerTimeline || view.FocusedID() != playerTimeline) {
				t.Fatalf("Remote Pause during scrub+chapters should restore playerTimeline: focus=%s focused=%s", state.Focus, view.FocusedID())
			}
			if useSkip {
				remoteHandlers.Skip(10)
			} else {
				remoteHandlers.Seek(136)
			}
			tester.Frame()
			if view.player.scrubbing || view.Playback.State().Playing || engineRate != 0 || lastNowPlaying.Rate != 0 {
				t.Fatalf("scrub -> Remote Pause -> Remote Seek/Skip must stay paused (chapters=%t skip=%t): scrubbing=%t playing=%t engine=%.2f npRate=%.2f",
					withChapters, useSkip, view.player.scrubbing, view.Playback.State().Playing, engineRate, lastNowPlaying.Rate)
			}
		}
	}
	remoteHandlers.Play()
	tester.Frame()

	// Playing 1.25x -> timeline double-tap Left (-2x rewind) -> Remote Seek(136) and Skip(+10) resume 1.25x.
	enterTimelineRewind := func() {
		tester.Advance(700 * time.Millisecond)
		tester.Key(0, ui.KeyLeft)
		tester.Frame()
		tester.Advance(200 * time.Millisecond)
		tester.Key(0, ui.KeyLeft)
		tester.Frame()
		if view.player.trick.rate != -2 || view.Playback.TrickRate() != -2 || engineRate != 0 {
			t.Fatalf("expected timeline -2x rewind setup, uiTrick=%.1f pbTrick=%.1f engine=%.2f",
				view.player.trick.rate, view.Playback.TrickRate(), engineRate)
		}
	}
	enterTimelineRewind()
	remoteHandlers.Seek(136)
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || !view.Playback.State().Playing ||
		engineRate != 1.25 || lastNowPlaying.Rate != 1.25 || math.Abs(view.Playback.State().Position-136) > 0.1 {
		t.Fatalf("timeline -2x -> Remote Seek(136) should resume 1.25x: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f pos=%.1f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate, view.Playback.State().Position)
	}
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	enterTimelineRewind()
	rewindPos := view.player.trick.position
	remoteHandlers.Skip(10)
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || !view.Playback.State().Playing ||
		engineRate != 1.25 || lastNowPlaying.Rate != 1.25 || math.Abs(view.Playback.State().Position-(rewindPos+10)) > 0.2 {
		t.Fatalf("timeline -2x -> Remote Skip(+10) should resume 1.25x: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f pos=%.1f want=%.1f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate, view.Playback.State().Position, rewindPos+10)
	}

	// Paused controls -> timeline scrub or timeline -2x -> Remote Seek/Skip must stay paused (0x).
	remoteHandlers.Pause()
	tester.Frame()
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	remoteHandlers.Seek(136)
	tester.Frame()
	if view.player.scrubbing || view.Playback.State().Playing || engineRate != 0 || lastNowPlaying.Rate != 0 {
		t.Fatalf("paused scrub -> Remote Seek(136) must stay paused: scrubbing=%t playing=%t engine=%.2f npRate=%.2f",
			view.player.scrubbing, view.Playback.State().Playing, engineRate, lastNowPlaying.Rate)
	}
	enterTimelineRewind()
	remoteHandlers.Seek(120)
	tester.Frame()
	if view.player.trick.rate != 0 || view.Playback.TrickRate() != 0 || view.Playback.State().Playing || engineRate != 0 || lastNowPlaying.Rate != 0 {
		t.Fatalf("paused timeline -2x -> Remote Seek(120) must stay paused: uiTrick=%.1f pbTrick=%.1f playing=%t engine=%.2f npRate=%.2f",
			view.player.trick.rate, view.Playback.TrickRate(), view.Playback.State().Playing, engineRate, lastNowPlaying.Rate)
	}

	// 13j. Remote Next/Previous from hidden HUD or chapter selection restores valid focus on foreground Player.
	remoteHandlers.Play()
	tester.Frame()
	ep2 := playbackItem{
		item:   provider.MediaItem{Ref: provider.MediaRef{EntryID: entries[0].ID, Kind: provider.Video, ID: "BV1trick"}, Title: "Trick Play Ep 2"},
		partID: "p2",
	}
	view.player.items = append(view.player.items, ep2)
	view.NotifyPlayback()
	tester.Frame()

	// Hidden HUD -> Remote Next (ep 2 without chapters) focuses playerToggle.
	view.player.visible = false
	state.Focus, view.reveal = playerWake, true
	view.NotifyPlayback()
	tester.Frame()
	source.plans <- provider.PlaybackPlan{PartID: "p2", Duration: 300, Access: provider.VideoAccessGranted}
	remoteHandlers.Next()
	deliver()
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 1 || !view.player.visible || state.Focus != playerToggle || view.FocusedID() != playerToggle {
		t.Fatalf("hidden HUD -> Remote Next focus failed: idx=%d visible=%t stateFocus=%s focusedID=%s",
			view.player.index, view.player.visible, state.Focus, view.FocusedID())
	}

	// Hidden HUD -> Remote Previous (back to ep 1 with chapters) focuses playerToggle.
	view.player.visible = false
	state.Focus, view.reveal = playerWake, true
	view.NotifyPlayback()
	tester.Frame()
	source.plans <- provider.PlaybackPlan{
		PartID: "p1", Duration: 300, Access: provider.VideoAccessGranted,
		Chapters: []provider.PlaybackChapter{{Title: "Opening", Start: 0}, {Title: "Main", Start: 120}},
	}
	remoteHandlers.Previous()
	deliver()
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 0 || !view.player.visible || state.Focus != playerToggle || view.FocusedID() != playerToggle {
		t.Fatalf("hidden HUD -> Remote Previous focus failed: idx=%d visible=%t stateFocus=%s focusedID=%s",
			view.player.index, view.player.visible, state.Focus, view.FocusedID())
	}

	// Chapter selection (Up -> Up) -> Remote Next (ep 2 without chapters) focuses playerTimeline so Right enters scrub.
	view.player.visible = false
	state.Focus, view.reveal = playerWake, true
	view.NotifyPlayback()
	tester.Frame()
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	tester.Key(0, ui.KeyUp)
	tester.Frame()
	if !view.player.selectingChapter {
		t.Fatalf("expected selectingChapter before Remote Next, focus=%s", state.Focus)
	}
	source.plans <- provider.PlaybackPlan{PartID: "p2", Duration: 300, Access: provider.VideoAccessGranted}
	remoteHandlers.Next()
	deliver()
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 1 || view.player.selectingChapter || state.Focus != playerTimeline || view.FocusedID() != playerTimeline {
		t.Fatalf("chapter selection -> Remote Next should restore playerTimeline: idx=%d chapters=%t stateFocus=%s focusedID=%s",
			view.player.index, view.player.selectingChapter, state.Focus, view.FocusedID())
	}
	tester.Advance(700 * time.Millisecond)
	tester.Key(0, ui.KeyRight)
	tester.Frame()
	if !view.player.scrubbing {
		t.Fatalf("expected Right after chapter -> Remote Next to enter scrubbing, focus=%s", view.FocusedID())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()

	// Episode-specific control buttons (quality/subtitles/media-mode/audio/branch) focused with panel closed:
	// Remote Next and Previous to an episode lacking those buttons reset focus to playerToggle so d-pad keeps working.
	richPlan := func(partID string) provider.PlaybackPlan {
		return provider.PlaybackPlan{
			PartID:         partID,
			Duration:       300,
			Access:         provider.VideoAccessGranted,
			Quality:        "1080",
			Qualities:      []provider.PlaybackQuality{{ID: "1080", Label: "1080P"}},
			Subtitles:      []provider.PlaybackTrack{{ID: "zh", Label: "Chinese"}},
			AvailableKinds: []string{provider.PlaybackMediaVideo, provider.PlaybackMediaAudio},
			AudioTracks: []provider.PlaybackTrack{
				{ID: "1", Label: "English", Default: true},
				{ID: "2", Label: "Chinese"},
			},
			Branch: &provider.PlaybackBranch{
				Options: []provider.PlaybackBranchOption{
					{ID: "a", Title: "Path A"},
					{ID: "b", Title: "Path B"},
				},
			},
		}
	}
	minimalPlan := func(partID string) provider.PlaybackPlan {
		return provider.PlaybackPlan{PartID: partID, Duration: 300, Access: provider.VideoAccessGranted}
	}
	ep3 := playbackItem{
		item:   provider.MediaItem{Ref: provider.MediaRef{EntryID: entries[0].ID, Kind: provider.Video, ID: "BV1trick"}, Title: "Trick Play Ep 3"},
		partID: "p3",
	}
	view.player.items = append(view.player.items, ep3)
	// Return to ep 1 (index 0) with rich controls.
	source.plans <- richPlan("p1")
	remoteHandlers.Previous()
	deliver()
	view.NotifyPlayback()
	tester.Frame()
	episodeButtons := []app.FocusID{playerQuality, playerSubtitles, playerMediaMode, playerAudio, playerBranchControl}
	for _, btn := range episodeButtons {
		// Forward: rich ep 1 -> minimal ep 2 via Remote Next.
		view.player.visible = true
		view.player.panel = ""
		state.Focus, view.reveal = btn, true
		view.NotifyPlayback()
		tester.Frame()
		if view.FocusedID() != btn {
			t.Fatalf("expected rich ep 1 to focus %s before Remote Next, got %s", btn, view.FocusedID())
		}
		source.plans <- minimalPlan("p2")
		remoteHandlers.Next()
		deliver()
		view.NotifyPlayback()
		tester.Frame()
		if view.player.index != 1 || state.Focus != playerToggle || view.FocusedID() != playerToggle {
			t.Fatalf("%s -> Remote Next should restore playerToggle: idx=%d stateFocus=%s focusedID=%s",
				btn, view.player.index, state.Focus, view.FocusedID())
		}
		tester.Key(0, ui.KeyRight)
		tester.Frame()
		if view.FocusedID() == "" || view.FocusedID() == playerToggle {
			t.Fatalf("expected Right after %s -> Remote Next to move focus, got %s", btn, view.FocusedID())
		}

		// Backward: rich ep 2 -> minimal ep 1 via Remote Previous.
		source.plans <- richPlan("p2")
		view.startPlaybackItem(1, nil)
		deliver()
		view.NotifyPlayback()
		tester.Frame()
		view.player.visible = true
		view.player.panel = ""
		state.Focus, view.reveal = btn, true
		view.NotifyPlayback()
		tester.Frame()
		if view.FocusedID() != btn {
			t.Fatalf("expected rich ep 2 to focus %s before Remote Previous, got %s", btn, view.FocusedID())
		}
		source.plans <- minimalPlan("p1")
		remoteHandlers.Previous()
		deliver()
		view.NotifyPlayback()
		tester.Frame()
		if view.player.index != 0 || state.Focus != playerToggle || view.FocusedID() != playerToggle {
			t.Fatalf("%s -> Remote Previous should restore playerToggle: idx=%d stateFocus=%s focusedID=%s",
				btn, view.player.index, state.Focus, view.FocusedID())
		}
		tester.Key(0, ui.KeyRight)
		tester.Frame()
		if view.FocusedID() == "" || view.FocusedID() == playerToggle {
			t.Fatalf("expected Right after %s -> Remote Previous to move focus, got %s", btn, view.FocusedID())
		}

		// Reload rich ep 1 for next button iteration.
		source.plans <- richPlan("p1")
		view.startPlaybackItem(0, nil)
		deliver()
		view.NotifyPlayback()
		tester.Frame()
	}

	// Visible non-panel playerTimeline and queue nav (playerNext/playerPrevious) stay focused across middle steps,
	// while edge-disabled playerNext falls back to playerToggle via startPlaybackItem.
	view.player.visible = true
	view.player.panel = ""
	state.Focus, view.reveal = playerNext, true
	view.NotifyPlayback()
	tester.Frame()
	source.plans <- minimalPlan("p2")
	remoteHandlers.Next()
	deliver()
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 1 || state.Focus != playerNext || view.FocusedID() != playerNext {
		t.Fatalf("middle playerNext -> Remote Next should keep playerNext: idx=%d stateFocus=%s focusedID=%s",
			view.player.index, state.Focus, view.FocusedID())
	}
	source.plans <- minimalPlan("p3")
	remoteHandlers.Next()
	deliver()
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 2 || state.Focus != playerToggle || view.FocusedID() != playerToggle {
		t.Fatalf("last-item playerNext -> Remote Next should fall back to playerToggle: idx=%d stateFocus=%s focusedID=%s",
			view.player.index, state.Focus, view.FocusedID())
	}
	state.Focus, view.reveal = playerPrevious, true
	view.NotifyPlayback()
	tester.Frame()
	source.plans <- minimalPlan("p2")
	remoteHandlers.Previous()
	deliver()
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 1 || state.Focus != playerPrevious || view.FocusedID() != playerPrevious {
		t.Fatalf("middle playerPrevious -> Remote Previous should keep playerPrevious: idx=%d stateFocus=%s focusedID=%s",
			view.player.index, state.Focus, view.FocusedID())
	}
	state.Focus, view.reveal = playerTimeline, true
	view.NotifyPlayback()
	tester.Frame()
	source.plans <- minimalPlan("p1")
	remoteHandlers.Previous()
	deliver()
	view.NotifyPlayback()
	tester.Frame()
	if view.player.index != 0 || state.Focus != playerTimeline || view.FocusedID() != playerTimeline {
		t.Fatalf("playerTimeline -> Remote Previous should keep playerTimeline: idx=%d stateFocus=%s focusedID=%s",
			view.player.index, state.Focus, view.FocusedID())
	}

	// 13k. In-place quality switch while the current stream is still playing preserves NowPlaying rate=1.25.
	view.Playback.ChooseQuality("1080")
	view.NotifyPlayback()
	tester.Frame()
	if !view.Playback.State().Switching || !lastNowPlaying.Active || lastNowPlaying.Rate != 1.25 || !lastNowPlaying.CanSeek {
		t.Fatalf("expected in-place quality switch to preserve live NowPlaying rate=1.25, switching=%t np=%+v",
			view.Playback.State().Switching, lastNowPlaying)
	}
}

func TestPlaybackCreatorAvatarFocusAndCapabilityGating(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Source WITH ReadCreator: bottom-left creator avatar to the left of Info is focusable and opens Creator Detail.
	entries := testEntries()
	entries[0].Capabilities = append(entries[0].Capabilities, provider.GetCatalogItem, provider.ResolvePlayback, provider.ReadCreator)
	state, err := app.NewState(entries, entries[0].ID, pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	deliveries := make(chan func(), 8)
	source := &autoNextPlaybackSession{plans: make(chan provider.PlaybackPlan, 4)}
	clock := player.Status{HasFrame: true, Duration: 120, Position: 35}
	var fullscreen bool
	view := newTestView(t, Options{State: state, Pages: pages, Assets: assets, Theme: theme.Default()})
	catalogEvents := make(chan func(), 8)
	view.Catalog = app.NewCatalog(func(string) provider.Session { return source }, func(fn func()) { catalogEvents <- fn }, func() {})
	view.Catalog.Select(entries[0])
	(<-catalogEvents)()
	view.Playback = app.NewPlayback(view.Catalog, player.Engine{
		Open:       func(string, float64) bool { return true },
		Snapshot:   func() player.Status { return clock },
		Fullscreen: func(v bool) { fullscreen = v },
	}, nil, func(fn func()) { deliveries <- fn }, func() {})
	defer view.Playback.Close()

	creator := &provider.Creator{ID: "up-39", Name: "Miku Creator", AvatarURL: "https://example.test/avatar.png"}
	item := provider.MediaItem{
		Ref:     provider.MediaRef{EntryID: entries[0].ID, Kind: provider.Video, ID: "BV1creator"},
		Title:   "Creator Jump Video",
		Creator: creator,
	}
	source.plans <- provider.PlaybackPlan{PartID: "p1", Duration: 120, Access: provider.VideoAccessGranted}
	view.context(state.Location, nil, true, 1920, 1080).openPlayback([]playbackItem{{item: item, partID: "p1"}}, 0, true, nil)
	(<-deliveries)()
	view.player.visible = true
	state.Focus, view.reveal = playerInfo, true

	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()
	if view.focus.item(playerCreator) == nil {
		t.Fatal("expected playerCreator to be focusable when entry supports ReadCreator")
	}

	// Left from Info focuses the creator avatar button right to its left.
	tester.Key(0, ui.KeyLeft)
	tester.Frame()
	if state.Focus != playerCreator {
		t.Fatalf("Left from playerInfo = %q, want %q", state.Focus, playerCreator)
	}

	// Clicking playerCreator exits playback cleanly (no zombie Player in history) and opens Creator Detail.
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if state.Page != app.Creator || view.creator == nil || view.creator.seed.ID != "up-39" {
		t.Fatalf("clicking playerCreator did not open Creator Detail: page=%s creator=%+v", state.Page, view.creator)
	}
	if view.Playback.Active() || fullscreen {
		t.Fatalf("playback stayed active behind Creator Detail: active=%t fullscreen=%t", view.Playback.Active(), fullscreen)
	}
	if state.RouteCount(app.Player) != 0 {
		t.Fatalf("Player remained in navigation history: count=%d", state.RouteCount(app.Player))
	}

	// Back from Creator Detail returns cleanly to Home, never to a dead Player screen.
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if state.Page != app.Home {
		t.Fatalf("Back from Creator Detail = %s, want Home", state.Page)
	}

	// 2. Source WITHOUT ReadCreator (e.g., Jellyfin): playerCreator must NOT be focusable.
	noCreatorEntries := testEntries()
	noCreatorEntries[0].Capabilities = append(noCreatorEntries[0].Capabilities, provider.ResolvePlayback)
	noCreatorState, err := app.NewState(noCreatorEntries, noCreatorEntries[0].ID, pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	noCreatorView := newTestView(t, Options{State: noCreatorState, Pages: pages, Assets: assets, Theme: theme.Default()})
	noCreatorView.Playback = app.NewPlayback(noCreatorView.Catalog, player.Engine{}, nil, func(func()) {}, func() {})
	noCreatorView.player.visible = true
	noCreatorState.Focus = playerInfo
	tester2 := ui.NewTester(func() {
		noCreatorView.focus.begin()
		p := noCreatorView.context(noCreatorState.Location, noCreatorView.focus.currentScope(), true, 1920, 1080)
		p.playbackControls(app.PlaybackState{Clock: player.Status{HasFrame: true}, Duration: 60}, playbackItem{item: item})
	}, 1920, 1080)
	tester2.Frame()
	if noCreatorView.focus.item(playerCreator) != nil {
		t.Fatal("playerCreator must not be focusable when plugin lacks ReadCreator capability")
	}
}
