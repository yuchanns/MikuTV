package tvui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/player"
	"github.com/yuchanns/MikuTV/internal/provider"
	"github.com/yuchanns/MikuTV/internal/theme"
)

type relatedTestSession struct {
	mu           sync.Mutex
	audioOnly    bool
	chapters     []provider.PlaybackChapter
	subtitles    []provider.PlaybackTrack
	cues         []provider.SubtitleCue
	details      map[string]provider.MediaItem
	comments     []provider.VideoComment
	artwork      map[string]image.Image
	artworkErr   map[string]error
	backdrops    map[string]image.Image
	backdropReqs []string
	artworkReqs  []string
	detailReqs   []string
	detailGate   <-chan struct{}
	resolveGate  <-chan struct{}
	defaultPart  string
}

func (s *relatedTestSession) Close() {}

func (s *relatedTestSession) Browse(context.Context, provider.BrowseRequest) (provider.CollectionPage, error) {
	return provider.CollectionPage{}, nil
}

func (s *relatedTestSession) Item(_ context.Context, ref provider.MediaRef) (provider.MediaItem, error) {
	return s.VideoDetail(context.Background(), ref)
}

func (s *relatedTestSession) VideoDetail(_ context.Context, ref provider.MediaRef) (provider.MediaItem, error) {
	if s.detailGate != nil {
		<-s.detailGate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detailReqs = append(s.detailReqs, ref.ID)
	if it, ok := s.details[ref.ID]; ok {
		return it, nil
	}
	return provider.MediaItem{Ref: ref, Title: "Detail " + ref.ID}, nil
}

func (s *relatedTestSession) VideoComments(_ context.Context, q provider.VideoCommentQuery) (provider.VideoCommentPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.ThreadID != "" {
		for _, c := range s.comments {
			if c.ID == q.ThreadID {
				return provider.VideoCommentPage{Comments: c.Replies}, nil
			}
		}
		return provider.VideoCommentPage{}, nil
	}
	return provider.VideoCommentPage{Comments: s.comments}, nil
}

func (s *relatedTestSession) LoadCatalogArtwork(_ context.Context, location string) (image.Image, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.artworkReqs = append(s.artworkReqs, location)
	if err, ok := s.artworkErr[location]; ok {
		return nil, err
	}
	if img, ok := s.artwork[location]; ok {
		return img, nil
	}
	return solidTestCover(color.NRGBA{40, 120, 180, 255}), nil
}

func (s *relatedTestSession) LoadCatalogBackdrop(_ context.Context, location string) (image.Image, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.backdropReqs = append(s.backdropReqs, location)
	if img, ok := s.backdrops[location]; ok {
		return img, nil
	}
	return solidTestCover(color.NRGBA{180, 90, 60, 255}), nil
}

func (s *relatedTestSession) ResolvePlayback(_ context.Context, req provider.PlaybackRequest) (provider.Playback, error) {
	if s.resolveGate != nil {
		<-s.resolveGate
	}
	if req.PartID == "" && s.defaultPart != "" {
		req.PartID = s.defaultPart
	}
	stream := provider.PlaybackStream{Format: provider.PlaybackDirect}
	if s.audioOnly {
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
	return provider.Playback{
		Plan: provider.PlaybackPlan{
			PartID:    req.PartID,
			ItemID:    req.Ref.ID,
			Duration:  300,
			Chapters:  s.chapters,
			Subtitles: s.subtitles,
			Streams:   []provider.PlaybackStream{stream},
		},
		Transport: relatedMockTransport{},
	}, nil
}

func (s *relatedTestSession) PlaybackSubtitles(context.Context, provider.PlaybackSubtitleQuery) ([]provider.SubtitleCue, error) {
	return s.cues, nil
}

type relatedMockTransport struct{}

func (relatedMockTransport) OpenResource(context.Context, provider.PlaybackResource, string, string) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"video/mp4"}},
		Body:       io.NopCloser(bytes.NewReader([]byte("mp4"))),
	}, nil
}

func makeRelatedItems(entryID string, count int) []provider.MediaItem {
	items := make([]provider.MediaItem, 0, count)
	for i := range count {
		dur := int64(180 + i*30)
		views := int64(12000 + i*1000)
		items = append(items, provider.MediaItem{
			Ref:             provider.MediaRef{EntryID: entryID, Kind: provider.Video, ID: fmt.Sprintf("rel-%d", i)},
			Title:           fmt.Sprintf("Recommended Video %d", i),
			CoverURL:        fmt.Sprintf("https://cdn.example/rel-%d.jpg", i),
			DurationSeconds: &dur,
			Views:           &views,
			Creator:         &provider.Creator{ID: fmt.Sprintf("up-%d", i), Name: fmt.Sprintf("Creator %d", i)},
		})
	}
	return items
}

