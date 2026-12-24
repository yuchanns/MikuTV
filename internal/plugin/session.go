package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	"github.com/MoeForge/moejs/webapi"
	"github.com/yuchanns/MikuTV/internal/provider"
	"golang.org/x/net/publicsuffix"
)

const (
	callTimeout     = 12 * time.Second
	heapLimit       = 32 << 20
	maxItemCreators = 24
)

type Session struct {
	source  *Source
	entryID string
	storage *Storage
	cache   *SessionCache
	client  *http.Client
	cdn     *cdnTracker
	context context.Context
	cancel  context.CancelFunc

	requests   sync.RWMutex
	active     *http.Client
	accountID  string
	secret     json.RawMessage
	userOrigin *url.URL
	scope      context.Context
	stop       context.CancelFunc
}

type sessionAuth struct {
	client *http.Client
	scope  context.Context
	owner  string
	secret json.RawMessage
}

func (a sessionAuth) signedIn() bool { return a.owner != "" }

func (s *Session) snapshotAuth() sessionAuth {
	s.requests.RLock()
	auth := sessionAuth{
		client: s.active,
		scope:  s.scope,
		owner:  s.accountID,
		secret: s.secret,
	}
	s.requests.RUnlock()
	return auth
}

func (s *Session) requireSignedIn() (sessionAuth, error) {
	auth := s.snapshotAuth()
	if !auth.signedIn() {
		return sessionAuth{}, &provider.Error{Code: provider.NeedsSignIn}
	}
	return auth, nil
}

func (s *Session) ownSummaryItem(item *provider.MediaItem) error {
	if item.VideoDetails != nil {
		return &provider.Error{Code: provider.PluginFailed}
	}
	return s.ownItem(item)
}

