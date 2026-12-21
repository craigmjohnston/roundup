package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/craigmjohnston/roundup/task"
)

func tabTask(source, key, tab string, created int) task.Task {
	return task.Task{Source: source, Key: key, Tab: tab, Created: day(created)}
}

func rowLabels(s *state) []string {
	var out []string
	for _, tb := range s.listedTabs() {
		out = append(out, "## "+tb.Name)
		for _, tk := range tb.Tasks {
			out = append(out, tk.Key)
		}
	}
	return out
}

func assertRows(t *testing.T, s *state, want ...string) {
	t.Helper()
	if got := rowLabels(s); !slices.Equal(want, got) {
		t.Errorf("rows: want %v, got %v", want, got)
	}
}

func tabIDs(s *state) []string {
	var ids []string
	for _, tb := range s.Tabs() {
		ids = append(ids, tb.ID)
	}
	return ids
}

func hiddenIDs(s *state) []string {
	var ids []string
	for _, tb := range s.Tabs() {
		if tb.Hidden {
			ids = append(ids, tb.ID)
		}
	}
	return ids
}

func assertHidden(t *testing.T, s *state, want ...string) {
	t.Helper()
	if got := hiddenIDs(s); !slices.Equal(want, got) {
		t.Errorf("hidden tabs: want %v, got %v", want, got)
	}
}

func threeTabs(t *testing.T) *state {
	t.Helper()
	s := &state{}
	s.AddSource(task.Info{ID: "x", Tabs: []task.Tab{{ID: "a", Order: 1, Counted: true}, {ID: "b", Order: 2, Counted: true}, {ID: "c", Order: 3}}})
	s.Snapshot("x", []task.Task{tabTask("x", "a1", "a", 1), tabTask("x", "b1", "b", 2), tabTask("x", "c1", "c", 3)})
	return s
}