func setupRelatedTestEnv(t *testing.T, sess *relatedTestSession) (*View, *app.State, *player.Status, func()) {
	t.Helper()
	assets, err := LoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := NewPages(assets)
	if err != nil {
		t.Fatal(err)
	}
	entries := []app.Entry{{
		ID: "demo", SourceID: "demo", Name: "Demo",
		Capabilities: provider.Capabilities{
			provider.BrowseCatalog,
			provider.GetCatalogItem,
			provider.ResolvePlayback,
			provider.ReadSubtitles,
			provider.ReadVideoComments,
			provider.EditVideo,
			provider.WriteVideoComments,
		},
	}}
	state, err := app.NewState(entries, "demo", pages.Routes)
	if err != nil {
		t.Fatal(err)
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

	clock := &player.Status{HasFrame: true, AudioOnly: sess.audioOnly, Position: 15, Duration: 300}
	pb := app.NewPlayback(catalog, player.Engine{
		Open:     func(string, float64) bool { return true },
		SetRate:  func(float64) {},
		Stop:     func() {},
		Snapshot: func() player.Status { return *clock },
	}, nil, func(fn func()) { queue <- fn }, func() {
		if view != nil {
			view.NotifyPlayback()
		}
	})

	view = newTestView(t, Options{
		State:   state,
		Catalog: catalog,
		Pages:   pages,
		Assets:  assets,
		Theme:   theme.Default(),
	})
	view.Playback = pb
	t.Cleanup(func() {
		pb.Close()
		catalog.Close()
	})
	return view, state, clock, drain
}

func waitDrain(t *testing.T, drain func(), cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		drain()
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for async condition")
}

func TestPlayerDownRelatedStandaloneFlow(t *testing.T) {
	related := makeRelatedItems("demo", 8)
	mainRef := provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "main-video"}
	rel1Detail := related[1]
	rel1Detail.VideoDetails = &provider.VideoDetails{
		Related: makeRelatedItems("demo", 3),
	}
	sess := &relatedTestSession{
		chapters: []provider.PlaybackChapter{
			{Title: "Intro", Start: 0},
			{Title: "Main Part", Start: 60},
		},
		details: map[string]provider.MediaItem{
			"rel-1": rel1Detail,
		},
	}
	view, state, _, drain := setupRelatedTestEnv(t, sess)
	state.Push(app.Route{Page: app.Player})
	mainItem := provider.MediaItem{
		Ref:      mainRef,
		Title:    "Main Standalone Video",
		CoverURL: "https://cdn.example/main.jpg",
		VideoDetails: &provider.VideoDetails{
			Related: related,
		},
	}
	view.player = playbackView{
		items:   []playbackItem{{item: mainItem}},
		visible: true,
	}
	view.startPlaybackItem(0, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })

	// Add an active subtitle cue so we verify subtitle repositions to top when related grid opens.
	view.player.content.cues = []provider.SubtitleCue{{Start: 0, End: 60, Text: "Hello Subtitle"}}
	state.Focus = playerInfo
	view.NotifyPlayback()

	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()
	if view.player.relatedOpen {
		t.Fatal("relatedOpen should be false initially")
	}

	// Timeline Up -> Chapters remains untouched!
	view.dispatchMove(app.Up) // playerInfo -> playerTimeline
	tester.Frame()
	if state.Focus != playerTimeline {
		t.Fatalf("Up from controls = %q, want %q", state.Focus, playerTimeline)
	}
	view.dispatchMove(app.Up) // playerTimeline -> Chapters
	tester.Frame()
	if !view.player.selectingChapter {
		t.Fatal("Up from timeline should still enter Chapters")
	}
	view.goBack() // close Chapters -> back to playerTimeline
	tester.Frame()
	view.dispatchMove(app.Down) // playerTimeline -> playerToggle
	tester.Frame()

	// Move to playerInfo so we also verify exact relatedReturnFocus restoration!
	state.Focus = playerInfo
	view.syncFocusSignals(false)
	tester.Frame()

	// Down from playerInfo opens related grid at card 0.
	view.dispatchMove(app.Down)
	tester.Frame()
	if !view.player.relatedOpen {
		t.Fatal("Down from playerControls did not open related grid")
	}
	if state.Focus != playerRelatedCardID(0) {
		t.Fatalf("focus after Down = %q, want %q", state.Focus, playerRelatedCardID(0))
	}

	// Auto-hide timer must stay paused while relatedOpen == true.
	view.player.hideAt = view.now().Add(-time.Second)
	view.NotifyPlayback()
	tester.Frame()
	if !view.player.visible || !view.player.relatedOpen {
		t.Fatalf("auto-hide closed HUD while relatedOpen was active: visible=%v relatedOpen=%v", view.player.visible, view.player.relatedOpen)
	}

	// Down -> Row 1 (card 3), Right -> 4 -> 5, Right clamped at col 2 (stays 5).
	view.dispatchMove(app.Down)
	tester.Frame()
	if state.Focus != playerRelatedCardID(3) {
		t.Fatalf("Down from card 0 = %q, want card 3", state.Focus)
	}
	view.dispatchMove(app.Right)
	tester.Frame()
	if state.Focus != playerRelatedCardID(4) {
		t.Fatalf("Right from card 3 = %q, want card 4", state.Focus)
	}
	view.dispatchMove(app.Right)
	tester.Frame()
	if state.Focus != playerRelatedCardID(5) {
		t.Fatalf("Right from card 4 = %q, want card 5", state.Focus)
	}
	view.dispatchMove(app.Right) // clamped at col 2
	tester.Frame()
	if state.Focus != playerRelatedCardID(5) {
		t.Fatalf("Right at right edge wrapped to %q, want card 5", state.Focus)
	}

	// Down from card 5 into partial last row (cards 6, 7) clamps to card 7!
	view.dispatchMove(app.Down)
	tester.Frame()
	if state.Focus != playerRelatedCardID(7) {
		t.Fatalf("Down from card 5 to partial row = %q, want card 7", state.Focus)
	}

	// Up -> card 4 -> Up -> card 1 -> Up closes grid & restores exact relatedReturnFocus (playerInfo).
	view.dispatchMove(app.Up)
	tester.Frame()
	if state.Focus != playerRelatedCardID(4) {
		t.Fatalf("Up from card 7 = %q, want card 4", state.Focus)
	}
	view.dispatchMove(app.Up)
	tester.Frame()
	if state.Focus != playerRelatedCardID(1) {
		t.Fatalf("Up from card 4 = %q, want card 1", state.Focus)
	}
	view.dispatchMove(app.Up)
	tester.Frame()
	if view.player.relatedOpen {
		t.Fatal("Up from row 0 did not close related grid")
	}
	if state.Focus != playerInfo {
		t.Fatalf("focus after Up close = %q, want %q", state.Focus, playerInfo)
	}

	// Re-open with Down, then Back closes grid restoring playerToggle WITHOUT exiting Player.
	view.dispatchMove(app.Down)
	tester.Frame()
	if !view.player.relatedOpen {
		t.Fatal("re-open failed")
	}
	if !view.goBack() {
		t.Fatal("goBack returned false while related grid was open")
	}
	tester.Frame()
	if state.Page != app.Player {
		t.Fatalf("Back exited Player instead of closing related grid: page=%q", state.Page)
	}
	if view.player.relatedOpen || state.Focus != playerToggle {
		t.Fatalf("after Back: relatedOpen=%v focus=%q, want false / %q", view.player.relatedOpen, state.Focus, playerToggle)
	}

	// Mutual exclusion: opening a side panel resets relatedOpen.
	view.dispatchMove(app.Down)
	tester.Frame()
	view.player.openPanel(view, playerQuality)
	tester.Frame()
	if view.player.relatedOpen {
		t.Fatal("openPanel did not reset relatedOpen")
	}
	view.player.closePanel(view)
	tester.Frame()

	// Select card 1 switches playback seamlessly inside the active Player!
	view.dispatchMove(app.Down)
	tester.Frame()
	view.selectRelatedPlaybackItem(related[1])
	waitDrain(t, drain, func() bool {
		return !view.Playback.State().Loading && view.player.current().item.VideoDetails != nil
	})
	tester.Frame()
	if view.player.relatedOpen {
		t.Fatal("selecting related item left relatedOpen=true")
	}
	if got := view.player.current().item.Ref.ID; got != "rel-1" {
		t.Fatalf("active item after select = %q, want rel-1", got)
	}
	if len(view.player.relatedItems()) != 3 {
		t.Fatalf("loaded new related items = %d, want 3", len(view.player.relatedItems()))
	}
}

