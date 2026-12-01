package socialmcp_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	socialmcp "github.com/socialmcp/socialmcp-go"
)

func newClient(t *testing.T, f *fakeAPI, opts ...socialmcp.Option) *socialmcp.Client {
	t.Helper()
	c, err := socialmcp.NewClient(append([]socialmcp.Option{
		socialmcp.WithAPIKey("smcp_test"), socialmcp.WithBaseURL(f.api()), socialmcp.WithMaxRetries(2),
	}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("\n got: %#v\nwant: %#v", got, want)
	}
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

var ctx = context.Background()

// --- client ---

func TestSendsAPIKeyAndClientHeaders(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/me", reply(200, obj{"user": obj{"id": "u1"}}))
	c := newClient(t, f, socialmcp.WithHeader("X-Trace", "abc"))
	me := must[*socialmcp.Me](t)(c.Me(ctx))
	equal(t, me.User.ID, "u1")
	h := f.requests()[0].Header
	equal(t, h.Get("Authorization"), "Bearer smcp_test")
	equal(t, h.Get("Accept"), "application/json")
	equal(t, h.Get("User-Agent"), "socialmcp-go/"+socialmcp.Version)
	equal(t, h.Get("X-SocialMCP-Client"), "go/"+socialmcp.Version)
	equal(t, h.Get("X-Trace"), "abc")
}

func TestReadsKeyAndBaseURLFromEnvironment(t *testing.T) {
	f := newFakeAPI(t)
	t.Setenv("SOCIALMCP_API_KEY", "smcp_env")
	t.Setenv("SOCIALMCP_BASE_URL", f.api()+"/")
	f.on("GET", "/api/v1/settings", reply(200, obj{"timezone": "UTC"}))
	c := must[*socialmcp.Client](t)(socialmcp.NewClient())
	s := must[*socialmcp.Settings](t)(c.Settings.Get(ctx))
	equal(t, s.Timezone, "UTC")
	equal(t, f.requests()[0].Header.Get("Authorization"), "Bearer smcp_env")
}

func TestExplainsMissingAPIKey(t *testing.T) {
	t.Setenv("SOCIALMCP_API_KEY", "")
	_, err := socialmcp.NewClient()
	if !errors.Is(err, socialmcp.ErrNoAPIKey) {
		t.Fatalf("got %v", err)
	}
	if !regexp.MustCompile(`SOCIALMCP_API_KEY.*section=developers`).MatchString(err.Error()) {
		t.Fatalf("unhelpful message: %v", err)
	}
}

func TestNeverPrintsTheAPIKey(t *testing.T) {
	f := newFakeAPI(t)
	c := newClient(t, f)
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		for _, v := range []any{c, *c} {
			if out := fmt.Sprintf(format, v); strings.Contains(out, "smcp_test") {
				t.Fatalf("%s of %T shows the API key: %s", format, v, out)
			}
		}
	}
}

// --- resources ---

func TestCallsEveryEndpoint(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/networks", reply(200, obj{"networks": []obj{{"id": "x", "characterLimit": 280}}}))
	f.on("PATCH", "/api/v1/settings", reply(200, obj{"timezone": "Europe/Paris"}))
	f.on("GET", "/api/v1/accounts", reply(200, obj{"accounts": []obj{{"id": "acc_1", "postingTimes": nil}}}))
	f.on("PATCH", "/api/v1/accounts/acc_1", reply(200, obj{"id": "acc_1"}))
	f.on("POST", "/api/v1/accounts/connect", reply(200, obj{"url": "https://c", "expiresAt": "2030-01-01T00:10:00.000Z"}))
	f.on("PUT", "/api/v1/posting-times", reply(200, obj{"accounts": []obj{}, "moved": 1, "kept": 0}))
	f.on("GET", "/api/v1/posting-times/open", reply(200, obj{"open": []obj{{"at": "2030-01-01T09:00:00.000Z", "accountIds": []string{}}}}))
	f.on("GET", "/api/v1/posting-times/next", reply(200, obj{"next": []obj{{"at": "2030-01-02T09:00:00.000Z", "accountIds": []string{"acc_1"}}}}))
	f.on("POST", "/api/v1/login-links", reply(200, obj{"url": "https://l", "expiresAt": "2030-01-01T00:10:00.000Z"}))
	f.on("GET", "/api/v1/posts/pst_1", reply(200, post(nil)))
	f.on("PATCH", "/api/v1/posts/pst_1", reply(200, post(nil)))
	f.on("DELETE", "/api/v1/posts/pst_1", reply(200, obj{"deleted": true, "deletedFrom": []obj{}, "stillLive": []obj{}}))
	f.on("POST", "/api/v1/posts/pst_1/cancel", reply(200, post(obj{"status": "canceled"})))
	f.on("POST", "/api/v1/posts/pst_1/retry", reply(200, post(nil)))
	f.on("POST", "/api/v1/media", reply(201, obj{"id": "med_1"}))
	f.on("POST", "/api/v1/uploads", reply(201, obj{"id": "upl_1", "parts": 1}))
	c := newClient(t, f)

	networks := must[[]socialmcp.NetworkInfo](t)(c.Networks.List(ctx))
	equal(t, networks[0].CharacterLimit, 280)
	must[*socialmcp.Settings](t)(c.Settings.Update(ctx, socialmcp.SettingsUpdate{
		Timezone: socialmcp.String("Europe/Paris"), DefaultNetworks: socialmcp.Networks(),
	}))
	accounts := must[[]socialmcp.Account](t)(c.Accounts.List(ctx))
	equal(t, accounts[0].ID, "acc_1")
	if accounts[0].PostingTimes != nil {
		t.Fatal("null posting times should stay nil")
	}
	must[*socialmcp.Account](t)(c.Accounts.Update(ctx, "acc_1", socialmcp.AccountUpdate{XLongPosts: "on"}))
	must[*socialmcp.Link](t)(c.Accounts.Connect(ctx, socialmcp.NetworkLinkedIn))
	set := must[*socialmcp.SetPostingTimesResult](t)(c.PostingTimes.Set(ctx, socialmcp.SetPostingTimesParams{
		Times: []socialmcp.PostingTime{{Time: "09:00", Days: []socialmcp.Weekday{socialmcp.Monday}}},
	}))
	equal(t, set.Moved, 1)
	must[*socialmcp.SetPostingTimesResult](t)(c.PostingTimes.Set(ctx, socialmcp.SetPostingTimesParams{}))
	open := must[[]socialmcp.OpenPostingTime](t)(c.PostingTimes.Open(ctx, socialmcp.OpenPostingTimesParams{
		From: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2030, 1, 8, 1, 0, 0, 0, time.FixedZone("CET", 3600)),
	}))
	equal(t, len(open), 1)
	next := must[[]socialmcp.OpenPostingTime](t)(c.PostingTimes.Next(ctx, socialmcp.NextPostingTimesParams{Accounts: []string{"acc_1", "acc_2"}, Units: 3}))
	equal(t, next[0].At, time.Date(2030, 1, 2, 9, 0, 0, 0, time.UTC))
	equal(t, next[0].AccountIDs, []string{"acc_1"})
	must[*socialmcp.Link](t)(c.LoginLinks.Create(ctx, socialmcp.LoginLinkParams{Path: "/app/settings"}))
	got := must[*socialmcp.Post](t)(c.Posts.Get(ctx, "pst_1"))
	equal(t, got.ScheduledAt, time.Date(2030, 1, 1, 9, 0, 0, 0, time.UTC))
	must[*socialmcp.Post](t)(c.Posts.Update(ctx, "pst_1", socialmcp.PostUpdateParams{Text: "new", ScheduledAt: time.Date(2030, 2, 1, 10, 0, 0, 0, time.UTC)}))
	deleted := must[*socialmcp.DeletedPost](t)(c.Posts.Delete(ctx, "pst_1", socialmcp.PostDeleteParams{FromNetworks: true}))
	equal(t, deleted.Deleted, true)
	canceled := must[*socialmcp.Post](t)(c.Posts.Cancel(ctx, "pst_1"))
	equal(t, canceled.Status, socialmcp.PostStatusCanceled)
	must[*socialmcp.Post](t)(c.Posts.Retry(ctx, "pst_1"))
	must[*socialmcp.Media](t)(c.Media.Create(ctx, socialmcp.MediaCreateParams{URL: "https://example.com/a.png", Alt: "A cat"}))
	must[*socialmcp.Upload](t)(c.Uploads.Create(ctx, socialmcp.UploadCreateParams{Size: 1234}))

	var calls []string
	for _, s := range f.requests() {
		line := s.Method + " " + s.Path
		if q := s.Query.Encode(); q != "" {
			line += "?" + q
		}
		calls = append(calls, line)
	}
	equal(t, calls, []string{
		"GET /api/v1/networks",
		"PATCH /api/v1/settings",
		"GET /api/v1/accounts",
		"PATCH /api/v1/accounts/acc_1",
		"POST /api/v1/accounts/connect",
		"PUT /api/v1/posting-times",
		"PUT /api/v1/posting-times",
		"GET /api/v1/posting-times/open?from=2030-01-01T00%3A00%3A00.000Z&to=2030-01-08T00%3A00%3A00.000Z",
		"GET /api/v1/posting-times/next?accounts=acc_1%2Cacc_2&units=3",
		"POST /api/v1/login-links",
		"GET /api/v1/posts/pst_1",
		"PATCH /api/v1/posts/pst_1",
		"DELETE /api/v1/posts/pst_1?fromNetworks=true",
		"POST /api/v1/posts/pst_1/cancel",
		"POST /api/v1/posts/pst_1/retry",
		"POST /api/v1/media",
		"POST /api/v1/uploads",
	})
	bodies := make([]string, 0)
	for _, s := range f.requests() {
		bodies = append(bodies, strings.TrimSpace(string(s.Body)))
	}
	equal(t, bodies[1], `{"timezone":"Europe/Paris","defaultNetworks":null}`)
	equal(t, bodies[3], `{"xLongPosts":"on"}`)
	equal(t, bodies[4], `{"network":"linkedin"}`)
	equal(t, bodies[5], `{"times":[{"time":"09:00","days":["mon"]}]}`)
	equal(t, bodies[6], `{"times":[]}`)
	equal(t, bodies[9], `{"path":"/app/settings"}`)
	equal(t, bodies[11], `{"text":"new","scheduledAt":"2030-02-01T10:00:00.000Z"}`)
	equal(t, bodies[15], `{"url":"https://example.com/a.png","alt":"A cat"}`)
	equal(t, bodies[16], `{"size":1234}`)
	for _, i := range []int{0, 2, 10, 12} {
		if len(f.requests()[i].Body) != 0 {
			t.Fatalf("request %d should have no body", i)
		}
	}
}

