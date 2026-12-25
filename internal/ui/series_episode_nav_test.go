package tvui

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/player"
	"github.com/yuchanns/MikuTV/internal/provider"
	"github.com/yuchanns/MikuTV/internal/theme"
	"github.com/yuchanns/MikuTV/internal/topshelf"
)

type epNavPrefsStore struct {
	lastPartReads int
	historySync   map[string]bool
	lastParts     map[string]string
	positions     map[string]float64
}

func (s *epNavPrefsStore) Save(app.Preferences) error { return nil }

func (s *epNavPrefsStore) HistorySync(entry, owner string) bool {
	if s.historySync == nil {
		return true
	}
	if v, ok := s.historySync[entry+":"+owner]; ok {
		return v
	}
	return true
}

func (s *epNavPrefsStore) SaveHistorySync(entry, owner string, enabled bool) error {
	if s.historySync == nil {
		s.historySync = make(map[string]bool)
	}
	s.historySync[entry+":"+owner] = enabled
	return nil
}

func (s *epNavPrefsStore) PlaybackPosition(owner string, target provider.PlaybackTarget) (float64, bool) {
	if s.positions == nil {
		return 0, false
	}
	sec, ok := s.positions[owner+":"+target.Ref.ID+":"+target.PartID]
	return sec, ok
}

func (s *epNavPrefsStore) SavePlaybackPosition(owner string, target provider.PlaybackTarget, seconds float64) error {
	if s.positions == nil {
		s.positions = make(map[string]float64)
	}
	if s.lastParts == nil {
		s.lastParts = make(map[string]string)
	}
	s.positions[owner+":"+target.Ref.ID+":"+target.PartID] = seconds
	if target.PartID != "" {
		s.lastParts[owner+":"+target.Ref.EntryID+":"+string(target.Ref.Kind)+":"+target.Ref.ID] = target.PartID
	}
	return nil
}

func (s *epNavPrefsStore) LastPlaybackPart(owner string, ref provider.MediaRef) (string, float64, bool) {
	s.lastPartReads++
	if s.lastParts == nil {
		return "", 0, false
	}
	part, ok := s.lastParts[owner+":"+ref.EntryID+":"+string(ref.Kind)+":"+ref.ID]
	if !ok || part == "" {
		return "", 0, false
	}
	return part, 120, true
}

type epNavTestSession struct {
	*relatedTestSession
}

func (*epNavTestSession) BeginSignIn(context.Context) (provider.QRAttempt, error) {
	return nil, nil
}
func (*epNavTestSession) RestoreAccount(_ context.Context, cred provider.Credential) (provider.Credential, error) {
	return cred, nil
}
func (*epNavTestSession) SetAccount(*provider.Credential) error              { return nil }
func (*epNavTestSession) SignOut(context.Context, provider.Credential) error { return nil }

func makeSeriesSegments(count int) []provider.VideoSegment {
	segs := make([]provider.VideoSegment, count)
	for i := range count {
		dur := int64(1440)
		segs[i] = provider.VideoSegment{
			Title:           fmt.Sprintf("第%d话 篇章%d", i+1, i+1),
			PartID:          fmt.Sprintf("cid-%d", i+1),
			DurationSeconds: &dur,
		}
	}
	return segs
}

func setupEpisodeNavEnv(t *testing.T, sess *relatedTestSession, prefs *epNavPrefsStore, owner string) (*View, *app.State, func()) {
	t.Helper()
	return setupEpisodeNavEnvWithQueue(t, &epNavTestSession{sess}, prefs, owner, make(chan func(), 64))
}

func setupEpisodeNavEnvWithQueue(t *testing.T, sess provider.Session, prefs *epNavPrefsStore, owner string, queue chan func()) (*View, *app.State, func()) {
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
			provider.BrowseSeries,
			provider.TrackSeries,
			provider.SignIn,
		},
	}}
	state, err := app.NewState(entries, "demo", pages.Routes)
	if err != nil {
		t.Fatal(err)
	}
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
	post := func(fn func()) { queue <- fn }
	notify := func() {
		if view != nil {
			view.Notify()
		}
	}
	catalog := app.NewCatalog(func(string) provider.Session { return sess }, post, notify)
	catalog.Open(entries[0])

	clock := &player.Status{HasFrame: true, Position: 15, Duration: 1440}
	pb := app.NewPlayback(catalog, player.Engine{
		Open:     func(string, float64) bool { return true },
		SetRate:  func(float64) {},
		Stop:     func() {},
		Snapshot: func() player.Status { return *clock },
	}, prefs, post, func() {
		if view != nil {
			view.NotifyPlayback()
		}
	})

	var keychain uiTestKeychain
	if owner != "" {
		keychain = uiTestKeychain{data: []byte(fmt.Sprintf(`{"selected":%q,"accounts":[{"account":{"id":%q,"name":"Tester"},"data":"e30="}]}`, owner, owner))}
	}
	auth := app.NewAuth(keychain, post, notify, notify, notify)
	view = newTestView(t, Options{
		State:       state,
		Catalog:     catalog,
		Auth:        auth,
		Preferences: prefs,
		Pages:       pages,
		Assets:      assets,
		Theme:       theme.Default(),
	})
	view.Playback = pb
	t.Cleanup(func() {
		auth.Close()
		pb.Close()
		catalog.Close()
	})
	view.SyncEntry()
	waitDrain(t, drain, func() bool {
		acc := auth.Accounts()
		return acc.Ready && !acc.Busy && acc.CurrentID == owner
	})
	return view, state, drain
}

