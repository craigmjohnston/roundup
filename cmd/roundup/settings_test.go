package main

import (
	"context"
	"errors"
	"maps"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/craigmjohnston/roundup/task"
)

type fakeSettingsStore struct {
	values  map[[2]string]string
	getErr  error
	setErr  error
	written [][3]string
}

func (s *fakeSettingsStore) Get(source, id string) (string, error) {
	return s.values[[2]string{source, id}], s.getErr
}

func (s *fakeSettingsStore) Set(source, id, value string) error {
	if s.setErr != nil {
		return s.setErr
	}
	if s.values == nil {
		s.values = map[[2]string]string{}
	}
	s.values[[2]string{source, id}] = value
	s.written = append(s.written, [3]string{source, id, value})
	return nil
}

// configurable is a source that declares an API token setting and records what it is given.
type configurable struct {
	infoSource
	mu         sync.Mutex
	configured []map[string]string
	runs       int
}

func (s *configurable) Configure(values map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.configured = append(s.configured, maps.Clone(values))
}

func (s *configurable) Run(ctx context.Context, _ func([]task.Task)) error {
	s.mu.Lock()
	s.runs++
	s.mu.Unlock()
	<-ctx.Done()
	return nil
}

func (s *configurable) configurations() []map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]string(nil), s.configured...)
}

var apiToken = task.Setting{ID: "token", Name: "API token", Secret: true, Help: "Create one in the account settings."}

func newConfigurable() *configurable {
	return &configurable{infoSource: infoSource{task.Info{ID: "acme", Name: "Acme", Settings: []task.Setting{apiToken}}}}
}

type settingsPanel struct {
	t     *testing.T
	a     *app
	tt    *ui.Tester
	src   *configurable
	store *fakeSettingsStore
}

func newSettingsPanel(t *testing.T, stored map[[2]string]string) *settingsPanel {
	t.Helper()
	p := &settingsPanel{t: t, src: newConfigurable(), store: &fakeSettingsStore{values: stored}}
	p.a = &app{}
	p.a.useSources(p.src)
	p.a.useSettings(p.store)
	p.tt = ui.NewTesterWith(p.a.view, panelWidth, panelHeight, ui.TesterOptions{})
	p.tt.Frame()
	return p
}

func (p *settingsPanel) click(name string) {
	p.t.Helper()
	acc, ok := p.tt.Access(name)
	if !ok {
		p.t.Fatalf("%q not found; texts: %q", name, p.tt.Texts())
	}
	p.tt.ClickAt(acc.Bounds.X+acc.Bounds.W/2, acc.Bounds.Y+acc.Bounds.H/2)
}

func (p *settingsPanel) tokenField() ui.AccessInfo {
	p.t.Helper()
	acc, ok := p.tt.AccessByRole(ui.RoleTextField, "API token")
	if !ok {
		p.t.Fatalf("no API token field; texts: %q", p.tt.Texts())
	}
	return acc
}

func (p *settingsPanel) typeInToken(text string) {
	p.t.Helper()
	b := p.tokenField().Bounds
	p.tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	p.tt.Type(text)
}