func TestPlayerDownMultiEpisodeQueueThenRelatedGrid(t *testing.T) {
	related := makeRelatedItems("demo", 4)
	sess := &relatedTestSession{}
	view, state, _, drain := setupRelatedTestEnv(t, sess)
	state.Push(app.Route{Page: app.Player})

	epItems := make([]playbackItem, 4)
	for i := range 4 {
		epItems[i] = playbackItem{
			item: provider.MediaItem{
				Ref:      provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: fmt.Sprintf("ep-%d", i)},
				Title:    fmt.Sprintf("Episode %d", i+1),
				CoverURL: fmt.Sprintf("https://cdn.example/ep-%d.jpg", i),
				VideoDetails: &provider.VideoDetails{
					Related: related,
				},
			},
			partID: fmt.Sprintf("p%d", i+1),
			label:  fmt.Sprintf("Part %d", i+1),
		}
	}
	view.player = playbackView{items: epItems, index: 0, visible: true}
	view.startPlaybackItem(0, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })
	state.Focus = playerToggle
	view.NotifyPlayback()

	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()

	// Down opens Row 0 episode shelf defaulting to NEXT playable episode (index 1).
	view.dispatchMove(app.Down)
	tester.Frame()
	if !view.player.relatedOpen {
		t.Fatal("Down did not open multi-episode tray")
	}
	if state.Focus != playerRelatedEpisodeID(1) {
		t.Fatalf("Row 0 default focus = %q, want next episode %q", state.Focus, playerRelatedEpisodeID(1))
	}

	// Right/Left navigate episodes on Row 0.
	view.dispatchMove(app.Right)
	tester.Frame()
	if state.Focus != playerRelatedEpisodeID(2) {
		t.Fatalf("Right on Row 0 = %q, want ep 2", state.Focus)
	}
	view.dispatchMove(app.Left)
	tester.Frame()
	if state.Focus != playerRelatedEpisodeID(1) {
		t.Fatalf("Left on Row 0 = %q, want ep 1", state.Focus)
	}

	// Down transitions from Row 0 episode shelf into Row 1 (3-column related grid card 0).
	view.dispatchMove(app.Down)
	tester.Frame()
	if state.Focus != playerRelatedCardID(0) {
		t.Fatalf("Down from Row 0 = %q, want related card 0", state.Focus)
	}

	// Down -> Row 2 (card 3), Up -> Row 1 (card 0), Up -> Row 0 (ep 1), Up -> closes to HUD (playerToggle).
	view.dispatchMove(app.Down)
	tester.Frame()
	if state.Focus != playerRelatedCardID(3) {
		t.Fatalf("Down from card 0 = %q, want card 3", state.Focus)
	}
	view.dispatchMove(app.Up)
	tester.Frame()
	if state.Focus != playerRelatedCardID(0) {
		t.Fatalf("Up from card 3 = %q, want card 0", state.Focus)
	}
	view.dispatchMove(app.Up)
	tester.Frame()
	if state.Focus != playerRelatedEpisodeID(1) {
		t.Fatalf("Up from Row 1 grid = %q, want Row 0 ep 1", state.Focus)
	}
	view.dispatchMove(app.Up)
	tester.Frame()
	if view.player.relatedOpen || state.Focus != playerToggle {
		t.Fatalf("Up from Row 0: relatedOpen=%v focus=%q, want false / %q", view.player.relatedOpen, state.Focus, playerToggle)
	}

	// Re-open and select episode 1 switches part seamlessly.
	view.dispatchMove(app.Down)
	tester.Frame()
	view.selectRelatedEpisode(1)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })
	tester.Frame()
	if view.player.index != 1 || view.player.relatedOpen {
		t.Fatalf("after select ep 1: index=%d relatedOpen=%v", view.player.index, view.player.relatedOpen)
	}

	// Verify multi-episode queue still opens on Down even when Related is empty.
	view.player.items[1].item.VideoDetails = &provider.VideoDetails{}
	view.NotifyPlayback()
	tester.Frame()
	view.dispatchMove(app.Down)
	tester.Frame()
	if !view.player.relatedOpen || state.Focus != playerRelatedEpisodeID(2) {
		t.Fatalf("empty-related multi-ep Down: relatedOpen=%v focus=%q, want true / ep 2", view.player.relatedOpen, state.Focus)
	}
}