func (s *Session) ownSummaryItems(items []provider.MediaItem) error {
	for index := range items {
		if err := s.ownSummaryItem(&items[index]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) activeUserOrigin() *url.URL {
	s.requests.RLock()
	origin := s.userOrigin
	s.requests.RUnlock()
	return origin
}

func (s *Session) allowRequestForSession(secure bool) func(*http.Request) error {
	return s.source.allowRequestWithOrigin(secure, s.activeUserOrigin())
}

func (s *Session) allowedURL(raw string) *url.URL {
	return allowedMediaURL(raw, s.source.AllowsUserServerOrigin(), s.activeUserOrigin())
}

// NewSession gives an entry its own cookies, storage and cancellation scope.
func (s *Source) NewSession(entryID string, storage *Storage) *Session {
	ctx, cancel := context.WithCancel(context.Background())
	scope, stop := context.WithCancel(ctx)
	client := s.httpClient()
	return &Session{
		source: s, entryID: entryID, storage: storage, cache: NewSessionCache(), client: client, cdn: newCDNTracker(),
		context: ctx, cancel: cancel, active: client, scope: scope, stop: stop,
	}
}

func (s *Session) Close() {
	s.cancel()
	if s.cache != nil {
		s.cache.Clear()
	}
	if s.client != nil {
		s.client.CloseIdleConnections()
	}
}

func (s *Source) Verify(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	storage, _ := NewStorage(nil, nil)
	_, err := s.execute(ctx, nil, storage, "", nil, false)
	return err
}

func (s *Session) Browse(ctx context.Context, request provider.BrowseRequest) (provider.CollectionPage, error) {
	var page provider.CollectionPage
	auth := s.snapshotAuth()
	input := struct {
		provider.BrowseRequest
		SignedIn bool            `json:"signedIn,omitempty"`
		Secret   json.RawMessage `json:"secret,omitempty"`
	}{request, auth.signedIn(), auth.secret}
	if err := s.invoke(ctx, auth.scope, auth.client, provider.BrowseCatalog, "browse", input, &page); err != nil {
		return page, err
	}
	for _, group := range slices.Concat(page.Collections, page.Shelves) {
		if group.ID == "" || strings.TrimSpace(group.Title) == "" {
			return provider.CollectionPage{}, &provider.Error{Code: provider.PluginFailed}
		}
		for index := range group.Items {
			if err := s.ownItem(&group.Items[index]); err != nil {
				return provider.CollectionPage{}, err
			}
		}
	}
	for _, filter := range page.Filters {
		if filter.ID == "" || strings.TrimSpace(filter.Title) == "" {
			return provider.CollectionPage{}, &provider.Error{Code: provider.PluginFailed}
		}
	}
	return page, nil
}

func (s *Session) Item(ctx context.Context, ref provider.MediaRef) (provider.MediaItem, error) {
	return s.item(ctx, ref, false)
}

func (s *Session) VideoDetail(ctx context.Context, ref provider.MediaRef) (provider.MediaItem, error) {
	return s.item(ctx, ref, true)
}

func (s *Session) item(ctx context.Context, ref provider.MediaRef, includeSections bool) (provider.MediaItem, error) {
	var item provider.MediaItem
	if ref.EntryID != s.entryID || !ref.Kind.Valid() || ref.ID == "" {
		return item, &provider.Error{Code: provider.Denied}
	}
	auth := s.snapshotAuth()
	input := struct {
		provider.MediaRef
		IncludeSections bool            `json:"includeSections,omitempty"`
		SignedIn        bool            `json:"signedIn,omitempty"`
		Secret          json.RawMessage `json:"secret,omitempty"`
	}{MediaRef: ref, IncludeSections: includeSections, SignedIn: auth.signedIn(), Secret: auth.secret}
	if err := s.invoke(ctx, auth.scope, auth.client, provider.GetCatalogItem, "getItem", input, &item); err != nil {
		return item, err
	}
	canonicalSeries := ref.Kind == provider.Episode && item.Ref.Kind == provider.Series && item.Ref.ID != ""
	if !canonicalSeries && (item.Ref.Kind != ref.Kind || item.Ref.ID != ref.ID) {
		return provider.MediaItem{}, &provider.Error{Code: provider.PluginFailed}
	}
	if err := s.ownItem(&item); err != nil {
		return provider.MediaItem{}, err
	}
	return item, nil
}

func (s *Session) sanitizeItemCreator(creator *provider.Creator) error {
	if strings.TrimSpace(creator.ID) == "" || len(creator.ID) > maxCreatorIDLength {
		return &provider.Error{Code: provider.PluginFailed}
	}
	creator.Name = strings.TrimSpace(creator.Name)
	if creator.AvatarURL != "" && s.allowedURL(creator.AvatarURL) == nil {
		creator.AvatarURL = ""
	}
	return nil
}

func (s *Session) ownItem(item *provider.MediaItem) error {
	if !item.Ref.Kind.Valid() || item.Ref.ID == "" || strings.TrimSpace(item.Title) == "" {
		return &provider.Error{Code: provider.PluginFailed}
	}
	if item.Creator != nil {
		if err := s.sanitizeItemCreator(item.Creator); err != nil {
			return err
		}
	}
	if len(item.Creators) > 0 {
		cleaned := make([]provider.Creator, 0, min(len(item.Creators), maxItemCreators))
		seen := make(map[string]bool, min(len(item.Creators), maxItemCreators))
		for i := range item.Creators {
			creator := item.Creators[i]
			if err := s.sanitizeItemCreator(&creator); err != nil {
				return err
			}
			if seen[creator.ID] {
				continue
			}
			seen[creator.ID] = true
			cleaned = append(cleaned, creator)
			if len(cleaned) >= maxItemCreators {
				break
			}
		}
		item.Creators = cleaned
	}
	if item.DurationSeconds != nil && *item.DurationSeconds < 0 ||
		item.Views != nil && *item.Views < 0 || item.ProgressSeconds != nil && *item.ProgressSeconds < 0 {
		return &provider.Error{Code: provider.PluginFailed}
	}
	if detail := item.VideoDetails; detail != nil {
		if detail.PublishedAt < 0 || detail.Comments != nil && *detail.Comments < 0 {
			return &provider.Error{Code: provider.PluginFailed}
		}
		switch detail.Access {
		case "", provider.VideoAccessGranted, provider.VideoAccessPreview, provider.VideoAccessRestricted:
		default:
			return &provider.Error{Code: provider.PluginFailed}
		}
		if err := s.ownVideoSections(detail); err != nil {
			return err
		}
	}
	if item.CoverURL != "" && s.allowedURL(item.CoverURL) == nil {
		item.CoverURL = ""
	}
	if item.BackdropURL != "" && s.allowedURL(item.BackdropURL) == nil {
		item.BackdropURL = ""
	}
	item.Ref.EntryID = s.entryID
	return nil
}

func (s *Session) ownVideoSections(detail *provider.VideoDetails) error {
	detail.DefaultPartID = strings.TrimSpace(detail.DefaultPartID)
	if len(detail.DefaultPartID) > 512 {
		return &provider.Error{Code: provider.PluginFailed}
	}
	switch detail.SegmentKind {
	case "", provider.VideoChapters, provider.VideoParts, provider.VideoCollection:
	default:
		return &provider.Error{Code: provider.PluginFailed}
	}
	for i := range detail.Segments {
		segment := &detail.Segments[i]
		if strings.TrimSpace(segment.Title) == "" || segment.StartSeconds < 0 || len(segment.Status) > 128 ||
			segment.DurationSeconds != nil && *segment.DurationSeconds < 0 {
			return &provider.Error{Code: provider.PluginFailed}
		}
		if segment.CoverURL != "" && s.allowedURL(segment.CoverURL) == nil {
			segment.CoverURL = ""
		}
		if segment.Ref != nil {
			if !segment.Ref.Kind.Valid() || segment.Ref.ID == "" {
				return &provider.Error{Code: provider.PluginFailed}
			}
			segment.Ref.EntryID = s.entryID
		}
	}
	if err := s.ownVideoComments(detail.Discussion, true); err != nil {
		return err
	}
	if err := ownVideoActions(detail.Actions); err != nil {
		return err
	}
	if err := s.ownSummaryItems(detail.Related); err != nil {
		return err
	}
	return nil
}

func (s *Session) ReadAccount(ctx context.Context, request provider.AccountRequest) (provider.AccountPage, error) {
	if len(request.Folder) > 512 {
		return provider.AccountPage{}, &provider.Error{Code: provider.Denied}
	}
	auth, err := s.requireSignedIn()
	if err != nil {
		return provider.AccountPage{}, err
	}
	input := struct {
		provider.AccountRequest
		Owner  string          `json:"owner"`
		Secret json.RawMessage `json:"secret,omitempty"`
	}{request, auth.owner, auth.secret}
	var page provider.AccountPage
	if err := s.invoke(ctx, auth.scope, auth.client, request.Section.Capability(), "readAccount", input, &page); err != nil {
		return provider.AccountPage{}, err
	}
	if len(page.NextCursor) > 4096 || page.Total != nil && *page.Total < 0 || page.Unread != nil && *page.Unread < 0 {
		return provider.AccountPage{}, &provider.Error{Code: provider.PluginFailed}
	}
	for index := range page.Rows {
		row := &page.Rows[index]
		if row.ID == "" || strings.TrimSpace(row.Title) == "" || row.Count != nil && *row.Count < 0 {
			return provider.AccountPage{}, &provider.Error{Code: provider.PluginFailed}
		}
		if row.DurationSeconds != nil && *row.DurationSeconds < 0 || row.Views != nil && *row.Views < 0 ||
			row.ProgressSeconds != nil && *row.ProgressSeconds < 0 {
			return provider.AccountPage{}, &provider.Error{Code: provider.PluginFailed}
		}
		if row.CreatorAvatarURL != "" && s.allowedURL(row.CreatorAvatarURL) == nil {
			row.CreatorAvatarURL = ""
		}
		if row.Ref != nil {
			if !row.Ref.Kind.Valid() || row.Ref.ID == "" {
				return provider.AccountPage{}, &provider.Error{Code: provider.PluginFailed}
			}
			row.Ref.EntryID = s.entryID
		}
		if row.Item != nil {
			if err := s.ownItem(row.Item); err != nil {
				return provider.AccountPage{}, err
			}
		}
		if row.Notice != nil {
			switch row.Notice.Filter {
			case "", provider.NoticeAll, provider.NoticeReply, provider.NoticeLike, provider.NoticeSystem:
			default:
				row.Notice.Filter = ""
			}
			switch row.Notice.Target {
			case "", provider.NoticeTargetComments:
			default:
				row.Notice.Target = ""
			}
			if len(row.Notice.ActorID) > 128 {
				row.Notice.ActorID = ""
			}
			if len(row.Notice.Cursor) > 512 {
				row.Notice.Cursor = ""
			}
		}
	}
	return page, nil
}

func (s *Session) EditFavoriteFolder(ctx context.Context, edit provider.FavoriteFolderEdit) error {
	if !edit.Valid() {
		return &provider.Error{Code: provider.Denied}
	}
	auth, err := s.requireSignedIn()
	if err != nil {
		return err
	}
	request := struct {
		provider.FavoriteFolderEdit
		Owner  string          `json:"owner"`
		Secret json.RawMessage `json:"secret"`
	}{edit, auth.owner, auth.secret}
	var result struct{}
	return s.invoke(ctx, auth.scope, auth.client, provider.EditFavoriteFolders, "editFavoriteFolder", request, &result)
}

func (s *Session) RemoveAccountItems(ctx context.Context, section provider.AccountSection, ids []string) error {
	capability := section.RemoveCapability()
	if capability == "" || len(ids) == 0 || len(ids) > 1000 {
		return &provider.Error{Code: provider.Denied}
	}
	for _, id := range ids {
		if id == "" || len(id) > 512 {
			return &provider.Error{Code: provider.Denied}
		}
	}
	auth, err := s.requireSignedIn()
	if err != nil {
		return err
	}
	input := struct {
		Section provider.AccountSection `json:"section"`
		IDs     []string                `json:"ids"`
		Secret  json.RawMessage         `json:"secret"`
	}{section, ids, auth.secret}
	var result struct{}
	return s.invoke(ctx, auth.scope, auth.client, capability, "removeAccountItems", input, &result)
}

func (s *Session) MarkNotificationsRead(ctx context.Context, request provider.NotificationReadRequest) (provider.NotificationReadResult, error) {
	if !request.Valid() {
		return provider.NotificationReadResult{}, &provider.Error{Code: provider.Denied}
	}
	auth, err := s.requireSignedIn()
	if err != nil {
		return provider.NotificationReadResult{}, err
	}
	input := struct {
		provider.NotificationReadRequest
		Owner  string          `json:"owner"`
		Secret json.RawMessage `json:"secret"`
	}{request, auth.owner, auth.secret}
	var result provider.NotificationReadResult
	if err := s.invoke(ctx, auth.scope, auth.client, provider.EditNotifications, "markNotificationsRead", input, &result); err != nil {
		return provider.NotificationReadResult{}, err
	}
	if result.Unread != nil && *result.Unread < 0 {
		return provider.NotificationReadResult{}, &provider.Error{Code: provider.PluginFailed}
	}
	return result, nil
}

func (s *Session) invoke(ctx, scope context.Context, client *http.Client, op provider.Capability, export string, request, result any) error {
	return s.invokeWithOrigin(ctx, scope, client, s.activeUserOrigin(), op, export, request, result)
}

func (s *Session) invokeWithOrigin(ctx, scope context.Context, client *http.Client, userOrigin *url.URL, op provider.Capability, export string, request, result any) error {
	if !s.source.manifest.Capabilities.Has(op) {
		return &provider.Error{Code: provider.Unsupported}
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	stop := context.AfterFunc(scope, cancel)
	defer stop()
	if scope.Err() != nil {
		return context.Canceled
	}
	params, err := json.Marshal(request)
	if err != nil {
		return &provider.Error{Code: provider.PluginFailed, Cause: err}
	}
	secure := strings.HasPrefix(string(op), "account.") || op == provider.ReportPlayback || op == provider.WriteLiveChat
	var cache *SessionCache
	if op != provider.SignIn {
		cache = s.cache
	}
	data, err := s.source.executeWithOrigin(ctx, client, s.storage, cache, export, params, secure, userOrigin)
	if scope.Err() != nil {
		return context.Canceled
	}
	if err != nil {
		return err
	}
	if err := decodeJSON(data, result); err != nil {
		return &provider.Error{Code: provider.PluginFailed, Cause: err}
	}
	return nil
}

const invokeBody = `
const fail = (error) => {
  let code = "";
  let message = "";
  try {
    if (error && typeof error.code === "string") code = error.code;
    if (error && typeof error.message === "string") message = error.message;
  } catch {}
  reject(code, message);
};
try {
  Promise.resolve(fn(arg)).then(resolve, fail);
} catch (error) {
  fail(error);
}`

var invokeScript = func() *moejs.Script {
	script, err := moejs.CompileFunction("invoke", "fn, arg, resolve, reject", invokeBody, moejs.FunctionOptions{})
	if err != nil {
		panic(err)
	}
	return script
}()

// Each operation owns its loop. Stopping it cannot interrupt a different call,
// and a completed call cannot leave its timers or promises running.
func (s *Source) execute(ctx context.Context, client *http.Client, store *Storage, export string, params []byte, secure bool) ([]byte, error) {
	return s.executeWithOrigin(ctx, client, store, nil, export, params, secure, nil)
}

func (s *Source) executeWithOrigin(ctx context.Context, client *http.Client, store *Storage, cache *SessionCache, export string, params []byte, secure bool, userOrigin *url.URL) ([]byte, error) {
	rt := moejs.NewRuntime(moejs.Options{MemoryLimit: heapLimit, DisableDynamicCode: true})
	loop, err := eventloop.New(rt, eventloop.Options{})
	if err != nil {
		return nil, &provider.Error{Code: provider.PluginFailed, Cause: err}
	}
	defer loop.Terminate()
	opts := webapi.Options{Context: ctx, Client: client, Allow: s.allowRequestWithOrigin(secure, userOrigin)}
	api, err := webapi.Install(loop, opts)
	if err != nil {
		return nil, &provider.Error{Code: provider.PluginFailed, Cause: err}
	}
	defer api.Close()
	if err := installHostWith(ctx, rt, store, cache, nil); err != nil {
		return nil, &provider.Error{Code: provider.PluginFailed, Cause: err}
	}
	stop := context.AfterFunc(ctx, func() { loop.Interrupt(ctx.Err()) })
	defer stop()
	var data []byte
	var callErr error
	done := false
	err = loop.Run(func(rt *moejs.Runtime) error {
		if err := rt.Load(s.module); err != nil {
			return err
		}
		for _, capability := range s.manifest.Capabilities {
			names, _ := s.manifest.requiredExports(capability)
			for _, name := range names {
				if value, ok := rt.Export(name); !ok || !value.IsObject() || !value.AsObject().IsCallable() {
					return fmt.Errorf("%w: %s is not callable", ErrIncompatible, name)
				}
			}
		}
		if export == "" {
			loop.StopNoWait()
			return nil
		}
		fn, _ := rt.Export(export)
		arg, err := rt.ParseJSON(params)
		if err != nil {
			return err
		}
		invoke, err := rt.RunScript(invokeScript)
		if err != nil {
			return err
		}
		resolve := rt.Function("resolve", 1, func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			data, callErr = rt.AppendJSON(nil, moejs.Arg(args, 0))
			done = true
			loop.StopNoWait()
			return moejs.Undefined(), nil
		})
		reject := rt.Function("reject", 2, func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			message := strings.TrimSpace(moejs.Arg(args, 1).String())
			if runes := []rune(message); len(runes) > 120 {
				message = string(runes[:120])
			}
			callErr = &provider.Error{Code: errorCode(moejs.Arg(args, 0).String()), Message: message}
			done = true
			loop.StopNoWait()
			return moejs.Undefined(), nil
		})
		_, err = rt.CallFunction(invoke, moejs.Undefined(), fn, arg, resolve, reject)
		return err
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, &provider.Error{Code: provider.PluginFailed, Cause: err}
	}
	if export == "" {
		return nil, nil
	}
	if callErr != nil {
		var typed *provider.Error
		if errors.As(callErr, &typed) {
			return nil, typed
		}
		return nil, &provider.Error{Code: provider.PluginFailed, Cause: callErr}
	}
	if !done || len(data) == 0 || data[0] != '{' {
		return nil, &provider.Error{Code: provider.PluginFailed}
	}
	return data, nil
}

func errorCode(value string) provider.ErrorCode {
	code := provider.ErrorCode(value)
	switch code {
	case provider.Unsupported, provider.NeedsSignIn, provider.Denied, provider.Expired,
		provider.Network, provider.RateLimited, provider.Canceled, provider.Timeout:
		return code
	default:
		return provider.PluginFailed
	}
}

func (s *Source) httpClient() *http.Client {
	if len(s.manifest.Permissions.Network) == 0 && !s.AllowsUserServerOrigin() {
		return nil
	}
	jar, _ := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	transport := http.DefaultTransport.(*http.Transport).Clone()
	return &http.Client{
		Jar: jar, Timeout: callTimeout, Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("redirect limit exceeded")
			}
			origin := via[0].URL
			sameOrigin := strings.EqualFold(origin.Host, req.URL.Host) && origin.Scheme == req.URL.Scheme
			for _, hop := range via[1:] {
				if !strings.EqualFold(origin.Host, hop.URL.Host) || origin.Scheme != hop.URL.Scheme {
					sameOrigin = false
					break
				}
			}
			if !sameOrigin {
				if req.Method != http.MethodGet && req.Method != http.MethodHead {
					return errors.New("cross-origin redirect requires a read request")
				}
				req.Header = make(http.Header)
			}
			return nil
		},
	}
}
