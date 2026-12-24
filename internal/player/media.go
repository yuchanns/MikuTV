package player

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuchanns/MikuTV/internal/provider"
)

const (
	speedBucketWidth = 100 * time.Millisecond
	speedBucketCount = 15
	speedMinWindow   = 250 * time.Millisecond
	hlsMaxChildren   = 4096
)

var mediaTrace = os.Getenv("MIKUTV_NAV_TRACE") == "1"

type hlsChildEntry struct {
	resource provider.PlaybackResource
	playlist bool
	usedAt   uint64
	refs     int
}

type speedBucket struct {
	slot  int64
	bytes int64
}

type speedMeter struct {
	mu          sync.Mutex
	origin      time.Time
	firstAt     time.Time
	buckets     [speedBucketCount]speedBucket
	transferBps float64
}

func (s *speedMeter) recordTransfer(bytes int64, elapsed time.Duration) {
	if bytes < 32<<10 && elapsed < 250*time.Millisecond {
		return
	}
	secs := elapsed.Seconds()
	if secs < 0.001 {
		secs = 0.001
	}
	bps := float64(bytes) / secs
	s.mu.Lock()
	if s.transferBps == 0 {
		s.transferBps = bps
	} else {
		s.transferBps = 0.35*bps + 0.65*s.transferBps
	}
	s.mu.Unlock()
}

func (s *speedMeter) activeTransferBps() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.transferBps
}

func (s *speedMeter) record(n int64, now time.Time) {
	if n <= 0 {
		return
	}
	s.mu.Lock()
	if s.origin.IsZero() {
		s.origin = now
	}
	if s.firstAt.IsZero() {
		s.firstAt = now
	}
	elapsed := now.Sub(s.origin)
	if elapsed < 0 {
		elapsed = 0
	}
	slot := int64(elapsed/speedBucketWidth) + 1
	b := &s.buckets[slot%speedBucketCount]
	if b.slot == slot {
		b.bytes += n
	} else {
		b.slot = slot
		b.bytes = n
	}
	s.mu.Unlock()
}

func (s *speedMeter) bytesPerSecond(now time.Time) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.firstAt.IsZero() || s.origin.IsZero() {
		return 0
	}
	elapsed := now.Sub(s.origin)
	if elapsed < 0 {
		return 0
	}
	curSlot := int64(elapsed/speedBucketWidth) + 1
	minSlot := curSlot - speedBucketCount + 1
	var total int64
	for _, b := range s.buckets {
		if b.slot >= minSlot && b.slot <= curSlot {
			total += b.bytes
		}
	}
	if total == 0 {
		return 0
	}
	window := now.Sub(s.firstAt)
	maxWindow := time.Duration(speedBucketCount) * speedBucketWidth
	if window < speedMinWindow {
		window = speedMinWindow
	} else if window > maxWindow {
		window = maxWindow
	}
	return float64(total) / window.Seconds()
}

type countingReader struct {
	r     io.Reader
	meter *speedMeter
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.meter.record(int64(n), time.Now())
	}
	return n, err
}

// Media publishes only the resources of one resolved playback over loopback.
// The native HLS client can seek in those resources without proxying a CDN URL
// or receiving the source account's request headers.
type Media struct {
	URL              string
	VideoRange       string
	AudioOnly        bool
	server           *http.Server
	transport        provider.PlaybackTransport
	prefix           string
	mux              *http.ServeMux
	ctx              context.Context
	cancel           context.CancelFunc
	wg               sync.WaitGroup
	mu               sync.Mutex
	closed           bool
	hlsChildren      map[string]hlsChildEntry
	hlsPlaylistRefs  map[string]map[string]struct{}
	hlsSeq           uint64
	hlsPrefetchBody  string
	hlsPrefetchUntil time.Time
	hlsLive          bool
	cache            *segmentCache
	direct           *directBuffer
	tracks           []*dashTrack
	audioTracks      []provider.PlaybackTrack
	audioOptionNames map[string]string
	audioCodecs      map[string]string
	defaultAudioID       string
	activeAudioID        string
	activeAudioName      string
	activeAudioTrack     *dashTrack
	activeAudioInitTries uint8
	bandwidthBps         float64
	primaryURLs      []string
	lastURL          atomic.Pointer[string]
	failure          atomic.Pointer[provider.ErrorCode]
	speed            speedMeter
}

func OpenMedia(ctx context.Context, playback provider.Playback) (*Media, error) {
	return OpenMediaWithAudio(ctx, playback, "")
}

