//go:build ios && tvos && arm64

package player

import (
	"bytes"
	"log"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	mpRemoteCommandHandlerStatusSuccess       = 0
	mpRemoteCommandHandlerStatusCommandFailed = 200

	mpNowPlayingInfoMediaTypeAudio = 1
	mpNowPlayingInfoMediaTypeVideo = 2

	defaultRemoteSkipInterval = 10.0
)

var (
	mpOnce   sync.Once
	mpLoaded bool
	mpNative struct {
		keyTitle        objc.ID
		keyArtist       objc.ID
		keyAlbum        objc.ID
		keyDuration     objc.ID
		keyElapsed      objc.ID
		keyRate         objc.ID
		keyDefaultRate  objc.ID
		keyMediaType    objc.ID
		keyIsLiveStream objc.ID
		keyArtwork      objc.ID

		selDefaultCenter              objc.SEL
		selSetNowPlayingInfo          objc.SEL
		selSharedCommandCenter        objc.SEL
		selInitWithPlayers            objc.SEL
		selSetDelegate                objc.SEL
		selNowPlayingInfoCenter       objc.SEL
		selRemoteCommandCenter        objc.SEL
		selIsActive                   objc.SEL
		selCanBecomeActive            objc.SEL
		selBecomeActiveWithCompletion objc.SEL
		selPlayCommand                objc.SEL
		selPauseCommand               objc.SEL
		selTogglePlayPauseCmd         objc.SEL
		selNextTrackCommand           objc.SEL
		selPreviousTrackCommand       objc.SEL
		selChangePositionCommand      objc.SEL
		selSkipForwardCommand         objc.SEL
		selSkipBackwardCommand        objc.SEL
		selSetPreferredIntervals      objc.SEL
		selInterval                   objc.SEL
		selSetEnabled                 objc.SEL
		selAddTargetWithHandler       objc.SEL
		selRemoveTarget               objc.SEL
		selPositionTime               objc.SEL
		selNumberWithDouble           objc.SEL
		selNumberWithBool             objc.SEL
		selMutableDict                objc.SEL
		selSetObjectForKey            objc.SEL
		selDataWithBytesLength        objc.SEL
		selImageWithData              objc.SEL
		selSize                       objc.SEL
		selInitWithBoundsHandler      objc.SEL

		numberWithDouble      func(objc.ID, objc.SEL, float64) objc.ID
		numberWithBool        func(objc.ID, objc.SEL, bool) objc.ID
		setObjectForKey       func(objc.ID, objc.SEL, objc.ID, objc.ID)
		dataWithBytesLength   func(objc.ID, objc.SEL, unsafe.Pointer, uintptr) objc.ID
		addTargetWithHandler  func(objc.ID, objc.SEL, objc.Block) objc.ID
		initArtworkWithBounds func(objc.ID, objc.SEL, cgSize, objc.Block) objc.ID
		getSize               func(objc.ID, objc.SEL) cgSize
		getFloat64            func(objc.ID, objc.SEL) float64
	}
)

type cgSize struct {
	W, H float64
}

type remoteCommandTarget struct {
	cmd    objc.ID
	target objc.ID
	block  objc.Block
}

type remoteCommandSet struct {
	play         objc.ID
	pause        objc.ID
	toggle       objc.ID
	next         objc.ID
	previous     objc.ID
	seek         objc.ID
	skipForward  objc.ID
	skipBackward objc.ID
}

