package tvui

import (
	"context"
	"fmt"
	"hash/fnv"
	"image"
	"image/draw"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/player"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	danmakuMovingTime     = 8.0
	danmakuStaticTime     = 4.5
	danmakuMaxScrollLanes = 14
	danmakuMaxStaticLanes = 4
)

type scheduledDanmaku struct {
	key   uint64
	text  string
	mode  provider.DanmakuMode
	start float64
	end   float64
	lane  int
	width float32
}

type danmakuNodeKey struct {
	id uint64
}

type playbackContent struct {
	subtitle               string
	subtitleChosen         bool
	subtitleQuery          context.CancelFunc
	cues                   []provider.SubtitleCue
	pgsTrack               *player.PGSTrack
	pgsCueIndex            int
	pgsFrame               player.PGSFrame
	pgsBitmap              *ui.Bitmap
	danmakuQuery           context.CancelFunc
	danmakuSegment         int
	danmakuRetry           time.Time
	danmaku                []provider.Danmaku
	danmakuGen             uint64
	danmakuSchedule        []scheduledDanmaku
	danmakuScheduleGen     uint64
	danmakuScheduleRules   uint64
	danmakuScheduleDensity int
	danmakuScheduleArea    app.DanmakuArea
	danmakuScheduleSize    app.DanmakuFontSize
	danmakuScheduleWidth   int
	danmakuClockAt         time.Time
	danmakuClockPos        float64
	danmakuClockRev        uint64
	danmakuStatus          provider.ErrorCode
	draft                  *danmakuDraft
	chooser                *playerFavoriteChooser
	message                string
	messageUntil           time.Time
	requestQuality         string
	resumeQuality          bool
	thumbIndex             int
	thumbScene             *app.CatalogArtwork
	thumbBitmap            *ui.Bitmap
	afterLogin             func()
}

func danmakuFontMetrics(size app.DanmakuFontSize) (fontSize float32, stride float32) {
	if size == app.DanmakuFontLarge {
		return 36, 52
	}
	return 28, 41
}

func danmakuLaneBounds(area app.DanmakuArea, size app.DanmakuFontSize) (scrollMax, topMax, bottomMax int) {
	large := size == app.DanmakuFontLarge
	switch area {
	case app.DanmakuAreaTop:
		if large {
			return 3, 2, 0
		}
		return 4, 2, 0
	case app.DanmakuAreaFull:
		if large {
			return 11, 3, 3
		}
		return danmakuMaxScrollLanes, danmakuMaxStaticLanes, danmakuMaxStaticLanes
	default: // upper half
		if large {
			return 7, 2, 0
		}
		return 9, 3, 0
	}
}

func (s *playbackContent) clearSubtitle() {
	if s.subtitleQuery != nil {
		s.subtitleQuery()
	}
	if s.pgsTrack != nil {
		s.pgsTrack.Close()
	}
	s.subtitle, s.cues, s.subtitleQuery = "", nil, nil
	s.pgsTrack, s.pgsCueIndex, s.pgsFrame, s.pgsBitmap = nil, -1, player.PGSFrame{}, nil
}

func (s *playbackContent) clearTracks() {
	s.clearSubtitle()
	s.subtitleChosen = false
	if s.danmakuQuery != nil {
		s.danmakuQuery()
	}
	s.danmakuQuery, s.danmaku, s.danmakuSegment = nil, nil, 0
	s.danmakuGen++
	s.danmakuSchedule = nil
	s.danmakuClockAt, s.danmakuClockPos, s.danmakuClockRev = time.Time{}, 0, 0
	s.danmakuRetry, s.danmakuStatus = time.Time{}, ""
	s.thumbBitmap, s.thumbScene = nil, nil
}

func (s *playbackContent) close() {
	s.clearTracks()
	if s.draft != nil && s.draft.cancel != nil {
		s.draft.cancel()
	}
	s.closeChooser()
}

func (s *playbackContent) notice(text string) {
	s.message, s.messageUntil = text, time.Now().Add(2600*time.Millisecond)
}

func (s *playbackContent) danmakuPosition(now time.Time, state app.PlaybackState, rate float64) float64 {
	if !state.Playing || state.Clock.Buffering || state.Clock.Ended || !state.Clock.HasFrame || rate <= 0 {
		s.danmakuClockAt = time.Time{}
		s.danmakuClockPos = state.Position
		s.danmakuClockRev = state.Revision
		return state.Position
	}
	if s.danmakuClockAt.IsZero() || s.danmakuClockRev != state.Revision {
		s.danmakuClockAt = now
		s.danmakuClockPos = state.Position
		s.danmakuClockRev = state.Revision
		return state.Position
	}
	dt := now.Sub(s.danmakuClockAt).Seconds()
	s.danmakuClockAt = now
	if dt < 0 || dt > 0.25 {
		s.danmakuClockPos = state.Position
		return state.Position
	}
	predicted := s.danmakuClockPos + dt*rate
	drift := state.Position - predicted
	if math.Abs(drift) > 0.12 {
		predicted = state.Position
	} else {
		predicted += drift * 0.10
	}
	s.danmakuClockPos = predicted
	return predicted
}

