package tvui

import (
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	catalogHoldSpeed = 1900.0 // DIPs per second in either direction.
)

type catalogHold struct {
	key   ui.Key
	frame time.Time
	loop  *ui.FrameLoop
}

type holdScrollTarget struct {
	scroll   *ui.ScrollState
	prefix   string
	viewport ui.Element
	isHome   bool
}

func (v *View) holdTarget(group string) (holdScrollTarget, bool) {
	if v == nil || v.State == nil {
		return holdScrollTarget{}, false
	}
	layers := v.State.Layers()
	switch v.State.Page {
	case app.Home:
		if len(layers) != 1 || layers[0].Page != app.Home {
			return holdScrollTarget{}, false
		}
		if group != "" && v.focus.groups()[group].navigation {
			return holdScrollTarget{}, false
		}
		scroll := v.activeScroll
		if scroll == nil || scroll.MaxY() == 0 {
			return holdScrollTarget{}, false
		}
		entry, _ := v.State.Current()
		if !entry.Capabilities.Has(provider.BrowseCatalog) {
			return holdScrollTarget{}, false
		}
		return holdScrollTarget{scroll: scroll, isHome: true}, true
	case app.VideoDetail:
		if v.commentLightbox != nil || v.videoDetail.tab != videoDetailEpisodes {
			return holdScrollTarget{}, false
		}
		if group != "" && group != videoDetailSegmentsRegion {
			return holdScrollTarget{}, false
		}
		if !strings.HasPrefix(string(v.State.Focus), "video-detail/segment/") {
			return holdScrollTarget{}, false
		}
		scroll := v.videoDetail.segmentScroll
		if scroll == nil || scroll.MaxY() == 0 {
			return holdScrollTarget{}, false
		}
		return holdScrollTarget{
			scroll:   scroll,
			prefix:   "video-detail/segment/",
			viewport: v.videoDetail.segmentViewport,
		}, true
	case app.Player:
		if v.commentLightbox != nil || v.player.panel != playerInfo {
			return holdScrollTarget{}, false
		}
		if group != "" && group != playerPanelGroup {
			return holdScrollTarget{}, false
		}
		if !strings.HasPrefix(string(v.State.Focus), "player/episode/") {
			return holdScrollTarget{}, false
		}
		scroll := v.player.panelScroll
		if scroll == nil || scroll.MaxY() == 0 {
			return holdScrollTarget{}, false
		}
		return holdScrollTarget{scroll: scroll, prefix: "player/episode/"}, true
	default:
		return holdScrollTarget{}, false
	}
}

func (v *View) stopCatalogHold() {
	if v.home.hold.loop != nil {
		v.home.hold.loop.Stop()
	}
	v.home.hold = catalogHold{}
	if v.holdKeySig != nil {
		v.holdKeySig.Set(ui.KeyUnknown)
	}
}

func (v *View) startCatalogHold(key ui.Key, group string) bool {
	if key != ui.KeyUp && key != ui.KeyDown {
		return false
	}
	target, ok := v.holdTarget(group)
	if !ok {
		return false
	}
	if key == ui.KeyDown && v.atLastDrawerEpisode() {
		return true
	}
	if v.home.hold.key != key {
		v.stopCatalogHold()
		v.home.hold = catalogHold{key: key}
		if target.scroll.Scrolling() {
			target.scroll.ScrollTo(target.scroll.X(), target.scroll.Y(), ui.Animation{Duration: time.Nanosecond})
		}
		if target.isHome {
			v.home.rotateAt = time.Time{}
		}
		v.ensureSignals()
		v.holdKeySig.Set(key)
	}
	return true
}

func (v *View) advanceCatalogHold(now time.Time) bool {
	c := ui.Current()
	hold := &v.home.hold
	if hold.key == ui.KeyUnknown {
		return false
	}
	target, active := v.holdTarget("")
	if !active {
		v.stopCatalogHold()
		return false
	}
	if !c.KeyDown(hold.key) {
		v.finishCatalogHold()
		return false
	}
	if hold.frame.IsZero() {
		hold.frame = now
		return true
	}
	height := c.Size().Peek().Height
	distance := float32(now.Sub(hold.frame).Seconds() * catalogHoldSpeed)
	hold.frame = now
	direction := app.Down
	if hold.key == ui.KeyUp {
		direction, distance = app.Up, -distance
	}
	scroll := target.scroll
	curY, maxY := scroll.Y(), scroll.MaxY()
	next := max(0, min(curY+distance, maxY))
	boundary := next == 0 || next == maxY
	movedFocus := v.followCatalogHold(direction, next-curY, height, boundary, target)
	// Upcoming rows extend the scroll range beyond the last focusable episode.
	if direction == app.Down && v.atLastDrawerEpisode() {
		v.finishCatalogHold()
		return false
	}
	if v.Trace && next != curY {
		log.Printf("catalog hold: page=%s y=%.2f delta=%.2f frame=%s", v.State.Page, next, next-curY, now.Format("15:04:05.000000"))
	}
	scroll.ScrollTo(scroll.X(), next)
	if !boundary || movedFocus {
		return true
	}
	// No more frames will run at the edge, so reveal the final row now.
	v.finishCatalogHold()
	return false
}

func (v *View) atLastDrawerEpisode() bool {
	if v.State.Page != app.Player || len(v.player.items) == 0 {
		return false
	}
	last := len(v.player.items) - 1
	if v.player.episodeReverse {
		last = 0
	}
	return v.State.Focus == playerEpisodeID(last)
}

func (v *View) finishCatalogHold() {
	v.stopCatalogHold()
	v.reveal = true
	v.syncFocusSignals(true)
}

func (v *View) followCatalogHold(direction app.Direction, delta, height float32, boundary bool, target holdScrollTarget) bool {
	current := v.focus.item(v.State.Focus)
	if current == nil {
		return false
	}
	viewTop, viewBot := float32(0), height
	if bounds := target.viewport.Bounds(); bounds.H > 0 {
		viewTop, viewBot = bounds.Y, bounds.Y+bounds.H
	}
	viewH := max(float32(1), viewBot-viewTop)
	center := current.target.Y + current.target.H/2 - delta
	const margin = 0.32
	if !boundary && ((direction == app.Down && center > viewTop+viewH*margin) ||
		(direction == app.Up && center < viewBot-viewH*margin)) {
		return false
	}
	next := v.focus.neighbor(current, direction)
	if next == v.State.Focus {
		return false
	}
	if target.prefix != "" && !strings.HasPrefix(string(next), target.prefix) {
		return false
	}
	item := v.focus.item(next)
	if item == nil {
		return false
	}
	y := item.target.Y + item.target.H/2 - delta
	if y <= viewTop || y >= viewBot {
		return false
	}
	v.moveFocus(next, direction, false)
	return true
}