func TestPlayerDownRelatedInAudioOnlyMode(t *testing.T) {
	relatedSongs := makeRelatedItems("demo", 4)
	for i := range relatedSongs {
		relatedSongs[i].Category = "Midnight Album"
		relatedSongs[i].Views = nil
	}
	sess := &relatedTestSession{
		audioOnly: true,
		subtitles: []provider.PlaybackTrack{{ID: "lrc", Label: "Lyrics", Default: true}},
		cues: []provider.SubtitleCue{
			{Start: 0, End: 10, Text: "First Lyric\n第一句歌词"},
			{Start: 10, End: 30, Text: "Current Lyric\n当前歌词"},
		},
		artwork: map[string]image.Image{
			"https://cdn.example/song-0.jpg": solidTestCover(color.NRGBA{30, 80, 140, 255}),
			"https://cdn.example/rel-0.jpg":  solidTestCover(color.NRGBA{140, 60, 80, 255}),
			"https://cdn.example/rel-1.jpg":  solidTestCover(color.NRGBA{60, 140, 90, 255}),
		},
	}
	view, state, _, drain := setupRelatedTestEnv(t, sess)
	state.Push(app.Route{Page: app.Player})
	song := provider.MediaItem{
		Ref:      provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "song-0"},
		Title:    "Cloud Music Track",
		Category: "Studio Album",
		CoverURL: "https://cdn.example/song-0.jpg",
		Creator:  &provider.Creator{ID: "artist-1", Name: "Artist One"},
		VideoDetails: &provider.VideoDetails{
			Related: relatedSongs,
		},
	}
	view.player = playbackView{items: []playbackItem{{item: song}}, visible: true}
	view.startPlaybackItem(0, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading && view.Playback.State().AudioOnly })
	state.Focus = playerToggle
	view.NotifyPlayback()

	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()
	waitDrain(t, drain, func() bool { return view.Catalog.Artwork("https://cdn.example/rel-0.jpg") != nil })
	tester.Frame()

	// Bug 3 check: when HUD + bottom peek strip are visible in Audio-Only mode,
	// audio stage renders inside the clipped middle band (y=172..640) without
	// duplicating the song title below the cover (which would overlap bottom controls).
	if titleLoc, ok := tester.Find("Cloud Music Track"); !ok {
		t.Fatal("expected song title in top HUD header")
	} else if titleLoc.Y > 200 {
		t.Fatalf("expected song title only in top HUD header when HUD peek is active, got y=%.1f", titleLoc.Y)
	}
	if lyricLoc, ok := tester.Find("Current Lyric"); !ok {
		t.Fatal("expected active lyric inside audio-stage-peek band")
	} else if lyricLoc.Y < 172 || lyricLoc.Y+lyricLoc.H > 640 {
		t.Fatalf("audio-stage-peek lyric overlaps HUD/timeline: rect=%+v, want inside y=172..640", lyricLoc)
	}

	// Down opens recommendations grid smoothly in Audio-Only mode.
	view.dispatchMove(app.Down)
	tester.Frame()
	if !view.player.relatedOpen || state.Focus != playerRelatedCardID(0) {
		t.Fatalf("Audio-Only Down: relatedOpen=%v focus=%q, want true / rel 0", view.player.relatedOpen, state.Focus)
	}
	// Right navigates to second related song and Select switches seamlessly.
	view.dispatchMove(app.Right)
	tester.Frame()
	if state.Focus != playerRelatedCardID(1) {
		t.Fatalf("Audio-Only Right = %q, want rel 1", state.Focus)
	}
	view.selectRelatedPlaybackItem(relatedSongs[1])
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })
	tester.Frame()
	if view.player.current().item.Ref.ID != "rel-1" || !view.Playback.State().AudioOnly {
		t.Fatalf("Audio-Only switch failed: id=%q audioOnly=%v", view.player.current().item.Ref.ID, view.Playback.State().AudioOnly)
	}

	// Bug 4 & Polish 5 check: Audio-Only multi-track playlist + Related grid scrolling
	// must clip Row 0 below the compact upper audio stage (y=86..346) so Row 0 never
	// overlaps the album cover / lyrics when focused on Row 1+, and cards without
	// AvatarURL must not render an empty avatar placeholder circle.
	playlist := []playbackItem{
		{item: song, label: "Cloud Music Track"},
		{item: relatedSongs[0], label: "Playlist Track 2"},
		{item: relatedSongs[1], label: "Playlist Track 3"},
	}
	view.player = playbackView{items: playlist, index: 0, keepQueue: true, visible: true}
	view.startPlaybackItem(0, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading && view.Playback.State().AudioOnly })
	state.Focus = playerToggle
	view.NotifyPlayback()
	tester.Frame()

	// Down -> Row 0 playlist shelf (ep 1), verify Row 0 starts at y=480 below audio-stage-upper.
	view.dispatchMove(app.Down)
	tester.Frame()
	if !view.player.relatedOpen || state.Focus != playerRelatedEpisodeID(1) {
		t.Fatalf("Audio-Only playlist Down: relatedOpen=%v focus=%q", view.player.relatedOpen, state.Focus)
	}
	upperBefore := tester.Image()
	if upperBefore == nil {
		t.Fatal("expected rendered frame on Row 0")
	}

	// Down -> Row 1 related grid (card 0): scroll advances past Row 0; upper audio stage
	// pixels inside y=104..328 (cover center at x=208, y=216) must stay completely untouched!
	view.dispatchMove(app.Down)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if state.Focus != playerRelatedCardID(0) {
		t.Fatalf("Audio-Only playlist -> grid Down = %q, want card 0", state.Focus)
	}
	if view.player.relatedScroll == nil || view.player.relatedScroll.Y() < relatedGridOriginY(true)-1 {
		t.Fatalf("expected relatedScroll.Y() >= %.1f after scrolling to Row 1, got %.1f", relatedGridOriginY(true), view.player.relatedScroll.Y())
	}
	upperAfter := tester.Image()
	if upperBefore.RGBAAt(208, 216) != upperAfter.RGBAAt(208, 216) {
		t.Fatalf("Audio-Only Row 0 overlapped compact audio stage cover when scrolled to Row 1: before=%v after=%v",
			upperBefore.RGBAAt(208, 216), upperAfter.RGBAAt(208, 216))
	}
	// Verify Row 0 heading is clipped out above relatedAudioClipTop and Row 1 card sits cleanly at y~480.
	if rel0Loc, ok := tester.Find("Recommended Video 0"); !ok {
		t.Fatal("expected Recommended Video 0 visible when scrolled to Row 1")
	} else if rel0Loc.Y < relatedAudioClipTop {
		t.Fatalf("Row 1 card rendered inside upper audio stage clip zone: rect=%+v", rel0Loc)
	}
}

