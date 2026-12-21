package shortcut

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/craigmjohnston/roundup/protocol"
	"github.com/craigmjohnston/roundup/protocol/protocoltest"
	"github.com/craigmjohnston/roundup/task"
)

const (
	memberRoute    = "GET /api/v3/member"
	workflowsRoute = "GET /api/v3/workflows"
	projectsRoute  = "GET /api/v3/projects"
	searchRoute    = "POST /api/v3/stories/search"
)

const goodToken = "sc-test-token"

const dropConnection = -1

type response struct {
	status int
	body   []byte
}

// fakeAPI serves the four endpoints with the captured responses and status codes, for the token goodToken.
type fakeAPI struct {
	srv *httptest.Server

	mu     sync.Mutex
	routes map[string]response
	calls  map[string]int
	search []byte
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{routes: map[string]response{}, calls: map[string]int{}}
	for route, name := range map[string]string{memberRoute: "member", workflowsRoute: "workflows", projectsRoute: "projects", searchRoute: "search"} {
		f.routes[route] = capture(t, name)
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func capture(t *testing.T, name string) response {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	return response{status: c.Status, body: c.Body}
}

func (f *fakeAPI) handle(w http.ResponseWriter, r *http.Request) {
	route := r.Method + " " + r.URL.Path
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[route]++
	if route == searchRoute {
		f.search = body
	}
	resp, ok := f.routes[route]
	switch {
	case !ok:
		w.WriteHeader(http.StatusNotFound)
	case resp.status == dropConnection:
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	case r.Header.Get("Shortcut-Token") != goodToken:
		w.WriteHeader(http.StatusUnauthorized)
	default:
		w.WriteHeader(resp.status)
		_, _ = w.Write(resp.body)
	}
}

func (f *fakeAPI) edit(t *testing.T, route string, change func(items []map[string]any) []map[string]any) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	resp := f.routes[route]
	var items []map[string]any
	if err := json.Unmarshal(resp.body, &items); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(change(items))
	if err != nil {
		t.Fatal(err)
	}
	resp.body = body
	f.routes[route] = resp
}

func (f *fakeAPI) editStory(t *testing.T, id int, change func(story map[string]any)) {
	t.Helper()
	f.edit(t, searchRoute, func(items []map[string]any) []map[string]any {
		for _, item := range items {
			if item["id"] == float64(id) {
				change(item)
			}
		}
		return items
	})
}

func (f *fakeAPI) editProject(t *testing.T, id int, change func(project map[string]any)) {
	t.Helper()
	f.edit(t, projectsRoute, func(items []map[string]any) []map[string]any {
		for _, item := range items {
			if item["id"] == float64(id) {
				change(item)
			}
		}
		return items
	})
}

func (f *fakeAPI) answer(route string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[route] = response{status: status, body: []byte(body)}
}

func (f *fakeAPI) restore(t *testing.T, route, name string) {
	t.Helper()
	resp := capture(t, name)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[route] = resp
}

func (f *fakeAPI) callCount(route string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[route]
}

func (f *fakeAPI) lastSearch() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.search
}

// waitForCalls waits until the route has been called n times, which says a poll has finished.
func (f *fakeAPI) waitForCalls(t *testing.T, route string, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for f.callCount(route) < n {
		if time.Now().After(deadline) {
			t.Fatalf("%s was called %d times, want %d", route, f.callCount(route), n)
		}
		time.Sleep(time.Millisecond)
	}
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// system is a Shortcut source served through the protocol against the fake API.
type system struct {
	t     *testing.T
	api   *fakeAPI
	clock *clock
	src   *Source
	s     *protocoltest.Session
}

func newSystem(t *testing.T, waiting ...string) *system {
	t.Helper()
	api := newFakeAPI(t)
	clk := &clock{now: time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)}
	src := New(waiting...)
	src.api.baseURL = api.srv.URL
	src.interval = time.Hour
	src.now = clk.Now
	s := protocoltest.Start(t, func(ctx context.Context, in io.Reader, out io.Writer) error {
		return protocol.ServeSource(ctx, in, out, src)
	})
	return &system{t: t, api: api, clock: clk, src: src, s: s}
}

// start answers the hello and gives the source its token.
func (sys *system) start(token string) {
	sys.t.Helper()
	sys.s.Want("hello")
	sys.s.SendSettings(map[string]string{"token": token})
}

func (sys *system) tasks() []task.Task {
	sys.t.Helper()
	line := sys.s.Want("tasks")
	data, err := json.Marshal(line["tasks"])
	if err != nil {
		sys.t.Fatal(err)
	}
	var tasks []task.Task
	if err := json.Unmarshal(data, &tasks); err != nil {
		sys.t.Fatal(err)
	}
	return tasks
}

func (sys *system) taskByKey(key string) task.Task {
	sys.t.Helper()
	for _, tk := range sys.tasks() {
		if tk.Key == key {
			return tk
		}
	}
	sys.t.Fatalf("no task with key %s", key)
	return task.Task{}
}
