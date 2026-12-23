package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MoeForge/moejs"
	"github.com/yuchanns/MikuTV/internal/provider"
	_ "golang.org/x/image/webp"
)

var operations = map[provider.Capability][]string{
	provider.BrowseLibrary:                     {"readAccount"},
	provider.BrowseFollowing:                   {"readFollowing"},
	provider.BrowseSeries:                      {"readSeries"},
	provider.TrackSeries:                       {"trackSeries"},
	provider.BrowseLive:                        {"readLive"},
	provider.LiveChat:                          {"connectLiveChat"},
	provider.WriteLiveChat:                     {"sendLiveChat"},
	provider.BrowseCatalog:                     {"browse"},
	provider.GetCatalogItem:                    {"getItem"},
	provider.SearchCatalog:                     {"search"},
	provider.SearchSuggest:                     {"searchSuggest"},
	provider.ReadCreator:                       {"readCreator"},
	provider.FollowCreator:                     {"followCreator"},
	provider.EditVideo:                         {"editVideo"},
	provider.ReadVideoComments:                 {"videoComments"},
	provider.WriteVideoComments:                {"editVideo"},
	provider.ResolvePlayback:                   {"resolvePlayback"},
	provider.ReportPlayback:                    {"reportPlayback"},
	provider.ReadSubtitles:                     {"readSubtitles"},
	provider.PlaybackModes:                     nil,
	provider.ReadDanmaku:                       {"readDanmaku"},
	provider.WriteDanmaku:                      {"postDanmaku"},
	provider.DanmakuRules:                      {"readDanmakuRules", "addDanmakuRule", "removeDanmakuRule"},
	provider.EditVideoFavorites:                {"videoFavoriteFolders", "editVideoFavoriteFolders"},
	provider.SignIn:                            {beginSignIn, pollSignIn, restoreAccount, signOut},
	provider.AccountHistory.Capability():       {"readAccount"},
	provider.AccountWatchLater.Capability():    {"readAccount"},
	provider.AccountFavorites.Capability():     {"readAccount"},
	provider.AccountTracking.Capability():      {"readAccount"},
	provider.AccountCourses.Capability():       {"readAccount"},
	provider.AccountNotifications.Capability(): {"readAccount"},
	provider.EditFavoriteFolders:               {"editFavoriteFolder"},
	provider.EditHistory:                       {"removeAccountItems"},
	provider.EditWatchLater:                    {"removeAccountItems"},
	provider.EditTracking:                      {"removeAccountItems"},
	provider.EditNotifications:                 {"markNotificationsRead"},
	provider.ReadPrivateMessages:               {"readPrivateConversations", "readPrivateMessages"},
	provider.WritePrivateMessages:              {"sendPrivateMessage", "markPrivateMessagesRead"},
}

type Source struct {
	manifest     sourceManifest
	cover        []byte
	authArtwork  []byte
	module       *moejs.Module
	digest       [sha256.Size]byte
	bundled      bool
	sourceCommit string
	licenseText  string
}

func (s *Source) Manifest() Manifest        { return s.manifest.Manifest }
func (s *Source) Cover() []byte             { return s.cover }
func (s *Source) AuthArtwork() []byte       { return s.authArtwork }
func (s *Source) Digest() [sha256.Size]byte { return s.digest }
func (s *Source) Bundled() bool             { return s.bundled }
func (s *Source) SourceCommit() string      { return s.sourceCommit }
func (s *Source) LicenseText() string       { return s.licenseText }
func (s *Source) Capabilities() provider.Capabilities {
	return append(provider.Capabilities(nil), s.manifest.Capabilities...)
}

func (m *sourceManifest) requiredExports(capability provider.Capability) ([]string, bool) {
	if capability == provider.SignIn {
		exports := []string{restoreAccount, signOut}
		for _, method := range m.Authentication.Methods {
			switch method {
			case string(provider.AuthMethodQRCode):
				exports = append(exports, beginSignIn, pollSignIn)
			case string(provider.AuthMethodCredentials):
				exports = append(exports, signInWithCredentials)
			}
		}
		return exports, true
	}
	names, ok := operations[capability]
	return names, ok
}