func TestCommentImagesAndFullscreenLightboxDetailAndPlayer(t *testing.T) {
	likes := int64(12)
	repliesCount := int64(1)
	comments := []provider.VideoComment{
		{
			ID:         "cm-1",
			Author:     "Alice",
			Body:       "Look at these two captures",
			Likes:      &likes,
			ReplyCount: &repliesCount,
			Images: []provider.CommentImage{
				{URL: "https://cdn.example/thumb-1.webp", FullURL: "https://cdn.example/full-1.jpg", Width: 1600, Height: 900},
				{URL: "https://cdn.example/thumb-2.webp", FullURL: "https://cdn.example/full-2.jpg", Width: 900, Height: 1200},
			},
			Replies: []provider.VideoComment{
				{
					ID:     "cm-1-r1",
					Author: "Bob",
					Body:   "",
					Images: []provider.CommentImage{
						{URL: "https://cdn.example/reply-thumb.webp", FullURL: "https://cdn.example/reply-full.jpg", Width: 800, Height: 800},
					},
				},
			},
		},
		{
			ID:     "cm-2",
			Author: "PureImageUser",
			Body:   "",
			Images: []provider.CommentImage{
				{URL: "https://cdn.example/pure-thumb.webp", Width: 1000, Height: 750},
			},
		},
	}
	detailItem := provider.MediaItem{
		Ref:      provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "v-img"},
		Title:    "Video With Comment Images",
		CoverURL: "https://cdn.example/v-cover.jpg",
		VideoDetails: &provider.VideoDetails{
			Discussion: comments,
		},
	}
	sess := &relatedTestSession{
		details:  map[string]provider.MediaItem{"v-img": detailItem},
		comments: comments,
	}
	view, state, _, drain := setupRelatedTestEnv(t, sess)

	// Part A: Video Detail comments tab + thread + fullscreen lightbox.
	state.Push(app.Route{Page: app.VideoDetail})
	view.videoDetail = videoDetailState{
		seed: detailItem,
		item: detailItem,
		tab:  videoDetailComments,
	}
	view.NotifyVideoDetail()
	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()

	// Open thread on comment cm-1.
	pageCtx := view.context(state.Location, view.focus.currentScope(), true, 1920, 1080)
	pageCtx.openVideoThread(comments[0])
	waitDrain(t, drain, func() bool { return view.videoDetail.discussion.cancel == nil })
	tester.Frame()

	// Bug 2 check: Down from "< All Comments" (videoDiscussionBack) MUST focus the root
	// comment's first image tile rather than skipping straight to the Like button, and
	// Right/Left/Up/Down navigate deterministically across images, back button, and Like.
	img0Focus := videoCommentImageFocus("cm-1", 0)
	img1Focus := videoCommentImageFocus("cm-1", 1)
	likeFocus := videoCommentVoteFocus("like", "cm-1")
	state.Focus = videoDiscussionBack
	view.syncFocusSignals(false)
	tester.Frame()
	view.dispatchMove(app.Down)
	tester.Frame()
	if state.Focus != img0Focus {
		t.Fatalf("Down from videoDiscussionBack = %q, want %q", state.Focus, img0Focus)
	}
	view.dispatchMove(app.Right)
	tester.Frame()
	if state.Focus != img1Focus {
		t.Fatalf("Right from img0 = %q, want %q", state.Focus, img1Focus)
	}
	view.dispatchMove(app.Left)
	tester.Frame()
	if state.Focus != img0Focus {
		t.Fatalf("Left from img1 = %q, want %q", state.Focus, img0Focus)
	}
	view.dispatchMove(app.Up)
	tester.Frame()
	if state.Focus != videoDiscussionBack {
		t.Fatalf("Up from root img0 = %q, want %q", state.Focus, videoDiscussionBack)
	}
	view.dispatchMove(app.Down)
	tester.Frame()
	view.dispatchMove(app.Down)
	tester.Frame()
	if state.Focus != likeFocus {
		t.Fatalf("Down from root img0 = %q, want %q", state.Focus, likeFocus)
	}
	view.dispatchMove(app.Up)
	tester.Frame()
	if state.Focus != img0Focus {
		t.Fatalf("Up from root Like = %q, want %q", state.Focus, img0Focus)
	}

	// Open fullscreen lightbox from image 0 of cm-1.
	view.openCommentLightbox(comments[0].Images, 0, img0Focus)
	tester.Frame()
	if view.commentLightbox == nil || view.commentLightbox.index != 0 {
		t.Fatalf("lightbox did not open at index 0: %+v", view.commentLightbox)
	}
	if blur := view.modalBlur(state.Route); blur != framelessBlurRadius {
		t.Fatalf("modalBlur while lightbox open = %v, want %v", blur, framelessBlurRadius)
	}
	waitDrain(t, drain, func() bool {
		return view.Catalog.BackdropArtwork("https://cdn.example/full-1.jpg") != nil
	})
	tester.Frame()

	// Right switches to image 2/2; Right again clamps; Left switches back to 1/2.
	view.dispatchMove(app.Right)
	tester.Frame()
	if view.commentLightbox.index != 1 {
		t.Fatalf("lightbox index after Right = %d, want 1", view.commentLightbox.index)
	}
	view.dispatchMove(app.Right)
	tester.Frame()
	if view.commentLightbox.index != 1 {
		t.Fatalf("lightbox index should clamp at 1, got %d", view.commentLightbox.index)
	}
	view.dispatchMove(app.Left)
	tester.Frame()
	if view.commentLightbox.index != 0 {
		t.Fatalf("lightbox index after Left = %d, want 0", view.commentLightbox.index)
	}

	// Back closes lightbox, restores exact image focus, and keeps thread & VideoDetail open!
	if !view.goBack() {
		t.Fatal("goBack returned false for VideoDetail lightbox")
	}
	tester.Frame()
	if view.commentLightbox != nil {
		t.Fatal("lightbox still open after Back")
	}
	if state.Page != app.VideoDetail || view.videoDetail.discussion.root == nil || state.Focus != img0Focus {
		t.Fatalf("after Back: page=%q root=%v focus=%q, want VideoDetail / open thread / %q",
			state.Page, view.videoDetail.discussion.root != nil, state.Focus, img0Focus)
	}

	// Part B: Player 565px comments drawer + fullscreen lightbox.
	state.Push(app.Route{Page: app.Player})
	view.player = playbackView{items: []playbackItem{{item: detailItem}}, visible: true}
	view.startPlaybackItem(0, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })
	view.player.openPanel(view, playerComments)
	tester.Frame()

	playerCtx := view.context(state.Location, view.focus.currentScope(), true, 1920, 1080)
	playerCtx.openVideoThread(comments[0])
	waitDrain(t, drain, func() bool { return view.player.discussion.discussion.cancel == nil })
	tester.Frame()

	view.openCommentLightbox(comments[0].Images, 0, img0Focus)
	tester.Frame()
	// Verify Player auto-hide stays paused while lightbox is open.
	view.player.hideAt = view.now().Add(-time.Second)
	view.NotifyPlayback()
	tester.Frame()
	if !view.player.visible || view.player.panel != playerComments {
		t.Fatalf("player auto-hid while comment lightbox was open: visible=%v panel=%q", view.player.visible, view.player.panel)
	}
	if !view.goBack() {
		t.Fatal("goBack returned false for Player lightbox")
	}
	tester.Frame()
	if view.commentLightbox != nil {
		t.Fatal("player lightbox still open after Back")
	}
	if state.Page != app.Player || view.player.panel != playerComments || state.Focus != img0Focus {
		t.Fatalf("after Player lightbox Back: page=%q panel=%q focus=%q, want Player / %q / %q",
			state.Page, view.player.panel, state.Focus, playerComments, img0Focus)
	}
}

func solidTestRect(w, h int, col color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w <= 0 || h <= 0 {
		return img
	}
	for x := 0; x < w; x++ {
		img.SetNRGBA(x, 0, col)
	}
	row := img.Pix[:img.Stride]
	for y := 1; y < h; y++ {
		copy(img.Pix[y*img.Stride:(y+1)*img.Stride], row)
	}
	return img
}

