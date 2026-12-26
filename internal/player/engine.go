package player

type ViewportRect struct {
	X, Y, W, H float64
	Cover      bool
}

type NowPlayingInfo struct {
	Active      bool
	AudioOnly   bool
	Live        bool
	CanSeek     bool
	CanNext     bool
	CanPrevious bool
	Title       string
	Artist      string
	Album       string
	Duration    float64
	Elapsed     float64
	Rate        float64
	DefaultRate float64
	Artwork     []byte
}

type RemoteHandlers struct {
	Play     func()
	Pause    func()
	Toggle   func()
	Next     func()
	Previous func()
	Seek     func(seconds float64)
	Skip     func(delta float64)
}

type Engine struct {
	Open                func(url string, position float64) bool
	Seek                func(seconds float64)
	SetRate             func(rate float64)
	SelectAudio         func(name string) bool
	SetAudioOnly        func(audioOnly bool)
	SetAllowScreensaver func(allow bool)
	SetNowPlaying       func(info NowPlayingInfo)
	SetRemoteHandlers   func(handlers RemoteHandlers)
	Stop                func()
	Snapshot            func() Status
	Fullscreen          func(bool)
	Preview             func(bool)
	Viewport            func(widthFraction float64)
	ViewportRect        func(ViewportRect)
	BackdropBlur        func(radius float32) bool
	Capabilities        func() Capabilities
}

type Capabilities struct {
	HDR  bool
	HEVC bool
}

type Status struct {
	Position            float64
	Duration            float64
	BufferEnd           float64
	HasFrame            bool
	AudioOnly           bool
	Buffering           bool
	Seeking             bool
	Ended               bool
	Failed              bool
	DisplayIncompatible bool
	AudioActive         bool
	HDRVideo            bool
	IdleDisabled        bool
	MatchDisplay        bool
	ErrorCode           int64
}
