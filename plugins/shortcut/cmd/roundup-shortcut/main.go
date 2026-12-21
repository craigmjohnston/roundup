// Command roundup-shortcut is a Shortcut source, as a program that speaks the protocol in PROTOCOL.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/craigmjohnston/roundup/plugins/shortcut"
	"github.com/craigmjohnston/roundup/protocol"
)

var newSource = shortcut.New

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("roundup-shortcut", flag.ContinueOnError)
	var waiting []string
	flags.Func("waiting-state", "a started workflow state shown as waiting on others; repeat for several, defaults to \"With Others\"", func(name string) error {
		waiting = append(waiting, name)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: roundup-shortcut [-waiting-state name]...")
	}
	return protocol.ServeSource(ctx, in, out, newSource(waiting...))
}