func OpenMediaWithAudio(ctx context.Context, playback provider.Playback, selectedAudioID string) (*Media, error) {
	if playback.Transport == nil {
		return nil, &provider.Error{Code: provider.Unsupported}
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	mctx, mcancel := context.WithCancel(context.Background())
	m := &Media{
		transport: playback.Transport, prefix: "/" + rand.Text() + "/",
		mux: http.NewServeMux(), ctx: mctx, cancel: mcancel,
		hlsChildren:     make(map[string]hlsChildEntry),
		hlsPlaylistRefs: make(map[string]map[string]struct{}),
		speed:           speedMeter{origin: time.Now()},
	}
	m.mux.HandleFunc(m.prefix+"c/", m.serveHLSChild)
	for _, stream := range playback.Plan.Streams {
		streamCtx := ctx
		var streamStop context.CancelFunc
		if len(playback.Plan.Streams) > 1 && stream.Format == provider.PlaybackHLS {
			streamCtx, streamStop = context.WithTimeout(ctx, 4*time.Second)
		}
		name, isAudio, err := m.prepareStream(streamCtx, stream, selectedAudioID)
		if streamStop != nil {
			streamStop()
		}
		if err != nil {
			if ctx.Err() != nil {
				mcancel()
				listener.Close()
				return nil, err
			}
			m.recordFailure(err)
			continue
		}
		m.AudioOnly = isAudio
		m.URL = "http://" + listener.Addr().String() + m.prefix + name
		m.failure.Store(nil)
		m.server = &http.Server{
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       120 * time.Second,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Host != listener.Addr().String() || r.Method != http.MethodGet && r.Method != http.MethodHead {
					http.NotFound(w, r)
					return
				}
				m.mux.ServeHTTP(w, r)
			}),
		}
		go m.server.Serve(listener)
		return m, nil
	}
	mcancel()
	listener.Close()
	if code := m.Failure(); code != "" {
		return nil, &provider.Error{Code: code}
	}
	return nil, &provider.Error{Code: provider.Unsupported}
}

func (m *Media) Failure() provider.ErrorCode {
	if code := m.failure.Load(); code != nil {
		return *code
	}
	return ""
}

func (m *Media) recordFailure(err error) {
	code := provider.CodeOf(err)
	if code != provider.Canceled {
		m.failure.Store(&code)
	}
}

func (m *Media) Close() {
	if m == nil {
		return
	}
	m.closeResources(true)
}

// CloseAsync cancels in-flight upstream requests immediately and shuts down
// the loopback server and prefetch workers in the background so UI-thread
// transitions (such as moving focus away from an inline preview) never stall.
func (m *Media) CloseAsync() {
	if m == nil {
		return
	}
	m.closeResources(false)
}

func (m *Media) closeResources(wait bool) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	tracks := m.tracks
	cache := m.cache
	direct := m.direct
	m.mu.Unlock()
	if m.cancel != nil {
		m.cancel()
	}
	cleanup := func() {
		for _, track := range tracks {
			track.close()
		}
		if cache != nil {
			cache.close()
		}
		if direct != nil {
			direct.close()
		}
		if m.server != nil {
			_ = m.server.Close()
		}
		m.wg.Wait()
	}
	if wait {
		cleanup()
		return
	}
	go cleanup()
}

// BytesPerSecond returns the recent downstream transfer rate observed by this
// media proxy across video, audio, and playlist fetches.
func (m *Media) BytesPerSecond(now time.Time) float64 {
	if m == nil {
		return 0
	}
	return m.speed.bytesPerSecond(now)
}

// TransferBps returns the EWMA active transfer rate observed while downloading
// segments, unaffected by idle periods when the forward buffer is full.
func (m *Media) TransferBps() float64 {
	if m == nil {
		return 0
	}
	return m.speed.activeTransferBps()
}

// BandwidthBps returns the nominal byte rate required by the active stream.
func (m *Media) BandwidthBps() float64 {
	if m == nil {
		return 0
	}
	return m.bandwidthBps
}

// HasHealthyBackup reports whether the primary stream has another unpenalized CDN host.
func (m *Media) HasHealthyBackup() bool {
	if m == nil || len(m.primaryURLs) < 2 {
		return false
	}
	reporter, ok := m.transport.(provider.PlaybackHealthReporter)
	if !ok {
		return false
	}
	current := ""
	if p := m.lastURL.Load(); p != nil {
		current = *p
	}
	return reporter.HasHealthyAlternative(m.primaryURLs, current)
}

func (m *Media) AudioTracks() []provider.PlaybackTrack {
	if m == nil || len(m.audioTracks) == 0 {
		return nil
	}
	return slices.Clone(m.audioTracks)
}

func (m *Media) DefaultAudioID() string {
	if m == nil {
		return ""
	}
	return m.defaultAudioID
}

func (m *Media) ActiveAudioID() string {
	if m == nil {
		return ""
	}
	return m.activeAudioID
}

func (m *Media) AudioOptionName(trackID string) (string, bool) {
	if m == nil || len(m.audioOptionNames) == 0 {
		return "", false
	}
	name, ok := m.audioOptionNames[trackID]
	return name, ok
}

