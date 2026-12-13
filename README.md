# SocialMCP Go SDK

[![Go Reference](https://pkg.go.dev/badge/github.com/socialmcp/socialmcp-go.svg)](https://pkg.go.dev/github.com/socialmcp/socialmcp-go)
[![CI](https://github.com/socialmcp/socialmcp-go/actions/workflows/ci.yml/badge.svg)](https://github.com/socialmcp/socialmcp-go/actions/workflows/ci.yml)

Post and schedule to X (Twitter), LinkedIn and more from your Go code. Write the post once; [SocialMCP](https://getsocialmcp.com) checks it fits every network, threads it where it can, and puts it on your calendar, where you can see and edit it before it goes out.

- Typed structs, standard library only
- `context.Context` on every call, errors you can check with `errors.Is` and `errors.As`
- Safe retries: a post is never sent twice
- Large videos upload straight from disk

## Install

```bash
go get github.com/socialmcp/socialmcp-go
```

Needs Go 1.23 or newer.

## Get an API key

Sign up at [getsocialmcp.com](https://getsocialmcp.com) (start free, no card needed), connect your accounts, then create a key under [Settings → Developers](https://getsocialmcp.com/app/settings?section=developers).

```bash
export SOCIALMCP_API_KEY=smcp_...
```

## Post now

```go
package main

import (
	"context"
	"fmt"
	"log"

	socialmcp "github.com/socialmcp/socialmcp-go"
)

func main() {
	client, err := socialmcp.NewClient() // reads SOCIALMCP_API_KEY
	if err != nil {
		log.Fatal(err)
	}

	post, err := client.Posts.Create(context.Background(), socialmcp.PostCreateParams{
		Text:     "Shipped dark mode today 🌙",
		Networks: []socialmcp.Network{socialmcp.NetworkX, socialmcp.NetworkLinkedIn},
	})
	if err != nil {
		log.Fatal(err)
	}

	for _, t := range post.Targets {
		fmt.Printf("%s: %s\n", t.Network, t.Status)
	}
}
```

## Examples

### A thread

On X, Bluesky and Threads each part is its own post in a chain. On LinkedIn the parts are joined into one post (you can change that in Settings).

```go
post, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{
	Parts: []socialmcp.Part{
		{Text: "We rebuilt our editor from scratch. Here is what we learned 🧵"},
		{Text: "1. Start with the undo stack, not the toolbar."},
		{Text: "2. Measure typing latency on the slowest laptop you can find."},
	},
})
```

### Schedule it

```go
post, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{
	Text:        "Our Black Friday sale starts now",
	ScheduledAt: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC),
})
```

### Put it in your next posting slot

Set the times you like to post once, and new posts fill the next free slot, like a queue.

```go
_, err := client.PostingTimes.Set(ctx, socialmcp.SetPostingTimesParams{
	Times: []socialmcp.PostingTime{{Time: "09:00", Days: socialmcp.Weekdays}},
})

post, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{
	Text:        "Tip of the day: …",
	PostingTime: socialmcp.PostingTimeNext,
})
fmt.Println(post.ScheduledAt)
```

### Images and videos

```go
image, err := client.Media.UploadFile(ctx, "screenshot.png", socialmcp.UploadParams{Alt: "The new dashboard in dark mode"})
video, err := client.Media.UploadFile(ctx, "demo.mp4", socialmcp.UploadParams{Alt: "A 30-second tour"}) // up to 1 GB

post, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{
	Parts: []socialmcp.Part{{Text: "Dark mode is here", MediaIDs: []string{image.ID}}},
})

// Or from a link (Dropbox and Google Drive share links work too):
fromLink, err := client.Media.Create(ctx, socialmcp.MediaCreateParams{URL: "https://example.com/launch.mp4"})
```

`Media.Upload` takes any `io.ReaderAt`: an `*os.File`, a `*bytes.Reader`, a `*strings.Reader`… Videos are read part by part, so a 1 GB file never sits in memory.

```go
media, err := client.Media.Upload(ctx, bytes.NewReader(png), socialmcp.UploadParams{Filename: "chart.png"})
```

### An X Article

A long-form post with a title, written in Markdown: headings, bold, lists, quotes, code blocks, tables and images. Articles go to X only, on accounts with X Premium.

```go
cover, err := client.Media.UploadFile(ctx, "cover.png", socialmcp.UploadParams{})

post, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{
	Article:  &socialmcp.Article{Title: "How we cut our build time in half", Cover: cover.ID}, // Cover is optional
	Text:     "## The problem\n\nOur CI took **22 minutes**.\n\n- Cache the dependencies\n- Split the test suite",
	Networks: []socialmcp.Network{socialmcp.NetworkX},
})
```

To put an uploaded image in the body, give it a line of its own: `![What it shows](<image.ID> "Caption")`. `Accounts.List` says which X accounts can publish Articles (`account.X.AllowsArticles`).

### A different version for each network

```go
post, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{
	Text: "v2.0 is out: faster sync, offline mode and a new API.",
	Overrides: socialmcp.Overrides{
		socialmcp.NetworkLinkedIn: {{Text: "Today we released v2.0. Three things our customers asked for most: …"}},
	},
})
```

### List posts

```go
// One page
page, err := client.Posts.List(ctx, socialmcp.PostListParams{
	Status: []socialmcp.PostStatus{socialmcp.PostStatusScheduled},
	Limit:  50,
})
// page.Posts, page.NextCursor

// Every page, fetched as you go
for post, err := range client.Posts.ListAll(ctx, socialmcp.PostListParams{
	Status: []socialmcp.PostStatus{socialmcp.PostStatusFailed, socialmcp.PostStatusMissed},
}) {
	if err != nil {
		return err
	}
	client.Posts.Retry(ctx, post.ID)
}

// Catch every post that published or failed since you last checked: the least recently changed
// come first, so keep the UpdatedAt of the last one and pass it next time.
lastChecked := time.Now().Add(-time.Hour)
for post, err := range client.Posts.ListAll(ctx, socialmcp.PostListParams{
	UpdatedSince: lastChecked,
	Status:       []socialmcp.PostStatus{socialmcp.PostStatusPublished, socialmcp.PostStatusPartial, socialmcp.PostStatusFailed},
}) {
	if err != nil {
		return err
	}
	fmt.Println(post.Status, post.ID)
	lastChecked = post.UpdatedAt
}
```

### Edit, cancel, delete

```go
client.Posts.Update(ctx, post.ID, socialmcp.PostUpdateParams{Text: "Fixed a typo", ScheduledAt: tomorrow})
client.Posts.Cancel(ctx, post.ID)
client.Posts.Delete(ctx, post.ID, socialmcp.PostDeleteParams{FromNetworks: true}) // also removes it from X, LinkedIn…
```

### Accounts, networks and settings

```go
accounts, err := client.Accounts.List(ctx)
networks, err := client.Networks.List(ctx) // character limits, threads, images per post
me, err := client.Me(ctx)                  // you, your plan and what you've used this month
client.Settings.Update(ctx, socialmcp.SettingsUpdate{Timezone: socialmcp.String("Europe/Berlin")})

// A link that opens the dashboard to connect another account
link, err := client.Accounts.Connect(ctx, socialmcp.NetworkLinkedIn)
```

Fields the API may leave empty are pointers (`*string`, `*time.Time`). Every response type keeps the JSON it came from in `RawJSON()`, so fields added to the API after this version are still reachable.

## Errors

When the API says no, you get a `*socialmcp.Error` with a stable `Code` to branch on. Check its kind with `errors.Is`:

```go
_, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{Text: longText, Networks: []socialmcp.Network{socialmcp.NetworkX}})

var apiErr *socialmcp.Error
switch {
case errors.Is(err, socialmcp.ErrRateLimit):
	// A posting limit: the daily limit, or another post on that account too close in time
case errors.As(err, &apiErr) && apiErr.Code == "too_long":
	fmt.Println(apiErr.Message, apiErr.Details) // "Too long for X (312/280)." map[network:x …]
case err != nil:
	return err
}
```

| Status | Sentinel |
|---|---|
| 400 | `ErrBadRequest` |
| 401 | `ErrAuthentication` |
| 403 | `ErrPermissionDenied` |
| 404 | `ErrNotFound` |
| 409 | `ErrConflict` |
| 410 | `ErrGone` |
| 413 | `ErrPayloadTooLarge` |
| 415 | `ErrUnsupportedMediaType` |
| 422 | `ErrUnprocessableEntity` |
| 429 | `ErrRateLimit` |
| 5xx | `ErrInternalServer` |
| any of these | `ErrAPI` (the error is a `*socialmcp.Error` with `Status`, `Code`, `Message`, `Details`, `Header`) |
| no answer | `ErrConnection`, and `ErrTimeout` when it timed out (a `*socialmcp.ConnectionError`) |
| anything | `ErrSocialMCP` matches every error this package returns, including an answer it can't read and a file it can't upload |

If your `ctx` is canceled or its deadline passes, `errors.Is(err, context.Canceled)` (or `context.DeadlineExceeded`) still works.

## Retries

Network errors, timeouts and 5xx answers are retried twice with backoff, honouring `Retry-After`. `Posts.Create` sends an idempotency key, so a retry never posts twice; set your own `IdempotencyKey` to make your own retries safe too. Posting limits (429) are not retried.

## Configuration

```go
client, err := socialmcp.NewClient(
	socialmcp.WithAPIKey("smcp_..."),                          // default: SOCIALMCP_API_KEY
	socialmcp.WithBaseURL("https://getsocialmcp.com/api/v1"), // default: SOCIALMCP_BASE_URL, then this
	socialmcp.WithTimeout(60*time.Second),                    // per attempt; 0 means no timeout
	socialmcp.WithMaxRetries(2),
	socialmcp.WithHTTPClient(&http.Client{}),                 // for a proxy or tracing
)

// Per request: any option, as the last arguments
page, err := client.Posts.List(ctx, socialmcp.PostListParams{}, socialmcp.WithTimeout(5*time.Second), socialmcp.WithMaxRetries(0))
```

## Common questions

**Do I need my own X or LinkedIn developer app?**
No. You connect your accounts in [SocialMCP](https://getsocialmcp.com) once, with each network's normal sign-in, and the SDK posts to all of them with one SocialMCP API key. No developer accounts, app reviews or tokens to refresh.

**Which networks can I post to?**
X (Twitter), LinkedIn and Bluesky today, with more on the way. The API's networks list gives each one's character limit, thread support and images per post.

**What if a post is too long for one network?**
SocialMCP checks every part against each network's limits before it accepts the post, and the error says which network and part, and by how much. A post written in parts goes out as a thread where the network has threads, and as one post where it doesn't.

**Can I see or change a post before it goes out?**
Yes. Scheduled posts appear on your SocialMCP calendar, where you can edit, reschedule or cancel them, and the SDK can do the same from your code.

**Is it free?**
You can start free, no card needed. Paid plans are on the [pricing page](https://getsocialmcp.com/pricing).

**Can an AI agent post for me instead?**
Yes. Claude, ChatGPT, Cursor and other agents connect to the same account through the [SocialMCP MCP server](https://getsocialmcp.com/docs/mcp), so posts from your agent and from your code land on one calendar.

## Also available

[Node.js](https://github.com/socialmcp/socialmcp-node) · [Python](https://github.com/socialmcp/socialmcp-python) · [PHP](https://github.com/socialmcp/socialmcp-php) · [Ruby](https://github.com/socialmcp/socialmcp-ruby) · [Java](https://github.com/socialmcp/socialmcp-java) · [.NET](https://github.com/socialmcp/socialmcp-dotnet) · [Rust](https://github.com/socialmcp/socialmcp-rust) · [CLI](https://github.com/socialmcp/socialmcp-cli) · [n8n](https://github.com/socialmcp/n8n-nodes-socialmcp) · [Make](https://github.com/socialmcp/socialmcp-make) · [MCP server for AI agents](https://getsocialmcp.com/docs/mcp)

## Links

- [SocialMCP website](https://getsocialmcp.com)
- [API reference](https://getsocialmcp.com/docs/api)
- [Package docs on pkg.go.dev](https://pkg.go.dev/github.com/socialmcp/socialmcp-go)
- [Changelog](CHANGELOG.md)

## Development

```bash
go test ./...
# Live tests against a SocialMCP API (they schedule a post 30 days out and delete it):
SOCIALMCP_TEST_API_KEY=smcp_... SOCIALMCP_TEST_BASE_URL=http://localhost:8787/api/v1 go test -run Live ./...
```

## License

MIT