func TestCreatesPostWithGeneratedIdempotencyKeyAndISODates(t *testing.T) {
	f := newFakeAPI(t)
	f.on("POST", "/api/v1/posts", reply(201, post(nil)))
	c := newClient(t, f)
	must[*socialmcp.CreatedPost](t)(c.Posts.Create(ctx, socialmcp.PostCreateParams{
		Text:        "Shipped",
		Networks:    []socialmcp.Network{socialmcp.NetworkX},
		ScheduledAt: time.Date(2030, 1, 1, 10, 0, 0, 0, time.FixedZone("CET", 3600)),
		Overrides:   socialmcp.Overrides{socialmcp.NetworkLinkedIn: {{Text: "Longer", MediaIDs: []string{"med_1"}}}},
	}))
	body := f.requests()[0].JSON
	equal(t, body["text"], "Shipped")
	equal(t, body["networks"], []any{"x"})
	equal(t, body["scheduledAt"], "2030-01-01T09:00:00.000Z")
	equal(t, body["overrides"], obj{"linkedin": []any{obj{"text": "Longer", "mediaIds": []any{"med_1"}}}})
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(body["idempotencyKey"].(string)) {
		t.Fatalf("not a UUID v4: %v", body["idempotencyKey"])
	}
}

func TestKeepsGivenIdempotencyKeyAndPassesPostingTimeNext(t *testing.T) {
	f := newFakeAPI(t)
	f.on("POST", "/api/v1/posts", reply(201, post(obj{"alsoCreated": []obj{post(obj{"id": "pst_2"})}})))
	c := newClient(t, f)
	created := must[*socialmcp.CreatedPost](t)(c.Posts.Create(ctx, socialmcp.PostCreateParams{Text: "Hi", PostingTime: socialmcp.PostingTimeNext, IdempotencyKey: "mine"}))
	equal(t, strings.TrimSpace(string(f.requests()[0].Body)), `{"text":"Hi","postingTime":"next","idempotencyKey":"mine"}`)
	equal(t, created.ID, "pst_1")
	equal(t, created.AlsoCreated[0].ID, "pst_2")
}

