package tvui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuchanns/MikuTV/internal/app"
	"github.com/yuchanns/MikuTV/internal/provider"
	"github.com/yuchanns/MikuTV/internal/theme"
)

type localeState struct {
	tag  string
	font string
	text labels
	rev  uint64
}

type playbackClockState struct {
	Position       float64
	Duration       float64
	BufferEnd      float64
	Rate           float64
	BytesPerSecond float64
	TrickRate      float64
	TrickPosition  float64
	TrickSkipDir   int
	TrickSkipDelta float64
	TrickSkipUntil time.Time
	Buffering      bool
	HasFrame       bool
	Revision       uint64
}

type playbackMediaState struct {
	Target           provider.PlaybackTarget
	AudioOnly        bool
	Live             bool
	LiveEnded        bool
	Loading          bool
	Switching        bool
	Failure          provider.ErrorCode
	Limit            provider.PlaybackLimit
	PreviewPending   bool
	BranchPending    bool
	BranchDismissed  bool
	Ended            bool
	AudioDimmed      bool
	Selected         string
	SelectedLine     string
	ActiveAudio      string
	DefaultAudio     string
	AudioTrackCount  int
	Quality          string
	QualityCount     int
	LineCount        int
	SubtitleCount    int
	Rate             float64
	QueueLen         int
	QueueIndex       int
	ItemRef          provider.MediaRef
	ItemTitle        string
	ItemCover        string
	ItemBackdrop     string
	LoopMode         app.PlaybackLoopMode
	BranchCount      int
	BranchNodeTitle  string
	ChapterCount     int
	CreatorID        string
	CreatorName      string
	CreatorFollowing bool
	Liked            bool
	Favorite         bool
	Revision         uint64
}

type playbackHudState struct {
	Visible          bool
	RelatedOpen      bool
	RelatedCount     int
	EpisodeShelf     bool
	EpisodeReverse   bool
	Panel            app.FocusID
	Scrubbing        bool
	ScrubPosition    float64
	SelectingChapter bool
	ChapterIndex     int
	AccessHelp       bool
	HasChooser       bool
	ChooserCount     int
	ChooserFailure   provider.ErrorCode
	ChooserLoading   bool
	ChooserWriting   bool
	HasDraft         bool
	DraftEdit        bool
	DraftLive        bool
	DraftMuted       bool
	DraftBody        string
	DraftMode        provider.DanmakuMode
	DraftFailure     provider.ErrorCode
	DraftSending     bool
	SubtitleActive   string
	SubtitleLoading  bool
	DanmakuShow      bool
}

type playbackOverlayState struct {
	Subtitle      string
	CuesLen       int
	PGSIndex      int
	DanmakuGen    uint64
	DanmakuCount  int
	DanmakuStatus provider.ErrorCode
	RulesRev      uint64
	Display       app.DanmakuDisplay
	Message       string
	MessageUntil  time.Time
	Tick          uint64
}

