package tvui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/player"
	"github.com/yuchanns/MikuTV/internal/provider"
	"github.com/yuchanns/MikuTV/internal/theme"
)

type bgAudioTestSession struct {
	audioOnlyByID map[string]bool
	errByID       map[string]error
	resolveCount  atomic.Int32
	coverImage    image.Image
}

func (s *bgAudioTestSession) Close() {}

func (s *bgAudioTestSession) Browse(context.Context, provider.BrowseRequest) (provider.CollectionPage, error) {
	return provider.CollectionPage{
		Collections: []provider.Collection{{
			ID: "featured",
			Items: []provider.MediaItem{{
				Ref:      provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "hero-vid"},
				Title:    "Hero Feature",
				CoverURL: "mock://hero",
			}},
		}},
	}, nil
}

func (s *bgAudioTestSession) Item(context.Context, provider.MediaRef) (provider.MediaItem, error) {
	return provider.MediaItem{}, nil
}

func (s *bgAudioTestSession) LoadCatalogArtwork(context.Context, string) (image.Image, error) {
	return s.coverImage, nil
}

func (s *bgAudioTestSession) ResolvePlayback(_ context.Context, req provider.PlaybackRequest) (provider.Playback, error) {
	s.resolveCount.Add(1)
	if err := s.errByID[req.Ref.ID]; err != nil {
		return provider.Playback{}, err
	}
	stream := provider.PlaybackStream{Format: provider.PlaybackDirect}
	if s.audioOnlyByID[req.Ref.ID] {
		stream.Audio = &provider.PlaybackTrack{
			ContentType: "audio/mpeg",
			Resource:    provider.PlaybackResource{URLs: []string{"https://cdn.example/" + req.Ref.ID + ".mp3"}},
		}
	} else {
		stream.Video = provider.PlaybackTrack{
			ContentType: "video/mp4",
			Resource:    provider.PlaybackResource{URLs: []string{"https://cdn.example/" + req.Ref.ID + ".mp4"}},
		}
	}
	plan := provider.PlaybackPlan{
		Duration: 180,
		Streams:  []provider.PlaybackStream{stream},
	}
	if req.Ref.Kind == provider.Live {
		plan.Live = true
		plan.Duration = 0
	}
	return provider.Playback{
		Plan:      plan,
		Transport: bgAudioMockTransport{},
	}, nil
}

type bgAudioMockTransport struct{}

func (bgAudioMockTransport) OpenResource(context.Context, provider.PlaybackResource, string, string) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"audio/mpeg"}},
		Body:       io.NopCloser(bytes.NewReader([]byte("ID3"))),
	}, nil
}