func TestStateTabs(t *testing.T) {
	t.Run("a source that declares no tabs gets a counted default tab named after the source, with its icon", func(t *testing.T) {
		var s state
		s.AddSource(task.Info{ID: "x", Name: "Example", Icon: "mark"})
		s.Snapshot("x", []task.Task{{Source: "x", Key: "k"}})

		want := task.Tab{ID: "x", Name: "Example", Icon: "mark", Counted: true}
		if got := s.Tabs(); len(got) != 1 || got[0].Tab != want || got[0].IconSource != "x" || got[0].Sort != "" {
			t.Errorf("want one tab %+v owned by x, got %+v", want, got)
		}
		assertRows(t, &s, "## Example", "k")
		if want, got := "1", s.TrayTitle(); want != got {
			t.Errorf("title: want %q, got %q", want, got)
		}
	})

	t.Run("a task with no tab goes to its source's first declared tab", func(t *testing.T) {
		var s state
		s.AddSource(task.Info{ID: "x", Tabs: []task.Tab{{ID: "first", Order: 2}, {ID: "second", Order: 1}}})
		s.Snapshot("x", []task.Task{{Source: "x", Key: "k"}})

		assertRows(t, &s, "## first", "k")
	})

	t.Run("lists tabs by order then name, each under its name, and gives an undeclared tab a bare definition", func(t *testing.T) {
		var s state
		s.AddSource(task.Info{ID: "x", Icon: "mark", Tabs: []task.Tab{{ID: "late", Name: "Late", Order: 2}, {ID: "early", Name: "Early", Order: -1}}})
		s.Snapshot("x", []task.Task{
			tabTask("x", "z", "Zeta", 1),
			tabTask("x", "l", "late", 2),
			tabTask("x", "a", "Alpha", 3),
			tabTask("x", "e", "early", 4),
		})

		assertRows(t, &s, "## Early", "e", "## Alpha", "a", "## Zeta", "z", "## Late", "l")
		bare := s.Tabs()[1]
		if want := (task.Tab{ID: "Alpha", Name: "Alpha", Icon: "mark"}); bare.Tab != want || bare.IconSource != "x" {
			t.Errorf("want %+v owned by x, got %+v", want, bare)
		}
	})

	t.Run("leaves a tab with no tasks out of the rows but keeps it in the tab list", func(t *testing.T) {
		var s state
		s.AddSource(task.Info{ID: "x", Tabs: []task.Tab{{ID: "full"}, {ID: "empty", Order: 1}}})
		s.Snapshot("x", []task.Task{{Source: "x", Key: "k"}})

		assertRows(t, &s, "## full", "k")
		if want, got := []string{"full", "empty"}, tabIDs(&s); !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
	})

	t.Run("two sources sharing a tab id are one tab defined by the lowest source id", func(t *testing.T) {
		var s state
		s.AddSource(task.Info{ID: "b", Icon: "b-mark", Tabs: []task.Tab{{ID: "shared", Name: "From b", Order: 5, Sort: task.TabSortNewest}}})
		s.AddSource(task.Info{ID: "a", Icon: "a-mark", Tabs: []task.Tab{{ID: "shared", Name: "From a", Counted: true}}})
		s.Snapshot("a", []task.Task{tabTask("a", "ka", "shared", 1)})
		s.Snapshot("b", []task.Task{tabTask("b", "kb", "shared", 2)})

		tabs := s.Tabs()
		if len(tabs) != 1 {
			t.Fatalf("want one tab, got %+v", tabs)
		}
		if want := (task.Tab{ID: "shared", Name: "From a", Icon: "a-mark", Counted: true}); tabs[0].Tab != want || tabs[0].IconSource != "a" {
			t.Errorf("want %+v owned by a, got %+v", want, tabs[0])
		}
		assertRows(t, &s, "## From a", "ka", "kb")
	})

	t.Run("the tab's definition does not depend on which source was added first", func(t *testing.T) {
		var s state
		s.AddSource(task.Info{ID: "a", Tabs: []task.Tab{{ID: "shared", Name: "From a"}}})
		s.AddSource(task.Info{ID: "b", Tabs: []task.Tab{{ID: "shared", Name: "From b"}}})

		if got := s.Tabs()[0].Name; got != "From a" {
			t.Errorf("want From a, got %q", got)
		}
	})

	t.Run("shows the newest created of tasks that share a tab and key across sources", func(t *testing.T) {
		var s state
		s.AddSource(task.Info{ID: "authored", Tabs: []task.Tab{{ID: "mine", Sort: task.TabSortNewest}}})
		s.AddSource(task.Info{ID: "deploys", Tabs: []task.Tab{{ID: "mine", Sort: task.TabSortNewest}}})
		s.Snapshot("authored", []task.Task{tabTask("authored", "acme/widgets#5", "mine", 1), tabTask("authored", "acme/widgets#6", "mine", 2)})
		s.Snapshot("deploys", []task.Task{tabTask("deploys", "acme/widgets#5", "mine", 3)})

		assertRows(t, &s, "## mine", "acme/widgets#5", "acme/widgets#6")
		if got := s.Tabs()[0].Tasks[0].Source; got != "deploys" {
			t.Errorf("want the deploys task shown, got %s", got)
		}
		if got := s.Tabs()[0].Count; got != 2 {
			t.Errorf("want a count of 2, got %d", got)
		}
	})

	t.Run("keeps tasks with the same key in different tabs apart", func(t *testing.T) {
		var s state
		s.Snapshot("x", []task.Task{tabTask("x", "a", "One", 1)})
		s.Snapshot("y", []task.Task{tabTask("y", "a", "Two", 2)})

		assertRows(t, &s, "## One", "a", "## Two", "a")
	})

	t.Run("shows the older task again when the newer one with its key is dismissed", func(t *testing.T) {
		var s state
		sharedTab(&s, "x", "y")
		s.Snapshot("x", []task.Task{tabTask("x", "a", "", 1)})
		s.Snapshot("y", []task.Task{tabTask("y", "a", "", 2)})
		s.Dismiss(tabTask("y", "a", "", 2))

		if got := shownTasks(&s); len(got) != 1 || got[0].Source != "x" {
			t.Errorf("want the task from x shown, got %v", got)
		}
	})

	t.Run("moving a tab changes the order of the tabs and of the sections", func(t *testing.T) {
		s := threeTabs(t)

		if err := s.MoveTab("c", 0); err != nil {
			t.Fatal(err)
		}
		if got, want := tabIDs(s), []string{"c", "a", "b"}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
		assertRows(t, s, "## c", "c1", "## a", "a1", "## b", "b1")

		s.MoveTab("c", 2)
		if got, want := tabIDs(s), []string{"a", "b", "c"}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
	})

	t.Run("a move to the same place, off the strip or of an unknown tab changes nothing", func(t *testing.T) {
		s := threeTabs(t)
		s.MoveTab("b", 1)
		s.MoveTab("b", -1)
		s.MoveTab("b", 3)
		s.MoveTab("nope", 0)
		if got, want := tabIDs(s), []string{"a", "b", "c"}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
		if s.tabOrder != nil {
			t.Errorf("want no saved order, got %v", s.tabOrder)
		}
	})

	t.Run("the order persists across a reload beside the hidden tabs", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "hidden-tabs.json")
		first := threeTabs(t)
		first.hiddenTabsPath = path
		if err := first.MoveTab("c", 0); err != nil {
			t.Fatal(err)
		}
		if err := first.SoloTab("b"); err != nil {
			t.Fatal(err)
		}

		second := &state{hiddenTabsPath: path, hiddenTabs: loadHiddenTabs(path), tabOrder: loadTabOrder(path)}
		second.AddSource(task.Info{ID: "x", Tabs: []task.Tab{{ID: "a", Order: 1}, {ID: "b", Order: 2}, {ID: "c", Order: 3}}})

		if got, want := tabIDs(second), []string{"c", "a", "b"}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
		assertHidden(t, second, "c", "a")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"version":1,"hidden":["a","c"],"order":["c","a","b"]}`; string(data) != want {
			t.Errorf("file: want %s, got %s", want, data)
		}
	})

	t.Run("a tab the saved order lacks goes last", func(t *testing.T) {
		s := threeTabs(t)
		s.MoveTab("c", 0)

		s.AddSource(task.Info{ID: "y", Tabs: []task.Tab{{ID: "d", Order: -5}}})

		if got, want := tabIDs(s), []string{"c", "a", "b", "d"}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
	})

	t.Run("a tab that vanishes keeps its place for when it returns", func(t *testing.T) {
		s := threeTabs(t)
		s.MoveTab("c", 0)
		s.MoveTab("b", 1)
		s.AddSource(task.Info{ID: "x", Tabs: []task.Tab{{ID: "a", Order: 1}, {ID: "c", Order: 3}}})
		s.Snapshot("x", []task.Task{tabTask("x", "a1", "a", 1), tabTask("x", "c1", "c", 3)})
		if got, want := tabIDs(s), []string{"c", "a"}; !slices.Equal(want, got) {
			t.Fatalf("tabs: want %v, got %v", want, got)
		}

		s.MoveTab("c", 1)
		s.Snapshot("x", []task.Task{tabTask("x", "a1", "a", 1), tabTask("x", "b1", "b", 2), tabTask("x", "c1", "c", 3)})
		s.AddSource(task.Info{ID: "x", Tabs: []task.Tab{{ID: "a", Order: 1}, {ID: "b", Order: 2}, {ID: "c", Order: 3}}})

		if got, want := tabIDs(s), []string{"b", "a", "c"}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
	})

	t.Run("a file with no order still loads and its hidden tabs apply", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "hidden-tabs.json")
		if err := os.WriteFile(path, []byte(`{"version":1,"hidden":["a"]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := loadTabOrder(path); len(got) != 0 {
			t.Errorf("order: got %v", got)
		}
		if got := loadHiddenTabs(path); !got["a"] {
			t.Errorf("hidden: got %v", got)
		}
		if got := loadTabOrder(filepath.Join(t.TempDir(), "missing.json")); len(got) != 0 {
			t.Errorf("missing: got %v", got)
		}
	})
}