func (s *playbackContent) ensureDanmakuSchedule(display app.DanmakuDisplay, rules []provider.DanmakuRule, rulesRev uint64, viewportWidth float32) []scheduledDanmaku {
	widthKey := int(math.Round(float64(viewportWidth)))
	if s.danmakuScheduleGen == s.danmakuGen &&
		s.danmakuScheduleRules == rulesRev &&
		s.danmakuScheduleDensity == display.Density &&
		s.danmakuScheduleArea == display.Area &&
		s.danmakuScheduleSize == display.FontSize &&
		s.danmakuScheduleWidth == widthKey {
		return s.danmakuSchedule
	}
	s.danmakuSchedule = scheduleDanmakuWithOptions(s.danmaku, display, rules, viewportWidth)
	s.danmakuScheduleGen = s.danmakuGen
	s.danmakuScheduleRules = rulesRev
	s.danmakuScheduleDensity = display.Density
	s.danmakuScheduleArea = display.Area
	s.danmakuScheduleSize = display.FontSize
	s.danmakuScheduleWidth = widthKey
	return s.danmakuSchedule
}

func (s *playbackContent) hasActiveDanmaku(pos, lookahead float64, display app.DanmakuDisplay, rules []provider.DanmakuRule, rulesRev uint64, viewportWidth float32) bool {
	schedule := s.ensureDanmakuSchedule(display, rules, rulesRev, viewportWidth)
	if len(schedule) == 0 {
		return false
	}
	first := sort.Search(len(schedule), func(i int) bool { return schedule[i].start > pos-danmakuMovingTime })
	for i := first; i < len(schedule); i++ {
		item := schedule[i]
		if item.start > pos+lookahead {
			break
		}
		if item.mode == provider.DanmakuScroll && pos < item.end {
			return true
		}
	}
	return false
}

func (s *playbackContent) needsAnimationFrame(v *View, state app.PlaybackState, now time.Time, viewportWidth float32) bool {
	snap := v.DanmakuRules.Snapshot()
	display := snap.Display
	entry, _ := v.State.Current()
	if state.Resolution.Plan.Live || state.Target.Ref.Kind == provider.Live ||
		!display.Show || !entry.Capabilities.Has(provider.ReadDanmaku) ||
		state.Target.PartID == "" || !state.Clock.HasFrame || state.Clock.Ended || state.Failure != "" {
		return false
	}
	v.DanmakuRules.EnsureSynced()
	s.loadDanmaku(v, state)
	if !state.Playing || state.Clock.Buffering || len(s.danmaku) == 0 {
		return false
	}
	pos := state.Position
	if !s.danmakuClockAt.IsZero() && s.danmakuClockRev == state.Revision {
		pos = s.danmakuClockPos
	}
	return s.hasActiveDanmaku(pos, 0.25, display, snap.Rules, snap.Revision, viewportWidth)
}

func (s *playbackContent) refresh(v *View, state app.PlaybackState) time.Duration {
	display := v.danmakuDisplay()
	entry, _ := v.State.Current()
	live := state.Resolution.Plan.Live || state.Target.Ref.Kind == provider.Live
	if !live && display.Show && entry.Capabilities.Has(provider.ReadDanmaku) &&
		state.Target.PartID != "" && state.Clock.HasFrame && !state.Clock.Ended {
		v.DanmakuRules.EnsureSynced()
		s.loadDanmaku(v, state)
	}
	if s.pgsTrack != nil && state.Playing {
		return 80 * time.Millisecond
	}
	if state.Playing || state.Loading || state.Switching || s.subtitle != "" {
		return 160 * time.Millisecond
	}
	return 500 * time.Millisecond
}

func (s *playbackContent) loadDanmaku(v *View, state app.PlaybackState) {
	segSeconds := state.Resolution.Plan.DanmakuSegmentSeconds
	segment := 1
	if segSeconds > 0 {
		segment = int(state.Position/float64(segSeconds)) + 1
	}
	if s.danmakuSegment == segment && (s.danmakuQuery != nil || s.danmakuStatus == "" || time.Now().Before(s.danmakuRetry)) {
		return
	}
	if s.danmakuQuery != nil {
		s.danmakuQuery()
	}
	previousSegment := s.danmakuSegment
	s.danmakuSegment, s.danmakuStatus = segment, ""
	query := provider.DanmakuQuery{PlaybackTarget: state.Target, ItemID: state.Resolution.Plan.ItemID, Segment: segment}
	s.danmakuQuery = v.Catalog.ReadPlaybackDanmaku(query, func(items []provider.Danmaku, err error) {
		s.danmakuQuery = nil
		if err != nil {
			s.danmakuStatus, s.danmakuRetry = provider.CodeOf(err), time.Now().Add(20*time.Second)
			v.NotifyPlayback()
			return
		}
		if segSeconds > 0 && segment == previousSegment+1 && len(s.danmaku) > 0 {
			boundary := float64((segment - 1) * segSeconds)
			cutoff := boundary - danmakuMovingTime
			var tail []provider.Danmaku
			for _, old := range s.danmaku {
				if old.Seconds >= cutoff && old.Seconds < boundary {
					tail = append(tail, old)
				}
			}
			if len(tail) > 0 {
				items = append(tail, items...)
			}
		}
		slices.SortStableFunc(items, func(a, b provider.Danmaku) int {
			switch {
			case a.Seconds < b.Seconds:
				return -1
			case a.Seconds > b.Seconds:
				return 1
			default:
				return 0
			}
		})
		s.danmaku = items
		s.danmakuGen++
		v.NotifyPlaybackText()
	})
}

