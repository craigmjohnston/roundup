package shortcut

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/craigmjohnston/roundup/task"
)

func ts(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func assertEqual(t *testing.T, want, got any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("want %#v, got %#v", want, got)
	}
}

func keys(tasks []task.Task) []string {
	var out []string
	for _, tk := range tasks {
		out = append(out, tk.Key)
	}
	return out
}

func TestPlugin_ListsTheCardsYouOwn(t *testing.T) {
	sys := newSystem(t)
	sys.src.Refresh()
	sys.src.Refresh()

	hello := sys.s.Want("hello")["source"].(map[string]any)
	assertEqual(t, map[string]any{
		"id": "shortcut", "name": "Shortcut", "icon": "shortcut", "canSignIn": false,
		"icons":    map[string]any{"shortcut": map[string]any{"svg": string(shortcutSVG), "template": true}},
		"tabs":     []any{map[string]any{"id": "shortcut", "name": "Your Shortcut cards", "order": float64(4), "counted": true, "sort": "source"}},
		"settings": []any{map[string]any{"id": "token", "name": "API token", "secret": true, "help": "A Shortcut API token. Create one in Shortcut’s settings under API tokens."}},
	}, hello)

	sys.s.SendSettings(map[string]string{"token": goodToken})
	tasks := sys.tasks()

	t.Run("started states come first in workflow order, then not-started states furthest along first, then newest update", func(t *testing.T) {
		assertEqual(t, []string{"78618", "105814", "114306", "114670", "120082", "118237", "119858", "119847", "100712", "90167"}, keys(tasks))
	})

	t.Run("a started card shows its state in accent, with its project", func(t *testing.T) {
		got := tasks[3]
		assertEqual(t, task.Task{
			Key: "114670", Source: "shortcut", Title: "Add retry counts to the export screen",
			URL: "https://app.shortcut.com/acme/story/114670", Created: ts("2026-07-10T07:49:02Z"),
			Lead:     &task.Status{Symbol: "plus", Tone: task.ToneWarning},
			Detail:   "sc-114670",
			Tag:      &task.Tag{Text: "Telemetry", Color: "#ff5555"},
			Readouts: []task.Readout{{Symbol: "circle.fill", Tone: task.ToneAccent, Text: "Doing", Alert: true}},
		}, got)
	})

	t.Run("a not-started card shows its state in neutral", func(t *testing.T) {
		got := tasks[4]
		assertEqual(t, task.Task{
			Key: "120082", Source: "shortcut", Title: "Run the audit on the contact centre project",
			URL: "https://app.shortcut.com/acme/story/120082", Created: ts("2026-12-18T09:34:58Z"),
			Lead:     &task.Status{Symbol: "plus", Tone: task.ToneWarning},
			Detail:   "sc-120082",
			Tag:      &task.Tag{Text: "Contact centre integration", Color: "#007cbd"},
			Readouts: []task.Readout{{Tone: task.ToneNeutral, Text: "Ready"}},
		}, got)
	})

	t.Run("a card in no project has no tag", func(t *testing.T) {
		got := tasks[9]
		assertEqual(t, (*task.Tag)(nil), got.Tag)
		assertEqual(t, "sc-90167", got.Detail)
	})

	t.Run("each story type has its own lead", func(t *testing.T) {
		leads := map[string]*task.Status{}
		for _, tk := range tasks {
			leads[tk.Key] = tk.Lead
		}
		assertEqual(t, &task.Status{Symbol: "ladybug", Tone: task.ToneDanger}, leads["119847"])
		assertEqual(t, &task.Status{Symbol: "wrench.adjustable", Tone: task.ToneNeutral}, leads["100712"])
	})

	t.Run("it asks for the owner's unstarted and started stories with the token", func(t *testing.T) {
		var body map[string]any
		if err := json.Unmarshal(sys.api.lastSearch(), &body); err != nil {
			t.Fatal(err)
		}
		assertEqual(t, map[string]any{
			"owner_ids":            []any{"07ee13a6-277f-05cc-bebc-216d00b4513d"},
			"workflow_state_types": []any{"unstarted", "started"},
			"archived":             false,
		}, body)
	})

	sys.s.Close()
	sys.s.WantExit(nil)
}