func loadMediaPlayer() bool {
	mpOnce.Do(func() {
		mpLib, err := purego.Dlopen("/System/Library/Frameworks/MediaPlayer.framework/MediaPlayer", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			log.Printf("player-nowplaying: MediaPlayer unavailable: %v", err)
			return
		}
		objcLib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			log.Printf("player-nowplaying: libobjc unavailable: %v", err)
			return
		}
		msgSend, err := purego.Dlsym(objcLib, "objc_msgSend")
		if err != nil {
			log.Printf("player-nowplaying: objc_msgSend unavailable: %v", err)
			return
		}
		for _, target := range []any{
			&mpNative.numberWithDouble,
			&mpNative.numberWithBool,
			&mpNative.setObjectForKey,
			&mpNative.dataWithBytesLength,
			&mpNative.addTargetWithHandler,
			&mpNative.initArtworkWithBounds,
			&mpNative.getSize,
			&mpNative.getFloat64,
		} {
			purego.RegisterFunc(target, msgSend)
		}
		loadID := func(name string, dst *objc.ID) bool {
			addr, err := purego.Dlsym(mpLib, name)
			if err != nil {
				return false
			}
			*dst = objc.ID(*(*uintptr)(unsafe.Pointer(addr)))
			return *dst != 0
		}
		for _, req := range []struct {
			name string
			dst  *objc.ID
		}{
			{"MPMediaItemPropertyTitle", &mpNative.keyTitle},
			{"MPMediaItemPropertyArtist", &mpNative.keyArtist},
			{"MPMediaItemPropertyAlbumTitle", &mpNative.keyAlbum},
			{"MPMediaItemPropertyPlaybackDuration", &mpNative.keyDuration},
			{"MPNowPlayingInfoPropertyElapsedPlaybackTime", &mpNative.keyElapsed},
			{"MPNowPlayingInfoPropertyPlaybackRate", &mpNative.keyRate},
		} {
			if !loadID(req.name, req.dst) {
				log.Printf("player-nowplaying: required symbol %s unavailable", req.name)
				return
			}
		}
		_ = loadID("MPNowPlayingInfoPropertyDefaultPlaybackRate", &mpNative.keyDefaultRate)
		_ = loadID("MPNowPlayingInfoPropertyMediaType", &mpNative.keyMediaType)
		_ = loadID("MPNowPlayingInfoPropertyIsLiveStream", &mpNative.keyIsLiveStream)
		_ = loadID("MPMediaItemPropertyArtwork", &mpNative.keyArtwork)

		sel := objc.RegisterName
		mpNative.selDefaultCenter = sel("defaultCenter")
		mpNative.selSetNowPlayingInfo = sel("setNowPlayingInfo:")
		mpNative.selSharedCommandCenter = sel("sharedCommandCenter")
		mpNative.selInitWithPlayers = sel("initWithPlayers:")
		mpNative.selSetDelegate = sel("setDelegate:")
		mpNative.selNowPlayingInfoCenter = sel("nowPlayingInfoCenter")
		mpNative.selRemoteCommandCenter = sel("remoteCommandCenter")
		mpNative.selIsActive = sel("isActive")
		mpNative.selCanBecomeActive = sel("canBecomeActive")
		mpNative.selBecomeActiveWithCompletion = sel("becomeActiveIfPossibleWithCompletion:")
		mpNative.selPlayCommand = sel("playCommand")
		mpNative.selPauseCommand = sel("pauseCommand")
		mpNative.selTogglePlayPauseCmd = sel("togglePlayPauseCommand")
		mpNative.selNextTrackCommand = sel("nextTrackCommand")
		mpNative.selPreviousTrackCommand = sel("previousTrackCommand")
		mpNative.selChangePositionCommand = sel("changePlaybackPositionCommand")
		mpNative.selSkipForwardCommand = sel("skipForwardCommand")
		mpNative.selSkipBackwardCommand = sel("skipBackwardCommand")
		mpNative.selSetPreferredIntervals = sel("setPreferredIntervals:")
		mpNative.selInterval = sel("interval")
		mpNative.selSetEnabled = sel("setEnabled:")
		mpNative.selAddTargetWithHandler = sel("addTargetWithHandler:")
		mpNative.selRemoveTarget = sel("removeTarget:")
		mpNative.selPositionTime = sel("positionTime")
		mpNative.selNumberWithDouble = sel("numberWithDouble:")
		mpNative.selNumberWithBool = sel("numberWithBool:")
		mpNative.selMutableDict = sel("dictionary")
		mpNative.selSetObjectForKey = sel("setObject:forKey:")
		mpNative.selDataWithBytesLength = sel("dataWithBytes:length:")
		mpNative.selImageWithData = sel("imageWithData:")
		mpNative.selSize = sel("size")
		mpNative.selInitWithBoundsHandler = sel("initWithBoundsSize:requestHandler:")
		mpLoaded = true
	})
	return mpLoaded
}

func (p *tvosPlayer) ensureNowPlayingSession() {
	if p.nowPlayingSession != 0 || p.player == 0 || !loadMediaPlayer() {
		return
	}
	cls := objc.ID(objc.GetClass("MPNowPlayingSession"))
	if cls == 0 {
		return
	}
	n := &tvosNative
	mp := &mpNative
	players := n.arrayWithObjects(objc.ID(objc.GetClass("NSArray")), n.selArrayWithObjectsCount, unsafe.Pointer(&p.player), 1)
	if players == 0 {
		return
	}
	alloc := n.getObj(cls, n.selAlloc)
	sess := n.withObj(alloc, mp.selInitWithPlayers, players)
	if sess == 0 {
		return
	}
	if p.observer != 0 {
		n.setObj(sess, mp.selSetDelegate, p.observer)
	}
	setOwned(&p.nowPlayingSession, sess)
	if p.trace {
		log.Printf("player-nowplaying: created MPNowPlayingSession for AVPlayer")
	}
}