func TestBackgroundAudioListeningAndRailNowPlaying(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entries := []app.Entry{
		{
			ID: "demo", SourceID: "demo", Name: "Demo",
			Capabilities: provider.Capabilities{provider.BrowseCatalog, provider.ResolvePlayback, provider.PlaybackModes},
		},
		{
			ID: "other", SourceID: "other", Name: "Other",
			Capabilities: provider.Capabilities{provider.BrowseCatalog, provider.ResolvePlayback},
		},
	}
	state, err := app.NewState(entries, "demo", pages.Routes)
	if err != nil {
		t.Fatal(err)
	}

	sess := &bgAudioTestSession{
		audioOnlyByID: map[string]bool{"track-1": true, "track-2": true, "vid-1": false},
		coverImage:    solidTestCover(color.NRGBA{40, 150, 145, 255}),
	}
	queue := make(chan func(), 64)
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
	catalog := app.NewCatalog(func(string) provider.Session { return sess }, func(fn func()) { queue <- fn }, func() {
		if view != nil {
			view.Notify()
		}
	})
	catalog.Open(entries[0])

	var fullscreenLog []bool
	var lastNowPlaying player.NowPlayingInfo
	var remoteHandlers player.RemoteHandlers
	clock := player.Status{HasFrame: true, AudioOnly: true, Position: 12, Duration: 180}

	pb := app.NewPlayback(catalog, player.Engine{
		Open:              func(string, float64) bool { clock.Ended = false; return true },
		SetRate:           func(float64) {},
		Seek:              func(pos float64) { clock.Position = pos },
		Stop:              func() {},
		Snapshot:          func() player.Status { return clock },
		Fullscreen:        func(active bool) { fullscreenLog = append(fullscreenLog, active) },
		SetNowPlaying:     func(info player.NowPlayingInfo) { lastNowPlaying = info },
		SetRemoteHandlers: func(h player.RemoteHandlers) { remoteHandlers = h },
	}, nil, func(fn func()) { queue <- fn }, func() {
		if view != nil {
			view.NotifyPlayback()
		}
	})

	prefs := app.NewPlaybackSettings(nil, nil)
	view = newTestView(t, Options{
		State:            state,
		Catalog:          catalog,
		PlaybackSettings: prefs,
		Pages:            pages,
		Assets:           assets,
		Theme:            theme.Default(),
	})
	view.Playback = pb
	pb.SetPreferences(prefs)
	pb.SetRemoteHandlers(view.RemoteHandlers(nil, view.NotifyPlayback))
	view.SyncEntry()
	t.Cleanup(func() {
		pb.Close()
		catalog.Close()
	})

	tester := ui.NewTester(view.Render, 1920, 1080)
	pump := func(n int) {
		for range n {
			time.Sleep(20 * time.Millisecond)
			drain()
			tester.Advance(60 * time.Millisecond)
		}
	}

	// Open a 2-track audio playlist.
	page := view.context(state.Location, nil, true, 1920, 1080)
	tracks := []playbackItem{
		{item: provider.MediaItem{
			Ref:      provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "track-1"},
			Title:    "Nocturne in Blue",
			Category: "Midnight Press",
			CoverURL: "mock://track-1",
			Creator:  &provider.Creator{ID: "a1", Name: "Studio Trio"},
		}},
		{item: provider.MediaItem{
			Ref:      provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "track-2"},
			Title:    "Rainlight Prelude",
			Category: "Morning Tape",
			CoverURL: "mock://track-2",
			Creator:  &provider.Creator{ID: "a2", Name: "Ensemble Two"},
		}},
	}
	view.dispatch(func() { page.openPlayback(tracks, 0, true, nil) })
	pump(6)

	if !pb.State().AudioOnly || !pb.Active() {
		t.Fatalf("expected active audio-only playback, got active=%v audioOnly=%v", pb.Active(), pb.State().AudioOnly)
	}
	if !lastNowPlaying.Active || lastNowPlaying.Title != "Nocturne in Blue" || lastNowPlaying.Artist != "Studio Trio" || len(lastNowPlaying.Artwork) == 0 {
		t.Fatalf("expected NowPlaying metadata and artwork synced, got %+v (art=%d)", lastNowPlaying, len(lastNowPlaying.Artwork))
	}
	if !lastNowPlaying.AudioOnly || lastNowPlaying.Live || !lastNowPlaying.CanSeek || !lastNowPlaying.CanNext || lastNowPlaying.DefaultRate != 1 {
		t.Fatalf("unexpected audio playlist NowPlaying flags: %+v", lastNowPlaying)
	}

	// 1st Back hides HUD; 2nd Back leaves Player while keeping audio active in background!
	if !view.goBack() {
		t.Fatal("1st Back should hide HUD")
	}
	if state.Page != app.Player || view.player.visible {
		t.Fatalf("expected still on Player with hidden HUD, got page=%s visible=%v", state.Page, view.player.visible)
	}
	if !view.goBack() {
		t.Fatal("2nd Back should leave Player into background listening")
	}
	if state.Page != app.Home {
		t.Fatalf("expected return to Home, got %s", state.Page)
	}
	if !pb.Active() || !view.HasBackgroundAudio() {
		t.Fatalf("expected background audio active after leaving Player, active=%v bg=%v", pb.Active(), view.HasBackgroundAudio())
	}
	if len(fullscreenLog) == 0 || fullscreenLog[len(fullscreenLog)-1] != false {
		t.Fatalf("expected Fullscreen(false) on soft-leave, got %v", fullscreenLog)
	}

	// Render Home (collapsed + expanded rail): Now Playing rail button must be bound,
	// Home Hero inline preview must stay suppressed while background audio is active.
	pump(3)
	if view.focus.item(railNowPlaying) == nil {
		t.Fatal("expected rail/now-playing button registered on Home rail")
	}
	if view.Playback.InlinePreviewState().Active || view.homePreviewShowing(state.Layers()) {
		t.Fatal("Home Hero inline preview must be suppressed while background audio is playing")
	}

	// Expanding rail and scrolling onto rail/now-playing must NOT navigate away.
	state.Focus, state.Area, view.reveal = railNowPlaying, app.NavigationArea, true
	view.Notify()
	view.selectRailFocus(railNowPlaying)
	if state.Page != app.Home {
		t.Fatalf("scrolling over rail/now-playing must not navigate, got %s", state.Page)
	}
	tester.Frame()
	if tester.Image() == nil {
		t.Fatal("expected rendered Home frame with focused rail/now-playing")
	}

	// Light theme renders focused rail/now-playing cleanly too.
	view.SetTheme(theme.DefaultLight())
	tester.Frame()
	if tester.Image() == nil {
		t.Fatal("expected rendered Light theme Home frame with rail/now-playing")
	}
	view.SetTheme(theme.Default())

	// Pressing KeySpace (tvOS Siri Remote Play/Pause) toggles background playback cleanly.
	state.Focus, state.Area, view.reveal = homePlayAction, app.ContentArea, true
	view.Notify()
	tester.Frame()
	if !pb.State().Playing {
		t.Fatal("expected audio playing before Play/Pause press")
	}
	tester.Key(0, ui.KeySpace)
	drain()
	tester.Frame()
	if pb.State().Playing || state.Page != app.Home {
		t.Fatalf("expected KeySpace to pause background audio without leaving Home, playing=%v page=%s", pb.State().Playing, state.Page)
	}
	if !lastNowPlaying.Active || lastNowPlaying.Rate != 0 {
		t.Fatalf("expected KeySpace background pause to sync NowPlaying rate=0 immediately, got %+v", lastNowPlaying)
	}

	// Remote Command Center Play/Next/Previous/Seek work while in background.
	remoteHandlers.Play()
	if !pb.State().Playing {
		t.Fatal("expected RemoteHandlers.Play to resume playback")
	}
	if !lastNowPlaying.Active || lastNowPlaying.Rate != 1 {
		t.Fatalf("expected RemoteHandlers.Play to sync NowPlaying rate=1, got %+v", lastNowPlaying)
	}
	remoteHandlers.Seek(45)
	if pb.State().Position != 45 {
		t.Fatalf("expected RemoteHandlers.Seek(45), got %.1f", pb.State().Position)
	}
	remoteHandlers.Skip(10)
	if pb.State().Position != 55 {
		t.Fatalf("expected RemoteHandlers.Skip(+10) -> 55, got %.1f", pb.State().Position)
	}
	remoteHandlers.Skip(-100)
	if pb.State().Position != 0 {
		t.Fatalf("expected RemoteHandlers.Skip(-100) clamped to 0, got %.1f", pb.State().Position)
	}
	// Advance engine clock without Tick (simulating paused UI ticks during screensaver) and verify Skip uses live position.
	clock.Position = 72
	remoteHandlers.Skip(10)
	if pb.State().Position != 82 {
		t.Fatalf("expected RemoteHandlers.Skip(+10) from live engine 72 -> 82, got %.1f", pb.State().Position)
	}
	// While a seek is still in-flight (clock.Seeking=true), repeated Skip preserves the pending seek target.
	clock.Seeking = true
	clock.Position = 72
	remoteHandlers.Skip(10)
	clock.Seeking = false
	if pb.State().Position != 92 {
		t.Fatalf("expected consecutive RemoteHandlers.Skip(+10) during seek -> 92, got %.1f", pb.State().Position)
	}

	// Track 1 ends in background -> auto-advances to Track 2 and updates NowPlaying.
	clock.Ended = true
	pump(6)
	clock.Ended = false
	clock.Position = 3
	pump(4)
	if view.player.index != 1 || pb.State().Target.Ref.ID != "track-2" {
		t.Fatalf("expected background auto-advance to track-2, got idx=%d ref=%s", view.player.index, pb.State().Target.Ref.ID)
	}
	if lastNowPlaying.Title != "Rainlight Prelude" {
		t.Fatalf("expected NowPlaying title updated to Rainlight Prelude, got %+v", lastNowPlaying)
	}

	// Clicking rail/now-playing resumes fullscreen Player with ZERO re-resolve!
	resolvesBefore := sess.resolveCount.Load()
	view.dispatch(func() { view.ResumeBackgroundAudio() })
	tester.Frame()
	tester.Frame()
	if state.Page != app.Player || view.HasBackgroundAudio() {
		t.Fatalf("expected seamless return to Player, page=%s bg=%v", state.Page, view.HasBackgroundAudio())
	}
	if sess.resolveCount.Load() != resolvesBefore {
		t.Fatalf("ResumeBackgroundAudio must not re-resolve stream: before=%d after=%d", resolvesBefore, sess.resolveCount.Load())
	}
	if len(fullscreenLog) == 0 || fullscreenLog[len(fullscreenLog)-1] != true {
		t.Fatalf("expected Fullscreen(true) on resume, got %v", fullscreenLog)
	}

	// Remote Play/Pause/Toggle while Player HUD is visible must reactively update the Play/Pause button
	// via pbPlayingSig without needing a dispatch/catalogSig bump.
	if _, ok := tester.Find(assets.Text.Playback.Pause); !ok {
		t.Fatalf("expected Pause button (%q) while playing on Player HUD", assets.Text.Playback.Pause)
	}
	remoteHandlers.Pause()
	tester.Frame()
	if pb.State().Playing {
		t.Fatal("expected RemoteHandlers.Pause to pause playback on Player HUD")
	}
	if _, ok := tester.Find(assets.Text.Playback.Play); !ok {
		t.Fatalf("expected Play button (%q) after RemoteHandlers.Pause", assets.Text.Playback.Play)
	}
	if _, ok := tester.Find(assets.Text.Playback.Pause); ok {
		t.Fatalf("expected Pause button (%q) replaced after RemoteHandlers.Pause", assets.Text.Playback.Pause)
	}
	remoteHandlers.Play()
	tester.Frame()
	if !pb.State().Playing {
		t.Fatal("expected RemoteHandlers.Play to resume playback on Player HUD")
	}
	if _, ok := tester.Find(assets.Text.Playback.Pause); !ok {
		t.Fatalf("expected Pause button (%q) restored after RemoteHandlers.Play", assets.Text.Playback.Pause)
	}
	remoteHandlers.Toggle()
	tester.Frame()
	if pb.State().Playing {
		t.Fatal("expected RemoteHandlers.Toggle to pause playback on Player HUD")
	}
	if _, ok := tester.Find(assets.Text.Playback.Play); !ok {
		t.Fatalf("expected Play button (%q) after RemoteHandlers.Toggle", assets.Text.Playback.Play)
	}
	remoteHandlers.Toggle()
	tester.Frame()
	if !pb.State().Playing {
		t.Fatal("expected second RemoteHandlers.Toggle to resume playback on Player HUD")
	}
	if _, ok := tester.Find(assets.Text.Playback.Pause); !ok {
		t.Fatalf("expected Pause button (%q) after second RemoteHandlers.Toggle", assets.Text.Playback.Pause)
	}
	// Remote Seek cancels any active TV timeline scrubbing so the UI reflects the remote seek immediately.
	view.player.scrubbing = true
	view.player.scrubPosition = 5
	remoteHandlers.Seek(40)
	tester.Frame()
	if view.player.scrubbing || pb.State().Position != 40 {
		t.Fatalf("expected RemoteHandlers.Seek(40) to clear scrubbing and seek to 40, scrubbing=%v pos=%.1f", view.player.scrubbing, pb.State().Position)
	}
	// Remote Previous keeps NowPlaying active (rate=0) while the previous track resolves, instead of flashing inactive.
	remoteHandlers.Previous()
	if !lastNowPlaying.Active || lastNowPlaying.Rate != 0 || lastNowPlaying.Title != "Nocturne in Blue" {
		t.Fatalf("expected NowPlaying preserved during remote track switch, got %+v", lastNowPlaying)
	}
	pump(6)
	if view.player.index != 0 || !lastNowPlaying.Active || lastNowPlaying.Title != "Nocturne in Blue" || lastNowPlaying.Rate != 1 {
		t.Fatalf("expected track-1 active after RemoteHandlers.Previous, idx=%d np=%+v", view.player.index, lastNowPlaying)
	}

	// Leave to background again, then opening a regular video hard-closes background audio
	// and transitions to video playback cleanly with Fullscreen(true).
	view.goBack() // hide HUD
	view.goBack() // leave to Home in background
	if !view.HasBackgroundAudio() {
		t.Fatal("expected background audio active before starting new video")
	}
	clock.AudioOnly = false
	page = view.context(state.Location, nil, true, 1920, 1080)
	view.dispatch(func() {
		page.openPlayback([]playbackItem{{item: provider.MediaItem{
			Ref:   provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "vid-1"},
			Title: "Regular Video",
		}}}, 0, false, nil)
	})
	pump(6)
	if pb.State().AudioOnly || !pb.Active() {
		t.Fatalf("expected active video-only playback, active=%v audioOnly=%v", pb.Active(), pb.State().AudioOnly)
	}
	if !lastNowPlaying.Active || lastNowPlaying.AudioOnly || lastNowPlaying.Live || !lastNowPlaying.CanSeek || lastNowPlaying.CanNext || lastNowPlaying.CanPrevious {
		t.Fatalf("unexpected single video NowPlaying flags: %+v", lastNowPlaying)
	}
	if len(fullscreenLog) == 0 || fullscreenLog[len(fullscreenLog)-1] != true {
		t.Fatalf("expected Fullscreen(true) when replacing background audio with video, got %v", fullscreenLog)
	}
	// Regression check: leaving video playback MUST still hard-close immediately (no background mode).
	view.goBack() // hide HUD
	view.goBack() // leave Player
	if pb.Active() || view.HasBackgroundAudio() {
		t.Fatalf("video playback must hard-close on Back, active=%v bg=%v", pb.Active(), view.HasBackgroundAudio())
	}

	// Verify entry switch also hard-closes background audio and clears NowPlaying.
	clock.AudioOnly = true
	page = view.context(state.Location, nil, true, 1920, 1080)
	view.dispatch(func() { page.openPlayback(tracks, 0, true, nil) })
	pump(6)
	view.goBack()
	view.goBack()
	if !view.HasBackgroundAudio() {
		t.Fatal("expected background audio active before entry switch")
	}
	state.SelectEntry("other")
	view.SyncEntry()
	if pb.Active() || view.HasBackgroundAudio() {
		t.Fatalf("expected hard-close on entry switch, active=%v bg=%v", pb.Active(), view.HasBackgroundAudio())
	}
	if lastNowPlaying.Active {
		t.Fatal("expected NowPlaying cleared on close")
	}

	// Mixed playlist auto-advancing from audio -> video in background must cleanly
	// close the incompatible video session instead of stranding an active non-fullscreen player.
	state.SelectEntry("demo")
	view.SyncEntry()
	clock = player.Status{HasFrame: true, AudioOnly: true, Position: 10, Duration: 180}
	mixed := []playbackItem{
		tracks[0],
		{item: provider.MediaItem{
			Ref:   provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "vid-1"},
			Title: "Mixed Video Item",
		}},
	}
	page = view.context(state.Location, nil, true, 1920, 1080)
	view.dispatch(func() { page.openPlayback(mixed, 0, true, nil) })
	pump(6)
	view.goBack() // hide HUD
	view.goBack() // enter background listening on Home
	if !view.HasBackgroundAudio() {
		t.Fatal("expected background audio active before mixed queue advance")
	}
	clock.Ended = true
	pump(3)
	clock.Ended = false
	clock.AudioOnly = false
	pump(6)
	if pb.Active() || view.HasBackgroundAudio() {
		t.Fatalf("mixed background advance into video must close cleanly, active=%v bg=%v", pb.Active(), view.HasBackgroundAudio())
	}
}