type viewSignals struct {
	signalsReady       bool
	stateBound         bool
	themeSig           *ui.Signal[theme.Theme]
	colorsSig          *ui.Signal[uiColors]
	localeSig          *ui.Signal[localeState]
	sysReduceMotionSig *ui.Signal[bool]

	entrySig       *ui.Signal[string]
	entriesSig     *ui.Signal[uint64]
	rootScreenSig  *ui.Signal[rootScreenDesc]
	rootRouteSig   *ui.Signal[app.Route]
	topRouteSig    *ui.Signal[app.Route]
	modalLayersSig *ui.Signal[[]modalLayerDesc]
	focusSig       *ui.Signal[app.FocusID]
	focusSel       *ui.Selector[app.FocusID]
	focusSeqSig    *ui.Signal[uint64]
	areaSig        *ui.Signal[app.FocusArea]
	activeScopeSig *ui.Signal[*focusScope]
	noticeSig      *ui.Signal[string]
	noticeRevSig   *ui.Signal[uint64]
	railSpanSig    *ui.Signal[float32]
	holdKeySig     *ui.Signal[ui.Key]

	// Domain-scoped signals (replacing global immediate-mode version ticks).
	catalogSig       *ui.Signal[uint64]
	artworkSig       *ui.Signal[uint64]
	homeFeatureSig   *ui.Signal[uint64]
	homeTimerSig     *ui.Signal[uint64]
	searchSig        *ui.Signal[uint64]
	followingSig     *ui.Signal[uint64]
	seriesSig        *ui.Signal[uint64]
	liveSig          *ui.Signal[uint64]
	liveChatSig      *ui.Signal[uint64]
	videoDetailSig   *ui.Signal[uint64]
	creatorSig       *ui.Signal[uint64]
	authSig          *ui.Signal[uint64]
	avatarSig        *ui.Signal[ui.ImageSource]
	activitySig      *ui.Signal[uint64]
	privateMsgSig    *ui.Signal[uint64]
	danmakuSig       *ui.Signal[uint64]
	playbackPrefsSig *ui.Signal[uint64]
	appearanceSig    *ui.Signal[uint64]
	privacySig       *ui.Signal[uint64]
	pluginsSig       *ui.Signal[uint64]
	recoverySig      *ui.Signal[app.PluginRecoveryState]
	feedbackSig      *ui.Signal[uint64]
	lightboxSig      *ui.Signal[uint64]

	// Fine-grained playback signals.
	hasBgAudioSig *ui.Signal[bool]
	pbPulseSig    *ui.Signal[uint64]
	pbMediaSig    *ui.Signal[playbackMediaState]
	pbPlayingSig  *ui.Signal[bool]
	pbClockSig    *ui.Signal[playbackClockState]
	pbHudSig      *ui.Signal[playbackHudState]
	pbOverlaySig  *ui.Signal[playbackOverlayState]
	pbPreviewSig  *ui.Signal[app.InlinePreviewState]
}

func bumpSignal(sig *ui.Signal[uint64]) {
	if sig != nil {
		sig.Set(sig.Peek() + 1)
	}
}

func (v *View) currentLocaleState(rev uint64) localeState {
	if v.Assets == nil {
		return localeState{tag: "zh-CN", font: "system-ui, PingFang SC, Hiragino Sans", rev: rev}
	}
	return localeState{
		tag:  v.Assets.LangTag(),
		font: v.Assets.FontFamily(),
		text: v.Assets.Text,
		rev:  rev,
	}
}