func (m *Media) CanSwitchAudioInPlace(fromID, toID string) bool {
	if m == nil || fromID == "" || toID == "" {
		return false
	}
	if _, ok := m.audioOptionNames[fromID]; !ok {
		return false
	}
	if _, ok := m.audioOptionNames[toID]; !ok {
		return false
	}
	return m.audioCodecs[fromID] != "" && m.audioCodecs[fromID] == m.audioCodecs[toID]
}

func supportedAudioCodec(codec string) bool {
	c := strings.ToLower(strings.TrimSpace(codec))
	if c == "" {
		return true
	}
	return strings.HasPrefix(c, "mp4a.") || c == "ec-3" || c == "ac-3"
}

func audioCodecFamily(codec string) string {
	c := strings.ToLower(strings.TrimSpace(codec))
	switch {
	case strings.HasPrefix(c, "mp4a."):
		return "mp4a"
	case c == "ec-3":
		return "ec-3"
	case c == "ac-3":
		return "ac-3"
	default:
		return c
	}
}

func directMediaEndpoint(contentType string, urls []string, hintAudio bool) (name, resolvedCT string, isAudio bool, supported bool) {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	var ext string
	for _, raw := range urls {
		if u, err := url.Parse(raw); err == nil {
			if e := strings.ToLower(path.Ext(u.Path)); e != "" {
				ext = e
				break
			}
		}
	}
	// tvOS AVPlayer does not natively decode Ogg containers (.ogg / audio/ogg).
	if ct == "audio/ogg" || ct == "application/ogg" || ext == ".ogg" || ext == ".oga" {
		return "", "", true, false
	}
	switch ct {
	case "audio/mpeg", "audio/mp3":
		return "audio.mp3", "audio/mpeg", true, true
	case "audio/flac", "audio/x-flac":
		return "audio.flac", "audio/flac", true, true
	case "audio/mp4", "audio/m4a", "audio/x-m4a":
		return "audio.m4a", "audio/mp4", true, true
	case "audio/aac", "audio/aacp":
		return "audio.aac", "audio/aac", true, true
	case "audio/wav", "audio/x-wav", "audio/wave":
		return "audio.wav", "audio/wav", true, true
	case "audio/x-caf", "audio/caf":
		return "audio.caf", "audio/x-caf", true, true
	}
	switch ext {
	case ".mp3":
		return "audio.mp3", "audio/mpeg", true, true
	case ".flac":
		return "audio.flac", "audio/flac", true, true
	case ".m4a":
		return "audio.m4a", "audio/mp4", true, true
	case ".aac":
		return "audio.aac", "audio/aac", true, true
	case ".wav":
		return "audio.wav", "audio/wav", true, true
	case ".caf":
		return "audio.caf", "audio/x-caf", true, true
	}
	if hintAudio || strings.HasPrefix(ct, "audio/") {
		if ct == "" {
			ct = "audio/mp4"
		}
		return "audio.m4a", ct, true, true
	}
	return "video.mp4", contentType, false, true
}

