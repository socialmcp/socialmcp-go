package socialmcp

import (
	"encoding/json"
	"fmt"
	"time"
)

// Network is a social network SocialMCP posts to.
type Network string

const (
	NetworkX         Network = "x"
	NetworkLinkedIn  Network = "linkedin"
	NetworkBluesky   Network = "bluesky"
	NetworkFacebook  Network = "facebook"
	NetworkInstagram Network = "instagram"
	NetworkThreads   Network = "threads"
	NetworkTikTok    Network = "tiktok"
)

// Weekday is a day of the week in a posting slot.
type Weekday string

const (
	Monday    Weekday = "mon"
	Tuesday   Weekday = "tue"
	Wednesday Weekday = "wed"
	Thursday  Weekday = "thu"
	Friday    Weekday = "fri"
	Saturday  Weekday = "sat"
	Sunday    Weekday = "sun"
)

// Weekdays is Monday to Friday.
var Weekdays = []Weekday{Monday, Tuesday, Wednesday, Thursday, Friday}

// PostStatus is where a post is in its life.
type PostStatus string

const (
	PostStatusScheduled  PostStatus = "scheduled"
	PostStatusPublishing PostStatus = "publishing"
	PostStatusPublished  PostStatus = "published"
	PostStatusPartial    PostStatus = "partial"
	PostStatusFailed     PostStatus = "failed"
	PostStatusMissed     PostStatus = "missed"
	PostStatusCanceled   PostStatus = "canceled"
)

// PostingTimeNext puts a post in each account's next open posting slot.
const PostingTimeNext = "next"

// raw keeps the JSON a response was decoded from, so fields this version doesn't know are still reachable.
type raw struct{ json []byte }

// RawJSON returns the JSON the value was decoded from, including fields this package doesn't know yet.
func (r raw) RawJSON() json.RawMessage { return json.RawMessage(r.json) }

func decodeRaw[T any](b []byte, v *T, r *raw) error {
	if err := json.Unmarshal(b, v); err != nil {
		return err
	}
	r.json = append([]byte(nil), b...)
	return nil
}

// NetworkInfo describes a network you can post to.
type NetworkInfo struct {
	ID   Network `json:"id"`
	Name string  `json:"name"`
	// CharacterLimit is characters per post (per part in a thread).
	CharacterLimit int `json:"characterLimit"`
	// Threads reports whether the network takes threads: several parts posted as a chain.
	Threads bool `json:"threads"`
	// MaxImages is images per post (per part in a thread).
	MaxImages int `json:"maxImages"`
	// Documents reports whether the network takes a PDF document in a post (LinkedIn shows it as a carousel).
	Documents bool `json:"documents"`
	// Articles reports whether the network has Articles: long-form posts with a title, written in
	// Markdown (X, for accounts with an X subscription).
	Articles bool `json:"articles"`
	raw
}

func (v *NetworkInfo) UnmarshalJSON(b []byte) error {
	type alias NetworkInfo
	return decodeRaw(b, (*alias)(v), &v.raw)
}

// Settings are your posting settings.
type Settings struct {
	// Timezone, e.g. Europe/London.
	Timezone string `json:"timezone"`
	Locale   string `json:"locale"`
	// LatePolicy is how late a delayed post may still go out: 30m, 2h, 6h, always, or ask (never post late).
	LatePolicy string `json:"latePolicy"`
	// LinkedInThreads: LinkedIn has no threads, so "combine" the parts into one post, or post the "first" part only.
	LinkedInThreads string `json:"linkedinThreads"`
	// DefaultNetworks is where posts go when no network is named; nil means every connected account.
	DefaultNetworks []Network `json:"defaultNetworks"`
	// ApprovalMode "ask_first" makes posts by agents wait for approval in the dashboard; "auto" doesn't.
	ApprovalMode string `json:"approvalMode"`
	raw
}

func (v *Settings) UnmarshalJSON(b []byte) error {
	type alias Settings
	return decodeRaw(b, (*alias)(v), &v.raw)
}

// SettingsUpdate changes posting settings. Only the fields you set change.
type SettingsUpdate struct {
	Timezone        *string `json:"timezone,omitempty"`
	Locale          *string `json:"locale,omitempty"`
	LatePolicy      *string `json:"latePolicy,omitempty"`
	LinkedInThreads *string `json:"linkedinThreads,omitempty"`
	// DefaultNetworks: point to a list to set it, or to a nil slice to post to every connected account.
	DefaultNetworks *[]Network `json:"defaultNetworks,omitempty"`
	ApprovalMode    *string    `json:"approvalMode,omitempty"`
}