func (s *Source) AuthMethods() []provider.AuthMethod {
	out := make([]provider.AuthMethod, 0, len(s.manifest.Authentication.Methods))
	for _, m := range s.manifest.Authentication.Methods {
		out = append(out, provider.AuthMethod(m))
	}
	return out
}

func (s *Source) HasAuthMethod(method provider.AuthMethod) bool {
	for _, m := range s.manifest.Authentication.Methods {
		if m == string(method) {
			return true
		}
	}
	return false
}

func (s *Source) ServerURLMode() string {
	return s.manifest.Authentication.ServerURL
}

func (s *Source) AllowsUserServerOrigin() bool {
	if !s.HasAuthMethod(provider.AuthMethodCredentials) {
		return false
	}
	return s.manifest.Authentication.ServerURL == "required" || s.manifest.Authentication.ServerURL == "optional"
}

func (s *Source) AuthPresentation() provider.AuthPresentation {
	return s.manifest.Authentication.Presentation
}

func (s *Source) Presentation() provider.SourcePresentation {
	return s.manifest.Presentation
}

// LocalizedMetadata resolves optional plugin.json "locales" overrides for tag,
// falling back to default manifest fields when no localized override matches.
func (s *Source) LocalizedMetadata(tag string) (name, description string, auth provider.AuthPresentation, pres provider.SourcePresentation) {
	name = s.manifest.Name
	description = s.manifest.Description
	auth = s.manifest.Authentication.Presentation
	pres = s.manifest.Presentation
	if len(s.manifest.Locales) == 0 {
		return
	}
	avail := make([]string, 0, len(s.manifest.Locales))
	for k := range s.manifest.Locales {
		avail = append(avail, k)
	}
	matched := MatchLocaleTag([]string{tag}, avail)
	if matched == "" {
		return
	}
	ov := s.manifest.Locales[matched]
	if strings.TrimSpace(ov.Name) != "" {
		name = ov.Name
	}
	if strings.TrimSpace(ov.Description) != "" {
		description = ov.Description
	}
	if strings.TrimSpace(ov.Auth.AccountSubtitle) != "" {
		auth.AccountSubtitle = ov.Auth.AccountSubtitle
	}
	if strings.TrimSpace(ov.Auth.GuestTitle) != "" {
		auth.GuestTitle = ov.Auth.GuestTitle
	}
	if strings.TrimSpace(ov.Auth.GuestDescription) != "" {
		auth.GuestDescription = ov.Auth.GuestDescription
	}
	if strings.TrimSpace(ov.Auth.QRTitle) != "" {
		auth.QRTitle = ov.Auth.QRTitle
	}
	if strings.TrimSpace(ov.Auth.QRDescription) != "" {
		auth.QRDescription = ov.Auth.QRDescription
	}
	if strings.TrimSpace(ov.Auth.CredentialsTitle) != "" {
		auth.CredentialsTitle = ov.Auth.CredentialsTitle
	}
	if strings.TrimSpace(ov.Auth.CredentialsDescription) != "" {
		auth.CredentialsDescription = ov.Auth.CredentialsDescription
	}
	if strings.TrimSpace(ov.Auth.ServerURLPlaceholder) != "" {
		auth.ServerURLPlaceholder = ov.Auth.ServerURLPlaceholder
	}
	if strings.TrimSpace(ov.Auth.UsernamePlaceholder) != "" {
		auth.UsernamePlaceholder = ov.Auth.UsernamePlaceholder
	}
	if strings.TrimSpace(ov.Presentation.CreatorMark) != "" {
		pres.CreatorMark = ov.Presentation.CreatorMark
	}
	if strings.TrimSpace(ov.Presentation.CreatorGroupTitle) != "" {
		pres.CreatorGroupTitle = ov.Presentation.CreatorGroupTitle
	}
	if strings.TrimSpace(ov.Presentation.Membership) != "" {
		pres.Membership = ov.Presentation.Membership
	}
	if strings.TrimSpace(ov.Presentation.MobileApp) != "" {
		pres.MobileApp = ov.Presentation.MobileApp
	}
	if strings.TrimSpace(ov.Presentation.Home.PicksTitle) != "" {
		pres.Home.PicksTitle = ov.Presentation.Home.PicksTitle
	}
	if strings.TrimSpace(ov.Presentation.Home.PicksNote) != "" {
		pres.Home.PicksNote = ov.Presentation.Home.PicksNote
	}
	if strings.TrimSpace(ov.Presentation.Home.ContinueTitle) != "" {
		pres.Home.ContinueTitle = ov.Presentation.Home.ContinueTitle
	}
	if strings.TrimSpace(ov.Presentation.Home.RankingNote) != "" {
		pres.Home.RankingNote = ov.Presentation.Home.RankingNote
	}
	if strings.TrimSpace(ov.Presentation.Sections.Library) != "" {
		pres.Sections.Library = ov.Presentation.Sections.Library
	}
	if strings.TrimSpace(ov.Presentation.Sections.History) != "" {
		pres.Sections.History = ov.Presentation.Sections.History
	}
	if strings.TrimSpace(ov.Presentation.Sections.Favorites) != "" {
		pres.Sections.Favorites = ov.Presentation.Sections.Favorites
	}
	if strings.TrimSpace(ov.Presentation.Sections.FolderUnit) != "" {
		pres.Sections.FolderUnit = ov.Presentation.Sections.FolderUnit
	}
	if strings.TrimSpace(ov.Presentation.Sections.WatchLater) != "" {
		pres.Sections.WatchLater = ov.Presentation.Sections.WatchLater
	}
	if strings.TrimSpace(ov.Presentation.Sections.Tracking) != "" {
		pres.Sections.Tracking = ov.Presentation.Sections.Tracking
	}
	if strings.TrimSpace(ov.Presentation.Sections.Courses) != "" {
		pres.Sections.Courses = ov.Presentation.Sections.Courses
	}
	if strings.TrimSpace(ov.Presentation.Sections.GuestTitle) != "" {
		pres.Sections.GuestTitle = ov.Presentation.Sections.GuestTitle
	}
	if strings.TrimSpace(ov.Presentation.Sections.GuestNote) != "" {
		pres.Sections.GuestNote = ov.Presentation.Sections.GuestNote
	}
	if strings.TrimSpace(ov.Presentation.Search.Hint) != "" {
		pres.Search.Hint = ov.Presentation.Search.Hint
	}
	if strings.TrimSpace(ov.Presentation.Search.Placeholder) != "" {
		pres.Search.Placeholder = ov.Presentation.Search.Placeholder
	}
	if strings.TrimSpace(ov.Presentation.Search.VideoLabel) != "" {
		pres.Search.VideoLabel = ov.Presentation.Search.VideoLabel
	}
	if strings.TrimSpace(ov.Presentation.Search.CreatorLabel) != "" {
		pres.Search.CreatorLabel = ov.Presentation.Search.CreatorLabel
	}
	if strings.TrimSpace(ov.Presentation.Search.SeriesLabel) != "" {
		pres.Search.SeriesLabel = ov.Presentation.Search.SeriesLabel
	}
	if strings.TrimSpace(ov.Presentation.Search.ItemCountLabel) != "" {
		pres.Search.ItemCountLabel = ov.Presentation.Search.ItemCountLabel
	}
	if strings.TrimSpace(ov.Presentation.Creator.VideosLabel) != "" {
		pres.Creator.VideosLabel = ov.Presentation.Creator.VideosLabel
	}
	if strings.TrimSpace(ov.Presentation.Creator.CollectionsLabel) != "" {
		pres.Creator.CollectionsLabel = ov.Presentation.Creator.CollectionsLabel
	}
	if strings.TrimSpace(ov.Presentation.Creator.EmptyVideos) != "" {
		pres.Creator.EmptyVideos = ov.Presentation.Creator.EmptyVideos
	}
	if strings.TrimSpace(ov.Presentation.Creator.EmptyCollections) != "" {
		pres.Creator.EmptyCollections = ov.Presentation.Creator.EmptyCollections
	}
	if strings.TrimSpace(ov.Presentation.Detail.ItemLabel) != "" {
		pres.Detail.ItemLabel = ov.Presentation.Detail.ItemLabel
	}
	if strings.TrimSpace(ov.Presentation.Detail.CollectionLabel) != "" {
		pres.Detail.CollectionLabel = ov.Presentation.Detail.CollectionLabel
	}
	if strings.TrimSpace(ov.Presentation.Detail.CollectionUnit) != "" {
		pres.Detail.CollectionUnit = ov.Presentation.Detail.CollectionUnit
	}
	if strings.TrimSpace(ov.Presentation.Detail.Loading) != "" {
		pres.Detail.Loading = ov.Presentation.Detail.Loading
	}
	if strings.TrimSpace(ov.Presentation.Detail.LoadFailed) != "" {
		pres.Detail.LoadFailed = ov.Presentation.Detail.LoadFailed
	}
	if strings.TrimSpace(ov.Presentation.Detail.PreviewAction) != "" {
		pres.Detail.PreviewAction = ov.Presentation.Detail.PreviewAction
	}
	if strings.TrimSpace(ov.Presentation.Detail.AccessAction) != "" {
		pres.Detail.AccessAction = ov.Presentation.Detail.AccessAction
	}
	if strings.TrimSpace(ov.Presentation.Series.TrackLabel) != "" {
		pres.Series.TrackLabel = ov.Presentation.Series.TrackLabel
	}
	if strings.TrimSpace(ov.Presentation.Series.TrackedLabel) != "" {
		pres.Series.TrackedLabel = ov.Presentation.Series.TrackedLabel
	}
	return
}

