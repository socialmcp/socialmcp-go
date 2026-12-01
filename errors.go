package socialmcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// Error is returned when the API answers with an error. Branch on Code: it is stable
// (for example "too_long" or "account_not_connected"). Check the kind of error with errors.Is and
// the sentinels below, or get the details with errors.As:
//
//	var apiErr *socialmcp.Error
//	if errors.As(err, &apiErr) && apiErr.Code == "too_long" { … }
//	if errors.Is(err, socialmcp.ErrRateLimit) { … }
type Error struct {
	// Status is the HTTP status.
	Status int
	// Code is a stable, machine-readable reason, or "unknown" when the body wasn't the usual JSON.
	Code string
	// Message is a human-readable explanation.
	Message string
	// Details carry more about the error (for example the network and length for "too_long").
	Details map[string]any
	// Header is the raw response headers.
	Header http.Header
}

func (e *Error) Error() string {
	return fmt.Sprintf("socialmcp: %d %s: %s", e.Status, e.Code, e.Message)
}

// Is reports whether the error is of the class target names (ErrNotFound, ErrRateLimit, …).
func (e *Error) Is(target error) bool {
	if target == ErrSocialMCP {
		return true
	}
	c, ok := target.(*statusClass)
	if !ok {
		return false
	}
	if c == ErrAPI {
		return true
	}
	if c == ErrInternalServer {
		return e.Status >= 500
	}
	return c.status == e.Status
}

type statusClass struct {
	status int
	name   string
}

func (c *statusClass) Error() string { return "socialmcp: " + c.name }

// Sentinels for errors.Is, one for each class of API error.
var (
	// ErrAPI matches every *Error.
	ErrAPI                  error = &statusClass{0, "API error"}
	ErrBadRequest           error = &statusClass{400, "bad request"}
	ErrAuthentication       error = &statusClass{401, "authentication failed"}
	ErrPermissionDenied     error = &statusClass{403, "permission denied"}
	ErrNotFound             error = &statusClass{404, "not found"}
	ErrConflict             error = &statusClass{409, "conflict"}
	ErrGone                 error = &statusClass{410, "gone"}
	ErrPayloadTooLarge      error = &statusClass{413, "payload too large"}
	ErrUnsupportedMediaType error = &statusClass{415, "unsupported media type"}
	ErrUnprocessableEntity  error = &statusClass{422, "unprocessable entity"}
	// ErrRateLimit is a posting limit: the daily limit, or another post on that account too close in
	// time. It is never retried: it won't clear in seconds.
	ErrRateLimit error = &statusClass{429, "rate limited"}
	// ErrInternalServer matches every 5xx answer.
	ErrInternalServer error = &statusClass{500, "internal server error"}
)

// ConnectionError means the request never got an answer (network down, DNS, connection reset, timeout).
type ConnectionError struct {
	// Timeout is true when the request took longer than the timeout.
	Timeout bool
	Err     error
}

func (e *ConnectionError) Error() string {
	if e.Timeout {
		return "socialmcp: request timed out: " + e.Err.Error()
	}
	return "socialmcp: could not reach SocialMCP: " + e.Err.Error()
}

func (e *ConnectionError) Unwrap() error { return e.Err }

// Is matches ErrSocialMCP and ErrConnection always, and ErrTimeout when the request timed out.
func (e *ConnectionError) Is(target error) bool {
	return target == ErrSocialMCP || target == ErrConnection || (e.Timeout && target == ErrTimeout)
}

// ErrSocialMCP matches every error this package returns: API errors, connection errors, timeouts,
// answers it can't read, files it can't upload, and a missing API key. When the error has a cause
// (the context was canceled, a file doesn't exist…), errors.Is and errors.As still find it.
var ErrSocialMCP = errors.New("socialmcp: error")

// clientError is an error raised by the client itself rather than by the API.
type clientError struct {
	msg string
	err error
}

func (e *clientError) Error() string {
	if e.err != nil {
		return "socialmcp: " + e.msg + ": " + e.err.Error()
	}
	return "socialmcp: " + e.msg
}

func (e *clientError) Unwrap() error { return e.err }

func (e *clientError) Is(target error) bool { return target == ErrSocialMCP }

// newError returns an error matching ErrSocialMCP; err, when not nil, is its cause.
func newError(err error, format string, args ...any) error {
	return &clientError{msg: fmt.Sprintf(format, args...), err: err}
}

var (
	// ErrConnection matches every *ConnectionError.
	ErrConnection = errors.New("socialmcp: connection error")
	// ErrTimeout matches a *ConnectionError for a request that took longer than the timeout.
	ErrTimeout = errors.New("socialmcp: timeout")
	// ErrNoAPIKey is returned by NewClient when no API key was given or found in SOCIALMCP_API_KEY.
	ErrNoAPIKey error = &clientError{msg: "no API key. Pass socialmcp.WithAPIKey or set the SOCIALMCP_API_KEY environment variable. Create a key at " + keysURL}
)

func newAPIError(status int, body []byte, header http.Header) *Error {
	e := &Error{Status: status, Code: "unknown", Message: string(body), Header: header}
	if e.Message == "" {
		e.Message = fmt.Sprintf("HTTP %d", status)
	}
	var parsed struct {
		Error *struct {
			Code    *string         `json:"code"`
			Message *string         `json:"message"`
			Details json.RawMessage `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Error != nil && parsed.Error.Code != nil {
		e.Code = *parsed.Error.Code
		if parsed.Error.Message != nil {
			e.Message = *parsed.Error.Message
		}
		var details map[string]any
		if json.Unmarshal(parsed.Error.Details, &details) == nil {
			e.Details = details
		}
	}
	return e
}
