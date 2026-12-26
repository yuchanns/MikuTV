package tvui

import (
	"bytes"
	"image/jpeg"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/player"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	nowPlayingDriftThreshold       = 2.0
	nowPlayingPausedDriftThreshold = 0.5
	backgroundAudioPoll            = 220 * time.Millisecond
)

type nowPlayingSyncKey struct {
	active      bool
	audioOnly   bool
	live        bool
	canSeek     bool
	canNext     bool
	canPrevious bool
	revision    uint64
	title       string
	artist      string
	album       string
	playing     bool
	rate        float64
	defaultRate float64
	duration    int64
	art         *app.CatalogArtwork
	hasArt      bool
}

func (v *View) canContinueAudioInBackground() bool {
	if v == nil || v.Playback == nil || !v.Playback.Active() || len(v.player.items) == 0 {
		return false
	}
	state := v.Playback.State()
	if !state.AudioOnly || isLivePlayback(state, v.player.current()) {
		return false
	}
	if state.Failure != "" || state.Clock.Ended || state.PreviewPending ||
		state.Resolution.Plan.Access == provider.VideoAccessRestricted {
		return false
	}
	return true
}

// HasBackgroundAudio reports whether pure-audio playback is continuing in the
// background while the user browses non-player pages.
func (v *View) HasBackgroundAudio() bool {
	if v == nil || v.State == nil || v.Playback == nil || !v.Playback.Active() || !v.player.background {
		return false
	}
	if v.State.Page == app.Player {
		return false
	}
	for _, location := range v.State.Layers() {
		if location.Page == app.Player {
			return false
		}
	}
	if len(v.player.items) == 0 {
		return false
	}
	state := v.Playback.State()
	if isLivePlayback(state, v.player.current()) {
		return false
	}
	return state.AudioOnly || state.Loading || state.Switching
}

// ResumeBackgroundAudio returns to the fullscreen Player route without
// interrupting or re-resolving the live background audio session.
func (v *View) ResumeBackgroundAudio() bool {
	if !v.HasBackgroundAudio() {
		return false
	}
	origin := v.State.Location
	if !v.State.Push(app.Route{Page: app.Player}) {
		return false
	}
	s := &v.player
	s.origin = origin
	s.background = false
	s.visible = true
	s.hideAt = time.Time{}
	s.panel = ""
	s.controlFocus = ""
	v.State.Focus, v.reveal = playerToggle, true
	v.Playback.SetFullscreen(true)
	return true
}

func (v *View) backgroundAudioPlayPauseAllowed() bool {
	if v.search.editing || v.pluginsUI.editing || v.pluginsUI.repo.editing ||
		v.danmakuUI.draft.editing || v.privateUI.draft.editing {
		return false
	}
	switch v.State.Page {
	case app.VideoCommentCompose, app.PrivateMessageCompose, favoriteFolderDialog,
		app.DanmakuRuleEditor, app.PluginRepoInput, app.SignInCredentials:
		return false
	}
	return true
}

func (v *View) hasBackgroundPlaybackSession() bool {
	if v == nil || v.State == nil || v.Playback == nil || !v.Playback.Active() || !v.player.background {
		return false
	}
	if v.State.Page == app.Player {
		return false
	}
	for _, location := range v.State.Layers() {
		if location.Page == app.Player {
			return false
		}
	}
	return true
}

func (v *View) tickBackgroundAudio() {
	c := ui.Current()
	if !v.hasBackgroundPlaybackSession() {
		return
	}
	now := c.Now()
	s := &v.player
	v.Playback.Tick(now)
	state := v.Playback.State()
	if !v.Playback.Active() {
		return
	}
	if len(s.items) == 0 || isLivePlayback(state, s.current()) ||
		(!state.Loading && !state.Switching && (!state.AudioOnly || state.Failure != "")) {
		v.closePlayback()
		return
	}
	state = v.advancePlaybackQueue(state, false)
	s.updatePlan(v, state)
	if cover := s.current().item.CoverURL; cover != "" && v.Catalog != nil {
		v.Catalog.PrepareArtwork([]string{cover})
	}
	v.syncNowPlaying(now)
	v.syncPlaybackSignals()
}

func (v *View) canPublishNowPlaying(state app.PlaybackState) bool {
	if v == nil || v.Playback == nil || !v.Playback.Active() {
		return false
	}
	if state.Failure != "" || state.LiveEnded || state.PreviewPending || playbackPreviewEnded(state) ||
		state.Resolution.Plan.Access == provider.VideoAccessRestricted {
		return false
	}
	if v.Playback.HasMedia() {
		return true
	}
	return v.player.nowPlayingKey.active && (state.Loading || state.Switching)
}