func TestPlaybackNowPlayingSteadyAndBufferingBackdropGuard(t *testing.T) {
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	caps := provider.Capabilities{
		provider.BrowseCatalog,
		provider.GetCatalogItem,
		provider.ResolvePlayback,
	}
	entries := []app.Entry{{ID: "demo", SourceID: "demo", Name: "Demo", Capabilities: caps}}
	state, err := app.NewState(entries, "demo", pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
	sess := &bgAudioTestSession{
		errByID: map[string]error{"login-only": &provider.Error{Code: provider.NeedsSignIn}},
	}
	queue := make(chan func(), 32)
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
	catalog := app.NewCatalog(func(string) provider.Session { return sess }, func(fn func()) { queue <- fn }, notify)
	catalog.Open(entries[0])

	var blurCalls []float32
	var nowPlayingCalls []player.NowPlayingInfo
	var remoteHandlers player.RemoteHandlers
	clock := player.Status{HasFrame: false, Buffering: true, Position: 0, Duration: 180}

	pb := app.NewPlayback(catalog, player.Engine{
		Open:              func(string, float64) bool { clock.Ended = false; return true },
		SetRate:           func(float64) {},
		Stop:              func() {},
		Snapshot:          func() player.Status { return clock },
		BackdropBlur:      func(r float32) bool { blurCalls = append(blurCalls, r); return r > 0 && clock.HasFrame },
		SetNowPlaying:     func(info player.NowPlayingInfo) { nowPlayingCalls = append(nowPlayingCalls, info) },
		SetRemoteHandlers: func(h player.RemoteHandlers) { remoteHandlers = h },
	}, nil, func(fn func()) { queue <- fn }, func() {
		if view != nil {
			view.NotifyPlayback()
		}
	})

	prefs := app.NewPlaybackSettings(nil, nil)
	view = newTestView(t, Options{
		State:            state,
		Catalog:          catalog,
		PlaybackSettings: prefs,
		Pages:            pages,
		Assets:           assets,
		Theme:            theme.Default(),
	})
	view.Playback = pb
	pb.SetPreferences(prefs)
	pb.SetRemoteHandlers(view.RemoteHandlers(nil, view.NotifyPlayback))
	view.SyncEntry()
	t.Cleanup(func() {
		pb.Close()
		catalog.Close()
	})

	tester := ui.NewTester(view.Render, 1920, 1080)
	pump := func(n int) {
		for range n {
			time.Sleep(15 * time.Millisecond)
			drain()
			tester.Advance(60 * time.Millisecond)
		}
	}

	page := view.context(state.Location, nil, true, 1920, 1080)
	view.dispatch(func() {
		page.openPlayback([]playbackItem{{item: provider.MediaItem{
			Ref:   provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "vid-1"},
			Title: "Steady Video",
		}}}, 0, false, nil)
	})
	pump(4)

	// Before first frame arrives, buffering feedback must never arm BackdropBlur(16).
	for _, r := range blurCalls {
		if r > 0 {
			t.Fatalf("unexpected non-zero BackdropBlur %.1f before HasFrame=true: %v", r, blurCalls)
		}
	}

	// Steady 1x playback over 10s must not repeatedly push SetNowPlaying.
	clock.HasFrame = true
	clock.Buffering = false
	clock.Position = 10
	base := time.Now()
	pb.Tick(base)
	view.syncNowPlaying(base)
	steadyStart := len(nowPlayingCalls)
	if steadyStart == 0 || nowPlayingCalls[steadyStart-1].Rate != 1 {
		t.Fatalf("expected active NowPlaying rate=1, got %+v", nowPlayingCalls)
	}
	for sec := 1; sec <= 10; sec++ {
		clock.Position = 10 + float64(sec)
		now := base.Add(time.Duration(sec) * time.Second)
		pb.Tick(now)
		view.syncNowPlaying(now)
	}
	if len(nowPlayingCalls) != steadyStart {
		t.Fatalf("steady playback spammed SetNowPlaying %d extra times", len(nowPlayingCalls)-steadyStart)
	}

	// An actual seek jump (>2s drift) must immediately resync NowPlaying.
	clock.Position = 42
	jumpNow := base.Add(11 * time.Second)
	pb.Tick(jumpNow)
	view.syncNowPlaying(jumpNow)
	if len(nowPlayingCalls) != steadyStart+1 || nowPlayingCalls[len(nowPlayingCalls)-1].Elapsed != 42 {
		t.Fatalf("expected seek drift to resync NowPlaying at 42s, got %+v", nowPlayingCalls[steadyStart:])
	}

	// Mid-playback stall flips NowPlaying rate to 0, then restores 1 on recovery.
	clock.Buffering = true
	stallNow := base.Add(12 * time.Second)
	pb.Tick(stallNow)
	view.syncNowPlaying(stallNow)
	if len(nowPlayingCalls) != steadyStart+2 || nowPlayingCalls[len(nowPlayingCalls)-1].Rate != 0 {
		t.Fatalf("expected buffering stall to set NowPlaying rate=0, got %+v", nowPlayingCalls[steadyStart:])
	}
	clock.Buffering = false
	resumeNow := base.Add(14 * time.Second)
	pb.Tick(resumeNow)
	view.syncNowPlaying(resumeNow)
	if len(nowPlayingCalls) != steadyStart+3 || nowPlayingCalls[len(nowPlayingCalls)-1].Rate != 1 {
		t.Fatalf("expected recovery to restore NowPlaying rate=1, got %+v", nowPlayingCalls[steadyStart:])
	}

	// Live playback publishes NowPlaying with Live=true, scrubbing/skip disabled, and zero duration/elapsed.
	clock = player.Status{HasFrame: true, Position: 0, Duration: 0}
	livePage := view.context(state.Location, nil, true, 1920, 1080)
	view.dispatch(func() {
		livePage.openPlayback([]playbackItem{{item: provider.MediaItem{
			Ref:     provider.MediaRef{EntryID: "demo", Kind: provider.Live, ID: "live-1"},
			Title:   "Evening Stream",
			Creator: &provider.Creator{ID: "h1", Name: "Host One"},
		}}}, 0, false, nil)
	})
	pump(6)
	liveInfo := nowPlayingCalls[len(nowPlayingCalls)-1]
	if !liveInfo.Active || !liveInfo.Live || liveInfo.CanSeek || liveInfo.CanNext || liveInfo.CanPrevious ||
		liveInfo.Duration != 0 || liveInfo.Elapsed != 0 || liveInfo.Title != "Evening Stream" || liveInfo.Artist != "Host One" {
		t.Fatalf("unexpected live NowPlaying info: %+v", liveInfo)
	}
	remoteHandlers.Seek(30)
	remoteHandlers.Skip(10)
	if pb.State().Position != 0 {
		t.Fatalf("expected live Seek/Skip to be ignored, got %.1f", pb.State().Position)
	}

	// NeedsSignIn without playable media must clear NowPlaying rather than publishing Active=true.
	loginPage := view.context(state.Location, nil, true, 1920, 1080)
	view.dispatch(func() {
		loginPage.openPlayback([]playbackItem{{item: provider.MediaItem{
			Ref:   provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "login-only"},
			Title: "Sign-in Required Video",
		}}}, 0, false, nil)
	})
	pump(6)
	if last := nowPlayingCalls[len(nowPlayingCalls)-1]; last.Active {
		t.Fatalf("expected NeedsSignIn without playable media to clear NowPlaying, got %+v", last)
	}
}