func TestVideoDetailDefaultEpisodeResolutionPrecedence(t *testing.T) {
	canonicalRef := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss28747"}
	epRef := provider.MediaRef{EntryID: "demo", Kind: provider.Episode, ID: "ep180"}
	segs := makeSeriesSegments(200)
	segs[0].Unavailable = true
	segs[1].Locked = true

	buildItem := func(defaultPart string) provider.MediaItem {
		return provider.MediaItem{
			Ref:      canonicalRef,
			Title:    "凡人修仙传",
			Category: "国创",
			VideoDetails: &provider.VideoDetails{
				DefaultPartID: defaultPart,
				SegmentKind:   provider.VideoParts,
				Segments:      segs,
			},
		}
	}

	// 1. Explicit Episode click ALWAYS wins over local LastPlaybackPart even when HistorySync is OFF.
	{
		prefs := &epNavPrefsStore{
			historySync: map[string]bool{"demo:u1": false},
			lastParts:   map[string]string{"u1:demo:series:ss28747": "cid-90"},
		}
		sess := &relatedTestSession{
			details: map[string]provider.MediaItem{"ep180": buildItem("cid-180")},
		}
		view, state, drain := setupEpisodeNavEnv(t, sess, prefs, "u1")
		page := view.context(state.Location, nil, true, 1920, 1080)
		page.openVideoDetail(provider.MediaItem{Ref: epRef, Title: "凡人修仙传"})
		waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
		if view.videoDetail.part != 179 || !view.videoDetail.resumed {
			t.Fatalf("explicit episode click: part=%d resumed=%v, want 179 / true", view.videoDetail.part, view.videoDetail.resumed)
		}
		if prefs.lastPartReads != 0 {
			t.Fatalf("local history reads = %d, want 0", prefs.lastPartReads)
		}
		if view.videoDetail.item.Ref != canonicalRef {
			t.Fatalf("expected canonical series ref %+v, got %+v", canonicalRef, view.videoDetail.item.Ref)
		}
		tester := ui.NewTester(view.Render, 1920, 1080)
		tester.Frame()
		if !tester.HasText(view.Assets.Text.Detail.ContinuePlay) {
			t.Fatalf("expected ContinuePlay label %q on hero play button", view.Assets.Text.Detail.ContinuePlay)
		}
		if !tester.HasText("第180话 篇章180") {
			t.Fatal("expected current episode title on VideoDetail hero indicator")
		}
	}

	// 2. General series entry with HistorySync ON: cloud DefaultPartID > local LastPlaybackPart > firstPlayable.
	{
		prefs := &epNavPrefsStore{
			historySync: map[string]bool{"demo:u1": true},
			lastParts:   map[string]string{"u1:demo:series:ss28747": "cid-90"},
		}
		sess := &relatedTestSession{
			details: map[string]provider.MediaItem{"ss28747": buildItem("cid-150")},
		}
		view, state, drain := setupEpisodeNavEnv(t, sess, prefs, "u1")
		page := view.context(state.Location, nil, true, 1920, 1080)
		page.openVideoDetail(provider.MediaItem{Ref: canonicalRef, Title: "凡人修仙传"})
		waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
		if view.videoDetail.part != 149 || !view.videoDetail.resumed {
			t.Fatalf("HistorySync ON cloud preference: part=%d resumed=%v, want 149 / true", view.videoDetail.part, view.videoDetail.resumed)
		}

		if prefs.lastPartReads != 0 {
			t.Fatalf("local history reads = %d, want 0", prefs.lastPartReads)
		}
		// When cloud DefaultPartID is empty, fallback to local LastPlaybackPart (cid-90 -> index 89).
		sess.details["ss28747"] = buildItem("")
		view.videoDetail.part, view.videoDetail.partSet, view.videoDetail.resumed = 0, false, false
		view.loadVideoDetail()
		waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
		if view.videoDetail.part != 89 || !view.videoDetail.resumed {
			t.Fatalf("HistorySync ON local fallback: part=%d resumed=%v, want 89 / true", view.videoDetail.part, view.videoDetail.resumed)
		}

		if prefs.lastPartReads != 1 {
			t.Fatalf("local history reads = %d, want 1", prefs.lastPartReads)
		}
		// When neither cloud nor local matches a playable episode, fallback to firstPlayableEpisode (index 2, skipping Unavailable[0] and Locked[1]).
		delete(prefs.lastParts, "u1:demo:series:ss28747")
		sess.details["ss28747"] = buildItem("cid-1") // Unavailable!
		view.videoDetail.part, view.videoDetail.partSet, view.videoDetail.resumed = 0, false, false
		view.loadVideoDetail()
		waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
		if view.videoDetail.part != 2 || view.videoDetail.resumed {
			t.Fatalf("fallback to firstPlayable: part=%d resumed=%v, want 2 / false", view.videoDetail.part, view.videoDetail.resumed)
		}
		if prefs.lastPartReads != 2 {
			t.Fatalf("local history reads = %d, want 2", prefs.lastPartReads)
		}
	}

	// 3. General series entry with HistorySync OFF: local LastPlaybackPart > cloud DefaultPartID.
	{
		prefs := &epNavPrefsStore{
			historySync: map[string]bool{"demo:u1": false},
			lastParts:   map[string]string{"u1:demo:series:ss28747": "cid-90"},
		}
		sess := &relatedTestSession{
			details: map[string]provider.MediaItem{"ss28747": buildItem("cid-150")},
		}
		view, state, drain := setupEpisodeNavEnv(t, sess, prefs, "u1")
		page := view.context(state.Location, nil, true, 1920, 1080)
		page.openVideoDetail(provider.MediaItem{Ref: canonicalRef, Title: "凡人修仙传"})
		waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
		if view.videoDetail.part != 89 || !view.videoDetail.resumed {
			t.Fatalf("HistorySync OFF local preference: part=%d resumed=%v, want 89 / true", view.videoDetail.part, view.videoDetail.resumed)
		}
	}
}