func TestPlugin_MapsEachCardToATask(t *testing.T) {
	t.Run("a project with no abbreviation tags the card with its name", func(t *testing.T) {
		sys := newSystem(t)
		sys.start(goodToken)

		got := sys.taskByKey("119847")

		assertEqual(t, &task.Tag{Text: "Gadgets", Color: "#37710c"}, got.Tag)
	})

	t.Run("a project with an abbreviation tags the card with it", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.editProject(t, 86707, func(p map[string]any) { p["abbreviation"] = "GAD" })
		sys.start(goodToken)

		got := sys.taskByKey("119847")

		assertEqual(t, &task.Tag{Text: "GAD", Color: "#37710c"}, got.Tag)
	})

	t.Run("a deadline on a not-started card shows instead of its state", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.editStory(t, 120082, func(st map[string]any) { st["deadline"] = "2027-01-09T00:00:00Z" })
		sys.start(goodToken)

		got := sys.taskByKey("120082")

		assertEqual(t, ts("2027-01-09T00:00:00Z"), got.Due)
		assertEqual(t, []task.Readout(nil), got.Readouts)
	})

	t.Run("a deadline on a started card leaves its state showing", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.editStory(t, 114670, func(st map[string]any) { st["deadline"] = "2027-01-09T00:00:00Z" })
		sys.start(goodToken)

		got := sys.taskByKey("114670")

		assertEqual(t, []task.Readout{{Symbol: "circle.fill", Tone: task.ToneAccent, Text: "Doing", Alert: true}}, got.Readouts)
	})

	t.Run("a card in With Others shows it as a warning", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.editStory(t, 114670, func(st map[string]any) { st["workflow_state_id"] = 500149757 })
		sys.start(goodToken)

		got := sys.taskByKey("114670")

		assertEqual(t, []task.Readout{{Symbol: "circle.fill", Tone: task.ToneWarning, Text: "With Others", Alert: true}}, got.Readouts)
	})

	t.Run("a named waiting state replaces With Others", func(t *testing.T) {
		sys := newSystem(t, "Finish these ones")
		sys.api.editStory(t, 114670, func(st map[string]any) { st["workflow_state_id"] = 500149757 })
		sys.start(goodToken)

		tasks := sys.tasks()

		byKey := map[string]task.Tone{}
		for _, tk := range tasks {
			byKey[tk.Key] = tk.Readouts[0].Tone
		}
		assertEqual(t, task.ToneWarning, byKey["78618"])
		assertEqual(t, task.ToneAccent, byKey["114670"])
	})

	t.Run("created is when the card last moved, falling back to when it was created", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.editStory(t, 90167, func(st map[string]any) { st["moved_at"] = nil })
		sys.start(goodToken)

		tasks := sys.tasks()

		created := map[string]time.Time{}
		for _, tk := range tasks {
			created[tk.Key] = tk.Created
		}
		assertEqual(t, ts("2024-07-01T15:42:09Z"), created["90167"])
		assertEqual(t, ts("2025-06-16T10:39:05Z"), created["100712"])
	})

	t.Run("a card of an unknown type has no lead", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.editStory(t, 90167, func(st map[string]any) { st["story_type"] = "epic" })
		sys.start(goodToken)

		got := sys.taskByKey("90167")

		assertEqual(t, (*task.Status)(nil), got.Lead)
	})
}

func TestPlugin_OrdersCardsAcrossWorkflows(t *testing.T) {
	sys := newSystem(t)
	sys.api.editStory(t, 114670, func(st map[string]any) { st["workflow_state_id"] = 500149757 })
	sys.start(goodToken)

	got := keys(sys.tasks())

	assertEqual(t, []string{"78618", "105814", "114306", "114670", "120082", "118237", "119858", "119847", "100712", "90167"}, got)
}

func TestPlugin_KeepsWhatItLearnedFromShortcut(t *testing.T) {
	t.Run("it loads workflows and projects once while their ids stay known", func(t *testing.T) {
		sys := newSystem(t)
		sys.start(goodToken)
		sys.tasks()

		sys.s.Send("refresh")
		sys.api.waitForCalls(t, searchRoute, 2)

		assertEqual(t, 1, sys.api.callCount(workflowsRoute))
		assertEqual(t, 1, sys.api.callCount(projectsRoute))
		assertEqual(t, 1, sys.api.callCount(memberRoute))
	})

	t.Run("it loads them again after an hour", func(t *testing.T) {
		sys := newSystem(t)
		sys.start(goodToken)
		sys.tasks()

		sys.clock.advance(time.Hour)
		sys.s.Send("refresh")
		sys.api.waitForCalls(t, projectsRoute, 2)

		assertEqual(t, 2, sys.api.callCount(workflowsRoute))
		assertEqual(t, 2, sys.api.callCount(projectsRoute))
	})

	t.Run("a card in a project it has not seen loads them again and picks up the tag", func(t *testing.T) {
		sys := newSystem(t)
		sys.start(goodToken)
		sys.tasks()

		sys.api.edit(t, projectsRoute, func(items []map[string]any) []map[string]any {
			added := maps(items[0])
			added["id"], added["name"], added["abbreviation"], added["color"] = 777, "Newcomers", nil, "#123456"
			return append(items, added)
		})
		sys.api.editStory(t, 90167, func(st map[string]any) { st["project_id"] = 777 })
		sys.s.Send("refresh")

		got := sys.taskByKey("90167")

		assertEqual(t, 2, sys.api.callCount(projectsRoute))
		assertEqual(t, &task.Tag{Text: "Newcomers", Color: "#123456"}, got.Tag)
	})

	t.Run("a card in a project that stays unknown has no tag", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.editStory(t, 90167, func(st map[string]any) { st["project_id"] = 888 })
		sys.start(goodToken)

		got := sys.taskByKey("90167")

		assertEqual(t, (*task.Tag)(nil), got.Tag)
	})

	t.Run("a card in a state that stays unknown sorts last with no readout", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.editStory(t, 114670, func(st map[string]any) { st["workflow_state_id"] = 999 })
		sys.start(goodToken)

		tasks := sys.tasks()

		last := tasks[len(tasks)-1]
		assertEqual(t, "114670", last.Key)
		assertEqual(t, []task.Readout(nil), last.Readouts)
	})

	t.Run("it sends tasks again only when they change", func(t *testing.T) {
		sys := newSystem(t)
		sys.start(goodToken)
		sys.tasks()

		sys.s.Send("refresh")
		sys.api.waitForCalls(t, searchRoute, 2)
		sys.api.editStory(t, 90167, func(st map[string]any) { st["name"] = "Renamed" })
		sys.s.Send("refresh")

		got := sys.tasks()

		assertEqual(t, "Renamed", got[len(got)-1].Title)
	})
}