func (m *Media) prepareStream(ctx context.Context, stream provider.PlaybackStream, selectedAudioID string) (string, bool, error) {
	m.activeAudioTrack = nil
	m.activeAudioInitTries = 0
	primary := stream.Video
	audioOnly := false
	if len(primary.Resource.URLs) == 0 && stream.Audio != nil {
		primary = *stream.Audio
		audioOnly = true
	}
	if mediaTrace {
		host := ""
		if len(primary.Resource.URLs) > 0 {
			if u, err := url.Parse(primary.Resource.URLs[0]); err == nil {
				host = u.Hostname()
			}
		}
		log.Printf("player-media: open format=%s audioOnly=%t host=%s ct=%q", stream.Format, audioOnly, host, primary.ContentType)
	}
	switch stream.Format {
	case provider.PlaybackDirect:
		name, ct, isAudio, supported := directMediaEndpoint(primary.ContentType, primary.Resource.URLs, audioOnly)
		if !supported {
			return "", isAudio, &provider.Error{Code: provider.Unsupported}
		}
		m.primaryURLs = primary.Resource.URLs
		m.bandwidthBps = float64(max(primary.Bandwidth, 0)) / 8.0
		buf := newDirectBuffer(m, primary.Resource, ct, isAudio)
		m.mu.Lock()
		m.direct = buf
		m.mu.Unlock()
		m.mux.HandleFunc(m.prefix+name, buf.serve)
		return name, isAudio, nil
	case provider.PlaybackHLS:
		body, err := m.fetchPlaylist(ctx, primary.Resource)
		if err != nil {
			return "", audioOnly, err
		}
		m.primaryURLs = primary.Resource.URLs
		m.bandwidthBps = float64(max(primary.Bandwidth, 0)) / 8.0
		m.mu.Lock()
		m.hlsLive = stream.Live
		m.hlsPrefetchBody = body
		m.hlsPrefetchUntil = time.Now().Add(750 * time.Millisecond)
		m.mu.Unlock()
		m.registerResource("stream.m3u8", primary.Resource, primary.ContentType, true)
		return "stream.m3u8", audioOnly, nil
	case provider.PlaybackDASH:
		video, initData, initCR, dynamicRange, err := m.readTrack(ctx, stream.Video, true)
		if err != nil {
			return "", false, err
		}
		rawAudio := stream.AudioTracks
		if len(rawAudio) == 0 && stream.Audio != nil {
			rawAudio = []provider.PlaybackTrack{*stream.Audio}
		}
		candidates := make([]provider.PlaybackTrack, 0, len(rawAudio))
		seenIDs := make(map[string]bool, len(rawAudio))
		for i, track := range rawAudio {
			if !supportedAudioCodec(track.Codec) {
				continue
			}
			track.ID = strings.TrimSpace(track.ID)
			if track.ID == "" {
				track.ID = fmt.Sprintf("audio-%d", i)
			}
			if seenIDs[track.ID] {
				continue
			}
			seenIDs[track.ID] = true
			track.Label = strings.TrimSpace(track.Label)
			if track.Label == "" {
				if len(candidates) == 0 {
					track.Label = "Audio"
				} else {
					track.Label = fmt.Sprintf("Audio %d", len(candidates)+1)
				}
			}
			candidates = append(candidates, track)
		}
		desiredIdx := 0
		if selectedAudioID != "" {
			if idx := slices.IndexFunc(candidates, func(t provider.PlaybackTrack) bool { return t.ID == selectedAudioID }); idx >= 0 {
				desiredIdx = idx
			}
		} else if idx := slices.IndexFunc(candidates, func(t provider.PlaybackTrack) bool { return t.Default }); idx >= 0 {
			desiredIdx = idx
		}

		desiredFamily := ""
		if len(candidates) > 0 {
			desiredFamily = audioCodecFamily(candidates[desiredIdx].Codec)
		}
		results := make([]audioReadResult, len(candidates))
		if len(candidates) == 1 {
			results[0] = m.readAudioTrack(ctx, candidates[0], true)
		} else if len(candidates) > 1 {
			var wg sync.WaitGroup
			for i, track := range candidates {
				probeInit := desiredFamily == "" || audioCodecFamily(track.Codec) == desiredFamily
				wg.Add(1)
				go func(idx int, tr provider.PlaybackTrack, probe bool) {
					defer wg.Done()
					results[idx] = m.readAudioTrack(ctx, tr, probe)
				}(i, track, probeInit)
			}
			wg.Wait()
		}

		audioTracks := make([]provider.PlaybackTrack, 0, len(candidates))
		audioFragments := make([][]fragment, 0, len(candidates))
		audioInits := make([]audioReadResult, 0, len(candidates))
		activeIdx := -1
		for i, track := range candidates {
			if results[i].err != nil {
				if i == desiredIdx {
					return "", false, results[i].err
				}
				continue
			}
			if i == desiredIdx {
				activeIdx = len(audioTracks)
			}
			if track.Channels == "" && results[i].channels != "" {
				track.Channels = results[i].channels
			}
			audioTracks = append(audioTracks, track)
			audioFragments = append(audioFragments, results[i].fragments)
			audioInits = append(audioInits, results[i])
		}
		if len(candidates) > 0 && len(audioTracks) == 0 {
			return "", false, results[desiredIdx].err
		}
		if activeIdx < 0 && len(audioTracks) > 0 {
			activeIdx = 0
		}

		m.VideoRange = dynamicRange
		m.primaryURLs = stream.Video.Resource.URLs
		totalBandwidth := stream.Video.Bandwidth
		if activeIdx >= 0 {
			totalBandwidth += audioTracks[activeIdx].Bandwidth
		}
		m.bandwidthBps = float64(max(totalBandwidth, 0)) / 8.0
		m.cache = newSegmentCache(dynamicRange == "PQ" || dynamicRange == "HLG")
		// Register handlers only once all indexes have been read. An alternate
		// representation can be tried without leaving partial handlers behind.
		m.registerPlaylist("video.m3u8", mediaPlaylist("video.mp4", *stream.Video.Init, video, stream.Live))
		videoTrack := newDashTrack(m.ctx, "video.mp4", stream.Video.Resource, "video/mp4", stream.Video.Bandwidth, true, *stream.Video.Init, video)
		m.cache.seedInit(videoTrack, *stream.Video.Init, initData, initCR)
		m.registerDashTrack(videoTrack)

		activeFamily := ""
		if activeIdx >= 0 {
			activeFamily = audioCodecFamily(audioTracks[activeIdx].Codec)
		}
		m.audioTracks = audioTracks
		m.audioCodecs = make(map[string]string, len(audioTracks))
		for i, track := range audioTracks {
			m.audioCodecs[track.ID] = audioCodecFamily(track.Codec)
			if i == 0 || track.Default {
				if m.defaultAudioID == "" || track.Default {
					m.defaultAudioID = track.ID
				}
			}
			if activeFamily != "" && audioCodecFamily(track.Codec) != activeFamily {
				continue
			}
			playlistName, mediaName := audioNames(i)
			m.registerPlaylist(playlistName, mediaPlaylist(mediaName, *track.Init, audioFragments[i], stream.Live))
			audioTrack := newDashTrack(m.ctx, mediaName, track.Resource, "audio/mp4", track.Bandwidth, false, *track.Init, audioFragments[i])
			if i == activeIdx {
				m.activeAudioID = track.ID
				m.activeAudioName = mediaName
				m.activeAudioTrack = audioTrack
				switch {
				case audioInits[i].initFailed:
					m.activeAudioInitTries = 1
				case len(audioInits[i].initData) == 0:
					m.activeAudioInitTries = 2
				}
			}
			if len(audioInits[i].initData) > 0 && audioInits[i].initCR != "" {
				m.cache.seedInit(audioTrack, *track.Init, audioInits[i].initData, audioInits[i].initCR)
			}
			m.registerDashTrack(audioTrack)
		}
		playlistBody, optionNames := buildMasterPlaylist(stream, audioTracks, activeIdx, dynamicRange)
		m.audioOptionNames = optionNames
		m.registerPlaylist("stream.m3u8", playlistBody)
		return "stream.m3u8", false, nil
	}
	return "", false, &provider.Error{Code: provider.Unsupported}
}