func TestSettings(t *testing.T) {
	t.Run("sources are given their stored values at the start, or none", func(t *testing.T) {
		p := newSettingsPanel(t, map[[2]string]string{{"acme", "token"}: "abc"})
		other := newConfigurable()
		other.info.ID = "beta"
		p.a.useSources(p.src, other)
		p.a.useSettings(p.store)

		p.a.configureSources()

		if want, got := []map[string]string{{"token": "abc"}}, p.src.configurations(); !equalMaps(want, got) {
			t.Errorf("acme: want %v, got %v", want, got)
		}
		if want, got := []map[string]string{{}}, other.configurations(); !equalMaps(want, got) {
			t.Errorf("beta: want %v, got %v", want, got)
		}
	})

	t.Run("a source with no settings is not configured", func(t *testing.T) {
		plain := &configurable{infoSource: infoSource{task.Info{ID: "plain", Name: "Plain"}}}
		a := &app{}
		a.useSources(plain)
		a.useSettings(&fakeSettingsStore{})
		a.configureSources()
		if got := plain.configurations(); len(got) != 0 {
			t.Errorf("want no Configure call, got %v", got)
		}
	})

	t.Run("the footer button appears only when a source declares settings", func(t *testing.T) {
		if _, ok := newSettingsPanel(t, nil).tt.Access("Settings"); !ok {
			t.Error("no Settings button for a source that declares settings")
		}
		a := &app{}
		a.useSources(infoSource{task.Info{ID: "plain", Name: "Plain"}})
		tt := ui.NewTesterWith(a.view, panelWidth, panelHeight, ui.TesterOptions{})
		tt.Frame()
		if _, ok := tt.Access("Settings"); ok {
			t.Error("a Settings button with no source declaring settings")
		}
	})

	t.Run("the dialog lists each setting under its source, with the stored value", func(t *testing.T) {
		p := newSettingsPanel(t, map[[2]string]string{{"acme", "token"}: "abc"})
		p.click("Settings")
		p.tt.Frame()

		for _, text := range []string{"Acme", "API token", "Create one in the account settings.", "Cancel", "Save"} {
			if !p.tt.HasText(text) {
				t.Errorf("%q not shown; texts: %q", text, p.tt.Texts())
			}
		}
		if p.tt.HasText("abc") || p.tokenField().Value == "abc" {
			t.Errorf("the secret is not masked; texts: %q", p.tt.Texts())
		}
		if got := *p.a.settings.drafts[[2]string{"acme", "token"}]; got != "abc" {
			t.Errorf("want the field to hold the stored value, got %q", got)
		}
	})

	t.Run("an empty secret field asks for the token", func(t *testing.T) {
		p := newSettingsPanel(t, nil)
		p.click("Settings")
		p.tt.Frame()
		if got := p.tokenField().Placeholder; got != "Paste your token" {
			t.Errorf("want the placeholder Paste your token, got %q", got)
		}
	})

	t.Run("saving stores the values, configures the source, runs it again and closes the dialog", func(t *testing.T) {
		p := newSettingsPanel(t, nil)
		p.click("Settings")
		p.tt.Frame()
		p.typeInToken("xyz")
		p.click("Save")
		p.tt.Frame()

		if want, got := [][3]string{{"acme", "token", "xyz"}}, p.store.written; !equalWrites(want, got) {
			t.Errorf("want %v written, got %v", want, got)
		}
		if want, got := []map[string]string{{"token": "xyz"}}, p.src.configurations(); !equalMaps(want, got) {
			t.Errorf("want %v, got %v", want, got)
		}
		if p.tt.HasText("Save") {
			t.Error("the dialog is still open")
		}
		if _, ok := p.a.runs["acme"]; !ok {
			t.Error("the source was not run again")
		}
	})

	t.Run("saving with nothing changed writes nothing and sends nothing", func(t *testing.T) {
		p := newSettingsPanel(t, map[[2]string]string{{"acme", "token"}: "abc"})
		p.click("Settings")
		p.tt.Frame()
		p.click("Save")
		p.tt.Frame()

		if len(p.store.written) != 0 || len(p.src.configurations()) != 0 {
			t.Errorf("want nothing written or sent, got %v and %v", p.store.written, p.src.configurations())
		}
		if p.tt.HasText("Save") {
			t.Error("the dialog is still open")
		}
	})

	t.Run("cancelling discards what was typed", func(t *testing.T) {
		p := newSettingsPanel(t, nil)
		p.click("Settings")
		p.tt.Frame()
		p.typeInToken("xyz")
		p.click("Cancel")
		p.tt.Frame()

		if len(p.store.written) != 0 || len(p.src.configurations()) != 0 {
			t.Errorf("want nothing written or sent, got %v and %v", p.store.written, p.src.configurations())
		}
		if p.tt.HasText("Save") {
			t.Error("the dialog is still open")
		}
	})

	t.Run("a store that fails to save keeps the dialog open with the error", func(t *testing.T) {
		p := newSettingsPanel(t, nil)
		p.store.setErr = errors.New("keychain locked")
		p.click("Settings")
		p.tt.Frame()
		p.typeInToken("xyz")
		p.click("Save")
		p.tt.Frame()

		if !p.tt.HasText("Couldn’t save to the Keychain: keychain locked") {
			t.Errorf("error not shown; texts: %q", p.tt.Texts())
		}
		if !p.tt.HasText("Save") {
			t.Error("the dialog closed")
		}
		if got := p.src.configurations(); len(got) != 0 {
			t.Errorf("want nothing sent, got %v", got)
		}
	})

	t.Run("a store that fails to read shows the error in the dialog", func(t *testing.T) {
		p := newSettingsPanel(t, nil)
		p.store.getErr = errors.New("keychain locked")
		p.a.useSettings(p.store)
		p.click("Settings")
		p.tt.Frame()
		if !p.tt.HasText("Couldn’t read from the Keychain: keychain locked") {
			t.Errorf("error not shown; texts: %q", p.tt.Texts())
		}
	})

	t.Run("opening the dialog after a failed read retries, clears the error and starts the source", func(t *testing.T) {
		p := newSettingsPanel(t, map[[2]string]string{{"acme", "token"}: "abc"})
		p.store.getErr = errors.New("keychain locked")
		p.a.useSettings(p.store)
		p.store.getErr = nil

		p.click("Settings")
		p.tt.Frame()

		if p.tt.HasText("Couldn’t read from the Keychain: keychain locked") {
			t.Errorf("error still shown; texts: %q", p.tt.Texts())
		}
		if got := *p.a.settings.drafts[[2]string{"acme", "token"}]; got != "abc" {
			t.Errorf("want the field to hold the stored value, got %q", got)
		}
		if want, got := []map[string]string{{"token": "abc"}}, p.src.configurations(); !equalMaps(want, got) {
			t.Errorf("want %v, got %v", want, got)
		}
		if _, ok := p.a.runs["acme"]; !ok {
			t.Error("the source was not started")
		}
	})
}