// An empty list the caller built (say, accounts filtered down to none) must reach the API, which
// rejects it, rather than be dropped: a missing "accounts" means every default network, and a missing
// "accounts" on PUT /posting-times means every connected account.
func TestSendsEmptyAccountAndNetworkListsInsteadOfDroppingThem(t *testing.T) {
	f := newFakeAPI(t)
	f.onTimes("POST", "/api/v1/posts", 1, reply(422, apiError("invalid_request", "accounts: Too small")))
	f.on("POST", "/api/v1/posts", reply(201, post(nil)))
	f.on("PUT", "/api/v1/posting-times", reply(422, apiError("invalid_request", "accounts: Too small")))
	c := newClient(t, f)
	_, err := c.Posts.Create(ctx, socialmcp.PostCreateParams{Text: "Hi", Accounts: []string{}, Networks: []socialmcp.Network{}, IdempotencyKey: "k"})
	if !errors.Is(err, socialmcp.ErrUnprocessableEntity) {
		t.Fatalf("got %v", err)
	}
	_, err = c.PostingTimes.Set(ctx, socialmcp.SetPostingTimesParams{Times: []socialmcp.PostingTime{}, Accounts: []string{}})
	if !errors.Is(err, socialmcp.ErrUnprocessableEntity) {
		t.Fatalf("got %v", err)
	}
	reqs := f.requests()
	equal(t, strings.TrimSpace(string(reqs[0].Body)), `{"text":"Hi","idempotencyKey":"k","networks":[],"accounts":[]}`)
	equal(t, strings.TrimSpace(string(reqs[1].Body)), `{"times":[],"accounts":[]}`)

	// Left nil, they are still left out.
	must[*socialmcp.CreatedPost](t)(c.Posts.Create(ctx, socialmcp.PostCreateParams{Text: "Hi", IdempotencyKey: "k"}))
	equal(t, strings.TrimSpace(string(f.requests()[2].Body)), `{"text":"Hi","idempotencyKey":"k"}`)
}

