package main

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/craigmjohnston/roundup/plugins/shortcut"
)

func TestRun_ServesTheSource(t *testing.T) {
	var out bytes.Buffer
	var waiting []string
	newSource = func(names ...string) *shortcut.Source {
		waiting = names
		return shortcut.New(names...)
	}
	t.Cleanup(func() { newSource = shortcut.New })

	err := run(context.Background(), []string{"-waiting-state", "Blocked", "-waiting-state", "With CS"}, strings.NewReader(""), &out)

	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"type":"hello"`) {
		t.Errorf("want a hello, got %q", out.String())
	}
	if !slices.Equal(waiting, []string{"Blocked", "With CS"}) {
		t.Errorf("want the waiting states Blocked and With CS, got %q", waiting)
	}
}

func TestRun_RejectsBadArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "when there is an argument", args: []string{"cards"}, want: "usage"},
		{name: "when a flag is unknown", args: []string{"-nope"}, want: "flag provided but not defined"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := run(context.Background(), tc.args, strings.NewReader(""), io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want an error containing %q, got %v", tc.want, err)
			}
		})
	}
}