func (v *View) ensureSignals() {
	if !v.signalsReady {
		v.signalsReady = true
		if v.scrolls == nil {
			v.scrolls = make(map[scrollKey]*ui.ScrollState)
		}
		v.themeSig = ui.NewSignalFunc(v.Theme, func(a, b theme.Theme) bool { return false })
		v.colorsSig = ui.NewSignal(deriveColors(v.Theme))
		v.localeSig = ui.NewSignalFunc(v.currentLocaleState(1), func(a, b localeState) bool {
			return a.rev == b.rev && a.tag == b.tag && a.font == b.font
		})
		v.sysReduceMotionSig = ui.NewSignal(false)

		v.entrySig = ui.NewSignal("")
		v.entriesSig = ui.NewSignal(uint64(1))
		v.rootScreenSig = ui.NewSignal(rootScreenDesc{})
		v.rootRouteSig = ui.NewSignal(app.Route{})
		v.topRouteSig = ui.NewSignal(app.Route{})
		v.modalLayersSig = ui.NewSignalFunc([]modalLayerDesc(nil), slices.Equal[[]modalLayerDesc])
		v.focusSig = ui.NewSignal(app.FocusID("")).OwnedWrite()
		v.focusSeqSig = ui.NewSignal(uint64(1)).OwnedWrite()
		v.areaSig = ui.NewSignal(app.FocusArea(app.ContentArea)).OwnedWrite()
		v.activeScopeSig = ui.NewSignal[*focusScope](nil).OwnedWrite()
		v.noticeSig = ui.NewSignal("")
		v.noticeRevSig = ui.NewSignal(uint64(0))
		v.railSpanSig = ui.NewSignal(collapsedRailWidth)
		v.holdKeySig = ui.NewSignal(ui.KeyUnknown)

		v.catalogSig = ui.NewSignal(uint64(1))
		v.artworkSig = ui.NewSignal(uint64(1))
		v.homeFeatureSig = ui.NewSignal(uint64(1)).OwnedWrite()
		v.homeTimerSig = ui.NewSignal(uint64(1))
		v.searchSig = ui.NewSignal(uint64(1))
		v.followingSig = ui.NewSignal(uint64(1))
		v.seriesSig = ui.NewSignal(uint64(1))
		v.liveSig = ui.NewSignal(uint64(1))
		v.liveChatSig = ui.NewSignal(uint64(1))
		v.videoDetailSig = ui.NewSignal(uint64(1))
		v.creatorSig = ui.NewSignal(uint64(1))
		v.authSig = ui.NewSignal(uint64(1))
		v.avatarSig = ui.NewSignalFunc[ui.ImageSource](nil, func(a, b ui.ImageSource) bool { return a == b })
		v.activitySig = ui.NewSignal(uint64(1))
		v.privateMsgSig = ui.NewSignal(uint64(1))
		v.danmakuSig = ui.NewSignal(uint64(1))
		v.playbackPrefsSig = ui.NewSignal(uint64(1))
		v.appearanceSig = ui.NewSignal(uint64(1))
		v.privacySig = ui.NewSignal(uint64(1))
		v.pluginsSig = ui.NewSignal(uint64(1))
		v.recoverySig = ui.NewSignal(app.PluginRecoveryState{})
		v.feedbackSig = ui.NewSignal(uint64(1))
		v.lightboxSig = ui.NewSignal(uint64(1))

		v.hasBgAudioSig = ui.NewSignal(false)
		v.pbPulseSig = ui.NewSignal(uint64(1))
		v.pbMediaSig = ui.NewSignal(playbackMediaState{})
		v.pbPlayingSig = ui.NewSignal(false)
		v.pbClockSig = ui.NewSignal(playbackClockState{})
		v.pbHudSig = ui.NewSignal(playbackHudState{})
		v.pbOverlaySig = ui.NewSignal(playbackOverlayState{})
		v.pbPreviewSig = ui.NewSignal(app.InlinePreviewState{})

		v.focus.onScope = func(scope *focusScope) {
			v.activeScopeSig.Set(scope)
		}
	}
	if !v.stateBound && v.State != nil {
		v.stateBound = true
		v.State.SetOnChange(func() {
			if v.dispatching > 0 {
				return
			}
			v.syncNavState()
			bumpSignal(v.entriesSig)
			v.notifyActiveDomain()
		})
	}
}

func (v *View) syncPlaybackSignals() {
	v.syncPlaybackSnapshot(false)
}