func (p *tvosPlayer) destroyNowPlayingSession() {
	if p.nowPlayingSession == 0 {
		return
	}
	if loadMediaPlayer() {
		tvosNative.setObj(p.nowPlayingSession, mpNative.selSetDelegate, 0)
	}
	// Release the session without calling removePlayer: first; on tvOS,
	// MPNowPlayingSession's dealloc unregisters its AVPlayer.currentItem KVO
	// observer and throws NSRangeException if removePlayer: already removed it.
	setOwned(&p.nowPlayingSession, 0)
}

func (p *tvosPlayer) onNowPlayingSessionCanBecomeActive() {
	runOnMain(func() {
		if p.destroyed || !p.nowPlayingActive {
			return
		}
		p.activateNowPlayingSessionIfNeeded()
	})
}

func (p *tvosPlayer) clearNowPlayingInfo() {
	p.nowPlayingActive = false
	p.lastNowPlaying = NowPlayingInfo{}
	if !loadMediaPlayer() {
		return
	}
	n := &tvosNative
	pool := n.poolPush()
	defer n.poolPop(pool)
	if center := p.nowPlayingInfoCenter(); center != 0 {
		n.setObj(center, mpNative.selSetNowPlayingInfo, 0)
	}
}

func (p *tvosPlayer) nowPlayingInfoCenter() objc.ID {
	n := &tvosNative
	mp := &mpNative
	if p.nowPlayingSession != 0 {
		if center := n.getObj(p.nowPlayingSession, mp.selNowPlayingInfoCenter); center != 0 {
			return center
		}
	}
	return n.getObj(objc.ID(objc.GetClass("MPNowPlayingInfoCenter")), mp.selDefaultCenter)
}

func (p *tvosPlayer) remoteCommandCenter() objc.ID {
	n := &tvosNative
	mp := &mpNative
	if p.nowPlayingSession != 0 {
		if center := n.getObj(p.nowPlayingSession, mp.selRemoteCommandCenter); center != 0 {
			return center
		}
	}
	return n.getObj(objc.ID(objc.GetClass("MPRemoteCommandCenter")), mp.selSharedCommandCenter)
}

func (p *tvosPlayer) activateNowPlayingSessionIfNeeded() {
	if p.destroyed || !p.nowPlayingActive || !loadMediaPlayer() {
		return
	}
	p.ensureNowPlayingSession()
	if p.nowPlayingSession == 0 {
		return
	}
	n := &tvosNative
	mp := &mpNative
	if n.getBool(p.nowPlayingSession, mp.selIsActive) {
		return
	}
	n.setObj(p.nowPlayingSession, mp.selBecomeActiveWithCompletion, 0)
	if p.trace {
		log.Printf("player-nowplaying: requested session activation canBecomeActive=%t", n.getBool(p.nowPlayingSession, mp.selCanBecomeActive))
	}
}

func (p *tvosPlayer) clearNowPlayingArtwork() {
	n := &tvosNative
	if p.nowPlayingArt != 0 {
		n.getObj(p.nowPlayingArt, n.selRelease)
		p.nowPlayingArt = 0
	}
	p.nowPlayingArtBytes = nil
}

func (p *tvosPlayer) setNowPlaying(info NowPlayingInfo) {
	if p.destroyed || !loadMediaPlayer() {
		return
	}
	p.nowPlayingActive = info.Active
	if info.Active {
		p.lastNowPlaying = info
		// Avoid retaining a caller-owned slice directly; artwork bytes are cached in p.nowPlayingArtBytes.
		p.lastNowPlaying.Artwork = nil
	} else {
		p.lastNowPlaying = NowPlayingInfo{}
	}

	n := &tvosNative
	pool := n.poolPush()
	defer n.poolPop(pool)

	if !info.Active {
		if p.nowPlayingSession != 0 || len(p.remoteTargets) > 0 {
			p.pushNowPlayingInfo(info)
			p.clearRemoteCommands()
			p.destroyNowPlayingSession()
		} else {
			p.clearNowPlayingArtwork()
		}
		return
	}

	p.ensureNowPlayingSession()
	if p.hasRemoteHandlers && len(p.remoteTargets) == 0 {
		p.installRemoteCommands()
	}
	p.pushNowPlayingInfo(info)
	p.syncRemoteCommandAvailability(info)
	p.activateNowPlayingSessionIfNeeded()
}

