package socialmcp_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// seen is a request the fake API received.
type seen struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   []byte
	JSON   map[string]any
}

type handler func(s *seen, w http.ResponseWriter)

type route struct {
	method string
	path   *regexp.Regexp
	h      handler
	times  int
}

// fakeAPI is a real HTTP server standing in for the SocialMCP API. Routes answer in order of
// registration.
type fakeAPI struct {
	*httptest.Server
	t      *testing.T
	mu     sync.Mutex
	seen   []*seen
	routes []*route
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{t: t}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

// URL of the fake API's /api/v1.
func (f *fakeAPI) api() string { return f.URL + "/api/v1" }

func (f *fakeAPI) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s := &seen{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone(), Body: body}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(body, &s.JSON); err != nil {
			f.t.Errorf("request body is not JSON: %v", err)
		}
	}
	f.mu.Lock()
	f.seen = append(f.seen, s)
	var match *route
	for i, rt := range f.routes {
		if rt.method == s.Method && rt.path.MatchString(s.Path) {
			match = rt
			if rt.times--; rt.times == 0 {
				f.routes = append(f.routes[:i], f.routes[i+1:]...)
			}
			break
		}
	}
	f.mu.Unlock()
	if match == nil {
		send(w, 404, map[string]any{"error": map[string]any{"code": "no_route", "message": s.Method + " " + s.Path}})
		return
	}
	match.h(s, w)
}

// on answers every request to method and path (an exact path, or a regexp when it starts with ^).
func (f *fakeAPI) on(method, path string, h handler) { f.onTimes(method, path, -1, h) }

// onTimes answers the next times requests only.
func (f *fakeAPI) onTimes(method, path string, times int, h handler) {
	re := path
	if !strings.HasPrefix(path, "^") {
		re = "^" + regexp.QuoteMeta(path) + "$"
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes = append(f.routes, &route{method: method, path: regexp.MustCompile(re), h: h, times: times})
}

func (f *fakeAPI) requests() []*seen {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*seen(nil), f.seen...)
}

// reply answers with status and body as JSON, plus headers given as key, value pairs.
func reply(status int, body any, headers ...string) handler {
	return func(_ *seen, w http.ResponseWriter) {
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		send(w, status, body)
	}
}

func send(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

type obj = map[string]any

func apiError(code, message string) obj {
	return obj{"error": obj{"code": code, "message": message}}
}

func post(over obj) obj {
	p := obj{
		"id": "pst_1", "status": "scheduled", "kind": "post", "parts": []obj{{"text": "hello"}},
		"scheduledAt": "2030-01-01T09:00:00.000Z", "slotAt": nil, "splitFrom": nil, "publishedAt": nil, "updatedAt": "2030-01-01T08:00:00.000Z",
		"createdVia": "api", "createdByAgent": nil, "needsApproval": false, "targets": []obj{},
	}
	for k, v := range over {
		p[k] = v
	}
	return p
}