// PostingTime is a posting slot: a time of day (24-hour, in your timezone) on some days of the week.
type PostingTime struct {
	// Time of day, e.g. "09:00".
	Time string    `json:"time"`
	Days []Weekday `json:"days"`
}

// AccountX is what SocialMCP knows about an X account.
type AccountX struct {
	Subscription    *string `json:"subscription"`
	LongPosts       string  `json:"longPosts"`
	AllowsLongPosts *bool   `json:"allowsLongPosts"`
	// AllowsArticles reports whether the account can publish X Articles (it has an X subscription).
	AllowsArticles bool `json:"allowsArticles"`
}

// Account is a connected social account.
type Account struct {
	ID             string     `json:"id"`
	Network        Network    `json:"network"`
	Username       *string    `json:"username"`
	DisplayName    *string    `json:"displayName"`
	AvatarURL      *string    `json:"avatarUrl"`
	Status         string     `json:"status"`
	TokenExpiresAt *time.Time `json:"tokenExpiresAt"`
	ConnectedAt    time.Time  `json:"connectedAt"`
	// X is set on X accounts only.
	X *AccountX `json:"x"`
	// PostingTimes are the account's posting slots. nil: not set up yet; empty: none.
	PostingTimes []PostingTime `json:"postingTimes"`
	raw
}

func (v *Account) UnmarshalJSON(b []byte) error {
	type alias Account
	return decodeRaw(b, (*alias)(v), &v.raw)
}

// AccountUpdate changes an account's settings.
type AccountUpdate struct {
	// XLongPosts allows posts over 280 characters on X: "auto" follows the X subscription detected when you connected, or "on"/"off".
	XLongPosts string `json:"xLongPosts,omitempty"`
}

// Link is a single-use link that expires.
type Link struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
	raw
}

func (v *Link) UnmarshalJSON(b []byte) error {
	type alias Link
	return decodeRaw(b, (*alias)(v), &v.raw)
}

// OpenPostingTime is an upcoming posting slot and the accounts it is open on.
type OpenPostingTime struct {
	At         time.Time `json:"at"`
	AccountIDs []string  `json:"accountIds"`
}

// Article makes a part an X Article: a long-form post with a title, for X accounts with an X
// subscription. The part's text is the body in Markdown: # and ## headings, **bold**, *italic*,
// ~~strikethrough~~, links, lists, > quotes, --- dividers, code blocks, tables, $$ LaTeX $$, an
// uploaded image as ![description](mediaId "caption") on its own line, and a link to a post on X on
// its own line to embed it. An Article is a single part. Other networks have no Articles: leave them
// out, or give them their own version in Overrides.
type Article struct {
	// Title is up to 300 characters.
	Title string `json:"title"`
	// Cover is the cover image: an id from Media.Create or Media.Upload. Optional.
	Cover string `json:"cover,omitempty"`
}

// Part is one post of a thread (or the whole post).
type Part struct {
	// Text of the part. For an Article, its body in Markdown.
	Text string `json:"text"`
	// MediaIDs from Media.Create or Media.Upload: images, or one video. For an Article this is
	// worked out for you: its cover and the images in its text.
	MediaIDs []string `json:"mediaIds,omitempty"`
	// Article publishes this part as an X Article with this title.
	Article *Article `json:"article,omitempty"`
}

// TikTokOptions are the choices TikTok asks for on every post.
type TikTokOptions struct {
	// Privacy: PUBLIC_TO_EVERYONE, MUTUAL_FOLLOW_FRIENDS, FOLLOWER_OF_CREATOR or SELF_ONLY.
	Privacy        string `json:"privacy"`
	AllowComment   bool   `json:"allowComment"`
	AllowDuet      bool   `json:"allowDuet"`
	AllowStitch    bool   `json:"allowStitch"`
	OwnBrand       bool   `json:"ownBrand"`
	BrandedContent bool   `json:"brandedContent"`
	AIGenerated    bool   `json:"aiGenerated"`
	// Consent must be true.
	Consent bool `json:"consent"`
}

// TargetError is why a post failed on one network.
type TargetError struct {
	Code    string  `json:"code"`
	Message *string `json:"message"`
}