func (v *View) syncPlaybackSnapshot(tickOverlay bool) {
	if v == nil {
		return
	}
	v.ensureSignals()
	v.hasBgAudioSig.Set(v.HasBackgroundAudio())
	if v.Playback == nil {
		return
	}
	st := v.Playback.State()
	preview := v.Playback.InlinePreviewState()
	cur := v.player.current()
	plan := st.Resolution.Plan
	var creatorID, creatorName string
	var creatorFollowing bool
	if cur.item.Creator != nil {
		creatorID = cur.item.Creator.ID
		creatorName = cur.item.Creator.Name
		creatorFollowing = cur.item.Creator.Following
	}
	var liked, favorite bool
	if cur.item.VideoDetails != nil {
		liked = cur.item.VideoDetails.Engagement.Liked
		favorite = cur.item.VideoDetails.Engagement.Favorite
	}
	var branchCount int
	var branchNodeTitle string
	if plan.Branch != nil {
		branchCount = len(plan.Branch.Options)
		branchNodeTitle = plan.Branch.NodeTitle
	}
	v.pbPlayingSig.Set(st.Playing)
	v.pbClockSig.Set(playbackClockState{
		Position:       st.Position,
		Duration:       st.Duration,
		BufferEnd:      st.Clock.BufferEnd,
		Rate:           v.Playback.Rate(),
		BytesPerSecond: st.BytesPerSecond,
		TrickRate:      v.player.trick.rate,
		TrickPosition:  v.player.trick.position,
		TrickSkipDir:   v.player.trick.skipDir,
		TrickSkipDelta: v.player.trick.skipDelta,
		TrickSkipUntil: v.player.trick.skipUntil,
		Buffering:      st.Clock.Buffering,
		HasFrame:       st.Clock.HasFrame,
		Revision:       st.Revision,
	})
	v.pbMediaSig.Set(playbackMediaState{
		Target:           st.Target,
		AudioOnly:        st.AudioOnly,
		Live:             plan.Live || st.Target.Ref.Kind == provider.Live,
		LiveEnded:        st.LiveEnded,
		Loading:          st.Loading,
		Switching:        st.Switching,
		Failure:          st.Failure,
		Limit:            st.Limit,
		PreviewPending:   st.PreviewPending,
		BranchPending:    st.BranchPending,
		BranchDismissed:  st.BranchDismissed,
		Ended:            st.Clock.Ended,
		AudioDimmed:      st.AudioDimmed,
		Selected:         st.Selected,
		SelectedLine:     st.SelectedLine,
		ActiveAudio:      st.ActiveAudio,
		DefaultAudio:     st.DefaultAudio,
		AudioTrackCount:  len(st.AudioTracks),
		Quality:          plan.Quality,
		QualityCount:     len(plan.Qualities),
		LineCount:        len(plan.Lines),
		SubtitleCount:    len(plan.Subtitles),
		Rate:             v.Playback.Rate(),
		QueueLen:         len(v.player.items),
		QueueIndex:       v.player.index,
		ItemRef:          cur.item.Ref,
		ItemTitle:        cur.item.Title,
		ItemCover:        cur.item.CoverURL,
		ItemBackdrop:     cur.item.BackdropURL,
		LoopMode:         v.playbackLoopMode(),
		BranchCount:      branchCount,
		BranchNodeTitle:  branchNodeTitle,
		ChapterCount:     len(plan.Chapters),
		CreatorID:        creatorID,
		CreatorName:      creatorName,
		CreatorFollowing: creatorFollowing,
		Liked:            liked,
		Favorite:         favorite,
		Revision:         st.Revision,
	})
	hud := playbackHudState{
		Visible:          v.player.visible,
		RelatedOpen:      v.player.relatedOpen,
		RelatedCount:     len(v.player.relatedItems()),
		EpisodeShelf:     v.player.hasEpisodeShelf(),
		EpisodeReverse:   v.player.episodeReverse,
		Panel:            v.player.panel,
		Scrubbing:        v.player.scrubbing,
		ScrubPosition:    v.player.scrubPosition,
		SelectingChapter: v.player.selectingChapter,
		ChapterIndex:     v.player.chapterIndex,
		AccessHelp:       v.player.showAccessHelp,
		SubtitleActive:   v.player.content.subtitle,
		SubtitleLoading:  v.player.content.subtitleQuery != nil,
		DanmakuShow:      v.danmakuDisplay().Show,
	}
	if ch := v.player.content.chooser; ch != nil {
		hud.HasChooser = true
		hud.ChooserCount = len(ch.folders)
		hud.ChooserFailure = ch.failure
		hud.ChooserLoading = ch.cancel != nil && !ch.writing
		hud.ChooserWriting = ch.writing
	}
	if dr := v.player.content.draft; dr != nil {
		hud.HasDraft = true
		hud.DraftEdit = dr.edit
		hud.DraftLive = dr.live
		hud.DraftMuted = dr.muted
		hud.DraftBody = dr.body
		hud.DraftMode = dr.mode
		hud.DraftFailure = dr.failure
		hud.DraftSending = dr.cancel != nil
	}
	v.pbHudSig.Set(hud)
	v.pbPreviewSig.Set(preview)
	v.syncPlaybackOverlaySignal(tickOverlay)
}

func (v *View) syncPlaybackOverlaySignal(bumpTick bool) {
	if v == nil {
		return
	}
	v.ensureSignals()
	var rulesRev uint64
	var display app.DanmakuDisplay
	if v.DanmakuRules != nil {
		snap := v.DanmakuRules.Snapshot()
		rulesRev, display = snap.Revision, snap.Display
	}
	tick := v.pbOverlaySig.Peek().Tick
	if bumpTick {
		tick++
	}
	v.pbOverlaySig.Set(playbackOverlayState{
		Subtitle:      v.player.content.subtitle,
		CuesLen:       len(v.player.content.cues),
		PGSIndex:      v.player.content.pgsCueIndex,
		DanmakuGen:    v.player.content.danmakuGen,
		DanmakuCount:  len(v.player.content.danmaku),
		DanmakuStatus: v.player.content.danmakuStatus,
		RulesRev:      rulesRev,
		Display:       display,
		Message:       v.player.content.message,
		MessageUntil:  v.player.content.messageUntil,
		Tick:          tick,
	})
}