func TestVideoDetailEpisodeIDFallback(t *testing.T) {
	episodes := makeSeriesSegments(4)
	episodes[3].Unavailable = true
	for _, tc := range []struct {
		name                  string
		kind                  provider.MediaKind
		id, defaultPart, want string
		reads                 int
	}{
		{"episode matches part", provider.Episode, "cid-3", "", "cid-3", 0},
		{"provider default wins", provider.Episode, "cid-3", "cid-1", "cid-1", 0},
		{"unlisted episode", provider.Episode, "cid-5", "", "", 0},
		{"unlisted with default", provider.Episode, "cid-5", "cid-1", "cid-1", 0},
		{"unavailable episode", provider.Episode, "cid-4", "", "cid-2", 1},
		{"canonical series", provider.Series, "cid-3", "", "cid-2", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := provider.MediaItem{
				Ref: provider.MediaRef{EntryID: "demo", Kind: tc.kind, ID: tc.id},
				VideoDetails: &provider.VideoDetails{
					SegmentKind: provider.VideoParts, Segments: episodes, DefaultPartID: tc.defaultPart,
				},
			}
			prefs := &epNavPrefsStore{lastParts: map[string]string{":demo:" + string(tc.kind) + ":" + tc.id: "cid-2"}}
			view := &View{Preferences: prefs}
			idx, resumed := view.resolveDefaultEpisode(provider.Episode, item, episodes)
			if tc.want == "" {
				if idx != -1 || resumed || prefs.lastPartReads != 0 {
					t.Fatalf("unlisted episode: index=%d resumed=%t reads=%d", idx, resumed, prefs.lastPartReads)
				}
				return
			}
			if got := episodes[idx].PartID; got != tc.want || prefs.lastPartReads != tc.reads {
				t.Fatalf("part=%q reads=%d, want %q reads=%d", got, prefs.lastPartReads, tc.want, tc.reads)
			}
		})
	}
}

func TestVideoDetailUnlistedEpisodePlayback(t *testing.T) {
	ref := provider.MediaRef{EntryID: "demo", Kind: provider.Episode, ID: "cid-206"}
	item := provider.MediaItem{Ref: ref, Title: "Episode 206", VideoDetails: &provider.VideoDetails{
		SegmentKind: provider.VideoParts, Segments: makeSeriesSegments(200),
	}}
	for _, early := range []bool{true, false} {
		t.Run(fmt.Sprintf("early=%t", early), func(t *testing.T) {
			prefs := &epNavPrefsStore{lastParts: map[string]string{":demo:episode:cid-206": "cid-70"}}
			sess := &relatedTestSession{details: map[string]provider.MediaItem{ref.ID: item}}
			view, state, drain := setupEpisodeNavEnv(t, sess, prefs, "")
			page := view.context(state.Location, nil, true, 1920, 1080)
			page.openVideoDetail(provider.MediaItem{Ref: ref, Title: item.Title})
			if !early {
				waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
			}
			tester := ui.NewTester(view.Render, 1920, 1080)
			tester.Frame()
			tester.Key(0, ui.KeyEnter)
			waitDrain(t, drain, func() bool { return !view.videoDetail.loading && !view.Playback.State().Loading })
			if target := view.Playback.State().Target; state.Page != app.Player || target.Ref != ref ||
				target.PartID != "" || len(view.player.items) != 1 || prefs.lastPartReads != 0 {
				t.Fatalf("unlisted episode: page=%s target=%+v queue=%d reads=%d", state.Page, target, len(view.player.items), prefs.lastPartReads)
			}
			for range 3 {
				if state.Page != app.Player {
					break
				}
				tester.Frame()
				tester.Key(0, ui.KeyEscape)
				drain()
			}
			if state.Page != app.VideoDetail || view.videoDetail.episodeIndex() != -1 || view.videoDetail.partSet {
				t.Fatalf("unexpected selection after back: page=%s index=%d", state.Page, view.videoDetail.episodeIndex())
			}
			view.videoDetail.tab = videoDetailEpisodes
			state.Focus = videoSegmentFocus(1)
			view.Notify()
			tester.Frame()
			tester.Key(0, ui.KeyEnter)
			waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })
			if target := view.Playback.State().Target; state.Page != app.Player || target.PartID != "cid-2" ||
				view.videoDetail.episodeIndex() != 1 || len(view.player.items) != 200 {
				t.Fatalf("manual selection: page=%s target=%+v queue=%d", state.Page, target, len(view.player.items))
			}
		})
	}
}

