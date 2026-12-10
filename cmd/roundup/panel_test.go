package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/craigmjohnston/roundup/task"
)

type panel struct {
	t      *testing.T
	a      *app
	tt     *ui.Tester
	opened []string
	path   string
}

func newPanel(t *testing.T, tasks ...task.Task) *panel {
	t.Helper()
	return newPanelAt(t, filepath.Join(t.TempDir(), "dismissed.json"), tasks...)
}

func newPanelAt(t *testing.T, path string, tasks ...task.Task) *panel {
	t.Helper()
	p := &panel{t: t, path: path}
	p.a = &app{openURL: func(url string) error {
		p.opened = append(p.opened, url)
		return nil
	}}
	p.a.useDismissals(path)
	p.a.st.AddSource(testInfo)
	p.a.st.Snapshot("test", tasks)
	p.tt = ui.NewTesterWith(p.a.view, panelWidth, panelHeight, ui.TesterOptions{})
	return p
}

func (p *panel) hover(text string) {
	p.t.Helper()
	box, ok := p.tt.Find(text)
	if !ok {
		p.t.Fatalf("%q not found; texts: %q", text, p.tt.Texts())
	}
	p.tt.Move(box.X+box.W/2, box.Y+box.H/2)
}

func (p *panel) dismiss(text string) {
	p.t.Helper()
	p.hover(text)
	if err := p.tt.Click("Dismiss"); err != nil {
		p.t.Fatal(err)
	}
}

func (p *panel) assertCount(want int) {
	p.t.Helper()
	if got := p.a.st.TrayTitle(); got != strconv.Itoa(want) {
		p.t.Errorf("tray count: want %d, got %q", want, got)
	}
}

func (p *panel) assertShows(text string, want bool) {
	p.t.Helper()
	if got := p.tt.HasText(text); got != want {
		p.t.Errorf("shows %q: want %v, got %v; texts: %q", text, want, got, p.tt.Texts())
	}
}

// find is where a foldout heading of that name is, or else a text.
func (p *panel) find(text string) (ui.Rect, bool) {
	if heading, ok := p.tt.AccessByRole(ui.RoleDisclosure, text); ok {
		return heading.Bounds, true
	}
	return p.tt.Find(text)
}

func (p *panel) assertHeading(name string, want bool) {
	p.t.Helper()
	if _, got := p.tt.AccessByRole(ui.RoleDisclosure, name); got != want {
		p.t.Errorf("heading %q: want %v, got %v; texts: %q", name, want, got, p.tt.Texts())
	}
}

func (p *panel) assertY(a, b string, aboveB bool) {
	p.t.Helper()
	boxA, okA := p.find(a)
	boxB, okB := p.find(b)
	if !okA || !okB {
		p.t.Fatalf("%q or %q not found; texts: %q", a, b, p.tt.Texts())
	}
	if (boxA.Y < boxB.Y) != aboveB {
		p.t.Errorf("%q at y=%v, %q at y=%v; want first above second: %v", a, boxA.Y, b, boxB.Y, aboveB)
	}
}

func item(key, title string, created int) task.Task {
	return task.Task{Source: "test", Key: key, Title: title, URL: "https://example.com/" + key, Created: day(created), Due: day(created)}
}

func inTab(t task.Task, tab string) task.Task {
	t.Tab = tab
	return t
}

func manyItems(prefix string, n int, tab string) []task.Task {
	var out []task.Task
	for i := range n {
		out = append(out, inTab(item(prefix+strconv.Itoa(i), prefix+" task "+strconv.Itoa(i), 1+i), tab))
	}
	return out
}

func TestDismissingACountedRow(t *testing.T) {
	p := newPanel(t, item("a", "Alpha", 1), item("b", "Bravo", 2), inTab(item("m", "Mine", 3), tabExtra))
	p.assertCount(2)

	p.dismiss("Alpha")

	p.assertShows("Alpha", false)
	p.assertShows("Bravo", true)
	p.assertCount(1)
	if len(p.opened) != 0 {
		t.Errorf("opened %v, want no link opened", p.opened)
	}
}

