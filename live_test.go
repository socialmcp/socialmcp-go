package socialmcp_test

import (
	"encoding/base64"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	socialmcp "github.com/socialmcp/socialmcp-go"
)

// Live tests run against a real SocialMCP API when SOCIALMCP_TEST_API_KEY is set (and
// SOCIALMCP_TEST_BASE_URL, e.g. http://localhost:8787/api/v1). They schedule a post 30 days out and
// remove it: nothing goes live.
func liveClient(t *testing.T) *socialmcp.Client {
	t.Helper()
	key := os.Getenv("SOCIALMCP_TEST_API_KEY")
	if key == "" {
		t.Skip("set SOCIALMCP_TEST_API_KEY (and SOCIALMCP_TEST_BASE_URL) to run live tests")
	}
	opts := []socialmcp.Option{socialmcp.WithAPIKey(key)}
	if u := os.Getenv("SOCIALMCP_TEST_BASE_URL"); u != "" {
		opts = append(opts, socialmcp.WithBaseURL(u))
	}
	c, err := socialmcp.NewClient(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLiveSchedulesFindsEditsCancelsAndDeletesAPost(t *testing.T) {
	c := liveClient(t)
	me := must[*socialmcp.Me](t)(c.Me(ctx))
	if me.User.ID == "" {
		t.Fatal("no user id")
	}
	if len(must[[]socialmcp.NetworkInfo](t)(c.Networks.List(ctx))) == 0 {
		t.Fatal("no networks")
	}
	accounts := must[[]socialmcp.Account](t)(c.Accounts.List(ctx))
	if len(accounts) == 0 {
		t.Fatal("the test user needs a connected account")
	}
	account := accounts[0]

	// Clear what an earlier, interrupted run left behind.
	for p, err := range c.Posts.ListAll(ctx, socialmcp.PostListParams{Status: []socialmcp.PostStatus{socialmcp.PostStatusScheduled}}) {
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Parts) > 0 && strings.HasPrefix(p.Parts[0].Text, "SDK live test") {
			must[*socialmcp.DeletedPost](t)(c.Posts.Delete(ctx, p.ID, socialmcp.PostDeleteParams{}))
		}
	}

	when := time.Now().Add(30 * 24 * time.Hour).UTC().Truncate(time.Minute)

	// An empty accounts list is refused, not taken as "every default network".
	_, err := c.Posts.Create(ctx, socialmcp.PostCreateParams{Text: "SDK live test (never published)", Accounts: []string{}, ScheduledAt: when})
	if !errors.Is(err, socialmcp.ErrUnprocessableEntity) {
		t.Fatalf("empty accounts: got %v, want ErrUnprocessableEntity", err)
	}

	created := must[*socialmcp.CreatedPost](t)(c.Posts.Create(ctx, socialmcp.PostCreateParams{
		Text: "SDK live test (never published)", Accounts: []string{account.ID}, ScheduledAt: when,
	}))
	equal(t, created.Status, socialmcp.PostStatusScheduled)
	equal(t, created.CreatedVia, "api")
	if !created.ScheduledAt.Equal(when) {
		t.Fatalf("scheduled at %v, want %v", created.ScheduledAt, when)
	}

	// The same idempotency key returns the same post (an hour later: posts on one account need space between them).
	later := when.Add(time.Hour)
	params := socialmcp.PostCreateParams{Text: "SDK live test 2", Accounts: []string{account.ID}, ScheduledAt: later, IdempotencyKey: "live-go-" + created.ID}
	again := must[*socialmcp.CreatedPost](t)(c.Posts.Create(ctx, params))
	repeat := must[*socialmcp.CreatedPost](t)(c.Posts.Create(ctx, params))
	equal(t, repeat.ID, again.ID)

	defer func() {
		for _, id := range []string{created.ID, again.ID} {
			if _, err := c.Posts.Delete(ctx, id, socialmcp.PostDeleteParams{}); err != nil {
				t.Errorf("cleaning up %s: %v", id, err)
			}
		}
		_, err := c.Posts.Get(ctx, created.ID)
		if !errors.Is(err, socialmcp.ErrNotFound) {
			t.Errorf("after delete: got %v, want ErrNotFound", err)
		}
	}()

	beforeEdit := time.Now().Add(-time.Second)
	edited := must[*socialmcp.Post](t)(c.Posts.Update(ctx, created.ID, socialmcp.PostUpdateParams{Text: "SDK live test, edited"}))
	equal(t, edited.Parts[0].Text, "SDK live test, edited")
	if edited.UpdatedAt.Before(beforeEdit) {
		t.Fatalf("updatedAt %v is before the edit (%v)", edited.UpdatedAt, beforeEdit)
	}

	// UpdatedSince finds the edited post, the least recently changed first.
	var changed []socialmcp.Post
	for p, err := range c.Posts.ListAll(ctx, socialmcp.PostListParams{UpdatedSince: beforeEdit, Limit: 2}) {
		if err != nil {
			t.Fatal(err)
		}
		changed = append(changed, p)
	}
	if !slices.ContainsFunc(changed, func(p socialmcp.Post) bool { return p.ID == created.ID }) {
		t.Fatalf("updatedSince did not find %s", created.ID)
	}
	for i, p := range changed {
		if p.UpdatedAt.Before(beforeEdit.Truncate(time.Millisecond)) || (i > 0 && p.UpdatedAt.Before(changed[i-1].UpdatedAt)) {
			t.Fatalf("post %d of %d changed at %v: not since %v, or out of order", i, len(changed), p.UpdatedAt, beforeEdit)
		}
	}

	var found []string
	for p, err := range c.Posts.ListAll(ctx, socialmcp.PostListParams{From: when.Add(-24 * time.Hour), To: when.Add(24 * time.Hour)}) {
		if err != nil {
			t.Fatal(err)
		}
		found = append(found, p.ID)
	}
	if !slices.Contains(found, created.ID) {
		t.Fatalf("listing did not find %s in %v", created.ID, found)
	}

	equal(t, must[*socialmcp.Post](t)(c.Posts.Cancel(ctx, created.ID)).Status, socialmcp.PostStatusCanceled)
}

func TestLiveUploadsAnImageDirectlyAndStartsAnUploadLink(t *testing.T) {
	c := liveClient(t)
	// A 1×1 PNG.
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	media := must[*socialmcp.Media](t)(c.Media.Upload(ctx, strings.NewReader(string(png)), socialmcp.UploadParams{Filename: "dot.png", Alt: "A dot"}))
	equal(t, media.Mime, "image/png")
	equal(t, *media.Alt, "A dot")
	up := must[*socialmcp.Upload](t)(c.Uploads.Create(ctx, socialmcp.UploadCreateParams{Size: int64(len(png))}))
	equal(t, up.Parts, 1)
}
