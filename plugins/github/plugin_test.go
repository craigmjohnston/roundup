package github

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/craigmjohnston/roundup/protocol"
	"github.com/craigmjohnston/roundup/protocol/protocoltest"
	"github.com/craigmjohnston/roundup/task"
)

func serveSource(t *testing.T, src task.Source) *protocoltest.Session {
	t.Helper()
	return protocoltest.Start(t, func(ctx context.Context, in io.Reader, out io.Writer) error {
		return protocol.ServeSource(ctx, in, out, src)
	})
}

func wantHello(t *testing.T, s *protocoltest.Session, id string, tab map[string]any) {
	t.Helper()
	hello := s.Want("hello")["source"].(map[string]any)
	if hello["id"] != id || hello["name"] != "GitHub" || hello["icon"] != "github" || hello["canSignIn"] != false {
		t.Errorf("unexpected hello source %v", hello)
	}
	if icon := hello["icons"].(map[string]any)["github"].(map[string]any); icon["template"] != true {
		t.Errorf("want a template github icon, got %v", icon)
	}
	if got, _ := hello["tabs"].([]any); !reflect.DeepEqual([]any{tab}, got) {
		t.Errorf("want tabs %v, got %v", tab, got)
	}
}

func TestPlugin_Reviews(t *testing.T) {
	f := newFakeAPI(t)
	f.set(requestedSearch, []pullRequest{newPR(7, "sam").requestedFrom(user(me), t1)})
	s := serveSource(t, newSource(f, staticToken, time.Hour))

	wantHello(t, s, "github-reviews", map[string]any{"id": "github-reviews", "name": "Review requests", "order": float64(2), "counted": true, "sort": "due"})
	if got := s.Want("tasks")["tasks"].([]any); len(got) != 1 {
		t.Fatalf("want one task, got %v", got)
	}

	f.set(requestedSearch, []pullRequest{newPR(7, "sam").requestedFrom(user(me), t1), newPR(8, "sam").requestedFrom(user(me), t2)})
	s.Send("refresh")
	if got := s.Want("tasks")["tasks"].([]any); len(got) != 2 {
		t.Errorf("want two tasks after the refresh, got %v", got)
	}

	s.Close()
	s.WantExit(nil)
}

func TestPlugin_Authored(t *testing.T) {
	f := newAuthoredAPI(t)
	f.with(func() { f.open = []authoredPR{openAt(1, testNow.Add(-time.Hour))} })
	s := serveSource(t, newAuthored(f, time.Hour))

	wantHello(t, s, "github-authored", map[string]any{"id": "github-mine", "name": "Your pull requests", "order": float64(3), "sort": "newest"})
	if got := s.Want("tasks")["tasks"].([]any); len(got) != 1 {
		t.Fatalf("want one task, got %v", got)
	}

	f.with(func() {
		f.open = []authoredPR{openAt(1, testNow.Add(-time.Hour)), openAt(2, testNow.Add(-2*time.Hour))}
	})
	s.Send("refresh")
	if got := s.Want("tasks")["tasks"].([]any); len(got) != 2 {
		t.Errorf("want two tasks after the refresh, got %v", got)
	}

	s.Close()
	s.WantExit(nil)
}

func TestPlugin_AuthoredTabCarriesTheViewersAvatar(t *testing.T) {
	f := newAuthoredAPI(t)
	f.with(func() { f.avatar = "https://avatars.githubusercontent.com/u/1?v=4&s=72" })
	a := newAuthored(f, time.Hour)
	if err := a.LoadAvatar(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := serveSource(t, a)

	wantHello(t, s, "github-authored", map[string]any{
		"id": "github-mine", "name": "Your pull requests", "order": float64(3), "sort": "newest",
		"avatarUrl": "https://avatars.githubusercontent.com/u/1?v=4&s=72",
	})
}

func TestAuthored_LoadAvatarRetriesWithinItsBudget(t *testing.T) {
	t.Run("a failure that clears gives the tab its avatar", func(t *testing.T) {
		f := newAuthoredAPI(t)
		f.with(func() { f.avatar = "https://avatars.githubusercontent.com/u/1?v=4&s=72"; f.avatarFails = 2 })
		a := newAuthored(f, time.Hour)
		a.avatarBackoff = time.Millisecond

		if err := a.LoadAvatar(context.Background()); err != nil {
			t.Fatal(err)
		}

		assertEqual(t, "https://avatars.githubusercontent.com/u/1?v=4&s=72", a.Info().Tabs[0].AvatarURL)
	})

	t.Run("a failure that lasts sends the hello without an avatar", func(t *testing.T) {
		f := newAuthoredAPI(t)
		f.with(func() { f.status = http.StatusBadGateway })
		a := newAuthored(f, time.Hour)
		a.avatarBackoff = time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		if err := a.LoadAvatar(ctx); err == nil {
			t.Error("want an error")
		}
		s := serveSource(t, a)

		wantHello(t, s, "github-authored", map[string]any{"id": "github-mine", "name": "Your pull requests", "order": float64(3), "sort": "newest"})
	})
}