func TestKeepsUnknownFieldsReachable(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/posts/pst_1", reply(200, post(obj{"brandNew": obj{"a": 1}})))
	c := newClient(t, f)
	p := must[*socialmcp.Post](t)(c.Posts.Get(ctx, "pst_1"))
	equal(t, p.ID, "pst_1")
	if !bytes.Contains(p.RawJSON(), []byte(`"brandNew":{"a":1}`)) {
		t.Fatalf("raw JSON lost the unknown field: %s", p.RawJSON())
	}
}

func TestListsOnePageAndListAllFollowsNextCursor(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/posts", func(s *seen, w http.ResponseWriter) {
		switch s.Query.Get("cursor") {
		case "":
			send(w, 200, obj{"posts": []obj{post(obj{"id": "a"}), post(obj{"id": "b"})}, "nextCursor": "c2"})
		case "c2":
			send(w, 200, obj{"posts": []obj{post(obj{"id": "c"})}, "nextCursor": nil})
		}
	})
	c := newClient(t, f)
	params := socialmcp.PostListParams{Status: []socialmcp.PostStatus{socialmcp.PostStatusFailed, socialmcp.PostStatusMissed}, Limit: 2}

	page := must[*socialmcp.PostPage](t)(c.Posts.List(ctx, params))
	equal(t, *page.NextCursor, "c2")

	var ids []string
	for p, err := range c.Posts.ListAll(ctx, params) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	equal(t, ids, []string{"a", "b", "c"})
	var queries []string
	for _, s := range f.requests() {
		queries = append(queries, s.Query.Encode())
	}
	equal(t, queries, []string{"limit=2&status=failed%2Cmissed", "limit=2&status=failed%2Cmissed", "cursor=c2&limit=2&status=failed%2Cmissed"})

	// Stopping early fetches no more pages.
	before := len(f.requests())
	for range c.Posts.ListAll(ctx, params) {
		break
	}
	equal(t, len(f.requests()), before+1)
}