type dismissSource struct {
	pushSource
	id        string
	dismissed [][2]string
}

func (d *dismissSource) Info() task.Info { return task.Info{ID: d.id} }
func (d *dismissSource) Dismiss(tab, key string) {
	d.dismissed = append(d.dismissed, [2]string{tab, key})
}

func TestDismissingTellsTheTasksSource(t *testing.T) {
	p := newPanel(t, inTab(item("a", "Alpha", 1), tabExtra), item("b", "Bravo", 2))
	owner, other := &dismissSource{id: "test"}, &dismissSource{id: "other"}
	p.a.sources = []task.Source{pushSource{}, owner, other}

	p.dismiss("Alpha")

	if want := [][2]string{{tabExtra, "a"}}; !slices.Equal(owner.dismissed, want) {
		t.Errorf("source told %q, want %q", owner.dismissed, want)
	}
	if len(other.dismissed) != 0 {
		t.Errorf("another source was told %q", other.dismissed)
	}
}

func TestARowItsSourceCompletesOffersMarkComplete(t *testing.T) {
	done := item("a", "Alpha", 1)
	done.Completes = true
	p := newPanel(t, done, item("b", "Bravo", 2))

	p.hover("Bravo")
	if _, ok := p.tt.AccessByRole(ui.RoleButton, "Mark complete"); ok {
		t.Error("a row its source does not complete offers Mark complete")
	}
	p.hover("Alpha")
	if err := p.tt.Click("Mark complete"); err != nil {
		t.Fatal(err)
	}

	p.assertShows("Alpha", false)
	p.assertShows("Bravo", true)
}

func TestDismissingKeepsThePanelOpen(t *testing.T) {
	p := newPanel(t, item("a", "Alpha", 1), item("b", "Bravo", 2))
	closed := 0
	p.a.closed = func() { closed++ }
	p.dismiss("Alpha")
	if closed != 0 {
		t.Errorf("panel closed %d times by a dismissal", closed)
	}
}

func TestClickingARowOpensItsLink(t *testing.T) {
	p := newPanel(t, item("a", "Alpha", 1), item("b", "Bravo", 2), inTab(item("m", "Mine", 3), tabExtra))
	closed := 0
	p.a.closed = func() { closed++ }

	if err := p.tt.Click("Bravo"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://example.com/b"}; !slices.Equal(want, p.opened) {
		t.Errorf("opened: want %v, got %v", want, p.opened)
	}
	if closed != 1 {
		t.Errorf("panel closed %d times, want 1", closed)
	}

	if err := p.tt.Click("Mine"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://example.com/b", "https://example.com/m"}; !slices.Equal(want, p.opened) {
		t.Errorf("opened: want %v, got %v", want, p.opened)
	}
}

func TestDismissingAnUncountedRowLeavesTheCount(t *testing.T) {
	const mine = tabExtra
	p := newPanel(t, item("a", "Alpha", 1), inTab(item("m1", "Mine one", 3), mine), inTab(item("m2", "Mine two", 4), mine))

	p.dismiss("Mine one")

	p.assertShows("Mine one", false)
	p.assertShows("Mine two", true)
	p.assertHeading(mine, true)
	p.assertCount(1)
	if len(p.opened) != 0 {
		t.Errorf("opened %v, want no link opened", p.opened)
	}

	p.dismiss("Mine two")
	p.assertHeading(mine, false)
	p.assertHeading(tabMain, false)
}

func TestADismissedTaskStaysHiddenInANewApp(t *testing.T) {
	tasks := []task.Task{item("a", "Alpha", 1), item("b", "Bravo", 2)}
	first := newPanel(t, tasks...)
	first.dismiss("Alpha")

	second := newPanelAt(t, first.path, tasks...)
	second.tt.Frame()
	second.assertShows("Alpha", false)
	second.assertShows("Bravo", true)
	second.assertCount(1)
}