func (v *View) canControlNowPlayingMedia(state app.PlaybackState) bool {
	return v != nil && v.Playback != nil && v.Playback.HasMedia() && v.canPublishNowPlaying(state)
}

func (v *View) syncNowPlaying(now time.Time) {
	if v == nil || v.Playback == nil || !v.Playback.Active() {
		return
	}
	s := &v.player
	state := v.Playback.State()
	item := s.current()
	if !v.canPublishNowPlaying(state) {
		if s.nowPlayingKey.active {
			s.nowPlayingKey = nowPlayingSyncKey{}
			v.Playback.SetNowPlaying(player.NowPlayingInfo{Active: false})
		}
		return
	}
	live := isLivePlayback(state, item)
	title := strings.TrimSpace(item.item.Title)
	artist := ""
	if item.item.Creator != nil {
		artist = strings.TrimSpace(item.item.Creator.Name)
	}
	album := strings.TrimSpace(item.item.Category)

	var art *app.CatalogArtwork
	if v.Catalog != nil && item.item.CoverURL != "" {
		art = v.Catalog.Artwork(item.item.CoverURL)
	}
	if art != s.nowPlayingArt {
		s.nowPlayingArt = art
		s.nowPlayingArtJPG = nil
		if art != nil && art.Image != nil {
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, art.Image, &jpeg.Options{Quality: 82}); err == nil {
				s.nowPlayingArtJPG = buf.Bytes()
			}
		}
	}

	rate := v.Playback.EffectiveRate()
	if state.Loading || !v.Playback.HasMedia() || state.Clock.Buffering || state.Clock.Ended {
		rate = 0
	}
	defaultRate := v.Playback.Rate()
	if live || defaultRate <= 0 {
		defaultRate = 1
	}
	mode := v.playbackLoopMode()
	_, canNext := s.stepIndex(1, mode)
	_, canPrev := s.stepIndex(-1, mode)
	if live {
		canNext, canPrev = false, false
	}
	canSeek := !live && v.Playback.HasMedia() && state.Duration > 0
	duration := state.Duration
	elapsed := state.Position
	if live {
		duration, elapsed = 0, 0
	}
	key := nowPlayingSyncKey{
		active:      true,
		audioOnly:   state.AudioOnly,
		live:        live,
		canSeek:     canSeek,
		canNext:     canNext,
		canPrevious: canPrev,
		revision:    state.Revision,
		title:       title,
		artist:      artist,
		album:       album,
		playing:     state.Playing,
		rate:        rate,
		defaultRate: defaultRate,
		duration:    int64(duration),
		art:         art,
		hasArt:      len(s.nowPlayingArtJPG) > 0,
	}
	drifted := false
	if !live {
		expectedPos := s.nowPlayingPos
		if s.nowPlayingKey.rate > 0 && !s.nowPlayingAt.IsZero() && now.After(s.nowPlayingAt) {
			expectedPos += now.Sub(s.nowPlayingAt).Seconds() * s.nowPlayingKey.rate
		}
		driftLimit := nowPlayingDriftThreshold
		if rate == 0 {
			driftLimit = nowPlayingPausedDriftThreshold
		}
		drifted = math.Abs(elapsed-expectedPos) >= driftLimit
	}
	if key == s.nowPlayingKey && !drifted && !s.nowPlayingAt.IsZero() {
		return
	}
	s.nowPlayingKey = key
	s.nowPlayingAt = now
	s.nowPlayingPos = elapsed
	v.Playback.SetNowPlaying(player.NowPlayingInfo{
		Active:      true,
		AudioOnly:   state.AudioOnly,
		Live:        live,
		CanSeek:     canSeek,
		CanNext:     canNext,
		CanPrevious: canPrev,
		Title:       title,
		Artist:      artist,
		Album:       album,
		Duration:    duration,
		Elapsed:     elapsed,
		Rate:        rate,
		DefaultRate: defaultRate,
		Artwork:     s.nowPlayingArtJPG,
	})
}

