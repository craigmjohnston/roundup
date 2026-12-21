package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/craigmjohnston/roundup/task"
)

type sortMode int

const (
	sortDue sortMode = iota
	sortAdded
)

type sourceState struct {
	info      task.Info
	tasks     []task.Task
	loaded    bool
	signedOut bool
	signingIn bool
	signInErr string
	// canSignIn is set when the source offers a Sign in button.
	canSignIn bool
}

// state is the data the panel and tray show; it is only touched from the main thread.
type state struct {
	sources map[string]*sourceState
	sort    sortMode
	// tabs are the tabs in display order, with their tasks.
	tabs []tab
	// dismissed is the set of hidden tasks, saved to dismissedPath when that is set.
	dismissed     dismissals
	dismissedPath string
	// hiddenTabs is the IDs of the tabs the user has toggled off, saved to hiddenTabsPath when that is set.
	hiddenTabs     map[string]bool
	hiddenTabsPath string
	// tabOrder is the user's saved tab order; tabs it lacks follow in plugin order.
	tabOrder []string
	// folded is the IDs of the tabs whose foldouts the user has closed; it lasts until the app quits.
	folded map[string]bool
	// updated is when a source last delivered its tasks.
	updated time.Time
	// noSources is set when no source is configured.
	noSources bool
}

// tab is a tab's definition with its tasks, as the panel draws it.
type tab struct {
	task.Tab
	// IconSource is the ID of the source whose Icons holds the tab's icon.
	IconSource string
	// Hidden is set while the user has the tab toggled off.
	Hidden bool
	// Count is the number of tasks in the tab, whether or not it is hidden.
	Count int
	// Tasks are the tab's tasks in its sort order; none while the tab is hidden.
	Tasks []task.Task
	all   []task.Task
}

func (s *state) source(id string) *sourceState {
	if s.sources == nil {
		s.sources = map[string]*sourceState{}
	}
	if s.sources[id] == nil {
		s.sources[id] = &sourceState{}
	}
	return s.sources[id]
}

// AddSource records a source's description, which says how its tabs are ordered and which icons its tasks use.
func (s *state) AddSource(info task.Info) {
	s.source(info.ID).info = info
	s.rebuild()
}

type tabDef struct {
	tab        task.Tab
	iconSource string
}

// tabDefs is the tabs the sources declare, a default tab for a source that declares none, and a bare tab for each undeclared one a task names.
// When sources define the same tab ID, the lowest source ID wins.
func (s *state) tabDefs() map[string]tabDef {
	defs := map[string]tabDef{}
	ids := slices.Sorted(maps.Keys(s.sources))
	for _, id := range ids {
		info := s.sources[id].info
		for _, def := range info.Tabs {
			if _, ok := defs[def.ID]; ok {
				continue
			}
			if def.Name == "" {
				def.Name = def.ID
			}
			if def.Icon == "" {
				def.Icon = info.Icon
			}
			defs[def.ID] = tabDef{tab: def, iconSource: id}
		}
		if len(info.Tabs) == 0 {
			if _, ok := defs[id]; !ok {
				defs[id] = tabDef{tab: task.Tab{ID: id, Name: cmp.Or(info.Name, id), Icon: info.Icon, Counted: true}, iconSource: id}
			}
		}
	}
	for _, id := range ids {
		src := s.sources[id]
		for _, t := range src.tasks {
			if tabID := s.tabOf(id, t); defs[tabID].tab.ID == "" {
				defs[tabID] = tabDef{tab: task.Tab{ID: tabID, Name: tabID, Icon: src.info.Icon}, iconSource: id}
			}
		}
	}
	return defs
}

// tabOf is the ID of the tab a task from the source is listed in.
func (s *state) tabOf(source string, t task.Task) string {
	switch {
	case t.Tab != "":
		return t.Tab
	case len(s.sources[source].info.Tabs) > 0:
		return s.sources[source].info.Tabs[0].ID
	}
	return source
}