func TestListAllEndsWithTheError(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/posts", reply(401, apiError("invalid_api_key", "Bad key")))
	c := newClient(t, f)
	n := 0
	for _, err := range c.Posts.ListAll(ctx, socialmcp.PostListParams{}) {
		n++
		if !errors.Is(err, socialmcp.ErrAuthentication) {
			t.Fatalf("got %v", err)
		}
	}
	equal(t, n, 1)
}

// --- errors ---

func TestTurnsErrorBodiesIntoTypedErrors(t *testing.T) {
	f := newFakeAPI(t)
	f.on("POST", "/api/v1/posts", reply(422, obj{"error": obj{
		"code": "too_long", "message": "Too long for X (312/280).", "details": obj{"network": "x", "length": 312},
	}}, "X-Request-Id", "req_1"))
	c := newClient(t, f)
	_, err := c.Posts.Create(ctx, socialmcp.PostCreateParams{Text: strings.Repeat("x", 312)})
	var apiErr *socialmcp.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("got %T %v", err, err)
	}
	equal(t, apiErr.Status, 422)
	equal(t, apiErr.Code, "too_long")
	equal(t, apiErr.Message, "Too long for X (312/280).")
	equal(t, apiErr.Details, map[string]any{"network": "x", "length": float64(312)})
	equal(t, apiErr.Header.Get("X-Request-Id"), "req_1")
	if !errors.Is(err, socialmcp.ErrUnprocessableEntity) || !errors.Is(err, socialmcp.ErrAPI) || errors.Is(err, socialmcp.ErrBadRequest) {
		t.Fatal("wrong error class")
	}
	equal(t, len(f.requests()), 1)
}

func TestMapsStatusesToClasses(t *testing.T) {
	classes := map[int]error{
		400: socialmcp.ErrBadRequest, 401: socialmcp.ErrAuthentication, 403: socialmcp.ErrPermissionDenied,
		404: socialmcp.ErrNotFound, 409: socialmcp.ErrConflict, 410: socialmcp.ErrGone,
		413: socialmcp.ErrPayloadTooLarge, 415: socialmcp.ErrUnsupportedMediaType,
		422: socialmcp.ErrUnprocessableEntity, 429: socialmcp.ErrRateLimit,
		500: socialmcp.ErrInternalServer, 502: socialmcp.ErrInternalServer, 503: socialmcp.ErrInternalServer,
	}
	all := []error{socialmcp.ErrBadRequest, socialmcp.ErrAuthentication, socialmcp.ErrPermissionDenied, socialmcp.ErrNotFound,
		socialmcp.ErrConflict, socialmcp.ErrGone, socialmcp.ErrPayloadTooLarge, socialmcp.ErrUnsupportedMediaType,
		socialmcp.ErrUnprocessableEntity, socialmcp.ErrRateLimit, socialmcp.ErrInternalServer}
	f := newFakeAPI(t)
	c := newClient(t, f, socialmcp.WithMaxRetries(0))
	for _, status := range []int{400, 401, 403, 404, 409, 410, 413, 415, 418, 422, 429, 500, 502, 503} {
		f.onTimes("GET", "/api/v1/me", 1, reply(status, apiError("e", "m")))
		_, err := c.Me(ctx)
		for _, class := range all {
			if errors.Is(err, class) != (class == classes[status]) {
				t.Fatalf("%d: errors.Is(%v) = %v", status, class, !(class == classes[status]))
			}
		}
		var apiErr *socialmcp.Error
		if !errors.As(err, &apiErr) || apiErr.Status != status || !errors.Is(err, socialmcp.ErrAPI) {
			t.Fatalf("%d: got %v", status, err)
		}
	}
}