// Target is a post's result on one account.
type Target struct {
	ID        string         `json:"id"`
	AccountID string         `json:"accountId"`
	Network   Network        `json:"network"`
	Account   *string        `json:"account"`
	Status    string         `json:"status"`
	Parts     []Part         `json:"parts"`
	TikTok    *TikTokOptions `json:"tiktok,omitempty"`
	// URL links to the live post (the first post of a thread).
	URL            *string      `json:"url"`
	PartsPublished int          `json:"partsPublished"`
	Error          *TargetError `json:"error"`
	Attempts       int          `json:"attempts"`
	NextAttemptAt  *time.Time   `json:"nextAttemptAt"`
	PublishedAt    *time.Time   `json:"publishedAt"`
}

// Post is a post (or thread) and its result on each network.
type Post struct {
	ID     string     `json:"id"`
	Status PostStatus `json:"status"`
	// Kind is "post", "thread" or "article" (an X Article).
	Kind        string    `json:"kind"`
	Parts       []Part    `json:"parts"`
	ScheduledAt time.Time `json:"scheduledAt"`
	// SlotAt is the posting slot this post was put in; nil when the post has a time of its own.
	SlotAt *time.Time `json:"slotAt"`
	// SplitFrom is set when this post was split off another one because its accounts' posting slots differ.
	SplitFrom   *string    `json:"splitFrom"`
	PublishedAt *time.Time `json:"publishedAt"`
	// UpdatedAt is the last time anything about the post changed: edited, moved, or a network's
	// result (published, failed…). Pass it as PostListParams.UpdatedSince to catch what changed next.
	UpdatedAt time.Time `json:"updatedAt"`
	// CreatedVia is where the post was made: "api" (an API key), "cli", "n8n" or "make" (the
	// SocialMCP CLI and integrations), "mcp" (an AI agent) or "dashboard".
	CreatedVia     string  `json:"createdVia"`
	CreatedByAgent *string `json:"createdByAgent"`
	NeedsApproval  bool    `json:"needsApproval"`
	// Targets are each network's result.
	Targets []Target `json:"targets"`
	raw
}

func (v *Post) UnmarshalJSON(b []byte) error {
	type alias Post
	return decodeRaw(b, (*alias)(v), &v.raw)
}

// CreatedPost is what Posts.Create returns.
type CreatedPost struct {
	Post
	// AlsoCreated holds, with PostingTime "next", posts split off for accounts whose next slots differ.
	AlsoCreated []Post `json:"alsoCreated,omitempty"`
}

func (v *CreatedPost) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &v.Post); err != nil {
		return err
	}
	var extra struct {
		AlsoCreated []Post `json:"alsoCreated"`
	}
	if err := json.Unmarshal(b, &extra); err != nil {
		return err
	}
	v.AlsoCreated = extra.AlsoCreated
	return nil
}

// Overrides are a network's own version of the post. LinkedIn takes a single part; Bluesky has none.
type Overrides map[Network][]Part

// PostCreateParams describe a new post.
type PostCreateParams struct {
	// Text is shorthand for a single-part post.
	Text string `json:"text,omitempty"`
	// Article, with Text, publishes it as an X Article with this title (the text is its body in Markdown).
	Article *Article `json:"article,omitempty"`
	// Parts are one item per post in a thread, on networks that take threads.
	Parts []Part `json:"parts,omitempty"`
	// Networks default to your default networks (Settings) when nil. An empty, non-nil list is sent
	// as it is, and the API rejects it.
	Networks []Network `json:"networks,omitempty"`
	// Accounts are specific account ids, instead of networks. Like Networks, nil leaves them out and
	// an empty list is sent (and rejected), so a list filtered down to nothing never posts everywhere.
	Accounts []string `json:"accounts,omitempty"`
	// ScheduledAt is when to post. Leave it zero to post now.
	ScheduledAt time.Time `json:"-"`
	// PostingTime is PostingTimeNext for each account's next open posting slot, or one open slot
	// from PostingTimes.Open (use FormatTime on its At).
	PostingTime string    `json:"postingTime,omitempty"`
	Overrides   Overrides `json:"overrides,omitempty"`
	// IdempotencyKey: sending the same key again returns the first post instead of posting twice.
	// Generated for you when empty.
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	// TikTok options, by account id.
	TikTok map[string]TikTokOptions `json:"tiktok,omitempty"`
}