// Open validates and compiles a package without executing its code.
func Open(ctx context.Context, data []byte, appVersion string) (*Source, error) {
	return openPackage(ctx, bytes.NewReader(data), int64(len(data)), sha256.Sum256(data), appVersion)
}

func openPackage(ctx context.Context, input io.ReaderAt, size int64, digest [sha256.Size]byte, appVersion string) (*Source, error) {
	files, err := readArchive(input, size)
	if err != nil {
		return nil, err
	}
	header, err := files.read("plugin.json")
	if err != nil {
		return nil, fmt.Errorf("plugin.json: %w", err)
	}
	manifest, err := decodeSource(header, appVersion)
	if err != nil {
		return nil, err
	}
	compileContext, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	module, err := compilePackage(compileContext, files, manifest.Main)
	if err != nil {
		return nil, err
	}
	exports := make(map[string]bool)
	for _, name := range module.Exports() {
		exports[name] = true
	}
	seen := make(map[provider.Capability]bool)
	for _, capability := range manifest.Capabilities {
		names, ok := manifest.requiredExports(capability)
		if !ok || seen[capability] {
			return nil, fmt.Errorf("%w: invalid operation declaration %q", ErrIncompatible, capability)
		}
		for _, name := range names {
			if !exports[name] {
				return nil, fmt.Errorf("%w: missing operation %q", ErrIncompatible, name)
			}
		}
		seen[capability] = true
	}
	cover, err := artworkFile(files, manifest.Artwork.Cover)
	if err != nil {
		return nil, err
	}
	authArtwork := cover
	if name := manifest.Authentication.Presentation.GuestArtwork; name != manifest.Artwork.Cover {
		authArtwork, err = artworkFile(files, name)
		if err != nil {
			return nil, err
		}
	}
	licenseText := readPluginLicenseText(files)
	return &Source{
		manifest: manifest, cover: cover, authArtwork: authArtwork,
		module: module, digest: digest, licenseText: licenseText,
	}, nil
}