func (s *playbackContent) setSubtitle(v *View, track provider.PlaybackTrack) {
	s.clearSubtitle()
	s.subtitle = track.ID
	if track.ID == "" {
		return
	}
	if player.IsPGSTrack(track) && len(track.Resource.URLs) > 0 && v.Playback != nil {
		targetID := track.ID
		s.subtitleQuery = v.Playback.OpenPGSSubtitle(track, func(pgs *player.PGSTrack, err error) {
			s.subtitleQuery = nil
			if s.subtitle != targetID {
				if pgs != nil {
					pgs.Close()
				}
				return
			}
			if err != nil || pgs == nil {
				s.subtitle = ""
				s.notice(v.Assets.Text.Playback.SubtitleFailed)
				v.NotifyPlayback()
				return
			}
			s.pgsTrack = pgs
			s.pgsCueIndex = -1
			s.pgsBitmap = nil
			v.NotifyPlayback()
		})
		return
	}
	query := provider.PlaybackSubtitleQuery{PlaybackTarget: v.Playback.State().Target, Track: track}
	s.subtitleQuery = v.Catalog.ReadPlaybackSubtitles(query, func(cues []provider.SubtitleCue, err error) {
		s.subtitleQuery = nil
		if err != nil {
			s.subtitle = ""
			s.notice(v.Assets.Text.Playback.SubtitleFailed)
			v.NotifyPlayback()
			return
		}
		s.cues = cues
		v.NotifyPlayback()
	})
}

func (s *playbackContent) pgsOverlay(position float64) (*ui.Bitmap, player.PGSFrame, bool) {
	if s.pgsTrack == nil {
		return nil, player.PGSFrame{}, false
	}
	frame, ok := s.pgsTrack.FrameAt(position)
	if !ok || frame.Image == nil {
		s.pgsCueIndex = -1
		s.pgsBitmap = nil
		return nil, player.PGSFrame{}, false
	}
	if frame.CueIndex != s.pgsCueIndex || s.pgsBitmap == nil {
		s.pgsCueIndex = frame.CueIndex
		s.pgsFrame = frame
		s.pgsBitmap = ui.NewBitmap(frame.Image)
	}
	return s.pgsBitmap, s.pgsFrame, true
}

func playbackThumbnailTile(sheet *provider.PlaybackThumbnails, seconds float64) (int, string) {
	if sheet == nil || len(sheet.Times) == 0 || len(sheet.Images) == 0 {
		return 0, ""
	}
	index := max(0, sort.Search(len(sheet.Times), func(i int) bool { return sheet.Times[i] > seconds })-1)
	perImage := sheet.Columns * sheet.Rows
	if perImage == 0 || index/perImage >= len(sheet.Images) {
		return 0, ""
	}
	return index, sheet.Images[index/perImage]
}

func (s *playbackContent) thumbnail(v *View, seconds float64) *ui.Bitmap {
	sheet := v.Playback.State().Resolution.Plan.Thumbnails
	index, location := playbackThumbnailTile(sheet, seconds)
	if location == "" {
		return nil
	}
	art := v.Catalog.Artwork(location)
	if art == nil || art.Image == nil {
		return nil
	}
	if index == s.thumbIndex && art == s.thumbScene {
		return s.thumbBitmap
	}
	tile := index % (sheet.Columns * sheet.Rows)
	x, y := tile%sheet.Columns*sheet.Width, tile/sheet.Columns*sheet.Height
	area := image.Rect(x, y, x+sheet.Width, y+sheet.Height).Add(art.Image.Bounds().Min)
	if !area.In(art.Image.Bounds()) {
		return nil
	}
	result := image.NewRGBA(image.Rect(0, 0, sheet.Width, sheet.Height))
	draw.Draw(result, result.Bounds(), art.Image, area.Min, draw.Src)
	s.thumbIndex, s.thumbScene, s.thumbBitmap = index, art, ui.NewBitmap(result)
	return s.thumbBitmap
}

