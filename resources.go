package socialmcp

import (
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// NetworksService lists the networks you can post to.
type NetworksService struct{ c *Client }

// List returns the networks you can post to, with their character and image limits.
func (s *NetworksService) List(ctx context.Context, opts ...Option) ([]NetworkInfo, error) {
	var out struct {
		Networks []NetworkInfo `json:"networks"`
	}
	err := s.c.do(ctx, request{method: http.MethodGet, path: "/networks"}, &out, opts)
	return required(out.Networks, "networks", err)
}

// SettingsService reads and changes your posting settings.
type SettingsService struct{ c *Client }

// Get returns your posting settings.
func (s *SettingsService) Get(ctx context.Context, opts ...Option) (*Settings, error) {
	return call[Settings](ctx, s.c, request{method: http.MethodGet, path: "/settings"}, opts)
}

// Update changes posting settings. Only the fields you set change.
func (s *SettingsService) Update(ctx context.Context, patch SettingsUpdate, opts ...Option) (*Settings, error) {
	return call[Settings](ctx, s.c, request{method: http.MethodPatch, path: "/settings", body: patch}, opts)
}

// AccountsService manages your connected social accounts.
type AccountsService struct{ c *Client }

// List returns your connected social accounts.
func (s *AccountsService) List(ctx context.Context, opts ...Option) ([]Account, error) {
	var out struct {
		Accounts []Account `json:"accounts"`
	}
	err := s.c.do(ctx, request{method: http.MethodGet, path: "/accounts"}, &out, opts)
	return required(out.Accounts, "accounts", err)
}

// Update changes an account's settings.
func (s *AccountsService) Update(ctx context.Context, id string, patch AccountUpdate, opts ...Option) (*Account, error) {
	return call[Account](ctx, s.c, request{method: http.MethodPatch, path: "/accounts/" + url.PathEscape(id), body: patch}, opts)
}

// Connect returns a single-use link (10 minutes) that opens the dashboard to connect an account on network.
func (s *AccountsService) Connect(ctx context.Context, network Network, opts ...Option) (*Link, error) {
	body := map[string]Network{"network": network}
	return call[Link](ctx, s.c, request{method: http.MethodPost, path: "/accounts/connect", body: body}, opts)
}

// PostingTimesService manages your posting slots: the times you like to post, which new posts fill
// like a queue.
type PostingTimesService struct{ c *Client }

// Set sets your posting slots on some accounts (all connected accounts when none are given).
// An empty list turns them off.
func (s *PostingTimesService) Set(ctx context.Context, params SetPostingTimesParams, opts ...Option) (*SetPostingTimesResult, error) {
	if params.Times == nil {
		params.Times = []PostingTime{}
	}
	return call[SetPostingTimesResult](ctx, s.c, request{method: http.MethodPut, path: "/posting-times", body: params}, opts)
}

// Open returns upcoming posting slots with no post yet, each with the accounts it is open on.
// Up to about two months at a time.
func (s *PostingTimesService) Open(ctx context.Context, params OpenPostingTimesParams, opts ...Option) ([]OpenPostingTime, error) {
	q := url.Values{}
	setQuery(q, "from", FormatTime(params.From))
	setQuery(q, "to", FormatTime(params.To))
	var out struct {
		Open []OpenPostingTime `json:"open"`
	}
	err := s.c.do(ctx, request{method: http.MethodGet, path: "/posting-times/open", query: q}, &out, opts)
	return required(out.Open, "open", err)
}

// Next returns each account's next open slot, as Posts.Create with PostingTimeNext would use them.
// Nothing is saved.
func (s *PostingTimesService) Next(ctx context.Context, params NextPostingTimesParams, opts ...Option) ([]OpenPostingTime, error) {
	q := url.Values{}
	setQuery(q, "accounts", strings.Join(params.Accounts, ","))
	if params.Units > 0 {
		q.Set("units", strconv.Itoa(params.Units))
	}
	var out struct {
		Next []OpenPostingTime `json:"next"`
	}
	err := s.c.do(ctx, request{method: http.MethodGet, path: "/posting-times/next", query: q}, &out, opts)
	return required(out.Next, "next", err)
}

// LoginLinksService makes links that open the dashboard already signed in.
type LoginLinksService struct{ c *Client }

// Create returns a single-use link (10 minutes) that opens the dashboard already signed in.
func (s *LoginLinksService) Create(ctx context.Context, params LoginLinkParams, opts ...Option) (*Link, error) {
	return call[Link](ctx, s.c, request{method: http.MethodPost, path: "/login-links", body: params}, opts)
}

// PostsService posts, schedules and manages posts.
type PostsService struct{ c *Client }

// Create posts now, schedules, or puts the post in your next posting slot. Length and limits are
// checked for every network before it's accepted. Safe to retry: an idempotency key is generated when
// you don't pass one, and the same key is sent on every retry.
func (s *PostsService) Create(ctx context.Context, params PostCreateParams, opts ...Option) (*CreatedPost, error) {
	if params.IdempotencyKey == "" {
		params.IdempotencyKey = newIdempotencyKey()
	}
	return call[CreatedPost](ctx, s.c, request{method: http.MethodPost, path: "/posts", body: params}, opts)
}

// List returns one page of posts. Newest first; with From (a calendar range), earliest first.
func (s *PostsService) List(ctx context.Context, params PostListParams, opts ...Option) (*PostPage, error) {
	q := url.Values{}
	setQuery(q, "from", FormatTime(params.From))
	setQuery(q, "to", FormatTime(params.To))
	if len(params.Status) > 0 {
		st := make([]string, len(params.Status))
		for i, v := range params.Status {
			st[i] = string(v)
		}
		q.Set("status", strings.Join(st, ","))
	}
	if params.Limit > 0 {
		q.Set("limit", strconv.Itoa(params.Limit))
	}
	setQuery(q, "cursor", params.Cursor)
	setQuery(q, "updatedSince", FormatTime(params.UpdatedSince))
	page, err := call[PostPage](ctx, s.c, request{method: http.MethodGet, path: "/posts", query: q}, opts)
	if err == nil && page.Posts == nil {
		return nil, newError(nil, "unexpected answer from the API: no posts list")
	}
	return page, err
}

// ListAll returns every post matching params, fetching pages as you go:
//
//	for post, err := range client.Posts.ListAll(ctx, socialmcp.PostListParams{}) {
//		if err != nil { return err }
//		fmt.Println(post.ID)
//	}
//
// An error ends the sequence.
func (s *PostsService) ListAll(ctx context.Context, params PostListParams, opts ...Option) iter.Seq2[Post, error] {
	return func(yield func(Post, error) bool) {
		for {
			page, err := s.List(ctx, params, opts...)
			if err != nil {
				yield(Post{}, err)
				return
			}
			for _, p := range page.Posts {
				if !yield(p, nil) {
					return
				}
			}
			if page.NextCursor == nil || *page.NextCursor == "" {
				return
			}
			params.Cursor = *page.NextCursor
		}
	}
}

// Get returns a post and its result on each network.
func (s *PostsService) Get(ctx context.Context, id string, opts ...Option) (*Post, error) {
	return call[Post](ctx, s.c, request{method: http.MethodGet, path: "/posts/" + url.PathEscape(id)}, opts)
}

// Update edits or reschedules a post that hasn't gone out.
func (s *PostsService) Update(ctx context.Context, id string, patch PostUpdateParams, opts ...Option) (*Post, error) {
	return call[Post](ctx, s.c, request{method: http.MethodPatch, path: "/posts/" + url.PathEscape(id), body: patch}, opts)
}

// Delete removes a post from your calendar. With FromNetworks, it also deletes what already went out.
func (s *PostsService) Delete(ctx context.Context, id string, params PostDeleteParams, opts ...Option) (*DeletedPost, error) {
	q := url.Values{}
	if params.FromNetworks {
		q.Set("fromNetworks", "true")
	}
	return call[DeletedPost](ctx, s.c, request{method: http.MethodDelete, path: "/posts/" + url.PathEscape(id), query: q}, opts)
}

// Cancel cancels what hasn't gone out yet.
func (s *PostsService) Cancel(ctx context.Context, id string, opts ...Option) (*Post, error) {
	return call[Post](ctx, s.c, request{method: http.MethodPost, path: "/posts/" + url.PathEscape(id) + "/cancel"}, opts)
}

// Retry posts failed or missed networks now.
func (s *PostsService) Retry(ctx context.Context, id string, opts ...Option) (*Post, error) {
	return call[Post](ctx, s.c, request{method: http.MethodPost, path: "/posts/" + url.PathEscape(id) + "/retry"}, opts)
}

// UploadsService starts uploads through an upload link. Most people want Media.Upload, which does
// the whole thing.
type UploadsService struct{ c *Client }

// Create starts an upload of params.Size bytes.
func (s *UploadsService) Create(ctx context.Context, params UploadCreateParams, opts ...Option) (*Upload, error) {
	return call[Upload](ctx, s.c, request{method: http.MethodPost, path: "/uploads", body: params}, opts)
}

func setQuery(q url.Values, key, value string) {
	if value != "" {
		q.Set(key, value)
	}
}

// required returns list, or an error when the answer had no list under key (a JSON null or nothing).
// An empty list is fine: decoding [] gives a non-nil slice.
func required[T any](list []T, key string, err error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, newError(nil, "unexpected answer from the API: no %s list", key)
	}
	return list, nil
}