func (p PostCreateParams) MarshalJSON() ([]byte, error) {
	type alias PostCreateParams
	return json.Marshal(struct {
		alias
		ScheduledAt string     `json:"scheduledAt,omitempty"`
		Networks    *[]Network `json:"networks,omitempty"`
		Accounts    *[]string  `json:"accounts,omitempty"`
	}{alias(p), FormatTime(p.ScheduledAt), unlessNil(p.Networks), unlessNil(p.Accounts)})
}

// unlessNil points to s, or is nil when s is: with omitempty, a nil slice is left out of the JSON
// while an empty one is sent as [].
func unlessNil[T any](s []T) *[]T {
	if s == nil {
		return nil
	}
	return &s
}

// PostUpdateParams edit or reschedule a post that hasn't gone out. Only what you set changes.
type PostUpdateParams struct {
	// Text is the new text. An Article keeps its title and cover; to change those, send Parts with Article.
	Text  string `json:"text,omitempty"`
	Parts []Part `json:"parts,omitempty"`
	// ScheduledAt moves the post; zero leaves it.
	ScheduledAt time.Time `json:"-"`
	// PostingTime is PostingTimeNext for the next slot open on all its accounts, or one open slot.
	PostingTime string                   `json:"postingTime,omitempty"`
	Overrides   Overrides                `json:"overrides,omitempty"`
	TikTok      map[string]TikTokOptions `json:"tiktok,omitempty"`
}

func (p PostUpdateParams) MarshalJSON() ([]byte, error) {
	type alias PostUpdateParams
	return json.Marshal(struct {
		alias
		ScheduledAt string `json:"scheduledAt,omitempty"`
	}{alias(p), FormatTime(p.ScheduledAt)})
}

// PostListParams filter Posts.List and Posts.ListAll.
type PostListParams struct {
	// From and To give a calendar range (earliest first); without From, newest first.
	From time.Time
	To   time.Time
	// Status keeps posts with any of these statuses.
	Status []PostStatus
	// Limit is posts per page, 1–500.
	Limit int
	// Cursor is a page's NextCursor. Posts.ListAll follows it for you.
	Cursor string
	// UpdatedSince keeps posts changed at or after this time, least recently changed first. Use the
	// UpdatedAt of the last post you saw.
	UpdatedSince time.Time
}

// PostPage is one page of posts.
type PostPage struct {
	Posts []Post `json:"posts"`
	// NextCursor is nil on the last page.
	NextCursor *string `json:"nextCursor"`
}

// PostDeleteParams are options for Posts.Delete.
type PostDeleteParams struct {
	// FromNetworks also deletes what already went out on the networks.
	FromNetworks bool
}

// LiveCopy is a post as it went out on one account.
type LiveCopy struct {
	Network   Network `json:"network"`
	AccountID string  `json:"accountId"`
	URL       *string `json:"url"`
}

// DeletedPost is what Posts.Delete returns.
type DeletedPost struct {
	Deleted     bool       `json:"deleted"`
	DeletedFrom []LiveCopy `json:"deletedFrom"`
	StillLive   []LiveCopy `json:"stillLive"`
}

// Media is an uploaded image or video.
type Media struct {
	ID   string  `json:"id"`
	Mime string  `json:"mime"`
	Size int64   `json:"size"`
	Alt  *string `json:"alt"`
	// Videos only, like the fields after it.
	DurationSeconds *float64 `json:"durationSeconds,omitempty"`
	Width           *int     `json:"width,omitempty"`
	Height          *int     `json:"height,omitempty"`
	FrameRate       *float64 `json:"frameRate,omitempty"`
	VideoCodec      *string  `json:"videoCodec,omitempty"`
	AudioCodec      *string  `json:"audioCodec,omitempty"`
	raw
}

func (v *Media) UnmarshalJSON(b []byte) error {
	type alias Media
	return decodeRaw(b, (*alias)(v), &v.raw)
}

// MediaCreateParams add an image or video from a public https link.
type MediaCreateParams struct {
	URL string `json:"url"`
	// Alt is what the image or video shows, for people who can't see it.
	Alt string `json:"alt,omitempty"`
}

// UploadParams are options for Media.Upload and Media.UploadFile.
type UploadParams struct {
	// Alt is what the image or video shows, for people who can't see it.
	Alt string
	// Filename defaults to the file's name.
	Filename string
	// ContentType defaults from the file name (jpg, png, webp, gif, mp4, mov).
	ContentType string
	// Size in bytes. Needed only when the reader can't tell (it has no Size or Stat method).
	Size int64
}

