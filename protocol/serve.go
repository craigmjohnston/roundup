package protocol

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/craigmjohnston/roundup/task"
)

// Hooks are the parts of a plugin that are optional.
type Hooks struct {
	// Refresh polls now. When nil, refresh requests are ignored.
	Refresh func()
	// SignIn signs in, and may open a browser. When set, the hello offers sign-in.
	SignIn func(ctx context.Context) error
	// Dismiss is told the tab and key of each task the person dismisses. When nil, dismissals are ignored.
	Dismiss func(tab, key string)
	// Configure receives the values of each settings message.
	Configure func(values map[string]string)
}

// Serve speaks the protocol on in and out for one source until in closes or ctx ends, and then returns nil.
// run supplies snapshots as the source's complete task list. When it returns task.ErrSignedOut, Serve tells the app, and runs it again after Hooks.SignIn succeeds.
// Any other error from run ends Serve with that error.
func Serve(ctx context.Context, in io.Reader, out io.Writer, info task.Info, run func(ctx context.Context, update func([]task.Task)) error, hooks Hooks) error {
	ctx, cancel := context.WithCancel(ctx)
	w := &writer{enc: json.NewEncoder(out)}
	if err := w.send(NewHello(info, hooks.SignIn != nil)); err != nil {
		cancel()
		return err
	}

	var wg sync.WaitGroup
	finish := func(err error) error {
		cancel()
		wg.Wait()
		return err
	}
	requests := readRequests(ctx, in)
	runDone := make(chan error, 1)
	signInDone := make(chan error, 1)
	running, signingIn, restarting := false, false, false
	var stopRun context.CancelFunc
	startRun := func() {
		var runCtx context.Context
		runCtx, stopRun = context.WithCancel(ctx)
		running = true
		wg.Go(func() { runDone <- run(runCtx, w.tasks) })
	}
	configurable := len(info.Settings) > 0
	if !configurable {
		startRun()
	}

	for {
		select {
		case <-ctx.Done():
			return finish(nil)
		case req, ok := <-requests:
			if !ok {
				return finish(nil)
			}
			switch typ := req.Type; {
			case typ == "refresh" && hooks.Refresh != nil:
				hooks.Refresh()
			case typ == "dismiss" && hooks.Dismiss != nil && req.Key != "":
				hooks.Dismiss(req.Tab, req.Key)
			case typ == "sign_in" && hooks.SignIn != nil && !running && !signingIn:
				signingIn = true
				wg.Go(func() { signInDone <- hooks.SignIn(ctx) })
			case typ == "settings" && configurable:
				if hooks.Configure != nil {
					hooks.Configure(req.Values)
				}
				switch {
				case running:
					restarting = true
					stopRun()
				case !signingIn:
					startRun()
				}
			}
		case err := <-runDone:
			running = false
			switch {
			case ctx.Err() != nil:
				return finish(nil)
			case restarting:
				restarting = false
				startRun()
			case errors.Is(err, task.ErrSignedOut) && (hooks.SignIn != nil || configurable):
				if err := w.send(map[string]string{"type": "signed_out"}); err != nil {
					return finish(err)
				}
			case err != nil:
				return finish(err)
			default:
				return finish(nil)
			}
		case err := <-signInDone:
			signingIn = false
			if err != nil {
				if err := w.send(map[string]string{"type": "sign_in_failed", "error": err.Error()}); err != nil {
					return finish(err)
				}
				continue
			}
			if err := w.send(map[string]string{"type": "signed_in"}); err != nil {
				return finish(err)
			}
			startRun()
		}
	}
}

// ServeSource serves src, offering refresh, sign-in, dismissal and settings when src implements them.
func ServeSource(ctx context.Context, in io.Reader, out io.Writer, src task.Source) error {
	var hooks Hooks
	if r, ok := src.(task.Refresher); ok {
		hooks.Refresh = r.Refresh
	}
	if s, ok := src.(task.SignIn); ok {
		hooks.SignIn = s.SignIn
	}
	if d, ok := src.(task.Dismisser); ok {
		hooks.Dismiss = d.Dismiss
	}
	if c, ok := src.(task.Configurer); ok {
		hooks.Configure = c.Configure
	}
	return Serve(ctx, in, out, src.Info(), src.Run, hooks)
}

type writer struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func (w *writer) send(msg any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.enc.Encode(msg); err != nil {
		return fmt.Errorf("writing to the app: %w", err)
	}
	return nil
}

func (w *writer) tasks(tasks []task.Task) {
	if tasks == nil {
		tasks = []task.Task{}
	}
	_ = w.send(struct {
		Type  string      `json:"type"`
		Tasks []task.Task `json:"tasks"`
	}{"tasks", tasks})
}

type request struct {
	Type   string            `json:"type"`
	Tab    string            `json:"tab"`
	Key    string            `json:"key"`
	Values map[string]string `json:"values"`
}

// readRequests delivers each request line from the app, and closes the channel when in ends.
func readRequests(ctx context.Context, in io.Reader) <-chan request {
	out := make(chan request)
	go func() {
		defer close(out)
		r := bufio.NewReader(in)
		for {
			line, err := r.ReadBytes('\n')
			var req request
			if json.Unmarshal(line, &req) == nil && req.Type != "" {
				select {
				case out <- req:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return out
}