func TestCopesWithABodyThatIsNotJSON(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/posts/nope", func(_ *seen, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(404)
		_, _ = w.Write([]byte("Not here"))
	})
	c := newClient(t, f)
	_, err := c.Posts.Get(ctx, "nope")
	var apiErr *socialmcp.Error
	if !errors.As(err, &apiErr) || !errors.Is(err, socialmcp.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	equal(t, apiErr.Code, "unknown")
	equal(t, apiErr.Message, "Not here")
}

// --- retries ---

func TestRetries503AndSendsTheSameIdempotencyKey(t *testing.T) {
	f := newFakeAPI(t)
	f.onTimes("POST", "/api/v1/posts", 1, reply(503, apiError("busy", "Busy"), "Retry-After", "0"))
	f.on("POST", "/api/v1/posts", reply(201, post(nil)))
	c := newClient(t, f)
	start := time.Now()
	must[*socialmcp.CreatedPost](t)(c.Posts.Create(ctx, socialmcp.PostCreateParams{Text: "Hi"}))
	if time.Since(start) > 400*time.Millisecond {
		t.Fatal("Retry-After: 0 should retry at once")
	}
	r := f.requests()
	equal(t, len(r), 2)
	equal(t, r[0].JSON["idempotencyKey"], r[1].JSON["idempotencyKey"])
}

func TestHonoursRetryAfter(t *testing.T) {
	f := newFakeAPI(t)
	f.onTimes("GET", "/api/v1/me", 1, reply(503, apiError("busy", "Busy"), "Retry-After", "1"))
	f.onTimes("GET", "/api/v1/me", 1, reply(502, apiError("busy", "Busy"), "Retry-After", time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)))
	f.on("GET", "/api/v1/me", reply(200, obj{"user": obj{"id": "u1"}}))
	c := newClient(t, f)
	start := time.Now()
	must[*socialmcp.Me](t)(c.Me(ctx))
	if d := time.Since(start); d < 950*time.Millisecond || d > 1500*time.Millisecond {
		t.Fatalf("waited %v, want about 1s (Retry-After: 1, then a date in the past)", d)
	}
	equal(t, len(f.requests()), 3)
}

func TestGivesUpAfterMaxRetriesWithTheLastError(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/me", reply(500, apiError("internal", "Oops"), "Retry-After", "0"))
	c := newClient(t, f)
	_, err := c.Me(ctx)
	if !errors.Is(err, socialmcp.ErrInternalServer) {
		t.Fatalf("got %v", err)
	}
	equal(t, len(f.requests()), 3)
}

func TestNeverRetries429Or422(t *testing.T) {
	for _, status := range []int{429, 422} {
		f := newFakeAPI(t)
		f.on("POST", "/api/v1/posts", reply(status, apiError("daily_limit", "Limit"), "Retry-After", "0"))
		c := newClient(t, f)
		_, err := c.Posts.Create(ctx, socialmcp.PostCreateParams{Text: "Hi"})
		var apiErr *socialmcp.Error
		if !errors.As(err, &apiErr) || apiErr.Status != status {
			t.Fatalf("got %v", err)
		}
		equal(t, len(f.requests()), 1)
	}
}

func TestRetriesADroppedConnectionThenReportsIt(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/me", func(_ *seen, w http.ResponseWriter) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	})
	c := newClient(t, f)
	_, err := c.Me(ctx, socialmcp.WithMaxRetries(1))
	var connErr *socialmcp.ConnectionError
	if !errors.As(err, &connErr) || !errors.Is(err, socialmcp.ErrConnection) || errors.Is(err, socialmcp.ErrTimeout) {
		t.Fatalf("got %T %v", err, err)
	}
	equal(t, len(f.requests()), 2)
}