func TestVideoDetailPlayDuringEpisodeLoad(t *testing.T) {
	series := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss123"}
	episode := provider.MediaRef{EntryID: "demo", Kind: provider.Episode, ID: "ep3"}
	for _, tc := range []struct {
		name       string
		seed       provider.MediaRef
		want       string
		back, fail bool
	}{
		{name: "resume after repeated presses", seed: series, want: "cid-2"},
		{name: "explicit episode", seed: episode, want: "cid-3"},
		{name: "back", seed: series, back: true},
		{name: "load failed", seed: series, fail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			detail := provider.MediaItem{Ref: series, Title: "Series", VideoDetails: &provider.VideoDetails{
				SegmentKind: provider.VideoParts, Segments: makeSeriesSegments(3), DefaultPartID: "cid-3",
			}}
			sess := &uiSeriesSession{plans: map[string]provider.PlaybackPlan{
				series.ID: {
					ItemID: "video", PartID: tc.want, Duration: 1440, Access: provider.VideoAccessGranted,
					Streams: []provider.PlaybackStream{{Format: provider.PlaybackDirect, Video: provider.PlaybackTrack{
						ContentType: "video/mp4", Resource: provider.PlaybackResource{URLs: []string{"https://example.test/episode.mp4"}},
					}}},
				},
			}}
			if !tc.fail {
				sess.detail = map[string]provider.MediaItem{tc.seed.ID: detail}
			}
			prefs := &epNavPrefsStore{lastParts: map[string]string{":demo:series:ss123": "cid-2"}}
			queue := make(chan func(), 64)
			view, state, drain := setupEpisodeNavEnvWithQueue(t, sess, prefs, "", queue)
			view.SyncEntry()
			waitDrain(t, drain, func() bool { return view.Catalog.Snapshot().Phase == app.CatalogReady })
			page := view.context(state.Location, nil, true, 1920, 1080)
			page.openVideoDetail(provider.MediaItem{Ref: tc.seed, Title: "Summary"})
			tester := ui.NewTester(view.Render, 1920, 1080)
			tester.Frame()
			if !view.videoDetail.loading || state.Focus != videoDetailPlay {
				t.Fatal("expected focus on Play while loading")
			}
			tester.Key(0, ui.KeyEnter)
			if state.Page != app.VideoDetail || view.Playback.Active() {
				t.Fatal("started playback before resolving the episode")
			}
			tester.Key(0, ui.KeyEnter)
			if tc.back {
				tester.Key(0, ui.KeyEscape)
			}
			select {
			case deliver := <-queue:
				deliver()
			case <-time.After(3 * time.Second):
				t.Fatal("missing detail callback")
			}
			waitDrain(t, drain, func() bool { return !view.videoDetail.loading && !view.Playback.State().Loading })
			sess.mu.Lock()
			defer sess.mu.Unlock()
			if tc.back || tc.fail {
				if view.Playback.Active() || len(sess.playCalls) != 0 || view.videoDetail.playAfterLoad != nil ||
					(tc.back && state.Page != app.Home) || (tc.fail && view.videoDetail.failure != provider.Expired) {
					t.Fatalf("pending play survived cancellation: page=%s calls=%v", state.Page, sess.playCalls)
				}
				return
			}
			if len(sess.playCalls) != 1 || sess.playCalls[0].Ref != series || sess.playCalls[0].PartID != tc.want ||
				state.Page != app.Player || view.player.current().partID != tc.want {
				t.Fatalf("expected one request for %q, got %+v", tc.want, sess.playCalls)
			}
		})
	}
}

func TestVideoDetailPendingPlayPreservesSignInAction(t *testing.T) {
	ref := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss123"}
	view, state, drain := setupEpisodeNavEnv(t, &relatedTestSession{}, &epNavPrefsStore{}, "u1")
	page := view.context(state.Location, nil, true, 1920, 1080)
	page.openVideoDetail(provider.MediaItem{Ref: ref, Title: "Series"})
	calls := 0
	view.resumeVideoAfterSignIn(func() { calls++ })
	page.playVideoDetail()
	page.playVideoDetail()
	waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
	if calls != 1 || view.Playback.Active() || view.videoDetail.playAfterLoad != nil {
		t.Fatalf("sign-in actions=%d active=%v", calls, view.Playback.Active())
	}
}

func TestTopShelfCancelsDetailPlayWithoutDiscardingEpisodes(t *testing.T) {
	ref := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss123"}
	item := provider.MediaItem{Ref: ref, Title: "Series", VideoDetails: &provider.VideoDetails{
		SegmentKind: provider.VideoParts, Segments: makeSeriesSegments(2),
	}}
	for _, returnFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("returnFirst=%t", returnFirst), func(t *testing.T) {
			sess := &relatedTestSession{details: map[string]provider.MediaItem{ref.ID: item}}
			prefs := &epNavPrefsStore{lastParts: map[string]string{":demo:series:ss123": "cid-2"}}
			view, state, drain := setupEpisodeNavEnv(t, sess, prefs, "")
			page := view.context(state.Location, nil, true, 1920, 1080)
			page.openVideoDetail(provider.MediaItem{Ref: ref, Title: item.Title})
			tester := ui.NewTester(view.Render, 1920, 1080)
			tester.Frame()
			tester.Key(0, ui.KeyEnter)
			link := topshelf.BuildURL(topshelf.Link{
				Action: topshelf.ActionDetail, EntryID: "removed", Kind: string(provider.Video), ID: "gone",
			})
			if !view.OpenTopShelfURL(link) || state.Page != app.Entries {
				t.Fatal("missing entry did not open the source picker")
			}
			if returnFirst {
				state.Back()
			}
			waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
			if !returnFirst {
				state.SelectEntry(state.CurrentEntry)
			}
			if state.Page != app.VideoDetail || view.Playback.Active() || view.videoDetail.episodeIndex() != 1 {
				t.Fatalf("stale playback or lost selection: page=%s target=%+v", state.Page, view.Playback.State().Target)
			}
			view.Notify()
			tester.Frame()
			tester.Key(0, ui.KeyEnter)
			waitDrain(t, drain, func() bool { return !view.Playback.State().Loading })
			if state.Page != app.Player || view.Playback.State().Target.PartID != "cid-2" || prefs.lastPartReads != 1 {
				t.Fatalf("manual resume: page=%s target=%+v reads=%d", state.Page, view.Playback.State().Target, prefs.lastPartReads)
			}
		})
	}
}