func TestStateTabSort(t *testing.T) {
	build := func() *state {
		var s state
		s.AddSource(task.Info{ID: "x", Tabs: []task.Tab{{ID: "due", Order: 1}, {ID: "newest", Order: 2, Sort: task.TabSortNewest}}})
		s.Snapshot("x", []task.Task{
			{Source: "x", Key: "d-old-due-first", Tab: "due", Due: day(1), Created: day(1)},
			{Source: "x", Key: "d-new-due-last", Tab: "due", Due: day(8), Created: day(8)},
			{Source: "x", Key: "n-old-due-first", Tab: "newest", Due: day(1), Created: day(1)},
			{Source: "x", Key: "n-new-due-last", Tab: "newest", Due: day(8), Created: day(8)},
		})
		return &s
	}

	t.Run("a due tab follows the due sort and a newest tab is always newest first", func(t *testing.T) {
		s := build()
		assertRows(t, s, "## due", "d-old-due-first", "d-new-due-last", "## newest", "n-new-due-last", "n-old-due-first")
	})

	t.Run("the sort button reorders a due tab and leaves a newest tab alone", func(t *testing.T) {
		s := build()
		s.SetSort(sortAdded)
		assertRows(t, s, "## due", "d-new-due-last", "d-old-due-first", "## newest", "n-new-due-last", "n-old-due-first")
	})
}

func TestStateTabCounts(t *testing.T) {
	t.Run("the menu bar number counts counted tabs only, and All counts every tab", func(t *testing.T) {
		s := threeTabs(t)

		if want, got := "2", s.TrayTitle(); want != got {
			t.Errorf("title: want %q, got %q", want, got)
		}
		if want, got := 3, s.AllCount(); want != got {
			t.Errorf("all: want %d, got %d", want, got)
		}
		if want, got := 2, s.CountedTotal(); want != got {
			t.Errorf("counted: want %d, got %d", want, got)
		}
	})

	t.Run("a dismissed task leaves its tab's count", func(t *testing.T) {
		s := threeTabs(t)
		s.Dismiss(tabTask("x", "a1", "a", 1))

		if want, got := 0, s.Tabs()[0].Count; want != got {
			t.Errorf("count: want %d, got %d", want, got)
		}
		if want, got := 2, s.AllCount(); want != got {
			t.Errorf("all: want %d, got %d", want, got)
		}
	})
}