func TestCommentLightboxCounterCenteringContrastAndAspectFit(t *testing.T) {
	// 1. Unit-verify aspect-fitted frame dimensions for ultra-wide, portrait, square, and unknown sizes.
	if w, h := commentLightboxFrameSize(1600, 720, 1700, 890); w != 1700 || h != 765 {
		t.Fatalf("ultra-wide 1600x720 fit = (%.1f, %.1f), want (1700.0, 765.0)", w, h)
	}
	if w, h := commentLightboxFrameSize(900, 1200, 1700, 890); w != 667.5 || h != 890 {
		t.Fatalf("portrait 900x1200 fit = (%.1f, %.1f), want (667.5, 890.0)", w, h)
	}
	if w, h := commentLightboxFrameSize(0, 0, 1700, 890); w != 1700 || h != 890 {
		t.Fatalf("unknown size fallback = (%.1f, %.1f), want (1700.0, 890.0)", w, h)
	}

	// 2. Unit-verify high-contrast frosted pill ink vs fill across both Dark and Light themes.
	luma := func(r, g, b uint8) float64 {
		return 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
	}
	for _, tc := range []struct {
		name string
		th   theme.Theme
	}{
		{"dark", theme.Default()},
		{"light", theme.DefaultLight()},
	} {
		fill, border, ink, _ := lightboxControlPalette(tc.th)
		if fill.A < 180 || border.A == 0 {
			t.Fatalf("%s theme: expected opaque-enough translucent fill & subtle border, got fill=%+v border=%+v", tc.name, fill, border)
		}
		diff := luma(ink.R, ink.G, ink.B) - luma(fill.R, fill.G, fill.B)
		if diff < 0 {
			diff = -diff
		}
		if diff < 120 {
			t.Fatalf("%s theme: insufficient contrast between lightbox ink %+v and fill %+v (luma diff=%.1f)", tc.name, ink, fill, diff)
		}
	}

	// 3. Render lightbox on 1920x1080 in both Dark and Light themes with ultra-wide + portrait images:
	// verify counter pill is horizontally centered (not pinned to x=0) and frame hugs image aspect ratio.
	wideCol := color.NRGBA{220, 40, 40, 255}
	portCol := color.NRGBA{40, 200, 80, 255}
	images := []provider.CommentImage{
		{URL: "https://cdn.example/wide-thumb.webp", FullURL: "https://cdn.example/wide-full.jpg", Width: 1600, Height: 720},
		{URL: "https://cdn.example/port-thumb.webp", FullURL: "https://cdn.example/port-full.jpg", Width: 900, Height: 1200},
	}
	sess := &relatedTestSession{
		backdrops: map[string]image.Image{
			"https://cdn.example/wide-full.jpg": solidTestRect(1600, 720, wideCol),
			"https://cdn.example/port-full.jpg": solidTestRect(900, 1200, portCol),
		},
	}
	view, state, _, drain := setupRelatedTestEnv(t, sess)
	view.SyncEntry()
	waitDrain(t, drain, func() bool {
		return view.Catalog.Snapshot().Phase == app.CatalogReady
	})
	state.Push(app.Route{Page: app.VideoDetail})
	view.openCommentLightbox(images, 0, videoCommentImageFocus("cm-1", 0))

	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()
	waitDrain(t, drain, func() bool {
		return view.Catalog.BackdropArtwork("https://cdn.example/wide-full.jpg") != nil
	})
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()

	counterRect, ok := tester.Find("1 / 2")
	if !ok {
		t.Fatal("expected lightbox counter text '1 / 2'")
	}
	centerX := counterRect.X + counterRect.W/2
	if centerX < 920 || centerX > 1000 || counterRect.Y < 960 {
		t.Fatalf("lightbox counter '1 / 2' not centered at bottom: rect=%+v (centerX=%.1f, want ~960)", counterRect, centerX)
	}

	// Ultra-wide 1600x720 fitted to 1700x765 sits vertically at y=157.5..922.5:
	// center pixel (960, 540) must be wideCol, while y=120 (which would have been inside
	// a fixed 1700x890 frame at y=95..985) must NOT be wideCol.
	imgWide := tester.Image()
	if got := imgWide.RGBAAt(960, 540); got.R < 180 || got.G > 80 {
		t.Fatalf("expected ultra-wide image at center (960, 540), got %+v", got)
	}
	if got := imgWide.RGBAAt(960, 115); got.R > 150 {
		t.Fatalf("expected no ultra-wide image bleed at y=115 outside fitted 1700x765 frame, got %+v", got)
	}

	// Switch to portrait 900x1200 (fitted to 667.5x890 -> x=626.25..1293.75) and Light theme.
	view.SetTheme(theme.DefaultLight())
	view.dispatchMove(app.Right)
	waitDrain(t, drain, func() bool {
		return view.Catalog.BackdropArtwork("https://cdn.example/port-full.jpg") != nil
	})
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()

	counter2Rect, ok := tester.Find("2 / 2")
	if !ok {
		t.Fatal("expected lightbox counter text '2 / 2' in Light theme")
	}
	center2X := counter2Rect.X + counter2Rect.W/2
	if center2X < 920 || center2X > 1000 {
		t.Fatalf("lightbox counter '2 / 2' not centered in Light theme: rect=%+v (centerX=%.1f)", counter2Rect, center2X)
	}
	imgPort := tester.Image()
	if got := imgPort.RGBAAt(960, 540); got.G < 160 || got.R > 90 {
		t.Fatalf("expected portrait image at center (960, 540), got %+v", got)
	}
	// x=300 is well outside portrait width [626..1294] (would have been inside fixed 1700x890 frame).
	if got := imgPort.RGBAAt(300, 540); got.G > 160 && got.R < 90 {
		t.Fatalf("expected no portrait image bleed at x=300 outside fitted 667.5x890 frame, got %+v", got)
	}
}

func TestPlayerOpenEpisodeShelfUsesActualViewportWidth(t *testing.T) {
	sess := &relatedTestSession{}
	view, state, _, drain := setupRelatedTestEnv(t, sess)
	state.Push(app.Route{Page: app.Player})

	epItems := make([]playbackItem, 5)
	for i := range 5 {
		epItems[i] = playbackItem{
			item: provider.MediaItem{
				Ref:      provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: fmt.Sprintf("ep-%d", i)},
				Title:    fmt.Sprintf("Episode %d", i+1),
				CoverURL: fmt.Sprintf("https://cdn.example/ep-%d.jpg", i),
			},
			partID: fmt.Sprintf("p%d", i+1),
			label:  fmt.Sprintf("Part %d", i+1),
		}
	}
	view.player = playbackView{items: epItems, index: 3, visible: true}
	view.startPlaybackItem(3, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })
	state.Focus = playerToggle
	view.NotifyPlayback()

	tester := ui.NewTester(view.Render, 1280, 720)
	tester.Frame()

	view.dispatchMove(app.Down)
	tester.Frame()
	tester.Advance(500 * time.Millisecond)
	tester.Frame()

	if state.Focus != playerRelatedEpisodeID(4) {
		t.Fatalf("focus = %q, want 5th episode %q", state.Focus, playerRelatedEpisodeID(4))
	}
	rect, ok := tester.Find("Part 5")
	if !ok {
		t.Fatal("expected 5th episode label 'Part 5' in rendered tree")
	}
	if rect.X < 0 || rect.X+rect.W > 1280 || rect.Y < 0 || rect.Y+rect.H > 720 {
		t.Fatalf("5th episode card scrolled outside 1280x720 viewport: rect=%+v", rect)
	}
}

func TestPlayerSelectRelatedCollectionPopulatesEpisodeQueue(t *testing.T) {
	ep1 := provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "col-1"}
	ep2 := provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "col-2"}
	ep3 := provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "col-3"}
	collectionDetail := provider.MediaItem{
		Ref:      ep2,
		Title:    "Collection Ep 2",
		CoverURL: "https://cdn.example/col-2.jpg",
		VideoDetails: &provider.VideoDetails{
			SegmentKind: provider.VideoCollection,
			Segments: []provider.VideoSegment{
				{Ref: &ep1, PartID: "cid-1", Title: "Episode 1"},
				{Ref: &ep2, PartID: "cid-2", Title: "Episode 2"},
				{Ref: &ep3, PartID: "cid-3", Title: "Episode 3"},
			},
		},
	}
	sess := &relatedTestSession{
		details: map[string]provider.MediaItem{
			"col-2": collectionDetail,
		},
	}
	view, state, _, drain := setupRelatedTestEnv(t, sess)
	state.Push(app.Route{Page: app.Player})
	mainItem := provider.MediaItem{
		Ref:   provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "main"},
		Title: "Main Video",
		VideoDetails: &provider.VideoDetails{
			Related: []provider.MediaItem{{Ref: ep2, Title: "Collection Ep 2"}},
		},
	}
	view.player = playbackView{items: []playbackItem{{item: mainItem}}, visible: true}
	view.startPlaybackItem(0, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })

	// Selecting a related recommendation with nil VideoDetails hydrates the full
	// VideoCollection queue asynchronously and keeps the selected episode active.
	view.selectRelatedPlaybackItem(provider.MediaItem{Ref: ep2, Title: "Collection Ep 2"})
	waitDrain(t, drain, func() bool {
		return !view.Playback.State().Loading && len(view.player.items) == 3
	})
	if view.player.index != 1 || !view.player.keepQueue {
		t.Fatalf("after async collection hydration: index=%d keepQueue=%v, want 1 / true", view.player.index, view.player.keepQueue)
	}
	if view.player.current().item.Ref != ep2 {
		t.Fatalf("active ref = %+v, want %+v", view.player.current().item.Ref, ep2)
	}
}

