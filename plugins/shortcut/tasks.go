package shortcut

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/craigmjohnston/roundup/task"
)

type workflowStateInfo struct {
	name     string
	typ      string
	position int
}

// metadata is what stories refer to by id: their workflow states and projects.
type metadata struct {
	states   map[int64]workflowStateInfo
	projects map[int64]project
}

func newMetadata(workflows []workflow, projects []project) metadata {
	m := metadata{states: map[int64]workflowStateInfo{}, projects: map[int64]project{}}
	for _, w := range workflows {
		for _, st := range w.States {
			m.states[st.ID] = workflowStateInfo{name: st.Name, typ: st.Type, position: st.Position}
		}
	}
	for _, p := range projects {
		m.projects[p.ID] = p
	}
	return m
}

func (m metadata) knows(st story) bool {
	_, state := m.states[st.WorkflowStateID]
	if st.ProjectID == nil {
		return state
	}
	_, proj := m.projects[*st.ProjectID]
	return state && proj
}

// rank groups cards as Doing, then waiting, then unstarted; positions only order cards within one workflow.
func (m metadata) rank(st story, waiting []string) (group, position int) {
	state := m.states[st.WorkflowStateID]
	switch {
	case state.typ != "started":
		return 2, -state.position
	case isWaiting(state.name, waiting):
		return 1, state.position
	}
	return 0, state.position
}

func buildTasks(stories []story, m metadata, waiting []string) []task.Task {
	stories = slices.Clone(stories)
	slices.SortFunc(stories, func(a, b story) int {
		groupA, positionA := m.rank(a, waiting)
		groupB, positionB := m.rank(b, waiting)
		return cmp.Or(
			cmp.Compare(groupA, groupB),
			cmp.Compare(positionA, positionB),
			b.UpdatedAt.Compare(a.UpdatedAt),
			cmp.Compare(a.ID, b.ID),
		)
	})
	tasks := make([]task.Task, 0, len(stories))
	for _, st := range stories {
		tasks = append(tasks, storyTask(st, m, waiting))
	}
	return tasks
}

func storyTask(st story, m metadata, waiting []string) task.Task {
	state := m.states[st.WorkflowStateID]
	tk := task.Task{
		Key:     strconv.FormatInt(st.ID, 10),
		Source:  sourceID,
		Title:   st.Name,
		URL:     st.AppURL,
		Detail:  "sc-" + strconv.FormatInt(st.ID, 10),
		Created: st.CreatedAt,
		Lead:    storyLead(st.StoryType),
	}
	if st.MovedAt != nil {
		tk.Created = *st.MovedAt
	}
	if st.ProjectID != nil {
		if p, ok := m.projects[*st.ProjectID]; ok {
			tk.Tag = &task.Tag{Text: cmp.Or(p.Abbreviation, p.Name), Color: p.Color}
		}
	}
	switch {
	case state.typ == "started":
		tone := task.ToneAccent
		if isWaiting(state.name, waiting) {
			tone = task.ToneWarning
		}
		tk.Readouts = []task.Readout{{Symbol: "circle.fill", Tone: tone, Text: state.name, Alert: true}}
	case st.Deadline != nil:
		tk.Due = *st.Deadline
	case state.name != "":
		tk.Readouts = []task.Readout{{Tone: task.ToneNeutral, Text: state.name}}
	}
	return tk
}

func isWaiting(stateName string, waiting []string) bool {
	return slices.ContainsFunc(waiting, func(w string) bool { return strings.EqualFold(w, stateName) })
}

func storyLead(storyType string) *task.Status {
	switch storyType {
	case "feature":
		return &task.Status{Symbol: "plus", Tone: task.ToneWarning}
	case "bug":
		return &task.Status{Symbol: "ladybug", Tone: task.ToneDanger}
	case "chore":
		return &task.Status{Symbol: "wrench.adjustable", Tone: task.ToneNeutral}
	}
	return nil
}