func TestStateHiddenTabs(t *testing.T) {
	t.Run("toggling a tab with every tab shown shows only it, then toggling adds and takes out tabs", func(t *testing.T) {
		s := threeTabs(t)

		s.ToggleTab("b")
		assertHidden(t, s, "a", "c")

		s.ToggleTab("c")
		assertHidden(t, s, "a")
		assertRows(t, s, "## b", "b1", "## c", "c1")
		if tb := s.Tabs()[0]; tb.Count != 1 || len(tb.Tasks) != 0 {
			t.Errorf("a hidden tab keeps its count and shows no tasks, got %+v", tb)
		}

		s.ToggleTab("b")
		assertHidden(t, s, "a", "b")
	})

	t.Run("taking out the only tab still shown shows them all", func(t *testing.T) {
		s := threeTabs(t)
		s.ToggleTab("a")
		assertHidden(t, s, "b", "c")

		s.ToggleTab("a")

		assertHidden(t, s)
	})

	t.Run("solo shows only that tab, and solo on a hidden tab shows it", func(t *testing.T) {
		s := threeTabs(t)
		s.SoloTab("b")
		assertHidden(t, s, "a", "c")
		assertRows(t, s, "## b", "b1")

		s.SoloTab("a")
		assertHidden(t, s, "b", "c")
		assertRows(t, s, "## a", "a1")
	})

	t.Run("show all shows every tab", func(t *testing.T) {
		s := threeTabs(t)
		s.SoloTab("b")

		s.ShowAllTabs()

		assertHidden(t, s)
	})

	t.Run("an unknown tab is ignored", func(t *testing.T) {
		s := threeTabs(t)
		s.ToggleTab("nope")
		s.SoloTab("nope")
		assertHidden(t, s)
	})

	t.Run("hiding every tab that exists shows them all", func(t *testing.T) {
		s := threeTabs(t)
		s.hiddenTabs = map[string]bool{"a": true, "b": true, "c": true, "gone": true}
		s.rebuild()

		assertHidden(t, s)
	})

	t.Run("toggling a tab while the saved set names every tab shows only that tab", func(t *testing.T) {
		s := threeTabs(t)
		s.hiddenTabs = map[string]bool{"a": true, "b": true, "c": true}
		s.rebuild()

		s.ToggleTab("b")

		assertHidden(t, s, "a", "c")
	})

	t.Run("the menu bar number ignores which tabs are hidden", func(t *testing.T) {
		s := threeTabs(t)
		s.Snapshot("x", []task.Task{tabTask("x", "a1", "a", 1), tabTask("x", "b1", "b", 2), tabTask("x", "c1", "c", 3), {Source: "x", Key: "b2", Tab: "b", Outcome: task.OutcomeFailed}})
		s.SoloTab("c")

		if want, got := (readout{total: "3", failed: 1}), s.Readout(); want != got {
			t.Errorf("want %+v, got %+v", want, got)
		}
		if want, got := 4, s.AllCount(); want != got {
			t.Errorf("all: want %d, got %d", want, got)
		}
	})

	t.Run("hidden tabs persist across a reload", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "hidden-tabs.json")
		first := threeTabs(t)
		first.hiddenTabsPath = path
		if err := first.SoloTab("b"); err != nil {
			t.Fatal(err)
		}

		second := &state{hiddenTabsPath: path, hiddenTabs: loadHiddenTabs(path)}
		second.AddSource(task.Info{ID: "x", Tabs: []task.Tab{{ID: "a", Order: 1}, {ID: "b", Order: 2}, {ID: "c", Order: 3}}})
		assertHidden(t, second, "a", "c")

		if err := second.ShowAllTabs(); err != nil {
			t.Fatal(err)
		}
		if got := loadHiddenTabs(path); len(got) != 0 {
			t.Errorf("want the file emptied, got %v", got)
		}
	})

	t.Run("a missing, corrupt or wrong-version file hides nothing", func(t *testing.T) {
		dir := t.TempDir()
		if got := loadHiddenTabs(filepath.Join(dir, "missing.json")); len(got) != 0 {
			t.Errorf("missing: got %v", got)
		}
		for name, content := range map[string]string{"corrupt.json": "{", "version.json": `{"version":9,"hidden":["a"]}`} {
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := loadHiddenTabs(path); len(got) != 0 {
				t.Errorf("%s: got %v", name, got)
			}
		}
	})

	t.Run("a save failure is returned", func(t *testing.T) {
		s := threeTabs(t)
		s.hiddenTabsPath = filepath.Join(t.TempDir(), "file", "hidden-tabs.json")
		if err := writeBlocker(filepath.Dir(s.hiddenTabsPath)); err != nil {
			t.Fatal(err)
		}
		if err := s.ToggleTab("a"); err == nil {
			t.Error("want error")
		}
		if err := s.MoveTab("a", 1); err == nil {
			t.Error("move: want error")
		}
	})
}