// UploadCreateParams start an upload through an upload link.
type UploadCreateParams struct {
	Size int64  `json:"size"`
	Alt  string `json:"alt,omitempty"`
}

// Upload is an upload link: send Parts parts of PartSize bytes, then complete it.
type Upload struct {
	ID string `json:"id"`
	// MediaID is the id the media will have once the upload is complete.
	MediaID   string    `json:"mediaId"`
	Size      int64     `json:"size"`
	PartSize  int64     `json:"partSize"`
	Parts     int       `json:"parts"`
	UploadURL string    `json:"uploadUrl"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// String describes the upload without its link, which is a permission to upload like an API key.
func (u Upload) String() string {
	return fmt.Sprintf("socialmcp.Upload{ID: %q, MediaID: %q, Size: %d, PartSize: %d, Parts: %d, UploadURL: [redacted], ExpiresAt: %s}",
		u.ID, u.MediaID, u.Size, u.PartSize, u.Parts, u.ExpiresAt.Format(time.RFC3339))
}

// GoString is String, for %#v.
func (u Upload) GoString() string { return u.String() }

// PlanName names a plan.
type PlanName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Plan is your plan, its limits and what you've used.
type Plan struct {
	Plan   PlanName       `json:"plan"`
	Limits map[string]any `json:"limits"`
	Day    string         `json:"day"`
	Month  string         `json:"month"`
	Used   map[string]any `json:"used"`
	raw
}

func (v *Plan) UnmarshalJSON(b []byte) error {
	type alias Plan
	return decodeRaw(b, (*alias)(v), &v.raw)
}

// User is you.
type User struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Plan   string `json:"plan"`
	Role   string `json:"role"`
	Paused bool   `json:"paused"`
}

// Me is who you are, your settings, connected accounts, and your plan with what you've used.
type Me struct {
	User    User `json:"user"`
	Session struct {
		Limited bool `json:"limited"`
	} `json:"session"`
	Settings Settings  `json:"settings"`
	Accounts []Account `json:"accounts"`
	// ConnectableNetworks are networks you can connect and post to now.
	ConnectableNetworks []Network      `json:"connectableNetworks"`
	Plan                Plan           `json:"plan"`
	Billing             map[string]any `json:"billing"`
	raw
}

func (v *Me) UnmarshalJSON(b []byte) error {
	type alias Me
	return decodeRaw(b, (*alias)(v), &v.raw)
}

// SetPostingTimesParams set your posting slots.
type SetPostingTimesParams struct {
	// Times are the slots. An empty list turns them off.
	Times []PostingTime `json:"times"`
	// Accounts are account ids. nil: every connected account. An empty, non-nil list is sent as it
	// is, and the API rejects it.
	Accounts []string `json:"accounts,omitempty"`
}

func (p SetPostingTimesParams) MarshalJSON() ([]byte, error) {
	type alias SetPostingTimesParams
	return json.Marshal(struct {
		alias
		Accounts *[]string `json:"accounts,omitempty"`
	}{alias(p), unlessNil(p.Accounts)})
}

// SetPostingTimesResult is what PostingTimes.Set returns.
type SetPostingTimesResult struct {
	Accounts []Account `json:"accounts"`
	// Moved is how many upcoming posts moved to another slot.
	Moved int `json:"moved"`
	// Kept is how many posts were left with no slot and keep their time.
	Kept int `json:"kept"`
}

// OpenPostingTimesParams pick the range for PostingTimes.Open (up to about two months).
type OpenPostingTimesParams struct {
	From time.Time
	To   time.Time
}

// NextPostingTimesParams are the accounts for PostingTimes.Next.
type NextPostingTimesParams struct {
	Accounts []string
	// Units is how many slots each account needs (for example a thread split over several). Optional.
	Units int
}

// LoginLinkParams pick where a login link lands: /app, /app?post={id} or /app/settings.
type LoginLinkParams struct {
	Path string `json:"path,omitempty"`
}

// FormatTime formats t as the API expects (ISO 8601 in UTC, with milliseconds). Zero gives "".
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// String returns a pointer to v, for optional fields.
func String(v string) *string { return &v }

// Bool returns a pointer to v, for optional fields.
func Bool(v bool) *bool { return &v }

// Networks returns a pointer to a list of networks, for SettingsUpdate.DefaultNetworks.
// Networks() with no arguments points to nil: every connected account.
func Networks(n ...Network) *[]Network { return &n }