const maxPluginLicenseBytes = 64 << 10

func readPluginLicenseText(files *packageArchive) string {
	candidates := [...]string{"license", "license.txt", "license.md", "notice", "notice.txt"}
	for _, want := range candidates {
		for name, file := range files.files {
			if strings.ToLower(name) != want || file.UncompressedSize64 > maxPluginLicenseBytes {
				continue
			}
			data, err := files.read(name)
			if err != nil || !utf8.Valid(data) {
				continue
			}
			if trimmed := strings.TrimSpace(string(data)); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func packagePath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, `\:`) &&
		strings.IndexFunc(name, unicode.IsControl) == -1
}

func modulePath(name string) bool {
	return packagePath(name) && (path.Ext(name) == ".js" || path.Ext(name) == ".mjs")
}

type packageArchive struct {
	files     map[string]*zip.File
	remaining uint64
}

func readArchive(input io.ReaderAt, size int64) (*packageArchive, error) {
	reader, err := zip.NewReader(input, size)
	if err != nil {
		return nil, fmt.Errorf("plugin archive: %w", err)
	}
	// Expand only manifest, imported code and cover files. Use the same memory
	// allowance as source execution when reading their uncompressed bytes.
	archive := &packageArchive{files: make(map[string]*zip.File), remaining: heapLimit}
	paths := make(map[string]bool)
	for _, file := range reader.File {
		name := strings.TrimSuffix(file.Name, "/")
		lower := strings.ToLower(name)
		if !packagePath(name) || file.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("invalid package path %q", file.Name)
		}
		if _, exists := paths[lower]; exists {
			return nil, fmt.Errorf("duplicate package path %q", name)
		}
		paths[lower] = file.FileInfo().IsDir()
		if file.FileInfo().IsDir() {
			continue
		}
		if !file.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid package file %q", name)
		}
		archive.files[name] = file
	}
	for name := range paths {
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if dir, exists := paths[parent]; exists && !dir {
				return nil, fmt.Errorf("package path %q is inside a file", name)
			}
		}
	}
	return archive, nil
}