func TestPlugin_IgnoresWhitespaceAroundTheToken(t *testing.T) {
	sys := newSystem(t)
	sys.start(goodToken + "\n")

	assertEqual(t, 10, len(sys.tasks()))
}

func TestPlugin_SignsOut(t *testing.T) {
	t.Run("with no token", func(t *testing.T) {
		sys := newSystem(t)
		sys.start("")

		sys.s.Want("signed_out")
		assertEqual(t, 0, sys.api.callCount(memberRoute))
	})

	t.Run("when Shortcut rejects the token, and again with a good one it lists the cards", func(t *testing.T) {
		sys := newSystem(t)
		sys.start("wrong")

		sys.s.Want("signed_out")
		sys.s.SendSettings(map[string]string{"token": goodToken})

		assertEqual(t, 10, len(sys.tasks()))
	})

	t.Run("when the token stops working while it runs", func(t *testing.T) {
		sys := newSystem(t)
		sys.start(goodToken)
		sys.tasks()

		sys.api.answer(searchRoute, 401, `{"message":"Unauthorized"}`)
		sys.s.Send("refresh")

		sys.s.Want("signed_out")
	})

	t.Run("when it is rejected while loading workflows", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.answer(workflowsRoute, 401, `{}`)
		sys.start(goodToken)

		sys.s.Want("signed_out")
	})
}

func TestPlugin_KeepsItsLastTasksWhenAPollFails(t *testing.T) {
	failures := map[string]struct {
		route string
		fail  func(sys *system)
	}{
		"the search answers with an error": {searchRoute, func(sys *system) { sys.api.answer(searchRoute, 502, `{}`) }},
		"the search answers with something that is not JSON": {searchRoute, func(sys *system) {
			sys.api.answer(searchRoute, 200, `not json`)
		}},
		"workflows cannot be loaded": {workflowsRoute, func(sys *system) {
			sys.api.answer(workflowsRoute, 502, `{}`)
			sys.api.editStory(sys.t, 90167, func(st map[string]any) { st["workflow_state_id"] = 999 })
		}},
		"the connection drops": {searchRoute, func(sys *system) { sys.api.answer(searchRoute, dropConnection, "") }},
		"projects cannot be loaded": {projectsRoute, func(sys *system) {
			sys.api.answer(projectsRoute, 502, `{}`)
			sys.api.editStory(sys.t, 90167, func(st map[string]any) { st["project_id"] = 888 })
		}},
	}
	for name, tc := range failures {
		t.Run("when "+name, func(t *testing.T) {
			sys := newSystem(t)
			sys.start(goodToken)
			sys.tasks()

			before := sys.api.callCount(tc.route)
			tc.fail(sys)
			sys.s.Send("refresh")
			sys.api.waitForCalls(t, tc.route, before+1)
			sys.api.restore(t, searchRoute, "search")
			sys.api.restore(t, workflowsRoute, "workflows")
			sys.api.restore(t, projectsRoute, "projects")
			sys.api.editStory(t, 90167, func(st map[string]any) { st["name"] = "Back again" })
			sys.s.Send("refresh")

			got := sys.tasks()

			assertEqual(t, "Back again", got[len(got)-1].Title)
		})
	}

	t.Run("when the member cannot be found at first, it asks again", func(t *testing.T) {
		sys := newSystem(t)
		sys.api.answer(memberRoute, 502, `{}`)
		sys.start(goodToken)
		sys.api.waitForCalls(t, memberRoute, 1)

		sys.api.restore(t, memberRoute, "member")
		sys.s.Send("refresh")

		assertEqual(t, 10, len(sys.tasks()))
	})
}

func TestPlugin_RefreshBeforeItRunsIsDropped(t *testing.T) {
	sys := newSystem(t)
	sys.src.Refresh()
	sys.start(goodToken)

	assertEqual(t, 10, len(sys.tasks()))
	deadline := time.Now().Add(200 * time.Millisecond)
	for sys.api.callCount(searchRoute) < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	assertEqual(t, 1, sys.api.callCount(searchRoute))
	sys.s.Close()
	sys.s.WantExit(nil)
}

func maps(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