func (p *PageContext) playbackTextLayers(state app.PlaybackState) {
	c := ui.Current()
	v, s, colors := p.host, &p.host.player, p.Theme.Colors
	if state.Clock.HasFrame && !state.Clock.Ended && state.Failure == "" {
		if v.danmakuDisplay().Show {
			p.drawDanmaku(state)
		}
		if !state.AudioOnly {
			if bmp, frame, ok := s.content.pgsOverlay(state.Position); ok && frame.VideoWidth > 0 && frame.VideoHeight > 0 {
				sx := p.Width / float32(frame.VideoWidth)
				sy := p.Height / float32(frame.VideoHeight)
				scale := min(sx, sy)
				offsetX := (p.Width - float32(frame.VideoWidth)*scale) * 0.5
				offsetY := (p.Height - float32(frame.VideoHeight)*scale) * 0.5
				left := offsetX + float32(frame.X)*scale
				top := offsetY + float32(frame.Y)*scale
				w := float32(frame.Image.Bounds().Dx()) * scale
				h := float32(frame.Image.Bounds().Dy()) * scale
				// Reposition bottom-aligned PGS subtitles to top band while related grid is open,
				// or lift them above the playback HUD when visible.
				if s.relatedOpen && top > p.Height*0.45 {
					top = max(offsetY, 96)
				} else {
					hudReserve := float32(0)
					if s.visible {
						hudReserve = 196
						if s.canShowRelatedTray(p.host, state, isLivePlayback(state, s.current())) {
							hudReserve = peekHUDReserve
						}
					} else if s.trick.hudVisible(c.Now()) {
						hudReserve = 152
					}
					if hudReserve > 0 && top+h > p.Height-hudReserve && top > p.Height*0.5 {
						top = max(offsetY, p.Height-hudReserve-h)
					}
				}
				ui.Image(bmp).Fit(ui.Contain).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(left), mygostyle.Top(top), mygostyle.Width(w), mygostyle.Height(h))
			}
			for _, cue := range s.content.cues {
				if cue.Start > state.Position {
					break
				}
				if cue.End <= state.Position {
					continue
				}
				if s.relatedOpen {
					ui.Column().Key("player-subtitle-top").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(p.Width*0.17), mygostyle.Right(p.Width*0.17), mygostyle.Top(96), mygostyle.Align(mygostyle.Center)).Children(func() {
						ui.Text(cue.Text).Style(mygostyle.Padding(6, 12), mygostyle.Radius(5), mygostyle.FontSize(30), mygostyle.FontWeight(550), mygostyle.TextColor(paint(colors.Playback.Subtitle)), mygostyle.Background(withAlpha(colors.Playback.SubtitleOutline, 0xc0)))
					})
					break
				}
				bottom := float32(73)
				if s.visible {
					bottom = 212
					if s.canShowRelatedTray(p.host, state, isLivePlayback(state, s.current())) {
						bottom = peekHUDReserve
					}
				} else if s.trick.hudVisible(c.Now()) {
					bottom = 168
				}
				ui.Column().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(p.Width*0.17), mygostyle.Right(p.Width*0.17), mygostyle.Bottom(bottom), mygostyle.Align(mygostyle.Center)).Children(func() {
					ui.Text(cue.Text).Style(mygostyle.Padding(6, 12), mygostyle.Radius(5), mygostyle.FontSize(30), mygostyle.FontWeight(550), mygostyle.TextColor(paint(colors.Playback.Subtitle)), mygostyle.Background(withAlpha(colors.Playback.SubtitleOutline, 0xc0)))
				})
				break
			}
		}
	}
	message, expiry := s.content.message, s.content.messageUntil
	if s.discussion.feedback.text != "" {
		message, expiry = s.discussion.feedback.text, c.Now().Add(2500*time.Millisecond)
		s.content.message, s.content.messageUntil = message, expiry
		s.discussion.feedback = videoDetailFeedback{}
	}
	p.playbackToast(message, expiry)
}

func estimateDanmakuWidthScaled(text string, size app.DanmakuFontSize) float32 {
	scale := float32(1)
	if size == app.DanmakuFontLarge {
		scale = 36.0 / 28.0
	}
	var width float32
	for _, r := range text {
		switch {
		case r > 0x7f || unicode.Is(unicode.Han, r):
			width += 30 * scale
		case r >= 'A' && r <= 'Z':
			width += 20 * scale
		case strings.ContainsRune("iIl1!.,;:'| ", r):
			width += 11 * scale
		default:
			width += 17 * scale
		}
	}
	return max(36, width+28)
}

func danmakuItemKey(item provider.Danmaku, ordinal int) uint64 {
	h := fnv.New64a()
	ms := int64(math.Round(item.Seconds * 1000))
	var buf [16]byte
	for i := range 8 {
		buf[i] = byte(ms >> (i * 8))
		buf[8+i] = byte(ordinal >> (i * 8))
	}
	_, _ = h.Write(buf[:])
	_, _ = h.Write([]byte(item.Mode))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(item.Text))
	return h.Sum64()
}

type scrollLaneState struct {
	occupied bool
	start    float64
	width    float64
	speed    float64
}

func scheduleDanmaku(items []provider.Danmaku, density int, viewportWidth float32) []scheduledDanmaku {
	display := app.DefaultDanmakuDisplay()
	display.Density = density
	display.Area = app.DanmakuAreaFull
	return scheduleDanmakuWithOptions(items, display, nil, viewportWidth)
}