// Snapshot replaces a source's tasks and forgets its dismissals that no longer match one; the error is from saving them.
func (s *state) Snapshot(name string, tasks []task.Task) error {
	src := s.source(name)
	src.tasks = tasks
	src.loaded = true
	src.signedOut = false
	s.updated = time.Now()
	pruned := s.dismissed.Prune(name, tasks)
	s.rebuild()
	if pruned {
		return s.saveDismissed()
	}
	return nil
}

// Dismiss hides the task as it is now; the error is from saving the dismissal.
func (s *state) Dismiss(t task.Task) error {
	if !s.dismissed.Add(t) {
		return nil
	}
	s.rebuild()
	return s.saveDismissed()
}

func (s *state) saveDismissed() error {
	if s.dismissedPath == "" {
		return nil
	}
	return s.dismissed.save(s.dismissedPath)
}

// ToggleTab adds the tab to the shown tabs or takes it out. With every tab shown it shows only this one, and taking out the only shown tab shows them all. The error is from saving.
func (s *state) ToggleTab(id string) error {
	i := slices.IndexFunc(s.tabs, func(t tab) bool { return t.ID == id })
	switch {
	case i < 0:
		return nil
	case s.shownTabs() == len(s.tabs):
		return s.SoloTab(id)
	case s.tabs[i].Hidden:
		delete(s.hiddenTabs, id)
	case s.shownTabs() == 1:
		s.hiddenTabs = nil
	default:
		s.hiddenTabs = map[string]bool{id: true}
		for _, t := range s.tabs {
			if t.Hidden {
				s.hiddenTabs[t.ID] = true
			}
		}
	}
	s.rebuild()
	return s.saveHiddenTabs()
}

// SoloTab shows only the tab. The error is from saving.
func (s *state) SoloTab(id string) error {
	if !slices.ContainsFunc(s.tabs, func(t tab) bool { return t.ID == id }) {
		return nil
	}
	s.hiddenTabs = map[string]bool{}
	for _, t := range s.tabs {
		if t.ID != id {
			s.hiddenTabs[t.ID] = true
		}
	}
	s.rebuild()
	return s.saveHiddenTabs()
}

// ShowAllTabs shows every tab. The error is from saving.
func (s *state) ShowAllTabs() error {
	s.hiddenTabs = nil
	s.rebuild()
	return s.saveHiddenTabs()
}

// MoveTab puts the tab at index to among the tabs shown in the strip and saves the order. Saved tabs that are absent keep their places. The error is from saving.
func (s *state) MoveTab(id string, to int) error {
	from := slices.IndexFunc(s.tabs, func(t tab) bool { return t.ID == id })
	if from < 0 || from == to || to < 0 || to >= len(s.tabs) {
		return nil
	}
	present := map[string]bool{}
	full := slices.Clone(s.tabOrder)
	for _, t := range s.tabs {
		present[t.ID] = true
		if !slices.Contains(full, t.ID) {
			full = append(full, t.ID)
		}
	}
	full = slices.DeleteFunc(full, func(x string) bool { return x == id })
	var rest []string
	for _, x := range full {
		if present[x] {
			rest = append(rest, x)
		}
	}
	at := len(full)
	if to < len(rest) {
		at = slices.Index(full, rest[to])
	}
	s.tabOrder = slices.Insert(full, at, id)
	s.rebuild()
	return s.saveHiddenTabs()
}

func (s *state) saveHiddenTabs() error {
	if s.hiddenTabsPath == "" {
		return nil
	}
	return saveHiddenTabs(s.hiddenTabsPath, s.hiddenTabs, s.tabOrder)
}

func (s *state) shownTabs() int {
	n := 0
	for _, t := range s.tabs {
		if !t.Hidden {
			n++
		}
	}
	return n
}

// SignedOut forgets the source's tasks and notes that it needs the person to sign in.
func (s *state) SignedOut(name string) {
	src := s.source(name)
	src.tasks = nil
	src.loaded = false
	src.signedOut = true
	s.rebuild()
}

