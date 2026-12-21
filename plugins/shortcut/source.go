package shortcut

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/craigmjohnston/roundup/task"
)

const (
	apiBase       = "https://api.app.shortcut.com"
	sourceID      = "shortcut"
	pollEvery     = time.Minute
	metadataEvery = time.Hour
)

//go:embed shortcut.svg
var shortcutSVG []byte

// Source lists the open Shortcut stories the token's owner owns.
type Source struct {
	api      api
	waiting  []string
	interval time.Duration
	now      func() time.Time
	refresh  chan struct{}

	mu    sync.Mutex
	token string
}

// New returns a Source that shows the started states named in waiting as warnings; it defaults to "With Others".
func New(waiting ...string) *Source {
	if len(waiting) == 0 {
		waiting = []string{"With Others"}
	}
	return &Source{
		api:      api{baseURL: apiBase, client: &http.Client{Timeout: 30 * time.Second}},
		waiting:  waiting,
		interval: pollEvery,
		now:      time.Now,
		refresh:  make(chan struct{}, 1),
	}
}

func (s *Source) Info() task.Info {
	return task.Info{
		ID:    sourceID,
		Name:  "Shortcut",
		Icon:  "shortcut",
		Icons: map[string]task.Icon{"shortcut": {SVG: shortcutSVG, Template: true}},
		Tabs:  []task.Tab{{ID: sourceID, Name: "Your Shortcut cards", Order: 4, Counted: true, Sort: task.TabSortSource}},
		Settings: []task.Setting{{
			ID:     "token",
			Name:   "API token",
			Secret: true,
			Help:   "A Shortcut API token. Create one in Shortcut’s settings under API tokens.",
		}},
	}
}

// Configure sets the API token from the person's settings.
func (s *Source) Configure(values map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = strings.TrimSpace(values["token"])
}

// Refresh asks Run to poll now. It never blocks, and requests made while a poll is pending become one poll.
func (s *Source) Refresh() {
	select {
	case s.refresh <- struct{}{}:
	default:
	}
}

// Run polls until ctx ends, then returns nil. It returns task.ErrSignedOut when there is no token or Shortcut rejects it.
// A failed poll keeps the last snapshot.
func (s *Source) Run(ctx context.Context, update func([]task.Task)) error {
	s.mu.Lock()
	token := s.token
	s.mu.Unlock()
	if token == "" {
		return task.ErrSignedOut
	}
	select {
	case <-s.refresh:
	default:
	}

	p := &poller{src: s, token: token}
	var last []task.Task
	published := false
	for {
		tasks, err := p.tasks(ctx)
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, errUnauthorized):
			return task.ErrSignedOut
		case err == nil:
			if !published || !reflect.DeepEqual(last, tasks) {
				update(tasks)
			}
			published, last = true, tasks
		}
		if !s.sleep(ctx) {
			return nil
		}
	}
}

// poller is one Run's token and what it has learned from Shortcut: the member id and the metadata cache.
type poller struct {
	src      *Source
	token    string
	memberID string
	meta     metadata
	metaAt   time.Time
}

func (p *poller) tasks(ctx context.Context) ([]task.Task, error) {
	s := p.src
	if p.memberID == "" {
		id, err := s.api.memberID(ctx, p.token)
		if err != nil {
			return nil, err
		}
		p.memberID = id
	}
	stories, err := s.api.search(ctx, p.token, p.memberID)
	if err != nil {
		return nil, err
	}
	if s.now().Sub(p.metaAt) >= metadataEvery || !allKnown(p.meta, stories) {
		meta, err := s.loadMetadata(ctx, p.token)
		if err != nil {
			return nil, err
		}
		p.meta, p.metaAt = meta, s.now()
	}
	return buildTasks(stories, p.meta, s.waiting), nil
}

func (s *Source) loadMetadata(ctx context.Context, token string) (metadata, error) {
	workflows, err := s.api.workflows(ctx, token)
	if err != nil {
		return metadata{}, err
	}
	projects, err := s.api.projects(ctx, token)
	if err != nil {
		return metadata{}, err
	}
	return newMetadata(workflows, projects), nil
}

func allKnown(m metadata, stories []story) bool {
	return !slices.ContainsFunc(stories, func(st story) bool { return !m.knows(st) })
}

// sleep waits out the interval, ending early on Refresh. It reports false when ctx ends.
func (s *Source) sleep(ctx context.Context) bool {
	timer := time.NewTimer(s.interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
	case <-s.refresh:
	}
	return true
}
