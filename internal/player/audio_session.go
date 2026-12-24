package player

import (
	"sync"
	"time"
)

type audioSessionOp uint8

const (
	audioSessionOpNone audioSessionOp = iota
	audioSessionOpPrepare
	audioSessionOpActivate
	audioSessionOpDeactivate
)

const defaultAudioDeactivateDelay = 350 * time.Millisecond

// audioSessionCoordinator serializes AVAudioSession category/activation updates
// off the main thread, coalesces rapid transitions (preventing deactivation
// churn across inline-preview -> fullscreen or item switches), and gates
// AVPlayer.setRate(nonzero) until the requested category/mode is active.
type audioSessionCoordinator struct {
	mu              sync.Mutex
	apply           func(op audioSessionOp, musicMode bool) error
	onReady         func()
	deactivateDelay time.Duration

	closed          bool
	working         bool
	inFlightOp      audioSessionOp
	dirty           bool
	wantOp          audioSessionOp
	wantMusicMode   bool
	force           bool
	configured      bool
	active          bool
	needDeactivate  bool
	activeMusicMode bool
	attemptFailed   bool
	failedMusicMode bool

	deactivateTimer *time.Timer
	deactivateGen   uint64
}

func newAudioSessionCoordinator(
	apply func(op audioSessionOp, musicMode bool) error,
	onReady func(),
	deactivateDelay time.Duration,
) *audioSessionCoordinator {
	if deactivateDelay < 0 {
		deactivateDelay = 0
	}
	return &audioSessionCoordinator{
		apply:           apply,
		onReady:         onReady,
		deactivateDelay: deactivateDelay,
	}
}

// PrepareCategory pre-configures AVAudioSessionCategoryPlayback before the
// first item starts playing without activating or interrupting external audio.
func (c *audioSessionCoordinator) PrepareCategory() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.configured || c.active || c.working || c.dirty {
		return
	}
	c.wantOp = audioSessionOpPrepare
	c.wantMusicMode = false
	c.dirty = true
	c.startLocked()
}

// RequestActive ensures AVAudioSession is configured for musicMode and active,
// cancelling any pending debounced deactivation.
func (c *audioSessionCoordinator) RequestActive(musicMode, force bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.cancelDeactivateLocked()
	if !force && !c.working && !c.dirty && c.active && c.activeMusicMode == musicMode {
		return
	}
	c.wantOp = audioSessionOpActivate
	c.wantMusicMode = musicMode
	if force {
		c.force = true
	}
	c.attemptFailed = false
	c.dirty = true
	c.startLocked()
}

// RequestDeactivate schedules session deactivation. Unless immediate is true,
// deactivation is debounced so rapid Preview(false)->Fullscreen(true) or item
// switches never emit spurious NotifyOthersOnDeactivation churn.
func (c *audioSessionCoordinator) RequestDeactivate(immediate bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if !immediate && c.deactivateDelay > 0 {
		c.deactivateGen++
		gen := c.deactivateGen
		if c.deactivateTimer != nil {
			c.deactivateTimer.Stop()
		}
		c.deactivateTimer = time.AfterFunc(c.deactivateDelay, func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.closed || c.deactivateGen != gen {
				return
			}
			c.deactivateTimer = nil
			c.scheduleDeactivateLocked()
		})
		return
	}
	c.cancelDeactivateLocked()
	c.scheduleDeactivateLocked()
}

// CanStartPlayback reports whether AVPlayer may safely apply a non-zero rate
// for the given musicMode without racing AVAudioSession configuration.
func (c *audioSessionCoordinator) CanStartPlayback(musicMode bool) bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return true
	}
	if c.dirty && c.wantOp == audioSessionOpActivate {
		return false
	}
	if c.working && c.inFlightOp == audioSessionOpActivate {
		return false
	}
	if c.active && c.activeMusicMode == musicMode {
		return true
	}
	if c.attemptFailed && c.failedMusicMode == musicMode {
		return true
	}
	return false
}

// Active reports whether the audio session is currently marked active.
func (c *audioSessionCoordinator) Active() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active
}

func (c *audioSessionCoordinator) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.closed = true
	c.dirty = false
	c.cancelDeactivateLocked()
	c.mu.Unlock()
}

func (c *audioSessionCoordinator) cancelDeactivateLocked() {
	c.deactivateGen++
	if c.deactivateTimer != nil {
		c.deactivateTimer.Stop()
		c.deactivateTimer = nil
	}
}

func (c *audioSessionCoordinator) scheduleDeactivateLocked() {
	if !c.active && !c.needDeactivate && !(c.working && c.inFlightOp == audioSessionOpActivate) && !(c.dirty && c.wantOp == audioSessionOpActivate) {
		return
	}
	c.wantOp = audioSessionOpDeactivate
	c.dirty = true
	c.startLocked()
}

func (c *audioSessionCoordinator) startLocked() {
	if c.working {
		return
	}
	c.working = true
	go c.drain()
}

func (c *audioSessionCoordinator) drain() {
	for {
		c.mu.Lock()
		if c.closed || !c.dirty {
			c.working = false
			c.inFlightOp = audioSessionOpNone
			c.mu.Unlock()
			return
		}
		op := c.wantOp
		musicMode := c.wantMusicMode
		force := c.force
		c.dirty = false
		c.force = false

		skip := false
		switch op {
		case audioSessionOpPrepare:
			skip = !force && (c.configured || c.active)
		case audioSessionOpActivate:
			skip = !force && c.active && c.activeMusicMode == musicMode
		case audioSessionOpDeactivate:
			skip = !force && !c.active && !c.needDeactivate
		default:
			skip = true
		}
		if skip {
			notify := op == audioSessionOpActivate && !c.closed && (!c.dirty || c.wantOp != audioSessionOpActivate)
			c.mu.Unlock()
			if notify && c.onReady != nil {
				c.onReady()
			}
			continue
		}
		c.inFlightOp = op
		applyFn := c.apply
		c.mu.Unlock()

		var err error
		if applyFn != nil {
			err = applyFn(op, musicMode)
		}

		c.mu.Lock()
		c.inFlightOp = audioSessionOpNone
		var notifyReady bool
		switch op {
		case audioSessionOpPrepare:
			if err == nil {
				c.configured = true
			}
		case audioSessionOpActivate:
			if err == nil {
				c.configured = true
				c.active = true
				c.needDeactivate = true
				c.activeMusicMode = musicMode
				c.attemptFailed = false
			} else {
				// Never falsely mark the session active on error so future
				// activations retry, while preserving needDeactivate if a prior
				// activation succeeded and unblocking the current rate gate.
				c.active = false
				c.attemptFailed = true
				c.failedMusicMode = musicMode
			}
			notifyReady = !c.closed && (!c.dirty || c.wantOp != audioSessionOpActivate)
		case audioSessionOpDeactivate:
			if err == nil {
				c.active = false
				c.needDeactivate = false
				c.attemptFailed = false
			}
		}
		onReady := c.onReady
		c.mu.Unlock()

		if notifyReady && onReady != nil {
			onReady()
		}
	}
}