func TestAppLoadsHiddenTabsOnceItsSourcesAreAdded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hidden-tabs.json")
	if err := saveHiddenTabs(path, map[string]bool{tabExtra: true}, []string{tabFixed, tabMain}); err != nil {
		t.Fatal(err)
	}
	a := &app{}
	a.st.AddSource(testInfo)
	a.useHiddenTabs(path)

	assertHidden(t, &a.st, tabExtra)
	if got, want := tabIDs(&a.st), []string{tabFixed, tabMain, tabExtra, tabFirst}; !slices.Equal(want, got) {
		t.Errorf("tabs: want %v, got %v", want, got)
	}
}

func stripPanel(t *testing.T) *panel {
	t.Helper()
	p := newPanel(t, item("a", "Alpha", 1), inTab(item("e", "Extra row", 2), tabExtra), inTab(item("f", "Fixed row", 3), tabFixed))
	p.tt.Frame()
	return p
}

func (p *panel) tile(name string) ui.AccessInfo {
	p.t.Helper()
	tile, ok := p.tt.AccessByRole(ui.RoleToggleButton, name)
	if !ok {
		p.t.Fatalf("no tile %q; texts: %q", name, p.tt.Texts())
	}
	return tile
}

func (p *panel) clickTile(name string, mods ui.Modifiers) {
	p.t.Helper()
	b := p.tile(name).Bounds
	p.tt.ClickAtWith(mods, b.X+b.W/2, b.Y+b.H/2)
	p.tt.Advance(time.Second)
}

func (p *panel) assertTilesOn(want ...string) {
	p.t.Helper()
	var on []string
	for _, tb := range p.a.st.Tabs() {
		if p.tile(tb.Name).Checked {
			on = append(on, tb.Name)
		}
	}
	if !slices.Equal(want, on) {
		p.t.Errorf("tiles on: want %v, got %v", want, on)
	}
}