func (p *tvosPlayer) refreshNowPlayingAfterSeek() {
	if p.destroyed || !p.nowPlayingActive || p.lastNowPlaying.Live || !loadMediaPlayer() {
		return
	}
	n := &tvosNative
	pool := n.poolPush()
	defer n.poolPop(pool)

	info := p.lastNowPlaying
	info.Artwork = p.nowPlayingArtBytes
	pos := p.target
	if item := n.getObj(p.player, n.selCurrentItem); item != 0 && !p.seeking {
		if cur := secondsAt(n.getCMTime(p.player, n.selCurrentTime)); cur >= 0 {
			pos = cur
		}
	}
	info.Elapsed = max(0, pos)
	info.Rate = float64(n.getFloat32(p.player, n.selRate))
	p.lastNowPlaying.Elapsed = info.Elapsed
	p.lastNowPlaying.Rate = info.Rate
	p.pushNowPlayingInfo(info)
}

func (p *tvosPlayer) pushNowPlayingInfo(info NowPlayingInfo) {
	n := &tvosNative
	mp := &mpNative
	center := p.nowPlayingInfoCenter()
	if center == 0 {
		return
	}
	if !info.Active {
		n.setObj(center, mp.selSetNowPlayingInfo, 0)
		p.clearNowPlayingArtwork()
		return
	}
	dict := n.getObj(objc.ID(objc.GetClass("NSMutableDictionary")), mp.selMutableDict)
	if dict == 0 {
		return
	}
	if info.Title != "" {
		mp.setObjectForKey(dict, mp.selSetObjectForKey, nsString(info.Title), mp.keyTitle)
	}
	if info.Artist != "" {
		mp.setObjectForKey(dict, mp.selSetObjectForKey, nsString(info.Artist), mp.keyArtist)
	}
	if info.Album != "" {
		mp.setObjectForKey(dict, mp.selSetObjectForKey, nsString(info.Album), mp.keyAlbum)
	}
	nsNum := objc.ID(objc.GetClass("NSNumber"))
	if mp.keyMediaType != 0 {
		mediaType := uint32(mpNowPlayingInfoMediaTypeVideo)
		if info.AudioOnly {
			mediaType = mpNowPlayingInfoMediaTypeAudio
		}
		mp.setObjectForKey(dict, mp.selSetObjectForKey, n.withUint32(nsNum, n.selNumberWithUnsignedInt, mediaType), mp.keyMediaType)
	}
	if mp.keyIsLiveStream != 0 {
		mp.setObjectForKey(dict, mp.selSetObjectForKey, mp.numberWithBool(nsNum, mp.selNumberWithBool, info.Live), mp.keyIsLiveStream)
	}
	if !info.Live {
		if info.Duration > 0 {
			mp.setObjectForKey(dict, mp.selSetObjectForKey, mp.numberWithDouble(nsNum, mp.selNumberWithDouble, info.Duration), mp.keyDuration)
		}
		if info.Elapsed >= 0 {
			mp.setObjectForKey(dict, mp.selSetObjectForKey, mp.numberWithDouble(nsNum, mp.selNumberWithDouble, info.Elapsed), mp.keyElapsed)
		}
	}
	mp.setObjectForKey(dict, mp.selSetObjectForKey, mp.numberWithDouble(nsNum, mp.selNumberWithDouble, info.Rate), mp.keyRate)
	if mp.keyDefaultRate != 0 {
		defRate := info.DefaultRate
		if defRate <= 0 {
			defRate = 1.0
		}
		mp.setObjectForKey(dict, mp.selSetObjectForKey, mp.numberWithDouble(nsNum, mp.selNumberWithDouble, defRate), mp.keyDefaultRate)
	}

	var newArt objc.ID
	var newArtBytes []byte
	reusedArt := false
	if len(info.Artwork) > 0 && mp.keyArtwork != 0 {
		if p.nowPlayingArt != 0 && bytes.Equal(p.nowPlayingArtBytes, info.Artwork) {
			mp.setObjectForKey(dict, mp.selSetObjectForKey, p.nowPlayingArt, mp.keyArtwork)
			reusedArt = true
		} else if data := mp.dataWithBytesLength(objc.ID(objc.GetClass("NSData")), mp.selDataWithBytesLength, unsafe.Pointer(&info.Artwork[0]), uintptr(len(info.Artwork))); data != 0 {
			runtime.KeepAlive(info.Artwork)
			if img := n.withObj(objc.ID(objc.GetClass("UIImage")), mp.selImageWithData, data); img != 0 {
				sz := mp.getSize(img, mp.selSize)
				if sz.W > 0 && sz.H > 0 {
					artBytes := bytes.Clone(info.Artwork)
					artBlock := objc.NewBlock(func(_ objc.Block, _ cgSize) objc.ID {
						if len(artBytes) == 0 {
							return 0
						}
						d := mp.dataWithBytesLength(objc.ID(objc.GetClass("NSData")), mp.selDataWithBytesLength, unsafe.Pointer(&artBytes[0]), uintptr(len(artBytes)))
						runtime.KeepAlive(artBytes)
						if d == 0 {
							return 0
						}
						return n.withObj(objc.ID(objc.GetClass("UIImage")), mp.selImageWithData, d)
					})
					alloc := n.getObj(objc.ID(objc.GetClass("MPMediaItemArtwork")), n.selAlloc)
					art := mp.initArtworkWithBounds(alloc, mp.selInitWithBoundsHandler, sz, artBlock)
					artBlock.Release()
					if art != 0 {
						mp.setObjectForKey(dict, mp.selSetObjectForKey, art, mp.keyArtwork)
						newArt = art
						newArtBytes = artBytes
					}
				}
			}
		}
	}
	n.setObj(center, mp.selSetNowPlayingInfo, dict)
	// Release previous artwork only after the center holds the new dictionary.
	if !reusedArt && (newArt != 0 || len(info.Artwork) == 0) {
		p.clearNowPlayingArtwork()
		if newArt != 0 {
			p.nowPlayingArt = newArt
			p.nowPlayingArtBytes = newArtBytes
		}
	}
}

