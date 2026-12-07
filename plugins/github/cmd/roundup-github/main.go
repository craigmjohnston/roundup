// Command roundup-github is a GitHub source, as a program that speaks the protocol in PROTOCOL.md.
// It runs the source named by its argument: reviews or authored.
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
	"time"

	"github.com/craigmjohnston/roundup/plugins/github"
	"github.com/craigmjohnston/roundup/protocol"
	"github.com/craigmjohnston/roundup/task"
)

// avatarTimeout keeps the avatar lookup inside the app's wait for the hello.
const avatarTimeout = 5 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("roundup-github", flag.ContinueOnError)
	var botLogins []string
	flags.Func("bot-login", "an account that acts for automation but appears as an ordinary user; repeat for several", func(login string) error {
		botLogins = append(botLogins, login)
		return nil
	})
	var excludePrefixes []string
	flags.Func("exclude-branch-prefix", "hide pull requests whose head branch starts with this; repeat for several", func(prefix string) error {
		excludePrefixes = append(excludePrefixes, prefix)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: roundup-github [-bot-login login]... [-exclude-branch-prefix prefix]... reviews|authored")
	}
	var src task.Source
	switch name := flags.Arg(0); name {
	case "reviews":
		reviews := github.NewReviews()
		reviews.BotLogins = botLogins
		reviews.ExcludeBranchPrefixes = excludePrefixes
		src = reviews
	case "authored":
		authored := github.NewAuthored()
		authored.BotLogins = botLogins
		authored.ExcludeBranchPrefixes = excludePrefixes
		loadCtx, cancel := context.WithTimeout(ctx, avatarTimeout)
		if err := authored.LoadAvatar(loadCtx); err != nil {
			log.Print(err)
		}
		cancel()
		src = authored
	default:
		return fmt.Errorf("unknown source %q; want reviews or authored", name)
	}
	return protocol.ServeSource(ctx, in, out, src)
}