func TestTheTabStrip(t *testing.T) {
	t.Run("All counts every tab and each tile counts its own tasks", func(t *testing.T) {
		p := stripPanel(t)

		for name, want := range map[string]string{"All": "3 tasks", tabMain: "1 task", tabExtra: "1 task", tabFirst: "0 tasks"} {
			if got := p.tile(name).Value; got != want {
				t.Errorf("%s: want %q, got %q", name, want, got)
			}
		}
		p.assertTilesOn()
		p.assertAllOn(true)
	})

	t.Run("clicking a tile shows only its tab, with its rows unheaded, and clicking it again keeps it", func(t *testing.T) {
		p := stripPanel(t)

		p.clickTile(tabExtra, 0)

		p.assertTilesOn(tabExtra)
		p.assertShows("Extra row", true)
		p.assertShows("Alpha", false)
		p.assertHeading(tabExtra, false)
		p.assertShows("Showing 1 of 4 sources.", true)
		if got := p.tile("All").Value; got != "3 tasks" {
			t.Errorf("All: want 3 tasks, got %q", got)
		}
		p.assertAllOn(false)

		p.clickTile(tabExtra, 0)

		p.assertTilesOn(tabExtra)
	})

	t.Run("Shift-click or Command-click adds a tab, and does it again to take the tab out", func(t *testing.T) {
		p := stripPanel(t)
		p.clickTile(tabMain, 0)

		p.clickTile(tabExtra, ui.Shift)

		p.assertTilesOn(tabMain, tabExtra)
		p.assertShows("Alpha", true)
		p.assertShows("Extra row", true)
		p.assertHeading(tabExtra, true)
		p.assertShows("Showing 2 of 4 sources.", true)

		p.clickTile(tabMain, ui.Cmd)

		p.assertTilesOn(tabExtra)
		p.assertShows("Alpha", false)
	})

	t.Run("Shift-click with every tab shown shows only that tab", func(t *testing.T) {
		p := stripPanel(t)

		p.clickTile(tabFixed, ui.Shift)

		p.assertTilesOn(tabFixed)
		p.assertShows("Fixed row", true)
		p.assertShows("Alpha", false)
	})

	t.Run("Shift-clicking the only tab shown shows them all", func(t *testing.T) {
		p := stripPanel(t)
		p.clickTile(tabMain, 0)

		p.clickTile(tabMain, ui.Shift)

		p.assertTilesOn()
		p.assertAllOn(true)
	})

	t.Run("a tab whose id is all is not the All tile", func(t *testing.T) {
		p := stripPanel(t)
		p.a.st.AddSource(task.Info{ID: "other", Tabs: []task.Tab{{ID: "all", Name: "Everything", Order: 9}}})
		p.tt.Frame()

		p.clickTile("Everything", 0)

		p.assertTilesOn("Everything")
		p.assertAllOn(false)
	})

	t.Run("clicking All shows every tab", func(t *testing.T) {
		p := stripPanel(t)
		p.clickTile(tabMain, 0)

		p.clickTile("All", 0)

		p.assertTilesOn()
		p.assertAllOn(true)
		p.assertShows("Updated just now", true)
	})

	t.Run("the footer's Show all shows every tab", func(t *testing.T) {
		p := stripPanel(t)
		p.clickTile(tabExtra, 0)

		if err := p.tt.Click("Show all"); err != nil {
			t.Fatal(err)
		}
		p.tt.Advance(time.Second)

		p.assertAllOn(true)
		p.assertShows("Showing", false)
	})

	t.Run("a tile names what a click and a Shift-click do", func(t *testing.T) {
		p := stripPanel(t)
		p.clickTile(tabMain, 0)

		if want, got := "Show only Extras. Shift-click to add Extras.", p.tile(tabExtra).Description; want != got {
			t.Errorf("not shown: want %q, got %q", want, got)
		}
		if want, got := "Show only Main. Shift-click to remove Main.", p.tile(tabMain).Description; want != got {
			t.Errorf("shown: want %q, got %q", want, got)
		}
	})

	t.Run("dragging a tile along the strip moves its tab, and the sections follow", func(t *testing.T) {
		p := stripPanel(t)
		step := p.tile(tabExtra).Bounds.X - p.tile(tabMain).Bounds.X

		p.dragTile(tabFixed, -2*step)

		if got, want := tabIDs(&p.a.st), []string{tabMain, tabFixed, tabExtra, tabFirst}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
		p.assertY(tabFixed, tabExtra, true)
		p.assertTilesOn()
		if p.tile(tabFixed).Bounds.X >= p.tile(tabExtra).Bounds.X {
			t.Error("the dragged tile did not come to rest in its slot")
		}
	})

	t.Run("a tile dragged past the ends stops at them, and All stays first", func(t *testing.T) {
		p := stripPanel(t)

		p.dragTile(tabMain, 10*p.tile(tabExtra).Bounds.W)

		if got, want := tabIDs(&p.a.st), []string{tabExtra, tabFirst, tabFixed, tabMain}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
		p.dragTile(tabMain, -10*p.tile(tabExtra).Bounds.W)
		if got, want := tabIDs(&p.a.st), []string{tabMain, tabExtra, tabFirst, tabFixed}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
		if p.tile("All").Bounds.X >= p.tile(tabMain).Bounds.X {
			t.Error("All is not first")
		}
	})

	t.Run("the other tiles slide aside while a tile is held", func(t *testing.T) {
		p := stripPanel(t)
		step := p.tile(tabExtra).Bounds.X - p.tile(tabMain).Bounds.X
		before := p.tile(tabExtra).Bounds.X
		b := p.tile(tabFixed).Bounds

		p.tt.Press(b.X+b.W/2, b.Y+b.H/2)
		for _, dx := range []float32{-20, -step, -2 * step} {
			p.tt.Move(b.X+b.W/2+dx, b.Y+b.H/2)
			p.tt.Frame()
		}
		p.tt.Advance(time.Second)

		if got := p.tile(tabExtra).Bounds.X; got <= before+step/2 {
			t.Errorf("Extras: want it moved a slot right of %v, got %v", before, got)
		}
		if got, want := tabIDs(&p.a.st), []string{tabMain, tabExtra, tabFirst, tabFixed}; !slices.Equal(want, got) {
			t.Errorf("the order changed before the tile was let go: %v", got)
		}
		p.tt.Release(b.X+b.W/2-2*step, b.Y+b.H/2)
		p.tt.Advance(time.Second)
		if got := p.tile(tabExtra).Bounds.X; got != before+step {
			t.Errorf("Extras after the drop: want %v, got %v", before+step, got)
		}
	})

	t.Run("the tiles slide aside to the left while a tile is held to the right", func(t *testing.T) {
		p := stripPanel(t)
		step := p.tile(tabExtra).Bounds.X - p.tile(tabMain).Bounds.X
		mainX, extraX, firstX := p.tile(tabMain).Bounds.X, p.tile(tabExtra).Bounds.X, p.tile(tabFirst).Bounds.X
		b := p.tile(tabMain).Bounds

		p.tt.Press(b.X+b.W/2, b.Y+b.H/2)
		for _, dx := range []float32{20, step, 2 * step} {
			p.tt.Move(b.X+b.W/2+dx, b.Y+b.H/2)
			p.tt.Frame()
		}
		p.tt.Advance(time.Second)

		if got, want := p.tile(tabExtra).Bounds.X, extraX-step; got != want {
			t.Errorf("Extras: want %v, got %v", want, got)
		}
		if got, want := p.tile(tabFirst).Bounds.X, firstX-step; got != want {
			t.Errorf("First: want %v, got %v", want, got)
		}
		if got := p.tile(tabMain).Bounds.X; got <= mainX+step {
			t.Errorf("Main: want it carried right of %v, got %v", mainX+step, got)
		}
		p.tt.Release(b.X+b.W/2+2*step, b.Y+b.H/2)
		p.tt.Advance(time.Second)
	})

	t.Run("a tile whose tab goes away while it is held rests in its slot when the tab returns", func(t *testing.T) {
		p := stripPanel(t)
		step := p.tile(tabExtra).Bounds.X - p.tile(tabMain).Bounds.X
		b := p.tile(tabFixed).Bounds
		x, y := b.X+b.W/2, b.Y+b.H/2
		p.tt.Press(x, y)
		for i := 1; i <= 8; i++ {
			p.tt.Move(x-1.5*step*float32(i)/8, y)
			p.tt.Frame()
		}
		p.a.st.AddSource(markInfo("test", testInfo.Tabs[0], testInfo.Tabs[1], testInfo.Tabs[2]))
		p.a.st.Snapshot("test", []task.Task{item("a", "Alpha", 1), inTab(item("e", "Extra row", 2), tabExtra)})
		p.a.refresh()
		p.tt.Frame()
		p.tt.Release(x-1.5*step, y)
		p.tt.Advance(time.Second)

		p.a.st.AddSource(testInfo)
		p.a.st.Snapshot("test", []task.Task{item("a", "Alpha", 1), inTab(item("e", "Extra row", 2), tabExtra), inTab(item("f", "Fixed row", 3), tabFixed)})
		p.a.refresh()
		p.tt.Frame()
		p.tt.Advance(time.Second)

		if got, want := p.tile(tabFixed).Bounds.X, p.tile(tabFirst).Bounds.X+step; got != want {
			t.Errorf("Fixed: want it in its slot at %v, got %v", want, got)
		}
	})

	t.Run("a tile grabbed while it glides to rest can be dragged on", func(t *testing.T) {
		p := stripPanel(t)
		step := p.dropFixedOffSlot()
		b := p.tile(tabFixed).Bounds
		x, y := b.X+b.W/2, b.Y+b.H/2

		p.tt.Press(x, y)
		for i := 1; i <= 8; i++ {
			p.tt.Move(x+step*float32(i)/8, y)
			p.tt.Frame()
		}
		p.tt.Release(x+step, y)
		p.tt.Advance(time.Second)

		if got, want := tabIDs(&p.a.st), []string{tabMain, tabExtra, tabFixed, tabFirst}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
	})

	t.Run("a tile held until it would have come to rest can be dragged on", func(t *testing.T) {
		p := stripPanel(t)
		step := p.dropFixedOffSlot()
		b := p.tile(tabFixed).Bounds
		x, y := b.X+b.W/2, b.Y+b.H/2

		p.tt.Press(x, y)
		p.tt.Move(x+10, y)
		p.tt.Frame()
		for range 40 {
			p.tt.Advance(16 * time.Millisecond)
		}
		p.tt.Move(x+step+10, y)
		p.tt.Frame()
		p.tt.Release(x+step+10, y)
		p.tt.Advance(time.Second)

		if got, want := tabIDs(&p.a.st), []string{tabMain, tabExtra, tabFixed, tabFirst}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
	})

	t.Run("a click on a tile that glides to rest still shows only its tab", func(t *testing.T) {
		p := stripPanel(t)
		p.dropFixedOffSlot()
		b := p.tile(tabFixed).Bounds

		p.tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
		p.tt.Advance(time.Second)

		p.assertTilesOn(tabFixed)
	})

	t.Run("a tile let go off its slot glides in from where it was let go", func(t *testing.T) {
		p := stripPanel(t)
		step := p.tile(tabExtra).Bounds.X - p.tile(tabMain).Bounds.X
		b := p.tile(tabFixed).Bounds
		x, y := b.X+b.W/2, b.Y+b.H/2
		releasedAt := b.X - 2*step + 20

		p.tt.Press(x, y)
		for i := 1; i <= 8; i++ {
			p.tt.Move(x+(20-2*step)*float32(i)/8, y)
			p.tt.Frame()
		}
		p.tt.Release(x+20-2*step, y)
		p.tt.Advance(16 * time.Millisecond)

		if got := p.tile(tabFixed).Bounds.X; got < releasedAt-5 || got > releasedAt+5 {
			t.Errorf("just after the drop: want near %v, got %v", releasedAt, got)
		}
		p.tt.Advance(time.Second)
		if got, want := p.tile(tabFixed).Bounds.X, p.tile(tabExtra).Bounds.X-step; got != want {
			t.Errorf("at rest: want %v, got %v", want, got)
		}
	})

	t.Run("a press that moves less than a click's slop still clicks", func(t *testing.T) {
		p := stripPanel(t)
		b := p.tile(tabExtra).Bounds

		p.tt.Press(b.X+b.W/2, b.Y+b.H/2)
		p.tt.Move(b.X+b.W/2+2, b.Y+b.H/2)
		p.tt.Release(b.X+b.W/2+2, b.Y+b.H/2)
		p.tt.Advance(time.Second)

		p.assertTilesOn(tabExtra)
		if got, want := tabIDs(&p.a.st), []string{tabMain, tabExtra, tabFirst, tabFixed}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
	})

	t.Run("a drag does not click, and a Shift-click still toggles", func(t *testing.T) {
		p := stripPanel(t)
		p.clickTile(tabMain, 0)

		p.dragTile(tabExtra, -p.tile(tabExtra).Bounds.W)

		p.assertTilesOn(tabMain)
		if got, want := tabIDs(&p.a.st), []string{tabExtra, tabMain, tabFirst, tabFixed}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
		p.clickTile(tabFirst, ui.Shift)
		p.assertTilesOn(tabMain, tabFirst)
	})

	t.Run("a press the system cancels leaves the order alone", func(t *testing.T) {
		p := stripPanel(t)
		b := p.tile(tabFixed).Bounds

		p.tt.Press(b.X+b.W/2, b.Y+b.H/2)
		p.tt.Move(b.X+b.W/2-100, b.Y+b.H/2)
		p.tt.Frame()
		p.tt.CancelPress()
		p.tt.Advance(time.Second)

		if got, want := tabIDs(&p.a.st), []string{tabMain, tabExtra, tabFirst, tabFixed}; !slices.Equal(want, got) {
			t.Errorf("tabs: want %v, got %v", want, got)
		}
		if got := p.tile(tabExtra).Bounds.X; got != p.tile(tabMain).Bounds.X+p.tile(tabExtra).Bounds.W+tileGap {
			t.Errorf("the tiles did not settle back: Extras at %v", got)
		}
	})
}