func TestTimesOut(t *testing.T) {
	f := newFakeAPI(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	f.on("GET", "/api/v1/me", func(_ *seen, w http.ResponseWriter) { <-release })
	c := newClient(t, f)
	start := time.Now()
	_, err := c.Me(ctx, socialmcp.WithTimeout(100*time.Millisecond), socialmcp.WithMaxRetries(0))
	if !errors.Is(err, socialmcp.ErrTimeout) || !errors.Is(err, socialmcp.ErrConnection) {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("did not time out in time")
	}
}

func TestTimeoutZeroMeansNoTimeout(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/settings", func(_ *seen, w http.ResponseWriter) {
		time.Sleep(50 * time.Millisecond)
		send(w, 200, obj{"timezone": "UTC"})
	})
	c := newClient(t, f, socialmcp.WithTimeout(0), socialmcp.WithMaxRetries(0))
	s := must[*socialmcp.Settings](t)(c.Settings.Get(ctx))
	equal(t, s.Timezone, "UTC")
}

func TestStopsRetryingWhenTheContextIsCanceled(t *testing.T) {
	f := newFakeAPI(t)
	f.on("GET", "/api/v1/me", reply(503, apiError("busy", "Busy"), "Retry-After", "30"))
	c := newClient(t, f)
	cctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	_, err := c.Me(cctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	equal(t, len(f.requests()), 1)
}

// --- media ---

func TestUploadsAnImageAsMultipartWithAltText(t *testing.T) {
	f := newFakeAPI(t)
	f.on("POST", "/api/v1/media", reply(201, obj{"id": "med_img", "mime": "image/png", "size": 4, "alt": "Logo"}))
	c := newClient(t, f)
	file := filepath.Join(t.TempDir(), "logo.png")
	if err := os.WriteFile(file, []byte{0x89, 0x50, 0x4e, 0x47}, 0o600); err != nil {
		t.Fatal(err)
	}
	media := must[*socialmcp.Media](t)(c.Media.UploadFile(ctx, file, socialmcp.UploadParams{Alt: "Logo"}))
	equal(t, media.ID, "med_img")
	equal(t, *media.Alt, "Logo")
	s := f.requests()[0]
	if !strings.HasPrefix(s.Header.Get("Content-Type"), "multipart/form-data; boundary=") {
		t.Fatalf("content type %q", s.Header.Get("Content-Type"))
	}
	equal(t, s.Header.Get("Authorization"), "Bearer smcp_test")
	body := string(s.Body)
	for _, want := range []string{`name="file"; filename="logo.png"`, "Content-Type: image/png", "\x89PNG", `name="alt"`, "Logo"} {
		if !strings.Contains(body, want) {
			t.Fatalf("multipart body lacks %q:\n%s", want, body)
		}
	}
}

func TestUploadsAVideoInPartsWithoutTheAPIKey(t *testing.T) {
	const size = 25
	f := newFakeAPI(t)
	f.on("POST", "/api/v1/uploads", func(_ *seen, w http.ResponseWriter) {
		send(w, 201, obj{"id": "upl_1", "mediaId": "med_vid", "size": size, "partSize": 10, "parts": 3, "uploadUrl": f.URL + "/u/upl_1", "expiresAt": "2030-01-01T00:00:00.000Z"})
	})
	var failedOnce atomic.Bool
	f.on("PUT", `^/u/upl_1/parts/\d$`, func(s *seen, w http.ResponseWriter) {
		if strings.HasSuffix(s.Path, "/2") && failedOnce.CompareAndSwap(false, true) {
			w.Header().Set("Retry-After", "0")
			send(w, 503, apiError("busy", "Busy"))
			return
		}
		send(w, 200, obj{"ok": true})
	})
	f.on("POST", "/u/upl_1/complete", reply(200, obj{"id": "med_vid", "mime": "video/mp4", "size": size, "alt": "Demo", "durationSeconds": 12.5}))
	c := newClient(t, f)

	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i)
	}
	media := must[*socialmcp.Media](t)(c.Media.Upload(ctx, bytes.NewReader(data), socialmcp.UploadParams{Filename: "demo.mp4", Alt: "Demo"}))
	equal(t, media.ID, "med_vid")
	equal(t, *media.DurationSeconds, 12.5)

	r := f.requests()
	equal(t, r[0].JSON, map[string]any{"size": float64(size), "alt": "Demo"})
	var parts []*seen
	var paths []string
	for _, s := range r {
		if s.Method == "PUT" {
			parts = append(parts, s)
			paths = append(paths, s.Path)
		}
	}
	equal(t, paths, []string{"/u/upl_1/parts/1", "/u/upl_1/parts/2", "/u/upl_1/parts/2", "/u/upl_1/parts/3"})
	for _, p := range parts {
		equal(t, p.Header.Get("Authorization"), "")
		equal(t, p.Header.Get("X-SocialMCP-Client"), "")
		equal(t, p.Header.Get("Content-Type"), "application/octet-stream")
	}
	equal(t, parts[0].Body, data[0:10])
	equal(t, parts[1].Body, data[10:20])
	equal(t, parts[2].Body, data[10:20])
	equal(t, parts[3].Body, data[20:25])
	complete := r[len(r)-1]
	equal(t, complete.Path, "/u/upl_1/complete")
	equal(t, complete.Header.Get("Authorization"), "")
}

