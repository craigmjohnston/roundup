package main

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/craigmjohnston/roundup/task"
)

func layoutState(mainTasks, extraTasks int) *state {
	s := &state{}
	s.AddSource(testInfo)
	tasks := manyItems("main", mainTasks, "")
	tasks = append(tasks, manyItems("extra", extraTasks, tabExtra)...)
	s.Snapshot("test", tasks)
	return s
}

const chrome = stripHeight + 2*dividerHeight + footerHeight

func TestLayout(t *testing.T) {
	t.Run("the body takes the height the strip and footer leave", func(t *testing.T) {
		assertNear(t, "main", flyoutHeight-chrome, layoutState(2, 5).mainHeight())
	})

	t.Run("a sign-in notice takes its height from the body", func(t *testing.T) {
		s := layoutState(2, 5)
		s.SignedOut("test")

		assertNear(t, "main", flyoutHeight-chrome-s.noticeHeight("test")-dividerHeight, s.mainHeight())
	})
}

func TestLayoutMatchesTheRenderedPanel(t *testing.T) {
	a := &app{}
	a.useDismissals(filepath.Join(t.TempDir(), "dismissed.json"))
	a.st.AddSource(testInfo)
	tasks := manyItems("main", 2, "")
	tasks = append(tasks, task.Task{Source: "test", Key: "extra", Title: "the extra row", Detail: "extra detail", Tab: tabExtra, Created: day(1)})
	a.st.Snapshot("test", tasks)
	tt := ui.NewTesterWith(a.view, flyoutWidth, flyoutHeight, ui.TesterOptions{})
	tt.Frame()
	const bodyTop = stripHeight + dividerHeight + bodyPadTop

	assertCentre(t, tt, tabMain, bodyTop+headingHeight/2)
	assertCentre(t, tt, "main task 0", bodyTop+headingHeight+rowHeight/2-8)
	assertCentre(t, tt, tabExtra, bodyTop+headingHeight+2*rowHeight+headingHeight/2)
	assertCentre(t, tt, "extra detail", bodyTop+2*headingHeight+2*rowHeight+rowHeight/2+9)
	assertCentre(t, tt, "Updated just now", flyoutHeight-footerHeight/2)

	for name, tc := range map[string]struct {
		signIn bool
		fail   bool
	}{
		"signed out without a Sign in button": {},
		"signed out with a Sign in button":    {signIn: true},
		"signed out with a failed sign in":    {signIn: true, fail: true},
	} {
		t.Run(name, func(t *testing.T) {
			info := infoSource{task.Info{ID: "source-a", Name: "Acme"}}
			var src task.Source = info
			if tc.signIn {
				src = signInSource{infoSource: info, signIn: func(context.Context) error { return nil }}
			}
			a := &app{}
			a.useSources(src, infoSource{task.Info{ID: "source-b", Name: "Beta"}})
			a.st.SignedOut("source-a")
			a.st.Snapshot("source-b", []task.Task{{Source: "source-b", Key: "k", Title: "a task"}})
			if tc.fail {
				a.st.SignInFailed("source-a", errors.New("chrome closed"))
			}
			tt := ui.NewTesterWith(a.view, flyoutWidth, flyoutHeight, ui.TesterOptions{})
			tt.Frame()

			assertCentre(t, tt, "Updated just now", flyoutHeight-footerHeight/2)
			noticeBottom := float32(stripHeight+dividerHeight) + a.st.noticeHeight("source-a")
			if tc.signIn {
				if b, ok := tt.Access("Sign in"); !ok || b.Bounds.Y+b.Bounds.H+8 > noticeBottom+1.5 {
					t.Errorf("Sign in button bottom %v, notice bottom %v", b.Bounds.Y+b.Bounds.H, noticeBottom)
				}
			}
			if tc.fail {
				if b, ok := tt.Find("chrome closed"); !ok || b.Y+b.H+8 > noticeBottom+1.5 {
					t.Errorf("failure text bottom %v, notice bottom %v", b.Y+b.H, noticeBottom)
				}
			}
		})
	}
}

func assertCentre(t *testing.T, tt *ui.Tester, text string, want float32) {
	t.Helper()
	box, ok := tt.Find(text)
	if heading, isHeading := tt.AccessByRole(ui.RoleDisclosure, text); isHeading {
		box, ok = heading.Bounds, true
	}
	if !ok {
		t.Fatalf("%q not found; texts: %q", text, tt.Texts())
	}
	assertNear(t, text+" centre", want, box.Y+box.H/2)
}

func assertNear(t *testing.T, what string, want, got float32) {
	t.Helper()
	if math.Abs(float64(want-got)) > 1.5 {
		t.Errorf("%s: want %v, got %v", what, want, got)
	}
}
