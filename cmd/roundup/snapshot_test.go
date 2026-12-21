package main

import (
	"bytes"
	"context"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/craigmjohnston/roundup/task"
)

const snapshotMineTab = "github-mine"

const snapshotViewer = "Robin Ash"

var snapshotMine = task.Tab{ID: snapshotMineTab, Name: "Your pull requests", Order: 3, Icon: "github", AvatarURL: snapshotPhotoURL(snapshotViewer), Sort: task.TabSortNewest}

const panelWidth, panelHeight = 380, 640

const snapshotDeploysSource = "github-deployments"

func snapshotBadge(fill string) []byte {
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="7" fill="` + fill + `"/></svg>`)
}

// TestSnapshots draws the panel in memory and writes PNGs to ROUNDUP_SNAPSHOT_DIR; it opens no window.
func TestSnapshots(t *testing.T) {
	dir := os.Getenv("ROUNDUP_SNAPSHOT_DIR")
	if dir == "" {
		t.Skip("set ROUNDUP_SNAPSHOT_DIR to write panel snapshots")
	}
	scenario := func(name string, build func(now time.Time) []task.Task, setup ...func(a *app)) snapshotScenario {
		return snapshotScenario{name: name, tasks: build, setup: setup}
	}
	split := func(now time.Time) (mainOnly, mineOnly []task.Task) {
		for _, tk := range snapshotTasks(now) {
			if tk.Tab == snapshotMineTab {
				mineOnly = append(mineOnly, tk)
			} else {
				mainOnly = append(mainOnly, tk)
			}
		}
		return mainOnly, mineOnly
	}
	many := func(now time.Time) []task.Task {
		mainOnly, _ := split(now)
		out := append([]task.Task{}, mainOnly...)
		for i := range 12 {
			out = append(out, task.Task{Key: fmt.Sprint("p", i), Source: "github-authored", Tab: snapshotMineTab, Title: fmt.Sprint("Pull request number ", i), Created: day(1 + i),
				Lead: &task.Status{Symbol: "ellipsis", Tone: task.ToneNeutral}, Detail: fmt.Sprint("widgets#", i),
				Readouts: []task.Readout{{Symbol: "checkmark", Tone: task.ToneSuccess, Text: "3/3"}}})
		}
		return out
	}
	scenarios := []snapshotScenario{
		scenario("list", snapshotTasks),
		scenario("one-hidden", snapshotTasks, func(a *app) { a.st.SoloTab("github-reviews"); a.st.ToggleTab(snapshotMineTab) }),
		scenario("solo", snapshotTasks, func(a *app) { a.st.SoloTab(snapshotMineTab) }),
		scenario("folded", snapshotTasks, func(a *app) { a.st.ToggleFold("github-reviews") }),
		scenario("reordered", snapshotTasks, func(a *app) { a.st.MoveTab("github-reviews", 0) }),
		{name: "dragging", tasks: snapshotTasks, after: func(tt *ui.Tester) { dragTileHalfway(tt, "Review requests", -1) }},
		{name: "tile-hover", tasks: snapshotTasks, after: func(tt *ui.Tester) {
			tile, _ := tt.AccessByRole(ui.RoleToggleButton, "Review requests")
			tt.Move(tile.Bounds.X+tile.Bounds.W/2, tile.Bounds.Y+tile.Bounds.H/2)
			tt.Advance(time.Second)
		}},
		scenario("photo-loading", snapshotTasks, func(a *app) { a.avatars = offlineAvatars(t) }),
		scenario("many-mine", many),
		scenario("few-main-many-mine", func(now time.Time) []task.Task {
			mainOnly, _ := split(now)
			all := many(now)
			return append(append([]task.Task{}, mainOnly[:2]...), all[len(mainOnly):]...)
		}),
		scenario("many-main-few-mine", func(now time.Time) []task.Task {
			_, mineOnly := split(now)
			out := append([]task.Task{}, mineOnly...)
			for i := range 16 {
				tk := task.Task{Key: fmt.Sprint("m", i), Source: "slack-later", Title: fmt.Sprint("Saved message number ", i), Detail: "Sam Lee in #devs", Due: day(1 + i), Created: day(1)}
				if i%3 != 2 {
					tk.Person, tk.AvatarURL = "Sam Lee", snapshotPhotoURL("Sam Lee")
				}
				out = append(out, tk)
			}
			return out
		}),
		scenario("short", func(now time.Time) []task.Task {
			m, mine := split(now)
			out := append([]task.Task{}, m[:2]...)
			prs, deploys := 0, 0
			for _, tk := range mine {
				switch {
				case tk.Source == "github-authored" && prs < 4:
					prs++
					out = append(out, tk)
				case tk.Source == snapshotDeploysSource && deploys < 1:
					deploys++
					out = append(out, tk)
				}
			}
			return out
		}),
		scenario("no-mine", func(now time.Time) []task.Task { m, _ := split(now); return m }),
		scenario("only-mine", func(now time.Time) []task.Task { _, s := split(now); return s }),
		scenario("empty", func(time.Time) []task.Task { return nil }),
		{name: "signed-out", expired: true, tasks: func(now time.Time) []task.Task { m, _ := split(now); return m[:2] }},
		{name: "loading", tasks: nil},
	}
	for _, dark := range []bool{false, true} {
		a := &app{configHint: configHint(filepath.Join(os.Getenv("HOME"), ".config/roundup/config.json"))}
		a.useSources()
		tt := ui.NewTesterWith(a.view, panelWidth, panelHeight, ui.TesterOptions{Dark: dark})
		tt.SetScale(snapshotScale())
		tt.Frame()
		writeSnapshot(t, tt, dir, "no-sources", dark)
		for _, sc := range scenarios {
			a := &app{}
			a.useSources(snapshotSources(t)...)
			a.avatars = snapshotAvatars(t)
			a.useDismissals(filepath.Join(t.TempDir(), "dismissed.json"))
			tt := ui.NewTesterWith(a.view, panelWidth, panelHeight, ui.TesterOptions{Dark: dark})
			if sc.tasks != nil {
				snapshotAll(a, sc.tasks(tt.Now()))
				a.st.updated = tt.Now().Add(-2 * time.Minute)
			}
			if sc.expired {
				a.st.SignedOut("slack-later")
			}
			for _, setup := range sc.setup {
				setup(a)
			}
			tt.SetScale(snapshotScale())
			tt.Frame()
			tt.Advance(time.Second)
			if sc.after != nil {
				sc.after(tt)
			}
			writeSnapshot(t, tt, dir, sc.name, dark)

			if sc.name != "list" {
				continue
			}
			if box, ok := tt.Find("Fix flaky checkout test"); ok {
				tt.Move(box.X+box.W/2, box.Y+box.H/2)
				writeSnapshot(t, tt, dir, "hover", dark)
			} else {
				t.Errorf("row to hover not found; texts: %q", tt.Texts())
			}
			if box, ok := tt.Find("Paginate the table widget"); ok {
				tt.Move(box.X+box.W/2, box.Y+box.H/2)
				writeSnapshot(t, tt, dir, "hover-mine", dark)
			}
		}
	}
}

// dragTileHalfway holds the named tile a slot and a half along the strip, to the right for 1 and to the left for -1.
func dragTileHalfway(tt *ui.Tester, name string, direction float32) {
	tile, ok := tt.AccessByRole(ui.RoleToggleButton, name)
	if !ok {
		panic("no tile " + name)
	}
	b := tile.Bounds
	x, y := b.X+b.W/2, b.Y+b.H/2
	tt.Press(x, y)
	for i := 1; i <= 8; i++ {
		tt.Move(x+direction*1.5*(b.W+tileGap)*float32(i)/8, y)
		tt.Frame()
	}
	tt.Advance(time.Second)
}

// snapshotSources describes the sources a person typically runs, with the icons the plugins ship.
func snapshotSources(t *testing.T) []task.Source {
	t.Helper()
	slackSVG, err := os.ReadFile("../../plugins/slack/slack.svg")
	if err != nil {
		t.Fatal(err)
	}
	mentionSVG, err := os.ReadFile("../../plugins/slack/mention.svg")
	if err != nil {
		t.Fatal(err)
	}
	githubSVG, err := os.ReadFile("../../plugins/github/github.svg")
	if err != nil {
		t.Fatal(err)
	}
	github := func(id string, tabs ...task.Tab) infoSource {
		return infoSource{task.Info{ID: id, Name: "GitHub", Icon: "github", Icons: map[string]task.Icon{"github": {SVG: githubSVG, Template: true}}, Tabs: tabs}}
	}
	slackTabs := []task.Tab{
		{ID: "slack", Name: "Slack to-dos", Counted: true, Sort: task.TabSortDue},
		{ID: "slack-unread", Name: "Unread mentions and DMs", Icon: "mention", Badge: "slack", Order: 1, Counted: true, Sort: task.TabSortNewest},
	}
	slackIcons := map[string]task.Icon{"slack": {SVG: slackSVG}, "mention": {SVG: mentionSVG, Template: true}}
	slack := signInSource{infoSource: infoSource{task.Info{ID: "slack-later", Name: "Slack", Icon: "slack", Icons: slackIcons, Tabs: slackTabs}}, signIn: func(context.Context) error { return nil }}
	reviews := task.Tab{ID: "github-reviews", Name: "Review requests", Order: 2, Counted: true, Sort: task.TabSortDue}
	return []task.Source{slack, github("github-reviews", reviews), github("github-authored", snapshotMine), infoSource{task.Info{
		ID:    snapshotDeploysSource,
		Name:  "Deploys",
		Icon:  "staging",
		Icons: map[string]task.Icon{"staging": {SVG: snapshotBadge("#f5c518")}, "production": {SVG: snapshotBadge("#0fd354")}, "github": {SVG: githubSVG, Template: true}},
		Tabs:  []task.Tab{snapshotMine},
	}}}
}

// snapshotAll delivers each source its own tasks, and an empty snapshot when it has none.
func snapshotAll(a *app, tasks []task.Task) {
	for _, src := range a.sources {
		id := src.Info().ID
		a.st.Snapshot(id, slices.DeleteFunc(slices.Clone(tasks), func(tk task.Task) bool { return tk.Source != id }))
	}
}

type snapshotScenario struct {
	name    string
	tasks   func(now time.Time) []task.Task
	expired bool
	setup   []func(a *app)
	after   func(tt *ui.Tester)
}

// infoSource is a source that only describes itself.
type infoSource struct{ info task.Info }

func (s infoSource) Info() task.Info                            { return s.info }
func (infoSource) Run(context.Context, func([]task.Task)) error { return nil }

// signInSource is an infoSource that can also sign in.
type signInSource struct {
	infoSource
	signIn func(context.Context) error
}

func (s signInSource) SignIn(ctx context.Context) error { return s.signIn(ctx) }

func writeSnapshot(t *testing.T, tt *ui.Tester, dir, name string, dark bool) {
	t.Helper()
	mode := "light"
	if dark {
		mode = "dark"
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.png", name, mode))
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func snapshotPhotoURL(person string) string {
	return "https://photos.test/" + strings.ReplaceAll(strings.ToLower(person), " ", "-") + ".png"
}

func snapshotAvatars(t *testing.T) *avatarStore {
	t.Helper()
	store := offlineAvatars(t)
	for _, person := range []string{"Jane Doe", "Sam Lee", "Priya Patel", "Omar Haddad", snapshotViewer} {
		seedAvatar(t, store, snapshotPhotoURL(person), standInPortrait(t, person))
	}
	return store
}

// standInPortrait draws a head and shoulders on a gradient tinted per person.
func standInPortrait(t *testing.T, name string) []byte {
	t.Helper()
	h := fnv.New32a()
	h.Write([]byte(name))
	hue := float64(h.Sum32()%360) / 360
	bg0, bg1 := hsl(hue, 0.45, 0.72), hsl(hue+0.06, 0.5, 0.52)
	skin := hsl(0.07+float64(h.Sum32()%7)/100, 0.45, 0.62+float64(h.Sum32()%20)/100)
	shirt := hsl(hue+0.5, 0.35, 0.3)
	const n = 96
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			f := float64(y) / n
			c := color.RGBA{uint8(float64(bg0.R)*(1-f) + float64(bg1.R)*f), uint8(float64(bg0.G)*(1-f) + float64(bg1.G)*f), uint8(float64(bg0.B)*(1-f) + float64(bg1.B)*f), 255}
			dx, dy := float64(x)-48, float64(y)-100
			if dx*dx/(40*40)+dy*dy/(42*42) < 1 {
				c = shirt
			}
			if math.Hypot(float64(x)-48, float64(y)-40) < 18 {
				c = skin
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func hsl(h, s, l float64) color.RGBA {
	h -= math.Floor(h)
	f := func(n float64) uint8 {
		k := math.Mod(n+h*12, 12)
		a := s * math.Min(l, 1-l)
		return uint8(255 * (l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))))
	}
	return color.RGBA{f(0), f(8), f(4), 255}
}

func snapshotTasks(now time.Time) []task.Task {
	checks := func(symbol string, tone task.Tone, text string) task.Readout {
		return task.Readout{Symbol: symbol, Tone: tone, Text: text}
	}
	comments := func(n int) task.Readout { return checks("bubble.left.fill", task.ToneNeutral, fmt.Sprint(n)) }
	pr := func(key, title, ref string, lead task.Status, created int, readouts ...task.Readout) task.Task {
		return task.Task{Key: key, Source: "github-authored", Tab: snapshotMineTab, Title: title, Created: day(created), URL: "https://example.com/" + key,
			Lead: &lead, Detail: ref, Readouts: readouts}
	}
	deploy := func(key, title, ref, env string, lead task.Status, outcome task.Outcome, created int, readouts ...task.Readout) task.Task {
		return task.Task{Key: key, Source: snapshotDeploysSource, Tab: snapshotMineTab, Title: title, Created: day(created), URL: "https://example.com/" + key,
			Badge: env, Lead: &lead, Detail: ref, Readouts: readouts, Outcome: outcome}
	}
	neutral := task.Status{Symbol: "ellipsis", Tone: task.ToneNeutral}
	running := task.Status{Symbol: "ellipsis", Tone: task.ToneWarning}
	failed := task.Status{Symbol: "xmark", Tone: task.ToneDanger}
	done := task.Status{Symbol: "checkmark", Tone: task.ToneSuccess}
	elapsed := func(ago time.Duration) task.Readout {
		return task.Readout{Since: now.Add(-ago), Clock: task.ClockElapsed}
	}
	alert := func(text string) task.Readout {
		return task.Readout{Symbol: "xmark", Tone: task.ToneDanger, Text: text, Alert: true}
	}
	return []task.Task{
		{Key: "s1", Source: "slack-later", Completes: true, Title: "Could we add a search bar for column sorting?", Detail: "Jane Doe in #product", Due: day(10), Created: day(3), Person: "Jane Doe", AvatarURL: snapshotPhotoURL("Jane Doe")},
		{Key: "s2", Source: "slack-later", Completes: true, Title: "Fix flaky checkout test", Detail: "Sam Lee in #devs", Due: day(12), Created: day(4), Person: "Sam Lee", AvatarURL: snapshotPhotoURL("Sam Lee")},
		{Key: "s3", Source: "slack-later", Completes: true, Title: "", Detail: "Alex Kim in #support", Created: day(5), Person: "Alex Kim"},
		{Key: "s5", Source: "slack-later", Completes: true, Title: "Onboarding call summary: Acme Ltd", Detail: "#customer-calls", Created: day(7)},
		{Key: "s4", Source: "slack-later", Title: "Reminder to send the quarterly numbers to finance before the end of the week", Detail: "Reminder", Due: day(14), Created: day(6)},
		{Key: "u1", Source: "slack-later", Tab: "slack-unread", Title: "Got a minute to look at the pricing page copy?", Detail: "DM with Jane Doe", Created: day(9), Person: "Jane Doe", AvatarURL: snapshotPhotoURL("Jane Doe")},
		{Key: "u2", Source: "slack-later", Tab: "slack-unread", Title: "@Craig can you check the deploy before standup?", Detail: "Sam Lee in #devs", Created: day(8), Person: "Sam Lee", AvatarURL: snapshotPhotoURL("Sam Lee")},
		{Key: "acme/widgets#7", Source: "github-reviews", Title: "Catch unexpected tokens in the number parser", Detail: "widgets#7 by priya", Created: day(8), Person: "Priya Patel", AvatarURL: snapshotPhotoURL("Priya Patel")},
		{Key: "acme/widgets#8", Source: "github-reviews", Title: "Notify on stuck imports", Detail: "widgets#8 by omar, reply from priya", Created: day(9), Person: "Omar Haddad", AvatarURL: snapshotPhotoURL("Omar Haddad")},
		pr("w12", "Paginate the table widget", "widgets#12", neutral, 20, checks("checkmark", task.ToneSuccess, "12/12")),
		pr("w11", "Show a dashboard's folder in the masthead", "widgets#11", task.Status{Symbol: "plusminus", Tone: task.ToneAccent}, 19, comments(2), checks("circle.fill", task.ToneWarning, "9/12")),
		pr("w10", "Allow filtering the live agent list", "widgets#10", task.Status{Symbol: "bubble.left.fill", Tone: task.ToneAccent}, 18, comments(1), checks("checkmark", task.ToneSuccess, "12/12")),
		pr("w9", "Retry the failed import", "widgets#9", failed, 17, checks("xmark", task.ToneDanger, "10/12")),
		pr("w8", "Rename the export button", "widgets#8", done, 16, checks("checkmark", task.ToneSuccess, "4/4")),
		pr("w7", "Draft: sketch the new settings page", "widgets#7", neutral, 15, comments(3)),
		deploy("d1", "Backfill queue events newest-first", "gadgets#1248", "staging", running, "", 30, elapsed(72*time.Second), checks("circle.fill", task.ToneWarning, "6/7 jobs")),
		deploy("d2", "Declare the blueprint on resource builders", "gazebo#2933", "staging", running, "", 29, elapsed(151*time.Second)),
		deploy("d3", "Pre-import a week of calls", "gazebo#2813", "staging", failed, task.OutcomeFailed, 28, task.Readout{Text: "3:05"}, alert("go test (test)")),
		deploy("d4", "Use Link for internal links", "site#676", "production", failed, task.OutcomeFailed, 27, task.Readout{Text: "0:48"}, alert("Deploy to production (deployment-tooling/deploy-to-production)")),
		deploy("d5", "Show teams on the live agents list", "gadgets#1435", "production", done, task.OutcomeSucceeded, 26, task.Readout{Since: now.Add(-4 * time.Minute), Clock: task.ClockAgo}, checks("checkmark", task.ToneSuccess, "3/3 jobs")),
		deploy("d6", "Cache the folder lookups", "widgets#14667", "staging", done, task.OutcomeSucceeded, 25, task.Readout{Since: now.Add(-2 * time.Hour), Clock: task.ClockAgo}, checks("checkmark", task.ToneSuccess, "5/5 jobs")),
	}
}

func snapshotScale() float32 {
	if os.Getenv("ROUNDUP_SNAPSHOT_SCALE") == "1" {
		return 1
	}
	return 2
}