type audioReadResult struct {
	fragments  []fragment
	initData   []byte
	initCR     string
	channels   string
	initFailed bool
	err        error
}

// VerifyActiveAudioInit checks a replacement's active DASH audio initialization
// segment and seeds the cache on success, counting any preparation channel probe
// toward the two total attempts. Callers holding a usable fallback media can
// reject a replacement whose required EXT-X-MAP bytes remain unreadable.
func (m *Media) VerifyActiveAudioInit(ctx context.Context) error {
	if m == nil || m.activeAudioTrack == nil || m.cache == nil {
		return nil
	}
	for left := m.activeAudioInitTries; left > 0; left-- {
		initData, initCR, err := m.readRange(ctx, m.activeAudioTrack.resource, m.activeAudioTrack.init)
		if err != nil {
			if left == 1 || ctx.Err() != nil {
				return err
			}
			continue
		}
		m.cache.seedInit(m.activeAudioTrack, m.activeAudioTrack.init, initData, initCR)
		m.activeAudioInitTries = 0
		return nil
	}
	return nil
}

func (m *Media) readAudioTrack(ctx context.Context, track provider.PlaybackTrack, probeInit bool) audioReadResult {
	frags, _, _, _, err := m.readTrack(ctx, track, false)
	if err != nil {
		return audioReadResult{err: err}
	}
	if !probeInit || track.Channels != "" || track.Init == nil {
		return audioReadResult{fragments: frags, channels: track.Channels}
	}
	initData, initCR, initErr := m.readRange(ctx, track.Resource, *track.Init)
	if initErr != nil {
		return audioReadResult{fragments: frags, initFailed: true}
	}
	return audioReadResult{
		fragments: frags,
		initData:  initData,
		initCR:    initCR,
		channels:  audioChannels(initData, track.Codec),
	}
}

func (m *Media) readTrack(ctx context.Context, track provider.PlaybackTrack, video bool) ([]fragment, []byte, string, string, error) {
	if track.Index == nil || track.Init == nil {
		return nil, nil, "", "", &provider.Error{Code: provider.Unsupported}
	}
	index, _, err := m.readRange(ctx, track.Resource, *track.Index)
	if err != nil {
		return nil, nil, "", "", err
	}
	fragments, err := segmentIndex(index, track.Index.First)
	if err != nil {
		return nil, nil, "", "", err
	}
	if !video {
		return fragments, nil, "", "", nil
	}
	initial, contentRange, err := m.readRange(ctx, track.Resource, *track.Init)
	if err != nil {
		return nil, nil, "", "", err
	}
	return fragments, initial, contentRange, videoRange(initial, track.Codec), nil
}

func (m *Media) readRange(ctx context.Context, resource provider.PlaybackResource, r provider.PlaybackRange) ([]byte, string, error) {
	// A sidx has at most 65535 12-byte entries. Allow room for other initialization
	// boxes, and reject a range that is too large to be playback metadata.
	const maxMetadata = 8 << 20
	if r.First < 0 || r.Last < r.First || r.Last-r.First >= maxMetadata {
		return nil, "", &provider.Error{Code: provider.Unsupported}
	}
	byteRange := fmt.Sprintf("bytes=%d-%d", r.First, r.Last)
	response, err := m.transport.OpenResource(ctx, resource, http.MethodGet, byteRange)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	contentRange := response.Header.Get("Content-Range")
	expected := fmt.Sprintf("bytes %d-%d/", r.First, r.Last)
	if response.StatusCode != http.StatusPartialContent || !strings.HasPrefix(contentRange, expected) {
		return nil, "", &provider.Error{Code: provider.Unsupported}
	}
	result := make([]byte, int(r.Last-r.First+1))
	started := time.Now()
	_, err = io.ReadFull(&countingReader{r: response.Body, meter: &m.speed}, result)
	if err != nil {
		return nil, "", &provider.Error{Code: provider.Network, Cause: err}
	}
	m.speed.recordTransfer(int64(len(result)), time.Since(started))
	return result, contentRange, nil
}