func TestSignedOutNoticeOffersSettingsToSourcesThatDeclareThemAndCannotSignIn(t *testing.T) {
	signable := signInSource{infoSource: infoSource{task.Info{ID: "beta", Name: "Beta", Settings: []task.Setting{apiToken}}}}
	plain := infoSource{task.Info{ID: "gamma", Name: "Gamma"}}
	p := newSettingsPanel(t, nil)
	p.a.useSources(p.src, signable, plain)
	p.a.useSettings(p.store)
	for _, id := range []string{"acme", "beta", "gamma"} {
		p.a.st.SignedOut(id)
	}
	p.tt.Frame()

	buttons := 0
	for _, acc := range p.tt.AccessAll() {
		if acc.Role == ui.RoleButton && acc.Name == "Open settings" {
			buttons++
		}
	}
	if buttons != 1 {
		t.Errorf("want one Open settings button, got %d; texts: %q", buttons, p.tt.Texts())
	}

	p.click("Open settings")
	p.tt.Frame()
	if !p.tt.HasText("Save") {
		t.Errorf("the dialog did not open; texts: %q", p.tt.Texts())
	}
}

func equalMaps(want, got []map[string]string) bool {
	if len(want) != len(got) {
		return false
	}
	for i := range want {
		if !maps.Equal(want[i], got[i]) {
			return false
		}
	}
	return true
}

func equalWrites(want, got [][3]string) bool {
	if len(want) != len(got) {
		return false
	}
	for i := range want {
		if want[i] != got[i] {
			return false
		}
	}
	return true
}