func scheduleDanmakuWithOptions(items []provider.Danmaku, display app.DanmakuDisplay, rules []provider.DanmakuRule, viewportWidth float32) []scheduledDanmaku {
	if len(items) == 0 || display.Density <= 0 || viewportWidth <= 0 {
		return nil
	}
	clamped := min(max(display.Density, 10), 100)
	scrollMax, topMax, bottomMax := danmakuLaneBounds(display.Area, display.FontSize)
	scrollCount := max(2, min(scrollMax, (clamped*scrollMax+99)/100))
	topCount := 0
	if topMax > 0 {
		topCount = max(1, min(topMax, (clamped*topMax+99)/100))
	}
	bottomCount := 0
	if bottomMax > 0 {
		bottomCount = max(1, min(bottomMax, (clamped*bottomMax+99)/100))
	}
	gap := float64(80 + (100-clamped)*4)
	viewW := float64(viewportWidth)

	scrollLanes := make([]scrollLaneState, scrollCount)
	topLanes := make([]float64, topCount)
	bottomLanes := make([]float64, bottomCount)
	for i := range topLanes {
		topLanes[i] = -1
	}
	for i := range bottomLanes {
		bottomLanes[i] = -1
	}

	seen := make(map[string]int, len(items))
	result := make([]scheduledDanmaku, 0, len(items))
	for _, item := range items {
		if app.DanmakuBlockedByRules(rules, item.Text, item.SenderID, item.SenderHash) {
			continue
		}
		t := item.Seconds
		sig := fmt.Sprintf("%d:%s:%s", int64(math.Round(t*1000)), item.Mode, item.Text)
		ordinal := seen[sig]
		seen[sig] = ordinal + 1
		key := danmakuItemKey(item, ordinal)

		switch item.Mode {
		case provider.DanmakuTop:
			lane := -1
			for l, end := range topLanes {
				if t >= end {
					lane = l
					break
				}
			}
			if lane < 0 {
				continue
			}
			topLanes[lane] = t + danmakuStaticTime
			result = append(result, scheduledDanmaku{
				key: key, text: item.Text, mode: item.Mode,
				start: t, end: t + danmakuStaticTime, lane: lane,
			})
		case provider.DanmakuBottom:
			lane := -1
			for l, end := range bottomLanes {
				if t >= end {
					lane = l
					break
				}
			}
			if lane < 0 {
				continue
			}
			bottomLanes[lane] = t + danmakuStaticTime
			result = append(result, scheduledDanmaku{
				key: key, text: item.Text, mode: item.Mode,
				start: t, end: t + danmakuStaticTime, lane: lane,
			})
		default:
			w := float64(estimateDanmakuWidthScaled(item.Text, display.FontSize))
			speed := (viewW + w) / danmakuMovingTime
			lane := -1
			for l, prev := range scrollLanes {
				if !prev.occupied {
					lane = l
					break
				}
				tailClear := prev.start + (prev.width+gap)/prev.speed
				noCatchUp := prev.start + danmakuMovingTime - max(0.0, viewW-gap)/speed
				if t >= tailClear && t >= noCatchUp {
					lane = l
					break
				}
			}
			if lane < 0 {
				continue
			}
			scrollLanes[lane] = scrollLaneState{occupied: true, start: t, width: w, speed: speed}
			result = append(result, scheduledDanmaku{
				key: key, text: item.Text, mode: provider.DanmakuScroll,
				start: t, end: t + danmakuMovingTime, lane: lane, width: float32(w),
			})
		}
	}
	return result
}

func (p *PageContext) drawDanmaku(state app.PlaybackState) {
	c := ui.Current()
	if state.Resolution.Plan.Live || state.Target.Ref.Kind == provider.Live {
		p.drawLiveDanmaku(state)
		return
	}
	snap := p.host.DanmakuRules.Snapshot()
	display := snap.Display
	content := &p.host.player.content
	if len(content.danmaku) == 0 || display.Density == 0 {
		return
	}
	rate := float64(1)
	if p.host.Playback != nil {
		rate = p.host.Playback.EffectiveRate()
	}
	position := content.danmakuPosition(c.Now(), state, rate)
	schedule := content.ensureDanmakuSchedule(display, snap.Rules, snap.Revision, p.Width)
	if len(schedule) == 0 {
		return
	}
	first := sort.Search(len(schedule), func(i int) bool { return schedule[i].start > position-danmakuMovingTime })
	ink := paint(p.Theme.Colors.Playback.Foreground)
	shadow := paint(p.Theme.Colors.Playback.SubtitleOutline)
	opacity := float32(display.Opacity) / 100
	fontSize, stride := danmakuFontMetrics(display.FontSize)
	for i := first; i < len(schedule); i++ {
		item := schedule[i]
		if item.start > position {
			break
		}
		if position >= item.end {
			continue
		}
		attrs := []mygostyle.Attr{
			mygostyle.Position(mygostyle.Absolute),
			mygostyle.FontSize(fontSize),
			mygostyle.FontWeight(640),
			mygostyle.Opacity(opacity),
			mygostyle.TextColor(ink),
			ui.TextShadow(0, 1, 4, shadow),
		}
		switch item.mode {
		case provider.DanmakuTop:
			attrs = append(attrs,
				mygostyle.Top(164+float32(item.lane)*stride),
				mygostyle.Left(p.Width*.28),
				mygostyle.Right(p.Width*.28),
				mygostyle.TextAlign(mygostyle.Center),
			)
		case provider.DanmakuBottom:
			attrs = append(attrs,
				mygostyle.Bottom(246+float32(item.lane)*stride),
				mygostyle.Left(p.Width*.28),
				mygostyle.Right(p.Width*.28),
				mygostyle.TextAlign(mygostyle.Center),
			)
		default:
			elapsed := position - item.start
			x := p.Width - (p.Width+item.width)*float32(elapsed/danmakuMovingTime)
			attrs = append(attrs,
				mygostyle.Left(0),
				mygostyle.Top(153+float32(item.lane)*stride),
				mygostyle.Width(item.width),
				mygostyle.MaxLines(1),
				mygostyle.X(x),
			)
		}
		ui.Text(item.text).Key(danmakuNodeKey{item.key}).Style(attrs...).Cache()
	}
}