func audioNames(index int) (playlist, media string) {
	if index == 0 {
		return "audio.m3u8", "audio.mp4"
	}
	return fmt.Sprintf("audio-%d.m3u8", index), fmt.Sprintf("audio-%d.mp4", index)
}

func mediaPlaylist(name string, init provider.PlaybackRange, fragments []fragment, live bool) string {
	var text strings.Builder
	var target float64
	for _, part := range fragments {
		target = max(target, part.duration)
	}
	fmt.Fprintf(&text, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n",
		int(math.Ceil(target)))
	if !live {
		text.WriteString("#EXT-X-PLAYLIST-TYPE:VOD\n")
	}
	fmt.Fprintf(&text, "#EXT-X-MAP:URI=%q,BYTERANGE=%q\n", name, fmt.Sprintf("%d@%d", init.Last-init.First+1, init.First))
	for _, part := range fragments {
		fmt.Fprintf(&text, "#EXTINF:%.6f,\n#EXT-X-BYTERANGE:%d@%d\n%s\n", part.duration, part.Last-part.First+1, part.First, name)
	}
	if !live {
		text.WriteString("#EXT-X-ENDLIST\n")
	}
	return text.String()
}

var codecName = regexp.MustCompile("^[A-Za-z0-9.-]+$")

func masterPlaylist(stream provider.PlaybackStream, audioTracks []provider.PlaybackTrack, dynamicRange string) string {
	body, _ := buildMasterPlaylist(stream, audioTracks, 0, dynamicRange)
	return body
}

func buildMasterPlaylist(stream provider.PlaybackStream, audioTracks []provider.PlaybackTrack, activeIdx int, dynamicRange string) (string, map[string]string) {
	var text strings.Builder
	text.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	codecs := stream.Video.Codec
	bandwidth := stream.Video.Bandwidth
	if !codecName.MatchString(codecs) {
		codecs = ""
	}
	if activeIdx < 0 || activeIdx >= len(audioTracks) {
		activeIdx = 0
	}
	activeFamily := ""
	if len(audioTracks) > 0 {
		activeFamily = audioCodecFamily(audioTracks[activeIdx].Codec)
	}
	maxAudioBandwidth := 0
	seenNames := make(map[string]int, len(audioTracks))
	optionNames := make(map[string]string, len(audioTracks))
	emittedAudio := 0
	for i, sound := range audioTracks {
		if activeFamily != "" && audioCodecFamily(sound.Codec) != activeFamily {
			continue
		}
		playlistName, _ := audioNames(i)
		name := strings.TrimSpace(sound.Label)
		if name == "" {
			if i == 0 {
				name = "Audio"
			} else {
				name = fmt.Sprintf("Audio %d", i+1)
			}
		}
		seenNames[name]++
		if seenNames[name] > 1 {
			name = fmt.Sprintf("%s (%d)", name, seenNames[name])
		}
		if sound.ID != "" {
			optionNames[sound.ID] = name
		}
		def := "NO"
		if i == activeIdx {
			def = "YES"
			if codecName.MatchString(sound.Codec) {
				if codecs != "" {
					codecs += ","
				}
				codecs += sound.Codec
			}
		}
		if sound.Bandwidth > maxAudioBandwidth {
			maxAudioBandwidth = sound.Bandwidth
		}
		var channelsAttr string
		if ch := provider.SanitizeAudioChannels(sound.Channels); ch != "" {
			channelsAttr = fmt.Sprintf(",CHANNELS=%q", ch)
		}
		fmt.Fprintf(&text, "#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=%q,DEFAULT=%s,AUTOSELECT=%s%s,URI=%q\n",
			name, def, def, channelsAttr, playlistName)
		emittedAudio++
	}
	bandwidth += maxAudioBandwidth
	fmt.Fprintf(&text, "#EXT-X-STREAM-INF:BANDWIDTH=%d,RESOLUTION=%dx%d,CODECS=%q,VIDEO-RANGE=%s",
		bandwidth, stream.Video.Width, stream.Video.Height, codecs, dynamicRange)
	if stream.Video.FrameRate > 0 {
		fmt.Fprintf(&text, ",FRAME-RATE=%.3f", stream.Video.FrameRate)
	}
	if emittedAudio > 0 {
		text.WriteString(",AUDIO=\"audio\"")
	}
	text.WriteString("\nvideo.m3u8\n")
	return text.String(), optionNames
}

func (m *Media) registerPlaylist(name, body string) {
	m.mux.HandleFunc(m.prefix+name, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if r.Method == http.MethodGet {
			io.WriteString(w, body)
		}
	})
}