func (p *tvosPlayer) syncRemoteCommandAvailability(info NowPlayingInfo) {
	n := &tvosNative
	mp := &mpNative
	setEnabled := func(cmd objc.ID, enabled bool) {
		if cmd != 0 {
			n.setBool(cmd, mp.selSetEnabled, enabled)
		}
	}
	setEnabled(p.remoteCmds.play, info.Active)
	setEnabled(p.remoteCmds.pause, info.Active)
	setEnabled(p.remoteCmds.toggle, info.Active)
	setEnabled(p.remoteCmds.seek, info.Active && info.CanSeek)
	setEnabled(p.remoteCmds.next, info.Active && info.CanNext)
	setEnabled(p.remoteCmds.previous, info.Active && info.CanPrevious)
	// On iPhone Lock Screen / Control Center, skip ±10s replaces prev/next when both are enabled;
	// keep prev/next prominent for multi-track audio playlists and skip ±10s for video / single items.
	skipEnabled := info.Active && info.CanSeek && (!info.AudioOnly || (!info.CanNext && !info.CanPrevious))
	setEnabled(p.remoteCmds.skipForward, skipEnabled)
	setEnabled(p.remoteCmds.skipBackward, skipEnabled)
}

func (p *tvosPlayer) clearRemoteCommands() {
	n := &tvosNative
	mp := &mpNative
	for _, entry := range p.remoteTargets {
		if entry.cmd != 0 && entry.target != 0 {
			n.setObj(entry.cmd, mp.selRemoveTarget, entry.target)
			n.setBool(entry.cmd, mp.selSetEnabled, false)
			n.getObj(entry.target, n.selRelease)
		}
		if entry.block != 0 {
			entry.block.Release()
		}
	}
	p.remoteTargets = nil
	p.remoteCmds = remoteCommandSet{}
}

func (p *tvosPlayer) setRemoteHandlers(handlers RemoteHandlers) {
	if p.destroyed || !loadMediaPlayer() {
		return
	}
	p.remoteHandlers = handlers
	p.hasRemoteHandlers = handlers.Play != nil || handlers.Pause != nil || handlers.Toggle != nil ||
		handlers.Next != nil || handlers.Previous != nil || handlers.Seek != nil || handlers.Skip != nil

	n := &tvosNative
	pool := n.poolPush()
	defer n.poolPop(pool)

	if !p.hasRemoteHandlers {
		p.clearRemoteCommands()
		return
	}
	if p.nowPlayingSession == 0 && !p.nowPlayingActive {
		return
	}
	p.installRemoteCommands()
}