func (p *PageContext) playbackDanmakuOptions() {
	v, text := p.host, p.Assets.Text.Playback
	colors := p.Theme.Colors
	display := v.danmakuDisplay()
	p.playbackOption(playbackOptionID(playerDanmaku, "enabled"), text.On, "", display.Show, func() {
		_ = v.DanmakuRules.UpdateDisplay(func(cfg *app.DanmakuDisplay) { cfg.Show = true })
	})
	p.playbackOption(playbackOptionID(playerDanmaku, "disabled"), text.Off, "", !display.Show, func() {
		_ = v.DanmakuRules.UpdateDisplay(func(cfg *app.DanmakuDisplay) { cfg.Show = false })
	})
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Margin(14, 0, 19, 0), mygostyle.Gap(13)).Children(func() {
		p.playbackSlider("density", text.Density, display.Density, 10, func(next int) {
			_ = v.DanmakuRules.UpdateDisplay(func(cfg *app.DanmakuDisplay) { cfg.Density = next })
		})
		p.playbackSlider("opacity", text.Opacity, display.Opacity, 5, func(next int) {
			_ = v.DanmakuRules.UpdateDisplay(func(cfg *app.DanmakuDisplay) { cfg.Opacity = next })
		})
	})
	entry, _ := p.State.Current()
	liveMode := v.Playback != nil && isLivePlayback(v.Playback.State(), v.player.current())
	if liveMode {
		if entry.Capabilities.Has(provider.WriteLiveChat) {
			muted := v.LiveChat != nil && v.LiveChat.Snapshot().Muted
			if muted {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(62), mygostyle.Radius(11), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(paint(colors.Disabled.Background))).IgnoreInput(true).Children(func() {
					ui.Icon(p.Assets.Icon("comment")).Style(mygostyle.Width(22), mygostyle.Height(22), mygostyle.TextColor(paint(colors.Disabled.Foreground)))
					ui.Text(text.LiveChatMuted).Style(mygostyle.FontSize(20), mygostyle.TextColor(paint(colors.Disabled.Foreground)))
				})
			} else {
				p.styledButton(text.LiveChatSend, "comment", playbackOptionID(playerDanmaku, "send"), playerPanelGroup,
					func() { p.beginLiveChatCompose(playbackOptionID(playerDanmaku, "send")) }, buttonAppearance{
						height: 62, radius: 11, fontSize: 20, iconSize: 22, iconGap: 12,
						background: withAlpha(colors.Playback.Foreground, 0x06), foreground: paint(colors.Accent.Soft),
					}).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
			}
		}
		return
	}
	if entry.Capabilities.Has(provider.WriteDanmaku) {
		p.styledButton(text.SendDanmaku, "comment", playbackOptionID(playerDanmaku, "send"), playerPanelGroup,
			p.beginDanmaku, buttonAppearance{
				height: 62, radius: 11, fontSize: 20, iconSize: 22, iconGap: 12,
				background: withAlpha(colors.Playback.Foreground, 0x06), foreground: paint(colors.Accent.Soft),
			}).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
	}
	if code := v.player.content.danmakuStatus; code != "" {
		ui.Text(p.requestError(code)).Style(mygostyle.Margin(8), mygostyle.FontSize(15), mygostyle.TextColor(paint(p.Theme.Colors.Playback.Secondary)))
	}
}

func (p *PageContext) playbackSlider(key, label string, value int, step int, onChange func(int)) {
	id := playbackOptionID(playerDanmaku, key)
	button := ui.Button("").Key(key).Label(fmt.Sprintf("%s %d%%", label, value)).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, 16, 16, 16), mygostyle.Radius(5), mygostyle.Background(mygostyle.Transparent), mygostyle.BorderWidth(0), mygostyle.BorderColor(mygostyle.Transparent))
	p.bindDirection(button, id, playerPanelGroup, func(direction app.Direction) bool {
		switch direction {
		case app.Left:
			onChange(max(10, value-step))
		case app.Right:
			onChange(min(100, value+step))
		default:
			return false
		}
		return true
	})
	sec := func() mygostyle.Color { return paint(p.currentTheme().Colors.Playback.Secondary) }
	accentSoft := func() mygostyle.Color { return paint(p.currentTheme().Colors.Accent.Soft) }
	button.Children(func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(16)).Children(func() {
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
				ui.Text(label).Style(mygostyle.FontSize(17), mygostyle.TextColor(sec))
				ui.Textf("%d%%", value).Style(mygostyle.FontSize(15), mygostyle.TextColor(sec))
			})
			ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(16)).Children(func() {
				const thumbRadius = 8
				fraction := float32(max(0, value-10)) / 90 * 100
				ui.Box().Style(
					mygostyle.Position(mygostyle.Absolute), mygostyle.Left(-2), mygostyle.Right(-6), mygostyle.Top(-4), mygostyle.Height(24), mygostyle.Radius(5),
					mygostyle.BorderWidth(2),
					mygostyle.BorderColor(func() mygostyle.Color {
						if p.isFocused(id) {
							return paint(p.currentTheme().Colors.Focus.Ring)
						}
						return mygostyle.Transparent
					}),
				)
				ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(2), mygostyle.Right(-2), mygostyle.Top(4), mygostyle.Height(9)).Children(func() {
					ui.Box().Style(
						mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(0), mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Radius(4.5),
						mygostyle.Background(func() mygostyle.Color { return paint(p.colors().sliderTrack) }),
						mygostyle.BorderWidth(2),
						mygostyle.BorderColor(func() mygostyle.Color { return paint(p.colors().sliderEdge) }),
					)
					ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(thumbRadius), mygostyle.Right(thumbRadius), mygostyle.Top(0.5), mygostyle.Height(8)).Children(func() {
						ui.Box().Style(mygostyle.Width(mygostyle.Percent(fraction)), mygostyle.Height(8)).Children(func() {
							if fraction > 0 {
								ui.Box().Style(
									mygostyle.Position(mygostyle.Absolute), mygostyle.Left(-thumbRadius), mygostyle.Right(0), mygostyle.Top(0), mygostyle.Height(8), mygostyle.Radius(4),
									mygostyle.Background(accentSoft),
									mygostyle.BorderWidth(1.5),
									mygostyle.BorderColor(func() mygostyle.Color { return paint(p.colors().sliderFillEdge) }),
								)
							}
							ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(-thumbRadius), mygostyle.Top(-4), mygostyle.Radius(thumbRadius), mygostyle.Background(accentSoft), mygostyle.Width(2*thumbRadius), mygostyle.Height(2*thumbRadius))
						})
					})
				})
			})
		})
	})
}