func (v *View) notifyDomain(slot **ui.Signal[uint64]) {
	v.ensureSignals()
	bumpSignal(*slot)
	v.syncNavState()
}

// Domain-targeted notifiers wired directly into app controllers and UI actions.
func (v *View) NotifyCatalog() {
	if v != nil {
		v.ensureSignals()
		bumpSignal(v.artworkSig)
		v.notifyDomain(&v.catalogSig)
	}
}

// NotifyArtwork wakes image-only reactive bindings without rebuilding feed containers or syncing navigation.
func (v *View) NotifyArtwork() {
	if v != nil {
		v.ensureSignals()
		bumpSignal(v.artworkSig)
	}
}
func (v *View) NotifySearch() {
	if v != nil {
		v.notifyDomain(&v.searchSig)
	}
}
func (v *View) NotifyFollowing() {
	if v != nil {
		v.notifyDomain(&v.followingSig)
	}
}
func (v *View) NotifySeries() {
	if v != nil {
		v.notifyDomain(&v.seriesSig)
	}
}
func (v *View) NotifyLive() {
	if v != nil {
		v.notifyDomain(&v.liveSig)
	}
}
func (v *View) NotifyLiveChat() {
	if v != nil {
		v.notifyDomain(&v.liveChatSig)
	}
}
func (v *View) NotifyVideoDetail() {
	if v != nil {
		v.notifyDomain(&v.videoDetailSig)
	}
}
func (v *View) NotifyCreator() {
	if v != nil {
		v.notifyDomain(&v.creatorSig)
	}
}
func (v *View) NotifyActivity() {
	if v != nil {
		v.notifyDomain(&v.activitySig)
	}
}
func (v *View) NotifyPrivateMessages() {
	if v != nil {
		v.notifyDomain(&v.privateMsgSig)
	}
}
func (v *View) NotifyPlaybackSettings() {
	if v != nil {
		v.notifyDomain(&v.playbackPrefsSig)
	}
}
func (v *View) NotifyAppearance() {
	if v != nil {
		v.notifyDomain(&v.appearanceSig)
	}
}
func (v *View) NotifyPrivacy() {
	if v != nil {
		v.notifyDomain(&v.privacySig)
	}
}

func (v *View) NotifyAuth() {
	if v == nil {
		return
	}
	v.ensureSignals()
	if v.Auth != nil {
		v.syncAccountAvatar()
	}
	bumpSignal(v.authSig)
	v.syncNavState()
}

func (v *View) NotifyDanmaku() {
	if v == nil {
		return
	}
	v.ensureSignals()
	bumpSignal(v.danmakuSig)
	v.syncPlaybackOverlaySignal(false)
	v.syncNavState()
}

func (v *View) NotifyPlugins() {
	if v == nil {
		return
	}
	v.ensureSignals()
	if v.PluginCatalog != nil {
		v.recoverySig.Set(v.PluginCatalog.RecoveryState())
	}
	bumpSignal(v.pluginsSig)
	v.syncNavState()
}

func (v *View) NotifyFeedback() {
	if v == nil {
		return
	}
	v.ensureSignals()
	bumpSignal(v.feedbackSig)
}

// NotifyPlayback updates only playback-domain signals without invalidating unrelated pages.
func (v *View) NotifyPlayback() {
	if v == nil {
		return
	}
	v.ensureSignals()
	bumpSignal(v.pbPulseSig)
	v.syncPlaybackSignals()
	v.syncNavState()
}

// NotifyPlaybackText updates subtitle/PGS/danmaku overlay signals without rebuilding playback controls.
func (v *View) NotifyPlaybackText() {
	if v == nil {
		return
	}
	v.syncPlaybackOverlaySignal(true)
}