func TestATaskWithANewCreatedTimeShowsAgain(t *testing.T) {
	p := newPanel(t, item("a", "Alpha", 1), item("b", "Bravo", 2))
	p.dismiss("Alpha")
	p.assertShows("Alpha", false)

	p.a.st.Snapshot("test", []task.Task{item("a", "Alpha", 5), item("b", "Bravo", 2)})
	p.tt.Frame()

	p.assertShows("Alpha", true)
	p.assertCount(2)
}

func TestAListLongerThanThePanelScrolls(t *testing.T) {
	p := newPanel(t, append(manyItems("main", 30, ""), manyItems("mine", 3, tabExtra)...)...)
	p.tt.Frame()
	before, ok := p.tt.Find("main task 0")
	if !ok {
		t.Fatalf("first row not found; texts: %q", p.tt.Texts())
	}

	p.tt.Scroll(panelWidth/2, 150, 0, 300)

	if after, _ := p.tt.Find("main task 0"); after == before {
		t.Errorf("list did not scroll: first row still at %v", after)
	}
}

func TestTheSortControlReordersOnlyTheTabsThatFollowIt(t *testing.T) {
	const mine = tabExtra
	newest := item("n", "Newest due last", 9)
	newest.Due = day(20)
	oldest := item("o", "Oldest due first", 1)
	oldest.Due = day(10)
	p := newPanel(t, newest, oldest, inTab(item("s1", "Extras old", 2), mine), inTab(item("s2", "Extras new", 8), mine))
	p.assertY("Oldest due first", "Newest due last", true)
	p.assertY("Extras new", "Extras old", true)

	if err := p.tt.Click("Sort tasks"); err != nil {
		t.Fatal(err)
	}
	if got := p.tt.Menu(); !slices.Equal(got, []string{"Due date", "Date added"}) {
		t.Fatalf("sort menu: got %q", got)
	}
	if err := p.tt.ChooseMenuItem("Date added"); err != nil {
		t.Fatal(err)
	}

	p.assertY("Newest due last", "Oldest due first", true)
	p.assertY("Extras new", "Extras old", true)
}

func TestNoHeadingIsDrawnForATabWithoutTasks(t *testing.T) {
	p := newPanel(t, item("a", "Alpha", 1), inTab(item("m", "Mine", 3), tabFixed))
	p.assertHeading(tabMain, true)
	p.assertHeading(tabFixed, true)
	p.assertHeading(tabExtra, false)
}

func TestAnUncountedTabsRowsShowWithoutAddingToTheCount(t *testing.T) {
	p := newPanel(t, inTab(item("m", "Mine", 3), tabExtra))

	p.assertShows("No tasks", false)
	p.assertShows("Mine", true)
	p.assertHeading(tabExtra, false)
	p.assertCount(0)
}

func TestNoTasksShowsOnceASourceHasDelivered(t *testing.T) {
	p := newPanel(t)
	p.assertShows("No tasks", true)

	loading := &panel{t: t, a: &app{}}
	loading.tt = ui.NewTesterWith(loading.a.view, panelWidth, panelHeight, ui.TesterOptions{})
	loading.assertShows("No tasks", false)
}

func TestThePanelNamesTheConfigFileWhenNoSourcesAreConfigured(t *testing.T) {
	hint := configHint("/etc/roundup/config.json")
	a := &app{configHint: hint}
	a.useSources()
	tt := ui.NewTesterWith(a.view, panelWidth, panelHeight, ui.TesterOptions{})
	p := &panel{t: t, a: a, tt: tt}

	p.assertShows(hint, true)
	p.assertShows("No tasks", false)
}

func TestConfigHintAbbreviatesTheHomeDirectory(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if want, got := "Add sources in ~/c/config.json.", configHint(filepath.Join(home, "c", "config.json")); want != got {
		t.Errorf("want %q, got %q", want, got)
	}
}