type danmakuDraft struct {
	mode          provider.DanmakuMode
	live          bool
	muted         bool
	returnFocus   app.FocusID
	body          string
	input         string
	edit          bool
	preview       *ui.ScrollState
	failure       provider.ErrorCode
	failureDetail string
	cancel        context.CancelFunc
}

func (d *danmakuDraft) previewScroll() *ui.ScrollState {
	if d.preview == nil {
		d.preview = ui.NewScrollState()
	}
	return d.preview
}

const (
	danmakuInput   app.FocusID = "player/danmaku-input"
	danmakuEdit    app.FocusID = "player/danmaku-edit"
	danmakuSend    app.FocusID = "player/danmaku-send"
	danmakuPreview app.FocusID = "player/danmaku-preview"
	danmakuRegion              = "player-danmaku-compose"
)

func (p *PageContext) beginDanmaku() {
	p.withPlayerAccount(func() {
		p.host.player.content.draft = &danmakuDraft{mode: provider.DanmakuScroll, edit: true}
		p.State.Focus, p.host.reveal = danmakuInput, true
	})
}

func (p *PageContext) drawDanmakuComposer(draft *danmakuDraft) {
	v := p.host
	editingSig := ui.NewMemo(func() bool {
		v.pbHudSig.Get()
		return draft.edit
	})
	eyebrow, title, maxLen := "DANMAKU", p.Assets.Text.Playback.SendDanmaku, provider.DanmakuLimit
	if draft.live {
		eyebrow, title, maxLen = "LIVE \u00b7 CHAT", p.Assets.Text.Playback.LiveChatSend, provider.LiveChatLimit
	}
	p.region(danmakuRegion, focusEdges{})
	p.renderPlayerFrameless("danmaku-compose", 820, func() {
		p.framelessHeader(eyebrow, "comment", title, "")
		ui.Show(editingSig.Get, func() {
			inputSig := ui.NewSignal(draft.input)
			text := p.text().Playback
			input := ui.TextInput(inputSig).
				Placeholder(text.DanmakuPlaceholder).MaxLength(maxLen).
				ReturnKey(ui.ReturnDone).
				OnChange(func() {
					draft.input = inputSig.Peek()
				}).
				OnTextKey(func(key ui.TextKey) bool {
					if key.Key != ui.KeyEnter && key.Key != ui.KeyEscape {
						return false
					}
					p.dispatch(func() {
						isMuted := draft.muted || (draft.live && v.LiveChat != nil && v.LiveChat.Snapshot().Muted)
						if key.Key == ui.KeyEnter {
							draft.body = key.Text()
							draft.previewScroll().ScrollTo(0, 0)
						}
						draft.edit = false
						p.State.Focus, p.host.reveal = danmakuEdit, true
						if strings.TrimSpace(draft.body) != "" && key.Key == ui.KeyEnter && !isMuted {
							p.State.Focus = danmakuSend
						}
					})
					return true
				})
			el := input.Key("danmaku-input").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(105), mygostyle.FontSize(28)).
				Label(title)
			if p.active {
				el.AutoFocus()
			}
			p.bindTextInput(el, danmakuInput, danmakuRegion)
		}, func() {
			ui.Dynamic(func() {
				v.pbHudSig.Get()
				text := p.text().Playback
				hasDraft := strings.TrimSpace(draft.body) != ""
				body := draft.body
				if !hasDraft {
					body = text.DanmakuPlaceholder
				}
				preview := ui.ScrollView().Key(string(danmakuPreview)).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(105)).
					TrackScroll(draft.previewScroll())
				preview.Children(func() {
					ui.Text(body).Style(mygostyle.Width(mygostyle.Fill), mygostyle.FontSize(28), mygostyle.LineHeight(1.8), mygostyle.TextColor(mygostyle.Palette.Text))
				})
				if hasDraft {
					p.bindDraftPreview(preview, danmakuPreview, danmakuRegion, draft.previewScroll(), danmakuEdit, 52)
				}
			})
		})
		ui.Dynamic(func() {
			v.pbHudSig.Get()
			v.catalogSig.Get()
			if draft.live {
				v.liveChatSig.Get()
			}
			text, colors := p.text().Playback, p.currentTheme().Colors
			hasDraft := strings.TrimSpace(draft.body) != ""
			isMuted := draft.muted || (draft.live && v.LiveChat != nil && v.LiveChat.Snapshot().Muted)
			if !draft.live {
				ui.Row().Style(mygostyle.Gap(12), mygostyle.Margin(28, 0, 0, 0)).Children(func() {
					for _, option := range []struct {
						mode  provider.DanmakuMode
						label string
					}{
						{provider.DanmakuScroll, text.ScrollMode}, {provider.DanmakuTop, text.TopMode}, {provider.DanmakuBottom, text.BottomMode},
					} {
						id := app.FocusID("player/danmaku-mode/" + option.mode)
						mode := option.mode
						appearance := p.framelessButtonAppearance()
						appearance.height, appearance.radius, appearance.padding, appearance.fontSize = 50, 13, 24, 19
						selected := draft.mode == mode
						if selected {
							appearance.background = withAlpha(colors.Accent.Primary, 0x22)
							appearance.foreground = paint(colors.Accent.Soft)
							appearance.border = withAlpha(colors.Accent.Soft, 0x58)
						}
						p.styledButton(option.label, "", id, danmakuRegion, func() { draft.mode = mode }, appearance).AccessSelected(selected)
					}
				})
			}
			if isMuted {
				ui.Text(text.LiveChatMuted).Style(mygostyle.Margin(16, 0, 0, 0), mygostyle.FontSize(18), mygostyle.TextColor(mygostyle.Palette.Danger))
			} else if draft.failure != "" {
				ui.Text(p.danmakuSendError(draft.failure, draft.failureDetail)).Style(mygostyle.Margin(16, 0, 0, 0), mygostyle.FontSize(18), mygostyle.TextColor(mygostyle.Palette.Danger))
			}
			ui.Row().Style(mygostyle.Gap(16), mygostyle.Margin(36, 0, 0, 0), mygostyle.AlignSelf(mygostyle.Start)).Children(func() {
				p.styledButton(p.text().Detail.EditComment, "", danmakuEdit, danmakuRegion, func() {
					draft.edit, draft.input = true, draft.body
					p.State.Focus, p.host.reveal = danmakuInput, true
				}, p.framelessButtonAppearance())
				p.styledButton(text.Send, "send", danmakuSend, danmakuRegion, func() {
					if draft.live {
						p.sendLiveChat(draft)
					} else {
						p.sendDanmaku(draft)
					}
				}, p.framelessButtonAppearance()).
					Disabled(draft.cancel != nil || draft.edit || !hasDraft || isMuted)
			})
		})
	})
}