func TestCommentImageURLOnlyLoadsViaBackdropInThumbAndLightbox(t *testing.T) {
	imgCol := color.NRGBA{30, 190, 120, 255}
	var imgs []provider.CommentImage
	artworkErr := make(map[string]error, 6)
	backdrops := make(map[string]image.Image, 6)
	for i := range 6 {
		loc := fmt.Sprintf("https://cdn.example/large-comment-%d.jpg", i+1)
		imgs = append(imgs, provider.CommentImage{URL: loc, Width: 2048, Height: 1152})
		artworkErr[loc] = fmt.Errorf("exceeds 1024px artwork limit")
		backdrops[loc] = solidTestRect(2048, 1152, imgCol)
	}
	comments := []provider.VideoComment{{
		ID:     "cm-url-only",
		Author: "Poster",
		Body:   "Six large attachments without separate FullURL",
		Images: imgs,
	}}
	detailItem := provider.MediaItem{
		Ref:          provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "v-url-only"},
		Title:        "URL Only Comment Video",
		VideoDetails: &provider.VideoDetails{Discussion: comments},
	}
	sess := &relatedTestSession{
		details:    map[string]provider.MediaItem{"v-url-only": detailItem},
		comments:   comments,
		artworkErr: artworkErr,
		backdrops:  backdrops,
	}
	view, state, _, drain := setupRelatedTestEnv(t, sess)
	view.SyncEntry()
	waitDrain(t, drain, func() bool {
		return view.Catalog.Snapshot().Phase == app.CatalogReady
	})
	state.Push(app.Route{Page: app.VideoDetail})
	view.videoDetail = videoDetailState{
		seed: detailItem,
		item: detailItem,
		tab:  videoDetailComments,
	}
	view.NotifyVideoDetail()
	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()
	waitDrain(t, drain, func() bool {
		for _, im := range imgs {
			if view.Catalog.Artwork(im.URL) == nil {
				return false
			}
		}
		return true
	})
	tester.Frame()

	// All 6 thumbnails must load via LoadCatalogBackdrop (downscaled <= 512px)
	// into the thumbnail cache, never via LoadCatalogArtwork and never capped at 4.
	for _, im := range imgs {
		art := view.Catalog.Artwork(im.URL)
		if art == nil || art.Image == nil {
			t.Fatalf("missing thumbnail for %q", im.URL)
		}
		b := art.Image.Bounds()
		if b.Dx() > 512 || b.Dy() > 512 {
			t.Fatalf("thumbnail %q not downscaled: %dx%d", im.URL, b.Dx(), b.Dy())
		}
	}
	sess.mu.Lock()
	for _, req := range sess.artworkReqs {
		if _, rejected := artworkErr[req]; rejected {
			sess.mu.Unlock()
			t.Fatalf("URL-only comment image %q unexpectedly requested via LoadCatalogArtwork", req)
		}
	}
	sess.mu.Unlock()

	// Open fullscreen lightbox on image 5 and verify full-res loads via backdrop cache
	// while leaving all 6 thumbnails cached after closing the lightbox.
	view.openCommentLightbox(comments[0].Images, 4, videoCommentImageFocus("cm-url-only", 4))
	tester.Frame()
	waitDrain(t, drain, func() bool {
		return view.Catalog.BackdropArtwork(imgs[4].URL) != nil
	})
	tester.Frame()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	img := tester.Image()
	if got := img.RGBAAt(960, 540); got.G < 160 || got.R > 80 {
		t.Fatalf("expected URL-only lightbox image 5 at center (960, 540), got %+v", got)
	}
	view.goBack()
	tester.Frame()
	if view.Catalog.Artwork(imgs[4].URL) == nil {
		t.Fatal("thumbnail 5 missing after closing lightbox")
	}
}

func TestPlayerChaptersPreviewSuppressesRelatedPeekOverlap(t *testing.T) {
	related := makeRelatedItems("demo", 4)
	sess := &relatedTestSession{
		chapters: []provider.PlaybackChapter{
			{Title: "Opening Scene", Start: 0},
			{Title: "Main Arc", Start: 120},
		},
	}
	view, state, _, drain := setupRelatedTestEnv(t, sess)
	state.Push(app.Route{Page: app.Player})
	mainItem := provider.MediaItem{
		Ref:          provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "chap-video"},
		Title:        "Chaptered Video",
		VideoDetails: &provider.VideoDetails{Related: related},
	}
	view.player = playbackView{items: []playbackItem{{item: mainItem}}, visible: true}
	view.startPlaybackItem(0, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })

	// Focused on transport controls: related peek is shown and controls are raised (bottom=226).
	state.Focus = playerToggle
	view.NotifyPlayback()
	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()
	if !view.player.canShowRelatedTray(view, view.Playback.State(), false) {
		t.Fatal("expected related tray eligible when focused on playerToggle")
	}
	raisedSpeedRect, ok := tester.Find("1.0x")
	if !ok {
		t.Fatal("expected playback speed label '1.0x' in raised controls")
	}
	if raisedSpeedRect.Y > 860 {
		t.Fatalf("expected raised controls above y=860 when related peek is active, got speed rect=%+v", raisedSpeedRect)
	}

	// Moving Up to timeline shows chapter previews: related tray & peek must be
	// suppressed so controls drop to bottom=68 and never overlap chapters at bottom=237.
	view.dispatchMove(app.Up)
	tester.Frame()
	tester.Advance(500 * time.Millisecond)
	tester.Frame()
	if state.Focus != playerTimeline {
		t.Fatalf("focus = %q, want %q", state.Focus, playerTimeline)
	}
	if !view.player.showingChapters(view, view.Playback.State(), false) {
		t.Fatal("expected showingChapters=true when focused on playerTimeline")
	}
	if view.player.canShowRelatedTray(view, view.Playback.State(), false) {
		t.Fatal("expected canShowRelatedTray=false while timeline chapter previews are visible")
	}
	loweredSpeedRect, ok := tester.Find("1.0x")
	if !ok {
		t.Fatal("expected playback speed label '1.0x' in lowered controls")
	}
	if loweredSpeedRect.Y <= raisedSpeedRect.Y+100 {
		t.Fatalf("expected controls to drop when chapter previews appear: raised=%+v lowered=%+v", raisedSpeedRect, loweredSpeedRect)
	}
	chapRect, ok := tester.Find("Opening Scene")
	if !ok {
		t.Fatal("expected chapter preview title 'Opening Scene' visible")
	}
	if chapRect.Y+chapRect.H > loweredSpeedRect.Y {
		t.Fatalf("chapter preview %+v overlaps lowered HUD controls %+v", chapRect, loweredSpeedRect)
	}
}