func TestRefusesAnUploadLinkWhosePartsDoNotFitTheFile(t *testing.T) {
	// (parts, partSize) the API might wrongly answer for a 25-byte file.
	for _, tc := range []struct{ parts, partSize int }{{4, 10}, {2, 10}, {1, 0}} {
		f := newFakeAPI(t)
		f.on("POST", "/api/v1/uploads", reply(201, obj{"id": "upl_9", "mediaId": "med_9", "size": 25, "partSize": tc.partSize, "parts": tc.parts, "uploadUrl": f.URL + "/u/upl_9", "expiresAt": "2030-01-01T00:00:00.000Z"}))
		f.on("PUT", `^/u/upl_9/parts/\d$`, reply(200, obj{}))
		f.on("POST", "/u/upl_9/complete", reply(200, obj{"id": "med_9", "mime": "video/mp4", "size": 25, "alt": nil}))
		c := newClient(t, f)
		_, err := c.Media.Upload(ctx, bytes.NewReader(make([]byte, 25)), socialmcp.UploadParams{Filename: "a.mp4"})
		if err == nil || !strings.Contains(err.Error(), "parts") {
			t.Fatalf("%d parts of %d: got %v, want an error about the parts", tc.parts, tc.partSize, err)
		}
		if n := len(f.requests()); n != 1 {
			t.Fatalf("%d parts of %d: %d requests, want only the create", tc.parts, tc.partSize, n)
		}
	}
}

func TestUploadsAnImageOver5MBThroughAnUploadLink(t *testing.T) {
	const size = 5*1024*1024 + 1
	f := newFakeAPI(t)
	f.on("POST", "/api/v1/uploads", func(s *seen, w http.ResponseWriter) {
		send(w, 201, obj{"id": "upl_2", "mediaId": "med_big", "size": s.JSON["size"], "partSize": 8 * 1024 * 1024, "parts": 1, "uploadUrl": f.URL + "/u/upl_2", "expiresAt": "2030-01-01T00:00:00.000Z"})
	})
	f.on("PUT", "/u/upl_2/parts/1", reply(200, obj{}))
	f.on("POST", "/u/upl_2/complete", reply(200, obj{"id": "med_big", "mime": "image/png", "size": size, "alt": nil}))
	c := newClient(t, f)
	file := filepath.Join(t.TempDir(), "big.png")
	if err := os.WriteFile(file, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
	media := must[*socialmcp.Media](t)(c.Media.UploadFile(ctx, file, socialmcp.UploadParams{}))
	equal(t, media.ID, "med_big")
	if media.Alt != nil {
		t.Fatal("alt should be nil")
	}
	for _, s := range f.requests() {
		if s.Method == "PUT" {
			equal(t, len(s.Body), size)
		}
	}
}

func TestUploadNeedsASize(t *testing.T) {
	f := newFakeAPI(t)
	c := newClient(t, f)
	_, err := c.Media.Upload(ctx, readerAtOnly{}, socialmcp.UploadParams{})
	if err == nil || !strings.Contains(err.Error(), "UploadParams.Size") {
		t.Fatalf("got %v", err)
	}
	equal(t, len(f.requests()), 0)
}

type readerAtOnly struct{}

func (readerAtOnly) ReadAt(p []byte, off int64) (int, error) { return 0, fmt.Errorf("unused") }