func TestSeriesHeroResolvesEpisodeBeforePlayback(t *testing.T) {
	ref := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss123"}
	for _, tc := range []struct {
		name, owner         string
		sync                bool
		local, remote, want string
		reads               int
	}{
		{"guest", "", true, "cid-2", "cid-1", "cid-2", 1},
		{"sync on", "u1", true, "cid-2", "cid-1", "cid-1", 0},
		{"sync off", "u1", false, "cid-2", "cid-1", "cid-2", 1},
		{"missing local", "u1", false, "deleted", "cid-2", "cid-2", 1},
		{"unavailable remote", "u1", true, "cid-2", "cid-3", "cid-2", 1},
		{"no valid history", "", false, "cid-3", "deleted", "cid-1", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			segments := makeSeriesSegments(3)
			segments[2].Unavailable = true
			item := provider.MediaItem{Ref: ref, Title: "Series", VideoDetails: &provider.VideoDetails{
				SegmentKind: provider.VideoParts, Segments: segments, DefaultPartID: tc.remote,
			}}
			sess := &relatedTestSession{details: map[string]provider.MediaItem{ref.ID: item}}
			prefs := &epNavPrefsStore{
				historySync: map[string]bool{"demo:" + tc.owner: tc.sync},
				lastParts:   map[string]string{tc.owner + ":demo:series:ss123": tc.local},
			}
			view, state, drain := setupEpisodeNavEnv(t, sess, prefs, tc.owner)
			if !state.Navigate(app.Route{Page: app.Series}) {
				t.Fatal("could not open series hub")
			}
			page := view.context(state.Location, nil, true, 1920, 1080)
			page.startDetailPlayback(provider.MediaItem{Ref: ref, Title: item.Title}, nil)
			if state.Page != app.Player || view.Playback.Active() {
				t.Fatal("playback should wait for current episodes")
			}
			waitDrain(t, drain, func() bool { return view.player.metadata == nil && !view.Playback.State().Loading })
			if got := view.Playback.State().Target; got.Ref != ref || got.PartID != tc.want ||
				view.player.current().partID != tc.want || len(view.player.items) != 2 || prefs.lastPartReads != tc.reads {
				t.Fatalf("target=%+v queue=%d current=%q reads=%d, want part=%q reads=%d",
					got, len(view.player.items), view.player.current().partID, prefs.lastPartReads, tc.want, tc.reads)
			}
		})
	}
}

func TestTopShelfSupersedesPendingSeriesPlayback(t *testing.T) {
	series := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss123"}
	video := provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "new"}
	for _, action := range []topshelf.ActionKind{topshelf.ActionDetail, topshelf.ActionPlay} {
		t.Run(string(action), func(t *testing.T) {
			sess := &relatedTestSession{details: map[string]provider.MediaItem{
				series.ID: {Ref: series, Title: "Series", VideoDetails: &provider.VideoDetails{
					SegmentKind: provider.VideoParts, Segments: makeSeriesSegments(2),
				}},
				video.ID: {Ref: video, Title: "New video"},
			}}
			queue := make(chan func(), 64)
			view, state, drain := setupEpisodeNavEnvWithQueue(t, &epNavTestSession{sess}, &epNavPrefsStore{}, "", queue)
			view.SyncEntry()
			waitDrain(t, drain, func() bool { return view.Catalog.Snapshot().Phase == app.CatalogReady })
			if !state.Navigate(app.Route{Page: app.Series}) {
				t.Fatal("could not open series hub")
			}
			page := view.context(state.Location, nil, true, 1920, 1080)
			page.startDetailPlayback(provider.MediaItem{Ref: series, Title: "Series"}, nil)

			// Deliver the old result only after the new route has taken ownership.
			var deliver func()
			select {
			case deliver = <-queue:
			case <-time.After(3 * time.Second):
				t.Fatal("missing series detail callback")
			}
			view.Playback.Suspend()
			if !view.OpenTopShelfURL(topshelf.BuildURL(topshelf.Link{
				Action: action, EntryID: video.EntryID, Kind: string(video.Kind), ID: video.ID,
			})) {
				t.Fatal("top shelf link rejected")
			}
			waitDrain(t, drain, func() bool {
				if action == topshelf.ActionDetail {
					return view.videoDetail.item.Ref == video && !view.videoDetail.loading
				}
				return view.Playback.State().Target.Ref == video && !view.Playback.State().Loading && view.player.metadata == nil
			})
			deliver()
			waitDrain(t, drain, func() bool {
				return !view.videoDetail.loading && view.player.metadata == nil && !view.Playback.State().Loading
			})
			if action == topshelf.ActionDetail {
				if state.Page != app.VideoDetail || view.videoDetail.item.Ref != video || view.Playback.Active() {
					t.Fatalf("stale playback on detail: page=%s target=%+v", state.Page, view.Playback.State().Target)
				}
			} else if state.Page != app.Player || view.Playback.State().Target.Ref != video || view.player.current().item.Ref != video {
				t.Fatalf("replaced top shelf playback: page=%s target=%+v", state.Page, view.Playback.State().Target)
			}
			if !state.Back() || state.Page != app.Home || state.RouteCount(app.Player) != 0 {
				t.Fatalf("unexpected return route after top shelf navigation: %s", state.Page)
			}
		})
	}
}