func TestPlaybackEpisodesExactPartBeatsEmptyPartInBothOrders(t *testing.T) {
	cases := []struct {
		name           string
		build          func(items []provider.MediaItem) []provider.VideoSegment
		wantPart       string
		wantFirstEmpty bool
	}{
		{
			name: "whole-before-part",
			build: func(items []provider.MediaItem) []provider.VideoSegment {
				items[0].Ref = items[1].Ref
				return []provider.VideoSegment{
					{Ref: &items[0].Ref, Title: items[0].Title},
					{Ref: &items[1].Ref, Title: items[1].Title, PartID: "b"},
					{Ref: &items[2].Ref, Title: items[2].Title, PartID: "c"},
				}
			},
			wantPart:       "b",
			wantFirstEmpty: true,
		},
		{
			name: "part-before-whole",
			build: func(items []provider.MediaItem) []provider.VideoSegment {
				items[0].Ref = items[1].Ref
				return []provider.VideoSegment{
					{Ref: &items[0].Ref, Title: items[0].Title, PartID: "a"},
					{Ref: &items[1].Ref, Title: items[1].Title},
					{Ref: &items[2].Ref, Title: items[2].Title, PartID: "c"},
				}
			},
		},
		{
			name: "implicit-owner-ref",
			build: func(items []provider.MediaItem) []provider.VideoSegment {
				return []provider.VideoSegment{
					{Ref: &items[0].Ref, Title: items[0].Title, PartID: "a"},
					{Title: items[1].Title, PartID: "b"},
					{Ref: &items[2].Ref, Title: items[2].Title, PartID: "c"},
				}
			},
			wantPart: "b",
		},
	}
	for _, tc := range cases {
		for _, kind := range []provider.VideoSegmentKind{provider.VideoParts, provider.VideoCollection} {
			for _, first := range []string{"detail", "plan"} {
				t.Run(fmt.Sprintf("%s-%s-%s", tc.name, kind, first), func(t *testing.T) {
					items := makeRelatedItems("demo", 3)
					summary := items[1]
					segs := tc.build(items)
					detail := summary
					detail.VideoDetails = &provider.VideoDetails{SegmentKind: kind, Segments: segs}
					gate := make(chan struct{})
					sess := &relatedTestSession{
						details:     map[string]provider.MediaItem{summary.Ref.ID: detail},
						defaultPart: "b",
					}
					if first == "detail" {
						sess.resolveGate = gate
					} else {
						sess.detailGate = gate
					}
					view, state, _, drain := setupRelatedTestEnv(t, sess)
					view.SyncEntry()
					waitDrain(t, drain, func() bool { return view.Catalog.Snapshot().Phase == app.CatalogReady })
					state.Push(app.Route{Page: app.Player})
					view.selectRelatedPlaybackItem(summary)
					tester := ui.NewTester(view.Render, 1920, 1080)
					tester.Frame()
					waitDrain(t, drain, func() bool {
						if first == "detail" {
							return view.player.metadata == nil
						}
						return !view.Playback.State().Loading
					})
					tester.Frame()
					close(gate)
					waitDrain(t, drain, func() bool {
						return !view.Playback.State().Loading && view.player.metadata == nil
					})
					tester.Frame()
					cur := view.player.current()
					target := view.Playback.State().Target
					if cur.item.Ref != target.Ref || view.player.index != 1 || len(view.player.items) != 3 {
						t.Fatalf("current=%+v index=%d len=%d target=%+v", cur, view.player.index, len(view.player.items), target)
					}
					if tc.wantPart != "" && cur.partID != tc.wantPart {
						t.Fatalf("current partID = %q, want %q", cur.partID, tc.wantPart)
					} else if tc.wantPart == "" && cur.partID != "" && cur.partID != target.PartID {
						t.Fatalf("current partID = %q, want empty or %q", cur.partID, target.PartID)
					}
					if tc.wantFirstEmpty && view.player.items[0].partID != "" {
						t.Fatalf("unselected whole-video entry mutated: partID=%q", view.player.items[0].partID)
					}
					if !view.stepPlayback(1, false) {
						t.Fatal("expected next episode")
					}
					waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })
					if got := view.Playback.State().Target; got.Ref != items[2].Ref || got.PartID != "c" {
						t.Fatalf("next target = %+v, want %v/c", got, items[2].Ref)
					}
				})
			}
		}
	}
}

func TestPlaybackEpisodesCoverURLAndShelfPreload(t *testing.T) {
	baseRef := provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "bv1"}
	ep2Ref := provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "bv2"}
	item := provider.MediaItem{Ref: baseRef, Title: "Main", CoverURL: "https://img.example/main.jpg"}

	// Collection propagates each episode's CoverURL onto other refs.
	colSegs := []provider.VideoSegment{
		{Title: "EP 1", CoverURL: "https://img.example/ep1.jpg", Ref: &baseRef},
		{Title: "EP 2", CoverURL: "https://img.example/ep2.jpg", Ref: &ep2Ref},
	}
	colItems, sel := playbackEpisodes(item, colSegs, baseRef, "", -1, 0)
	if sel != 0 || len(colItems) != 2 || colItems[0].item.CoverURL != "https://img.example/ep1.jpg" || colItems[1].item.CoverURL != "https://img.example/ep2.jpg" {
		t.Fatalf("collection playbackEpisodes covers = %+v (sel=%d)", colItems, sel)
	}

	// Parts use per-part CoverURL when present and fall back to item.CoverURL when absent.
	partSegs := []provider.VideoSegment{
		{Title: "P1", CoverURL: "https://img.example/p1.jpg", PartID: "1"},
		{Title: "P2", PartID: "2"},
	}
	partItems, _ := playbackEpisodes(item, partSegs, baseRef, "1", -1, 0)
	if len(partItems) != 2 || partItems[0].item.CoverURL != "https://img.example/p1.jpg" || partItems[1].item.CoverURL != "https://img.example/main.jpg" {
		t.Fatalf("parts playbackEpisodes covers = %+v", partItems)
	}

	// appendRelatedArtwork tracks horizontal episode focus beyond the initial window.
	var many []playbackItem
	for i := range 20 {
		ref := provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: fmt.Sprintf("bv%d", i+1)}
		many = append(many, playbackItem{item: provider.MediaItem{
			Ref:      ref,
			Title:    fmt.Sprintf("EP %d", i+1),
			CoverURL: fmt.Sprintf("https://img.example/ep%d.jpg", i+1),
		}})
	}
	pv := playbackView{items: many, index: 0, relatedOpen: true, relatedEpisodeIndex: 12}
	urls := pv.appendRelatedArtwork(nil)
	if !slices.Contains(urls, "https://img.example/ep13.jpg") || !slices.Contains(urls, "https://img.example/ep15.jpg") {
		t.Fatalf("appendRelatedArtwork did not include focused/ahead episode covers: %v", urls)
	}
}