// RemoteHandlers builds tvOS MPRemoteCommandCenter callbacks that safely
// dispatch playback actions onto the UI main thread.
func (v *View) RemoteHandlers(post func(func()), invalidate func()) player.RemoteHandlers {
	run := func(fn func()) {
		exec := func() {
			fn()
			if invalidate != nil {
				invalidate()
			}
		}
		if post != nil {
			post(exec)
		} else {
			exec()
		}
	}
	clearInteractiveHUD := func(keepTrickPos bool, resetTrickRate bool) {
		s := &v.player
		if s.trick.active() {
			wasScanning := s.trick.scanning()
			targetPos := s.trick.position
			s.trick.reset()
			if keepTrickPos && wasScanning && v.Playback != nil && v.Playback.Active() {
				state := v.Playback.State()
				if math.Abs(targetPos-state.Position) > 0.25 || state.Clock.Seeking {
					v.Playback.Seek(targetPos)
				}
			}
		}
		if resetTrickRate && v.Playback != nil && v.Playback.TrickRate() != 0 {
			v.Playback.SetTrickRate(0)
		}
		s.trick.clearFeedback()
		s.trick.clearScrubTap()
		s.scrubbing = false
		s.scrubWasPlaying = false
		if s.selectingChapter {
			s.selectingChapter = false
			if !s.background && v.State != nil && v.State.Page == app.Player && s.visible {
				v.State.Focus, v.reveal = playerTimeline, true
			}
		}
		if s.visible {
			s.hideAt = time.Time{}
		}
	}
	remoteResumeIntent := func() bool {
		s := &v.player
		if s.trick.active() {
			return s.trick.wasPlaying
		}
		if s.scrubbing {
			return s.scrubWasPlaying
		}
		return false
	}
	return player.RemoteHandlers{
		Play: func() {
			run(func() {
				if v.Playback != nil && v.canControlNowPlayingMedia(v.Playback.State()) {
					wasTrick := v.player.trick.active() || v.Playback.TrickRate() != 0
					if wasTrick || !v.Playback.State().Playing {
						clearInteractiveHUD(true, true)
						if !v.Playback.State().Playing {
							v.Playback.Toggle()
						}
						v.syncNowPlaying(time.Now())
					}
				}
			})
		},
		Pause: func() {
			run(func() {
				if v.Playback != nil && v.canControlNowPlayingMedia(v.Playback.State()) {
					wasTrick := v.player.trick.active() || v.Playback.TrickRate() != 0
					if wasTrick || v.player.scrubbing || v.Playback.State().Playing {
						if v.Playback.State().Playing {
							clearInteractiveHUD(true, false)
							v.Playback.Toggle()
						} else {
							clearInteractiveHUD(true, true)
						}
						v.syncNowPlaying(time.Now())
					}
				}
			})
		},
		Toggle: func() {
			run(func() {
				if v.Playback != nil && v.canControlNowPlayingMedia(v.Playback.State()) {
					wasTrick := v.player.trick.active() || v.Playback.TrickRate() != 0
					clearInteractiveHUD(true, true)
					if wasTrick {
						if !v.Playback.State().Playing {
							v.Playback.Toggle()
						}
					} else {
						v.Playback.Toggle()
					}
					v.syncNowPlaying(time.Now())
				}
			})
		},
		Next: func() {
			run(func() {
				if v.Playback != nil && v.canPublishNowPlaying(v.Playback.State()) && !isLivePlayback(v.Playback.State(), v.player.current()) {
					if v.stepPlayback(1, false) {
						v.syncNowPlaying(time.Now())
					}
				}
			})
		},
		Previous: func() {
			run(func() {
				if v.Playback != nil && v.canPublishNowPlaying(v.Playback.State()) && !isLivePlayback(v.Playback.State(), v.player.current()) {
					if v.stepPlayback(-1, false) {
						v.syncNowPlaying(time.Now())
					}
				}
			})
		},
		Seek: func(seconds float64) {
			if math.IsNaN(seconds) || math.IsInf(seconds, 0) {
				return
			}
			run(func() {
				if v.Playback != nil && v.canControlNowPlayingMedia(v.Playback.State()) && !isLivePlayback(v.Playback.State(), v.player.current()) {
					resumeAfter := remoteResumeIntent()
					clearInteractiveHUD(false, true)
					v.Playback.Seek(seconds)
					if resumeAfter && !v.Playback.State().Playing {
						v.Playback.Toggle()
					}
					v.syncNowPlaying(time.Now())
				}
			})
		},
		Skip: func(delta float64) {
			if math.IsNaN(delta) || math.IsInf(delta, 0) {
				return
			}
			run(func() {
				if v.Playback != nil && v.canControlNowPlayingMedia(v.Playback.State()) && !isLivePlayback(v.Playback.State(), v.player.current()) {
					resumeAfter := remoteResumeIntent()
					scanning := v.player.trick.active() && v.player.trick.scanning()
					scanPos := v.player.trick.position
					clearInteractiveHUD(false, true)
					if scanning {
						v.Playback.Seek(scanPos + delta)
					} else {
						v.Playback.Skip(delta)
					}
					if resumeAfter && !v.Playback.State().Playing {
						v.Playback.Toggle()
					}
					v.syncNowPlaying(time.Now())
				}
			})
		},
	}
}