func (m *Media) registerResource(name string, resource provider.PlaybackResource, mediaType string, playlist bool) {
	m.mux.HandleFunc(m.prefix+name, func(w http.ResponseWriter, request *http.Request) {
		if playlist {
			m.servePlaylist(w, request, resource)
			return
		}
		m.serveDirectResource(w, request, resource, mediaType)
	})
}

func (m *Media) serveDirectResource(w http.ResponseWriter, request *http.Request, resource provider.PlaybackResource, mediaType string) {
	started := time.Now()
	byteRange := request.Header.Get("Range")
	response, err := m.transport.OpenResource(request.Context(), resource, request.Method, byteRange)
	if err != nil {
		if mediaTrace && request.Context().Err() == nil {
			log.Printf("player-media: direct open failed method=%s range=%q elapsed=%s err=%v",
				request.Method, byteRange, time.Since(started).Round(time.Millisecond), err)
		}
		m.recordFailure(err)
		http.Error(w, "Media unavailable", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	if mediaTrace {
		if hdrWait := time.Since(started); hdrWait >= time.Second {
			log.Printf("player-media: slow direct header status=%d range=%q wait=%s",
				response.StatusCode, byteRange, hdrWait.Round(time.Millisecond))
		}
	}
	if response.Request != nil && response.Request.URL != nil {
		u := response.Request.URL.String()
		m.lastURL.Store(&u)
	}
	for _, name := range []string{"Accept-Ranges", "Content-Length", "Content-Range", "Content-Type"} {
		if value := response.Header.Get(name); value != "" {
			w.Header().Set(name, value)
		}
	}
	if mediaType != "" {
		w.Header().Set("Content-Type", mediaType)
	}
	w.WriteHeader(response.StatusCode)
	if request.Method == http.MethodGet {
		buf := make([]byte, 128*1024)
		n, copyErr := io.CopyBuffer(w, &countingReader{r: response.Body, meter: &m.speed}, buf)
		m.speed.recordTransfer(n, time.Since(started))
		if mediaTrace && copyErr != nil && request.Context().Err() == nil {
			log.Printf("player-media: direct copy ended early bytes=%d range=%q elapsed=%s err=%v",
				n, byteRange, time.Since(started).Round(time.Millisecond), copyErr)
		}
	}
}

var playlistURI = regexp.MustCompile("URI=\"([^\"]+)\"")

func (m *Media) fetchPlaylist(ctx context.Context, resource provider.PlaybackResource) (string, error) {
	res, err := m.transport.OpenResource(ctx, resource, http.MethodGet, "")
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.Request != nil && res.Request.URL != nil {
		u := res.Request.URL.String()
		m.lastURL.Store(&u)
	}
	var body strings.Builder
	pending := make(map[string]hlsChildEntry)
	addChild := func(value string, isPlaylist bool) string {
		name, entry, ok := m.resolvePlaylistChild(res.Request.URL, value, resource.Headers, isPlaylist)
		if !ok {
			return "unavailable"
		}
		if prev, exists := pending[name]; exists {
			entry.playlist = entry.playlist || prev.playlist
		}
		pending[name] = entry
		return m.prefix + "c/" + name
	}
	scanner := bufio.NewScanner(&countingReader{r: res.Body, meter: &m.speed})
	scanner.Buffer(make([]byte, 4096), 1<<20)
	nextIsPlaylist := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case strings.HasPrefix(line, "#"):
			if strings.HasPrefix(line, "#EXT-X-STREAM-INF") {
				nextIsPlaylist = true
			}
			uriIsPlaylist := strings.HasPrefix(line, "#EXT-X-MEDIA:") || strings.HasPrefix(line, "#EXT-X-I-FRAME-STREAM-INF:")
			line = playlistURI.ReplaceAllStringFunc(line, func(pattern string) string {
				match := playlistURI.FindStringSubmatch(pattern)
				return "URI=" + strconv.Quote(addChild(match[1], uriIsPlaylist))
			})
		case line != "":
			line = addChild(line, nextIsPlaylist)
			nextIsPlaylist = false
		}
		body.WriteString(line)
		body.WriteByte('\n')
	}
	if err := scanner.Err(); err != nil || !strings.HasPrefix(body.String(), "#EXTM3U\n") {
		return "", errors.New("invalid HLS playlist")
	}
	playlistKey := ""
	if len(resource.URLs) > 0 {
		playlistKey = resource.URLs[0]
	} else if res.Request != nil && res.Request.URL != nil {
		playlistKey = res.Request.URL.String()
	}
	m.commitPlaylistChildren(playlistKey, pending)
	return body.String(), nil
}