func (p *panel) dropFixedOffSlot() float32 {
	p.t.Helper()
	step := p.tile(tabExtra).Bounds.X - p.tile(tabMain).Bounds.X
	b := p.tile(tabFixed).Bounds
	x, y := b.X+b.W/2, b.Y+b.H/2
	p.tt.Press(x, y)
	for i := 1; i <= 8; i++ {
		p.tt.Move(x+(20-2*step)*float32(i)/8, y)
		p.tt.Frame()
	}
	p.tt.Release(x+20-2*step, y)
	p.tt.Advance(50 * time.Millisecond)
	return step
}

func (p *panel) dragTile(name string, dx float32) {
	p.t.Helper()
	b := p.tile(name).Bounds
	x, y := b.X+b.W/2, b.Y+b.H/2
	p.tt.Press(x, y)
	for i := 1; i <= 8; i++ {
		p.tt.Move(x+dx*float32(i)/8, y)
		p.tt.Frame()
	}
	p.tt.Release(x+dx, y)
	p.tt.Advance(time.Second)
}

func (p *panel) assertAllOn(want bool) {
	p.t.Helper()
	if got := p.tile("All").Checked; want != got {
		p.t.Errorf("All on: want %v, got %v", want, got)
	}
}

func (p *panel) clickHeading(name string) {
	p.t.Helper()
	heading, ok := p.tt.AccessByRole(ui.RoleDisclosure, name)
	if !ok {
		p.t.Fatalf("no heading %q; texts: %q", name, p.tt.Texts())
	}
	b := heading.Bounds
	p.tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	p.tt.Advance(time.Second)
}

func TestFoldouts(t *testing.T) {
	t.Run("clicking a heading folds its rows away and clicking it again brings them back", func(t *testing.T) {
		p := stripPanel(t)

		p.clickHeading(tabExtra)

		p.assertShows("Extra row", false)
		p.assertShows("Alpha", true)
		p.assertHeading(tabExtra, true)
		if heading, _ := p.tt.AccessByRole(ui.RoleDisclosure, tabExtra); heading.Expanded {
			t.Error("folded heading reads as expanded")
		}

		p.clickHeading(tabExtra)

		p.assertShows("Extra row", true)
	})

	t.Run("a foldout closes over a moment, or at once when the Mac asks for less motion", func(t *testing.T) {
		for _, reduce := range []bool{false, true} {
			p := stripPanel(t)
			p.tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
			heading, _ := p.tt.AccessByRole(ui.RoleDisclosure, tabExtra)
			b := heading.Bounds

			p.tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
			p.tt.Advance(100 * time.Millisecond)

			p.assertShows("Extra row", !reduce)
			p.tt.Advance(time.Second)
			p.assertShows("Extra row", false)
		}
	})
}