func TestTopShelfMissingEntryReturnsToSeriesAfterPendingStart(t *testing.T) {
	link := topshelf.BuildURL(topshelf.Link{
		Action: topshelf.ActionDetail, EntryID: "removed", Kind: string(provider.Video), ID: "gone",
	})
	for _, selectCurrent := range []bool{false, true} {
		t.Run(fmt.Sprintf("selectCurrent=%t", selectCurrent), func(t *testing.T) {
			view, state, drain := setupEpisodeNavEnv(t, &relatedTestSession{}, &epNavPrefsStore{}, "")
			if !state.Navigate(app.Route{Page: app.Series}) {
				t.Fatal("could not open series hub")
			}
			state.Focus = seriesHeroPlayFocus
			page := view.context(state.Location, nil, true, 1920, 1080)
			page.startDetailPlayback(provider.MediaItem{
				Ref: provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss123"}, Title: "Series",
			}, nil)
			if state.Page != app.Player || view.player.metadata == nil || view.Playback.Active() {
				t.Fatal("expected pending episode selection")
			}
			if !view.OpenTopShelfURL(link) || state.Page != app.Entries {
				t.Fatal("missing entry did not open the source picker")
			}
			drain()
			if selectCurrent {
				state.SelectEntry(state.CurrentEntry)
			} else {
				state.Back()
			}
			if state.Page != app.Series || state.Focus != seriesHeroPlayFocus ||
				state.RouteCount(app.Player) != 0 || view.player.metadata != nil || view.Playback.Active() {
				t.Fatalf("unexpected return to page=%s focus=%s active=%v", state.Page, state.Focus, view.Playback.Active())
			}
		})
	}
}

func TestSeriesHeroPreservesCollectionPosition(t *testing.T) {
	other := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss1"}
	current := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss2"}
	view := &View{}
	view.player.items = []playbackItem{{item: provider.MediaItem{Ref: current}}}
	view.selectSeriesEpisode(provider.MediaItem{Ref: current, VideoDetails: &provider.VideoDetails{
		SegmentKind: provider.VideoCollection,
		Segments:    []provider.VideoSegment{{Ref: &other, Title: "First"}, {Ref: &current, Title: "Second"}},
	}})
	if !view.player.keepQueue || len(view.player.items) != 2 || view.player.index != 1 || view.player.current().item.Ref != current {
		t.Fatalf("lost current title in collection: index=%d queue=%+v", view.player.index, view.player.items)
	}
}

func TestVideoDetailLongEpisodeNavigationAndFastScroll(t *testing.T) {
	canonicalRef := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss28747"}
	segs := makeSeriesSegments(220)
	item := provider.MediaItem{
		Ref:      canonicalRef,
		Title:    "凡人修仙传",
		Category: "国创",
		VideoDetails: &provider.VideoDetails{
			DefaultPartID: "cid-126",
			SegmentKind:   provider.VideoParts,
			Segments:      segs,
		},
	}
	sess := &relatedTestSession{details: map[string]provider.MediaItem{"ss28747": item}}
	prefs := &epNavPrefsStore{}
	view, state, drain := setupEpisodeNavEnv(t, sess, prefs, "u1")

	page := view.context(state.Location, nil, true, 1920, 1080)
	page.openVideoDetail(provider.MediaItem{Ref: canonicalRef, Title: "凡人修仙传"})
	waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
	if view.videoDetail.part != 125 || view.videoDetail.episodeChunk != 2 {
		t.Fatalf("initial episode/chunk = (%d, %d), want (125, 2)", view.videoDetail.part, view.videoDetail.episodeChunk)
	}

	// Switch to Episodes tab.
	view.videoDetail.tab = videoDetailEpisodes
	state.Focus = videoDetailEpisodes.focusID()
	view.NotifyVideoDetail()
	tester := ui.NewTester(view.Render, 1920, 1080)
	tester.Frame()

	// Down from videoDetailEpisodes lands directly on the active episode (index 125), NOT index 0!
	view.dispatchMove(app.Down)
	tester.Frame()
	if state.Focus != videoSegmentFocus(125) {
		t.Fatalf("Down from videoDetailEpisodes = %q, want %q", state.Focus, videoSegmentFocus(125))
	}

	// Up from row 0 of active chunk (index 100) lands on active chunk pill (chunk 2);
	// Up again returns to videoDetailEpisodes tab.
	state.Focus = videoSegmentFocus(100)
	view.syncFocusSignals(false)
	tester.Frame()
	view.dispatchMove(app.Up)
	tester.Frame()
	if state.Focus != videoDetailEpisodeChunkFocus(2) {
		t.Fatalf("Up from chunk top row = %q, want %q", state.Focus, videoDetailEpisodeChunkFocus(2))
	}
	view.dispatchMove(app.Up)
	tester.Frame()
	if state.Focus != videoDetailEpisodes.focusID() {
		t.Fatalf("Up from range bar = %q, want %q", state.Focus, videoDetailEpisodes.focusID())
	}

	// Switch to chunk 0 (1–50) via bar click and verify Down enters index 0.
	view.videoDetail.episodeChunk = 0
	view.videoDetail.segmentScroll.ScrollTo(0, 0)
	state.Focus = videoDetailEpisodeChunkFocus(0)
	view.NotifyVideoDetail()
	tester.Frame()
	view.dispatchMove(app.Down)
	tester.Frame()
	if state.Focus != videoSegmentFocus(0) {
		t.Fatalf("Down from chunk 0 = %q, want %q", state.Focus, videoSegmentFocus(0))
	}

	// The last row has only two cells. Stay in the first column and reveal it on release.
	tester.KeyPress(0, ui.KeyDown)
	tester.Advance(300 * time.Millisecond)
	tester.KeyRepeat(0, ui.KeyDown)
	for range 90 {
		tester.Frame()
	}
	tester.KeyRelease(0, ui.KeyDown)
	tester.Advance(time.Second)
	row := view.focus.item(state.Focus)
	if state.Focus != videoSegmentFocus(48) || row == nil || row.target.Y < 0 || row.target.Y+row.target.H > 1080 ||
		view.videoDetail.segmentScroll.Y() <= 0 || view.home.hold.key != ui.KeyUnknown {
		t.Fatalf("hold at bottom: focus=%q row=%+v scroll=%v hold=%v", state.Focus, row, view.videoDetail.segmentScroll.Y(), view.home.hold.key)
	}

	// Toggle reverse order -> latest episode (index 219) becomes first item of chunk 0 (220–171)!
	if got := episodeChunkLabel(220, true, 0); got != "220\u2013171" {
		t.Fatalf("reverse chunk 0 label = %q, want 220–171", got)
	}
	view.moveFocus(videoDetailEpisodeOrderFocus, app.Up, true)
	tester.Frame()
	tester.Key(0, ui.KeyEnter)
	tester.Advance(500 * time.Millisecond)
	tester.Key(0, ui.KeyDown)
	if state.Focus != videoSegmentFocus(219) {
		t.Fatalf("Down after reverse toggle = %q, want latest %q", state.Focus, videoSegmentFocus(219))
	}
}