func (m *Media) servePlaylist(w http.ResponseWriter, r *http.Request, resource provider.PlaybackResource) {
	var body string
	isRoot := r.URL.Path == m.prefix+"stream.m3u8"
	if isRoot {
		m.mu.Lock()
		if m.hlsPrefetchBody != "" && time.Now().Before(m.hlsPrefetchUntil) {
			body = m.hlsPrefetchBody
		}
		m.hlsPrefetchBody = ""
		m.hlsPrefetchUntil = time.Time{}
		m.mu.Unlock()
	}
	if body == "" {
		var err error
		body, err = m.fetchPlaylist(r.Context(), resource)
		if err != nil {
			m.recordFailure(err)
			http.Error(w, "Playlist unavailable", http.StatusBadGateway)
			return
		}
	}
	m.mu.Lock()
	live := m.hlsLive
	m.mu.Unlock()
	if live {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method == http.MethodGet {
		io.WriteString(w, body)
	}
}

func (m *Media) serveHLSChild(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, m.prefix+"c/")
	m.mu.Lock()
	entry, ok := m.hlsChildren[name]
	if ok {
		m.hlsSeq++
		entry.usedAt = m.hlsSeq
		m.hlsChildren[name] = entry
	}
	m.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	if entry.playlist {
		m.servePlaylist(w, r, entry.resource)
		return
	}
	m.serveDirectResource(w, r, entry.resource, "")
}

func (m *Media) resolvePlaylistChild(base *url.URL, value string, headers map[string]string, isPlaylist bool) (string, hlsChildEntry, bool) {
	ref, err := base.Parse(value)
	allowedScheme := err == nil && (ref.Scheme == "https" ||
		(ref.Scheme == "http" && base != nil && base.Scheme == "http" && strings.EqualFold(ref.Host, base.Host)))
	if err != nil || ref.User != nil || !allowedScheme || ref.Host == "" {
		return "", hlsChildEntry{}, false
	}
	if !strings.EqualFold(ref.Host, base.Host) {
		forwarded := make(map[string]string, len(headers))
		for k, v := range headers {
			switch strings.ToLower(k) {
			case "accept", "accept-language", "referer", "user-agent":
				forwarded[k] = v
			}
		}
		if len(forwarded) == 0 {
			headers = nil
		} else {
			headers = forwarded
		}
	}
	sum := sha256.Sum256([]byte(ref.String()))
	ext := path.Ext(ref.Path)
	if len(ext) > 10 {
		ext = ""
	}
	playlist := isPlaylist || strings.EqualFold(ext, ".m3u8") || strings.EqualFold(ext, ".m3u")
	name := fmt.Sprintf("%x%s", sum[:16], ext)
	return name, hlsChildEntry{
		resource: provider.PlaybackResource{URLs: []string{ref.String()}, Headers: headers},
		playlist: playlist,
	}, true
}

func (m *Media) commitPlaylistChildren(playlistKey string, pending map[string]hlsChildEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.hlsPlaylistRefs == nil {
		m.hlsPlaylistRefs = make(map[string]map[string]struct{})
	}
	prev := m.hlsPlaylistRefs[playlistKey]
	next := make(map[string]struct{}, len(pending))
	for name, entry := range pending {
		m.hlsSeq++
		if existing, ok := m.hlsChildren[name]; ok {
			existing.usedAt = m.hlsSeq
			if entry.playlist {
				existing.playlist = true
			}
			if _, had := prev[name]; !had {
				existing.refs++
			}
			m.hlsChildren[name] = existing
		} else {
			entry.usedAt = m.hlsSeq
			entry.refs = 1
			m.hlsChildren[name] = entry
		}
		next[name] = struct{}{}
	}
	for name := range prev {
		if _, kept := next[name]; kept {
			continue
		}
		if existing, ok := m.hlsChildren[name]; ok && existing.refs > 0 {
			existing.refs--
			m.hlsChildren[name] = existing
		}
	}
	m.hlsPlaylistRefs[playlistKey] = next
	m.evictHLSChildrenLocked()
}

func (m *Media) evictHLSChildrenLocked() {
	for len(m.hlsChildren) > hlsMaxChildren {
		var oldestKey string
		var oldestSeq uint64
		for key, item := range m.hlsChildren {
			if item.refs > 0 {
				continue
			}
			if oldestKey == "" || item.usedAt < oldestSeq {
				oldestKey, oldestSeq = key, item.usedAt
			}
		}
		if oldestKey == "" {
			return
		}
		delete(m.hlsChildren, oldestKey)
	}
}

func (m *Media) playlistChild(base *url.URL, value string, headers map[string]string, isPlaylist bool) string {
	name, entry, ok := m.resolvePlaylistChild(base, value, headers, isPlaylist)
	if !ok {
		return "unavailable"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hlsSeq++
	if existing, ok := m.hlsChildren[name]; ok {
		existing.usedAt = m.hlsSeq
		if entry.playlist {
			existing.playlist = true
		}
		m.hlsChildren[name] = existing
		return m.prefix + "c/" + name
	}
	entry.usedAt = m.hlsSeq
	m.hlsChildren[name] = entry
	m.evictHLSChildrenLocked()
	return m.prefix + "c/" + name
}