func (a *packageArchive) read(name string) ([]byte, error) {
	file := a.files[name]
	if file == nil {
		return nil, fs.ErrNotExist
	}
	if file.UncompressedSize64 > a.remaining {
		return nil, errors.New("source package memory budget exceeded")
	}
	body, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer body.Close()
	size := int64(file.UncompressedSize64)
	content, err := io.ReadAll(io.LimitReader(body, size+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) != size {
		return nil, errors.New("invalid uncompressed size")
	}
	a.remaining -= uint64(len(content))
	return content, nil
}

func artworkFile(files *packageArchive, name string) ([]byte, error) {
	if name == "" {
		return nil, nil
	}
	if !packagePath(name) {
		return nil, fmt.Errorf("invalid artwork path %q", name)
	}
	format, ok := map[string]string{".png": "png", ".jpg": "jpeg", ".jpeg": "jpeg", ".webp": "webp"}[strings.ToLower(path.Ext(name))]
	if !ok {
		return nil, fmt.Errorf("unsupported artwork extension")
	}
	data, err := files.read(name)
	if err != nil {
		return nil, nil
	}
	cfg, actual, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || actual != format || cfg.Width <= 0 || cfg.Height <= 0 ||
		cfg.Width > heapLimit/4/cfg.Height {
		return nil, nil
	}
	return data, nil
}

func compilePackage(ctx context.Context, files *packageArchive, entry string) (*moejs.Module, error) {
	modules := make(map[string]*moejs.Module)
	compile := func(name string) (*moejs.Module, error) {
		if m := modules[name]; m != nil {
			return m, nil
		}
		if !modulePath(name) {
			return nil, fmt.Errorf("invalid module path %q", name)
		}
		data, err := files.read(name)
		if err != nil {
			return nil, fmt.Errorf("module %q: %w", name, err)
		}
		m, err := moejs.CompileWith(name, string(data), moejs.CompileOptions{Context: ctx})
		if err == nil {
			modules[name] = m
		}
		return m, err
	}
	main, err := compile(entry)
	if err != nil {
		return nil, err
	}
	return moejs.Link(main, func(referrer moejs.Referrer, specifier string) (*moejs.Module, error) {
		if !strings.HasPrefix(specifier, "./") && !strings.HasPrefix(specifier, "../") {
			return nil, fmt.Errorf("expected a package-relative import")
		}
		return compile(path.Join(path.Dir(referrer.Name()), specifier))
	})
}