func TestPlayerDrawerLongEpisodesOrderJumpAndFastScroll(t *testing.T) {
	canonicalRef := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss28747"}
	segs := makeSeriesSegments(220)
	item := provider.MediaItem{
		Ref:   canonicalRef,
		Title: "凡人修仙传",
		VideoDetails: &provider.VideoDetails{
			DefaultPartID: "cid-50",
			SegmentKind:   provider.VideoParts,
			Segments:      segs,
		},
	}
	sess := &relatedTestSession{details: map[string]provider.MediaItem{"ss28747": item}}
	prefs := &epNavPrefsStore{}
	view, state, drain := setupEpisodeNavEnv(t, sess, prefs, "u1")

	page := view.context(state.Location, nil, true, 1920, 1080)
	page.openVideoDetail(provider.MediaItem{Ref: canonicalRef, Title: item.Title})
	waitDrain(t, drain, func() bool { return !view.videoDetail.loading })
	tester := ui.NewTester(view.Render, 1920, 1080)
	settle := func() {
		tester.Frame()
		drain()
		tester.Advance(500 * time.Millisecond)
		tester.Frame()
	}
	key := func(k ui.Key) {
		tester.Key(0, k)
		settle()
	}
	ready := func() bool { return !view.Playback.State().Loading && view.player.metadata == nil }
	settle()
	page.selectVideoDetailTab(videoDetailEpisodes, app.Right)
	settle()
	key(ui.KeyDown)
	if state.Focus != videoSegmentFocus(49) {
		t.Fatalf("initial episode focus = %q", state.Focus)
	}
	key(ui.KeyEnter)
	waitDrain(t, drain, ready)
	settle()
	view.player.openPanel(view, playerInfo)
	settle()
	if state.Focus != playerPanelExit || view.focus.item(playerPanelLatest) == nil {
		t.Fatalf("missing episode controls, focus=%q", state.Focus)
	}
	key(ui.KeyRight)
	key(ui.KeyEnter)
	latest, first := view.focus.item(playerEpisodeID(219)), view.focus.item(playerEpisodeID(0))
	if !tester.HasText(view.Assets.Text.Detail.EpisodeOrderDesc) || latest == nil || first == nil ||
		latest.target.Y < 0 || latest.target.Y+latest.target.H > 1080 || latest.target.Y >= first.target.Y {
		t.Fatalf("reversed drawer: latest=%+v first=%+v", latest, first)
	}
	key(ui.KeyDown)
	if state.Focus != playerEpisodeID(219) {
		t.Fatalf("first row in reversed drawer = %q", state.Focus)
	}
	key(ui.KeyEnter)
	waitDrain(t, drain, ready)
	settle()
	if got := view.Playback.State().Target.PartID; got != "cid-220" {
		t.Fatalf("selected part = %q, want cid-220", got)
	}

	for range 3 {
		if state.Page != app.Player {
			break
		}
		view.goBack()
		settle()
	}
	active := view.focus.item(videoSegmentFocus(219))
	if state.Page != app.VideoDetail || state.Focus != videoSegmentFocus(219) || view.videoDetail.episodeChunk != 4 ||
		view.videoDetail.part != 219 || !view.videoDetail.partSet || !view.videoDetail.resumed ||
		active == nil || active.target.Y < 0 || active.target.Y+active.target.H > 1080 {
		t.Fatalf("return from player: page=%s focus=%q chunk=%d active=%+v", state.Page, state.Focus, view.videoDetail.episodeChunk, active)
	}
	for range 8 {
		if state.Focus == videoDetailEpisodes.focusID() {
			break
		}
		key(ui.KeyUp)
	}
	if state.Focus != videoDetailEpisodes.focusID() {
		t.Fatalf("could not reach episodes tab from %q", state.Focus)
	}
	key(ui.KeyDown)
	if state.Focus != videoSegmentFocus(219) {
		t.Fatalf("re-entered episode grid at %q", state.Focus)
	}

	key(ui.KeyEnter)
	waitDrain(t, drain, ready)
	settle()
	view.player.openPanel(view, playerInfo)
	settle()
	key(ui.KeyDown)
	tester.KeyPress(0, ui.KeyDown)
	tester.Advance(300 * time.Millisecond)
	tester.KeyRepeat(0, ui.KeyDown)
	for range 12 {
		tester.Frame()
	}
	tester.KeyRelease(0, ui.KeyDown)
	settle()
	if view.player.panelScroll.Y() <= 0 || view.home.hold.key != ui.KeyUnknown {
		t.Fatalf("drawer hold: scroll=%v key=%v", view.player.panelScroll.Y(), view.home.hold.key)
	}
}