func (p *PageContext) danmakuSendError(code provider.ErrorCode, detail string) string {
	switch code {
	case provider.Network, provider.Timeout:
		return p.Assets.Text.Auth.NetworkFailed
	case provider.RateLimited:
		return p.Assets.Text.Playback.LiveChatRateLimited
	case provider.NeedsSignIn, provider.Expired:
		return p.Assets.Text.Auth.AccountExpired
	default:
		if detail != "" && !strings.HasPrefix(detail, "code:") {
			return detail
		}
		return p.Assets.Text.Playback.LiveChatSendFailed
	}
}

func (p *PageContext) sendDanmaku(draft *danmakuDraft) {
	if draft.cancel != nil || draft.edit || strings.TrimSpace(draft.body) == "" {
		return
	}
	v, s := p.host, &p.host.player
	state := v.Playback.State()
	input := provider.DanmakuPost{PlaybackProgress: provider.PlaybackProgress{
		PlaybackTarget: state.Target, ItemID: state.Resolution.Plan.ItemID, Owner: v.Playback.Owner(),
	}, Start: state.Position, Mode: draft.mode, Text: strings.TrimSpace(draft.body)}
	draft.cancel = v.Catalog.PostPlaybackDanmaku(input, func(err error) {
		draft.cancel = nil
		if err != nil {
			draft.failure = provider.CodeOf(err)
			v.NotifyPlayback()
			return
		}
		s.content.draft = nil
		s.content.danmaku = append(s.content.danmaku, provider.Danmaku{Mode: input.Mode, Text: input.Text, Seconds: input.Start})
		slices.SortStableFunc(s.content.danmaku, func(a, b provider.Danmaku) int {
			if a.Seconds < b.Seconds {
				return -1
			}
			if a.Seconds > b.Seconds {
				return 1
			}
			return 0
		})
		s.content.danmakuGen++
		s.content.notice(p.Assets.Text.Playback.DanmakuSent)
		p.State.Focus, v.reveal = playbackOptionID(playerDanmaku, "send"), true
		v.NotifyPlayback()
	})
}