func (s *state) SignInStarted(name string) {
	src := s.source(name)
	src.signingIn = true
	src.signInErr = ""
}

func (s *state) SignInFailed(name string, err error) {
	src := s.source(name)
	src.signingIn = false
	src.signInErr = err.Error()
}

func (s *state) SignedIn(name string) {
	src := s.source(name)
	src.signingIn = false
	src.signInErr = ""
	src.signedOut = false
}

func (s *state) SetSort(m sortMode) {
	s.sort = m
	s.rebuild()
}

// noticeHeight is the height of the source's signed-out notice, which depends on its Sign in button and failure line.
func (s *state) noticeHeight(id string) float32 {
	src := s.source(id)
	h := float32(noticeHeight)
	if src.canSignIn {
		h = noticeSignInHeight
	}
	if src.signInErr != "" {
		h += noticeErrorHeight
	}
	return h
}

// SignedOutIDs lists the signed-out sources by ID.
func (s *state) SignedOutIDs() []string {
	var ids []string
	for id, src := range s.sources {
		if src.signedOut {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func (s *state) loadedAny() bool {
	for _, src := range s.sources {
		if src.loaded {
			return true
		}
	}
	return false
}

func (s *state) rebuild() {
	defs := s.tabDefs()
	byTab := map[string][]task.Task{}
	for at, t := range s.visible() {
		byTab[at.tab] = append(byTab[at.tab], t)
	}
	saved := func(id string) int {
		if i := slices.Index(s.tabOrder, id); i >= 0 {
			return i
		}
		return len(s.tabOrder)
	}
	order := slices.SortedFunc(maps.Keys(defs), func(a, b string) int {
		return cmp.Or(cmp.Compare(saved(a), saved(b)), cmp.Compare(defs[a].tab.Order, defs[b].tab.Order), cmp.Compare(defs[a].tab.Name, defs[b].tab.Name), cmp.Compare(a, b))
	})
	everyHidden := len(order) > 0 && !slices.ContainsFunc(order, func(id string) bool { return !s.hiddenTabs[id] })
	s.tabs = nil
	for _, id := range order {
		def := defs[id]
		tasks := byTab[id]
		if def.tab.Sort == task.TabSortNewest {
			slices.SortFunc(tasks, compareNewest)
		} else {
			slices.SortFunc(tasks, s.sort.compare)
		}
		t := tab{Tab: def.tab, IconSource: def.iconSource, Hidden: s.hiddenTabs[id] && !everyHidden, Count: len(tasks), all: tasks}
		if !t.Hidden {
			t.Tasks = tasks
		}
		s.tabs = append(s.tabs, t)
	}
}

type slot struct{ tab, key string }

// visible is the tasks not dismissed by tab and key; of those sharing a tab and key across sources, only the newest created shows.
func (s *state) visible() map[slot]task.Task {
	shown := map[slot]task.Task{}
	for id, src := range s.sources {
		for _, t := range src.tasks {
			if s.dismissed.Has(t) {
				continue
			}
			at := slot{s.tabOf(id, t), t.Key}
			if cur, ok := shown[at]; !ok || compareNewest(t, cur) < 0 {
				shown[at] = t
			}
		}
	}
	return shown
}

// Tabs are the tabs in display order.
func (s *state) Tabs() []tab { return s.tabs }

// AllCount is the number of tasks in every tab, whichever are hidden.
func (s *state) AllCount() int {
	n := 0
	for _, t := range s.tabs {
		n += t.Count
	}
	return n
}

// listedTabs are the shown tabs that have tasks, in display order.
func (s *state) listedTabs() []tab {
	var listed []tab
	for _, t := range s.tabs {
		if len(t.Tasks) > 0 {
			listed = append(listed, t)
		}
	}
	return listed
}

// Headed reports whether the body heads each tab with a foldout, which it does while more than one shown tab has tasks.
func (s *state) Headed() bool { return len(s.listedTabs()) > 1 }

// Folded reports whether the user has closed the tab's foldout.
func (s *state) Folded(id string) bool { return s.folded[id] }

// ToggleFold opens a closed foldout and closes an open one.
func (s *state) ToggleFold(id string) {
	if s.folded == nil {
		s.folded = map[string]bool{}
	}
	s.folded[id] = !s.folded[id]
}

func compareNewest(a, b task.Task) int {
	return cmp.Or(b.Created.Compare(a.Created), cmp.Compare(a.Key, b.Key), cmp.Compare(a.Source, b.Source))
}

func (m sortMode) compare(a, b task.Task) int {
	var c int
	if m == sortAdded {
		c = b.Created.Compare(a.Created)
	} else {
		c = compareDue(a, b)
	}
	return cmp.Or(c, cmp.Compare(a.Key, b.Key), cmp.Compare(a.Source, b.Source))
}

func compareDue(a, b task.Task) int {
	switch {
	case a.Due.IsZero() && b.Due.IsZero():
		return a.Created.Compare(b.Created)
	case a.Due.IsZero():
		return 1
	case b.Due.IsZero():
		return -1
	}
	return cmp.Or(a.Due.Compare(b.Due), a.Created.Compare(b.Created))
}

type mode int

const (
	modeLoading mode = iota
	modeList
	modeEmpty
	modeNoSources
)

// Mode says what the body shows.
func (s *state) Mode() mode {
	switch {
	case s.noSources:
		return modeNoSources
	case !s.loadedAny():
		return modeLoading
	case len(s.listedTabs()) == 0:
		return modeEmpty
	default:
		return modeList
	}
}

// readout is what the menu bar item shows beside its icon.
type readout struct {
	// total is the open-task count, empty before the first snapshot.
	total string
	// failed counts the tasks whose outcome is failed.
	failed int
	// succeeded counts the tasks whose outcome is succeeded.
	succeeded int
}

// Readout counts failed and succeeded tasks across every tab, and the open tasks in counted tabs, whichever tabs are hidden.
func (s *state) Readout() readout {
	r := readout{total: s.TrayTitle()}
	for _, tb := range s.tabs {
		for _, t := range tb.all {
			switch t.Outcome {
			case task.OutcomeFailed:
				r.failed++
			case task.OutcomeSucceeded:
				r.succeeded++
			}
		}
	}
	return r
}

// TrayTitle is the number of open tasks in counted tabs, or nothing before the first snapshot.
func (s *state) TrayTitle() string {
	if !s.loadedAny() {
		return ""
	}
	return strconv.Itoa(s.CountedTotal())
}

// CountedTotal is the number of tasks in counted tabs, whichever are hidden.
func (s *state) CountedTotal() int {
	n := 0
	for _, t := range s.tabs {
		if t.Counted {
			n += t.Count
		}
	}
	return n
}

const loadingTitle = "Loading…"

// rowTitle is the text to show for a task's title, and whether it is a placeholder.
func rowTitle(t task.Task) (text string, placeholder bool) {
	if t.Title == "" {
		return loadingTitle, true
	}
	return t.Title, false
}

func dueLabel(due, now time.Time) string {
	if due.IsZero() {
		return ""
	}
	due = due.In(now.Location())
	if due.Year() == now.Year() {
		return fmt.Sprintf("due %d %s", due.Day(), due.Format("Jan"))
	}
	return fmt.Sprintf("due %d %s %d", due.Day(), due.Format("Jan"), due.Year())
}

// formatClock renders a duration as m:ss, or h:mm:ss from an hour.
func formatClock(d time.Duration) string {
	secs := int(max(d, 0) / time.Second)
	h, m, s := secs/3600, secs/60%60, secs%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func formatAgo(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
}

// readoutText is a readout's text, with a live clock drawn from its Since.
func readoutText(r task.Readout, now time.Time) string {
	switch r.Clock {
	case task.ClockElapsed:
		return formatClock(now.Sub(r.Since))
	case task.ClockAgo:
		return formatAgo(now.Sub(r.Since))
	}
	return r.Text
}