func TestPlayerDrawerHoldStopsBeforeUpcomingEpisodes(t *testing.T) {
	const playable = 32
	ref := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss123"}
	segments := makeSeriesSegments(playable)
	for range 10 {
		segments = append(segments, provider.VideoSegment{Title: "Upcoming", Unavailable: true})
	}
	item := provider.MediaItem{Ref: ref, Title: "Series", VideoDetails: &provider.VideoDetails{
		SegmentKind: provider.VideoParts, Segments: segments,
	}}
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("reverse=%t", reverse), func(t *testing.T) {
			sess := &relatedTestSession{details: map[string]provider.MediaItem{ref.ID: item}}
			view, state, drain := setupEpisodeNavEnv(t, sess, &epNavPrefsStore{}, "u1")
			state.Push(app.Route{Page: app.Player})
			items, index := playbackEpisodes(item, nil, ref, "cid-1", 0, 0)
			view.player = playbackView{items: items, visible: true}
			view.startPlaybackItem(index, nil)
			waitDrain(t, drain, func() bool { return !view.Playback.State().Loading && view.player.metadata == nil })
			view.player.openPanel(view, playerInfo)
			tester := ui.NewTester(view.Render, 1920, 1080)
			tester.Frame()
			last := playable - 1
			if reverse {
				tester.Key(0, ui.KeyRight)
				tester.Key(0, ui.KeyEnter)
				last = 0
			}
			tester.Key(0, ui.KeyDown)
			tester.KeyPress(0, ui.KeyDown)
			tester.Advance(300 * time.Millisecond)
			tester.KeyRepeat(0, ui.KeyDown)
			for frame := range 150 {
				if frame%7 == 6 {
					tester.KeyRepeat(0, ui.KeyDown)
				} else {
					tester.Frame()
				}
			}
			check := func() {
				t.Helper()
				row := view.focus.item(state.Focus)
				if state.Focus != playerEpisodeID(last) || row == nil || row.target.H <= 0 ||
					row.target.Y < 0 || row.target.Y+row.target.H > 1080 {
					t.Fatalf("expected visible episode %d, focus=%s row=%+v", last+1, state.Focus, row)
				}
			}
			check()
			tester.KeyRelease(0, ui.KeyDown)
			tester.Advance(time.Second)
			check()
			tester.Key(0, ui.KeyEnter)
			if got := view.Playback.State().Target.PartID; got != segments[last].PartID {
				t.Fatalf("played %q, want %q", got, segments[last].PartID)
			}
		})
	}
}

func TestRetainedQueueEpisodeHydration(t *testing.T) {
	canonicalRef := provider.MediaRef{EntryID: "demo", Kind: provider.Series, ID: "ss28747"}
	segs := makeSeriesSegments(220)
	sess := &relatedTestSession{details: make(map[string]provider.MediaItem)}
	view, state, drain := setupEpisodeNavEnv(t, sess, &epNavPrefsStore{}, "u1")
	state.Push(app.Route{Page: app.Player})

	// Retained queue (keepQueue=true, e.g. Watch Later) hydrating Episode -> canonical Series must
	// preserve the resolved/default partID, or keep the Episode ref when no partID is known.
	epRefA := provider.MediaRef{EntryID: "demo", Kind: provider.Episode, ID: "ep3854830"}
	epRefB := provider.MediaRef{EntryID: "demo", Kind: provider.Episode, ID: "ep9999999"}
	otherRef := provider.MediaRef{EntryID: "demo", Kind: provider.Video, ID: "BV1other"}
	sess.details["ep3854830"] = provider.MediaItem{
		Ref:   canonicalRef,
		Title: "凡人修仙传",
		VideoDetails: &provider.VideoDetails{
			SegmentKind:   provider.VideoParts,
			DefaultPartID: "cid-206",
			Segments:      segs,
		},
	}
	sess.details["ep9999999"] = provider.MediaItem{
		Ref:   canonicalRef,
		Title: "凡人修仙传",
		VideoDetails: &provider.VideoDetails{
			SegmentKind: provider.VideoParts,
			Segments:    segs,
		},
	}
	sess.details["BV1other"] = provider.MediaItem{Ref: otherRef, Title: "其他视频"}

	view.player = playbackView{
		keepQueue: true,
		items: []playbackItem{
			{item: provider.MediaItem{Ref: epRefA, Title: "第206话"}},
			{item: provider.MediaItem{Ref: epRefB, Title: "无Part集"}},
			{item: provider.MediaItem{Ref: otherRef, Title: "其他视频"}},
		},
	}
	view.startPlaybackItem(0, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading && view.player.metadata == nil })
	if view.player.items[0].item.Ref != canonicalRef || view.player.items[0].partID != "cid-206" {
		t.Fatalf("retained queue episode hydration lost partID: ref=%+v partID=%q",
			view.player.items[0].item.Ref, view.player.items[0].partID)
	}
	view.startPlaybackItem(1, nil)
	waitDrain(t, drain, func() bool { return !view.Playback.State().Loading && view.player.metadata == nil })
	if view.player.items[1].item.Ref != epRefB || view.player.items[1].partID != "" {
		t.Fatalf("retained queue episode without partID must keep Episode ref: ref=%+v partID=%q",
			view.player.items[1].item.Ref, view.player.items[1].partID)
	}
}