func (p *tvosPlayer) installRemoteCommands() {
	n := &tvosNative
	mp := &mpNative
	handlers := p.remoteHandlers

	p.clearRemoteCommands()
	p.ensureNowPlayingSession()
	center := p.remoteCommandCenter()
	if center == 0 {
		return
	}
	bindSimple := func(cmdSel objc.SEL, fn func(), dst *objc.ID) {
		cmd := n.getObj(center, cmdSel)
		if cmd == 0 {
			return
		}
		if fn == nil {
			n.setBool(cmd, mp.selSetEnabled, false)
			return
		}
		*dst = cmd
		n.setBool(cmd, mp.selSetEnabled, true)
		blk := objc.NewBlock(func(_ objc.Block, _ objc.ID) int64 {
			fn()
			return mpRemoteCommandHandlerStatusSuccess
		})
		target := mp.addTargetWithHandler(cmd, mp.selAddTargetWithHandler, blk)
		if target != 0 {
			n.getObj(target, n.selRetain)
		}
		p.remoteTargets = append(p.remoteTargets, remoteCommandTarget{cmd: cmd, target: target, block: blk})
	}
	bindSimple(mp.selPlayCommand, handlers.Play, &p.remoteCmds.play)
	bindSimple(mp.selPauseCommand, handlers.Pause, &p.remoteCmds.pause)
	bindSimple(mp.selTogglePlayPauseCmd, handlers.Toggle, &p.remoteCmds.toggle)
	bindSimple(mp.selNextTrackCommand, handlers.Next, &p.remoteCmds.next)
	bindSimple(mp.selPreviousTrackCommand, handlers.Previous, &p.remoteCmds.previous)

	if seekCmd := n.getObj(center, mp.selChangePositionCommand); seekCmd != 0 {
		if handlers.Seek == nil {
			n.setBool(seekCmd, mp.selSetEnabled, false)
		} else {
			p.remoteCmds.seek = seekCmd
			n.setBool(seekCmd, mp.selSetEnabled, true)
			blk := objc.NewBlock(func(_ objc.Block, ev objc.ID) int64 {
				if ev == 0 {
					return mpRemoteCommandHandlerStatusCommandFailed
				}
				pos := mp.getFloat64(ev, mp.selPositionTime)
				handlers.Seek(pos)
				return mpRemoteCommandHandlerStatusSuccess
			})
			target := mp.addTargetWithHandler(seekCmd, mp.selAddTargetWithHandler, blk)
			if target != 0 {
				n.getObj(target, n.selRetain)
			}
			p.remoteTargets = append(p.remoteTargets, remoteCommandTarget{cmd: seekCmd, target: target, block: blk})
		}
	}

	bindSkip := func(cmdSel objc.SEL, sign float64, dst *objc.ID) {
		cmd := n.getObj(center, cmdSel)
		if cmd == 0 {
			return
		}
		if handlers.Skip == nil {
			n.setBool(cmd, mp.selSetEnabled, false)
			return
		}
		*dst = cmd
		nsNum := objc.ID(objc.GetClass("NSNumber"))
		intervalNum := mp.numberWithDouble(nsNum, mp.selNumberWithDouble, defaultRemoteSkipInterval)
		if intervalNum != 0 {
			intervals := n.arrayWithObjects(objc.ID(objc.GetClass("NSArray")), n.selArrayWithObjectsCount, unsafe.Pointer(&intervalNum), 1)
			if intervals != 0 {
				n.setObj(cmd, mp.selSetPreferredIntervals, intervals)
			}
		}
		n.setBool(cmd, mp.selSetEnabled, true)
		blk := objc.NewBlock(func(_ objc.Block, ev objc.ID) int64 {
			delta := defaultRemoteSkipInterval
			if ev != 0 {
				if iv := mp.getFloat64(ev, mp.selInterval); iv > 0 {
					delta = iv
				}
			}
			handlers.Skip(sign * delta)
			return mpRemoteCommandHandlerStatusSuccess
		})
		target := mp.addTargetWithHandler(cmd, mp.selAddTargetWithHandler, blk)
		if target != 0 {
			n.getObj(target, n.selRetain)
		}
		p.remoteTargets = append(p.remoteTargets, remoteCommandTarget{cmd: cmd, target: target, block: blk})
	}
	bindSkip(mp.selSkipForwardCommand, 1, &p.remoteCmds.skipForward)
	bindSkip(mp.selSkipBackwardCommand, -1, &p.remoteCmds.skipBackward)

	p.syncRemoteCommandAvailability(p.lastNowPlaying)
}