func (v *View) notifyRouteDomain(route app.Route) {
	switch route.Page {
	case app.Home, app.HomeAction:
		bumpSignal(v.catalogSig)
		bumpSignal(v.homeFeatureSig)
		bumpSignal(v.homeTimerSig)
	case app.Search, app.SearchFilters:
		bumpSignal(v.searchSig)
	case app.Following, app.FollowingAll:
		bumpSignal(v.followingSig)
	case app.Series, app.SeriesAll, app.SeriesIndex, app.SeriesIndexFilter, app.SeriesCalendar:
		bumpSignal(v.seriesSig)
	case app.Live, app.LiveAll:
		bumpSignal(v.liveSig)
		bumpSignal(v.liveChatSig)
	case app.VideoDetail, app.VideoConfirm, app.VideoCommentCompose:
		bumpSignal(v.videoDetailSig)
	case app.Creator:
		bumpSignal(v.creatorSig)
	case app.Player:
		bumpSignal(v.pbPulseSig)
		v.syncPlaybackSignals()
		bumpSignal(v.liveChatSig)
		bumpSignal(v.catalogSig)
		bumpSignal(v.videoDetailSig)
	case app.Account, app.AccountDetails, app.AccountPicker, app.SignInQR, app.SignInCredentials, app.SignOut:
		if v.Auth != nil {
			v.syncAccountAvatar()
		}
		bumpSignal(v.authSig)
		bumpSignal(v.activitySig)
	case app.Library, favoriteFolderDialog, app.AccountMessages, noticePage:
		bumpSignal(v.activitySig)
		bumpSignal(v.privateMsgSig)
		bumpSignal(v.catalogSig)
	case app.PrivateMessageCompose:
		bumpSignal(v.privateMsgSig)
	case app.Entries:
		bumpSignal(v.entriesSig)
	case app.Settings:
		switch route.Section {
		case "playback":
			bumpSignal(v.playbackPrefsSig)
		case "danmaku":
			bumpSignal(v.danmakuSig)
		case "appearance":
			bumpSignal(v.appearanceSig)
		case "privacy":
			bumpSignal(v.privacySig)
		case "plugins":
			if v.PluginCatalog != nil {
				v.recoverySig.Set(v.PluginCatalog.RecoveryState())
			}
			bumpSignal(v.pluginsSig)
		default:
			bumpSignal(v.playbackPrefsSig)
			bumpSignal(v.appearanceSig)
		}
	case app.PlaybackSettingPicker:
		bumpSignal(v.playbackPrefsSig)
	case app.DanmakuSettingPicker, app.DanmakuRuleEditor:
		bumpSignal(v.danmakuSig)
	case app.AppearanceModePicker, app.LanguagePicker, app.ThemePicker, app.ThemeError:
		bumpSignal(v.appearanceSig)
	case app.PrivacyConfirm, app.PrivacyDetails:
		bumpSignal(v.privacySig)
	case app.PluginRepoInput, app.PluginInstallDialog, app.PluginUpdateDialog, app.PluginDisableDialog, app.PluginRemoveDialog:
		if v.PluginCatalog != nil {
			v.recoverySig.Set(v.PluginCatalog.RecoveryState())
		}
		bumpSignal(v.pluginsSig)
	}
	bumpSignal(v.feedbackSig)
}

func (v *View) notifyActiveDomain() {
	if v == nil || v.State == nil {
		return
	}
	v.notifyRouteDomain(v.State.Route)
	if layers := v.State.Layers(); len(layers) > 1 {
		v.notifyRouteDomain(layers[0].Route)
	}
}

// Notify synchronizes View's reactive state and active/controller domain signals.
// Production controllers invoke their targeted Notify* methods directly;
// Notify serves cross-domain events (auth settlement, entry sync, tests).
func (v *View) Notify() {
	if v == nil {
		return
	}
	v.ensureSignals()
	if v.Auth != nil {
		v.syncAccountAvatar()
	}
	if v.PluginCatalog != nil {
		v.recoverySig.Set(v.PluginCatalog.RecoveryState())
	}
	v.syncNavState()
	bumpSignal(v.entriesSig)
	bumpSignal(v.authSig)
	v.notifyActiveDomain()
	if v.Playback != nil {
		bumpSignal(v.pbPulseSig)
		v.syncPlaybackSignals()
	}
	if v.State != nil {
		v.syncFocusSignals(v.reveal)
	}
}
