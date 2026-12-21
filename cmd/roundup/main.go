package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/craigmjohnston/roundup/config"
	"github.com/craigmjohnston/roundup/external"
	"github.com/craigmjohnston/roundup/install"
	"github.com/craigmjohnston/roundup/task"
)

//go:embed close.svg
var closeSVG []byte

var closeIcon = ui.MustParseSVG(closeSVG)

const (
	iconSize      = 14
	leadSize      = 28
	tileIconSize  = 14
	badgeSize     = 15
	badgeIconSize = 11
	badgeOutset   = 3
)

type app struct {
	sources    []task.Source
	openURL    func(string) error
	closed     func()
	st         state
	tray       *mygo.Tray
	panel      *mygo.Window
	avatars    *avatarStore
	bitmaps    map[string]*ui.Bitmap
	icons      map[[2]string]*parsedIcon
	configHint string
	scroll     ui.ScrollState
	pops       map[string]*countPop
	trayShown  trayShown
	sortIndex  int
	// lastDrag is the previous frame's drag, read by the tiles drawn before the dragged one.
	drag     *tileDrag
	lastDrag *tileDrag
	offsets  map[string]*ui.Point
	settling map[string]bool
	slides   int
}

func main() {
	configPath := flag.String("config", "", "configuration file (default ~/.config/roundup/config.json)")
	flag.Parse()
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	a, err := newApp(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.SetName("Roundup")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func newApp(configPath string) (*app, error) {
	if configPath == "" {
		var err error
		if configPath, err = config.DefaultPath(); err != nil {
			return nil, err
		}
	}
	cfg, _, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}
	a := &app{openURL: mygo.Shell.OpenExternal, configHint: configHint(configPath)}
	a.useSources(buildSources(cfg)...)
	a.useAvatars()
	path, err := dismissalsPath()
	if err != nil {
		log.Print("dismissals: ", err)
		return a, nil
	}
	a.useDismissals(path)
	hiddenPath, err := hiddenTabsPath()
	if err != nil {
		log.Print("hidden tabs: ", err)
		return a, nil
	}
	a.useHiddenTabs(hiddenPath)
	return a, nil
}

// buildSources starts the configured programs together, so startup takes as long as the slowest hello.
// A program that fails to start is logged and left out; the rest keep their configured order.
// A package source is installed with go install first, inside its own concurrent open.
func buildSources(cfg config.Config) []task.Source {
	installer := sync.OnceValues(func() (*install.Installer, error) {
		dir, err := install.DefaultDir()
		if err != nil {
			return nil, err
		}
		return install.New(dir), nil
	})
	return openSources(cfg.Sources, func(src config.Source) (task.Source, error) {
		command := src.Command
		if src.Package != "" {
			inst, err := installer()
			if err != nil {
				return nil, err
			}
			ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
			bin, err := inst.Resolve(ctx, src.Package)
			cancel()
			if err != nil {
				return nil, err
			}
			command = append([]string{bin}, src.Args...)
		}
		return external.Open(context.Background(), command)
	})
}

// installTimeout bounds a go install, which can stall on the network and holds up startup.
const installTimeout = 5 * time.Minute

func openSources(configured []config.Source, open func(src config.Source) (task.Source, error)) []task.Source {
	opened := make([]task.Source, len(configured))
	var wg sync.WaitGroup
	for i, ext := range configured {
		wg.Go(func() {
			src, err := open(ext)
			if err != nil {
				log.Printf("source %s: %v", ext.Name(), err)
				return
			}
			opened[i] = src
		})
	}
	wg.Wait()
	var sources []task.Source
	for _, src := range opened {
		if src != nil {
			sources = append(sources, src)
		}
	}
	return sources
}

// configHint is the line shown when no sources are configured.
func configHint(path string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+string(filepath.Separator)) {
		path = "~" + path[len(home):]
	}
	return "Add sources in " + path + "."
}

func (a *app) useSources(sources ...task.Source) {
	a.sources = sources
	a.st.noSources = len(sources) == 0
	for _, src := range sources {
		a.st.AddSource(src.Info())
		_, a.st.source(src.Info().ID).canSignIn = src.(task.SignIn)
	}
}

func (a *app) useAvatars() {
	dir, err := defaultAvatarDir()
	if err != nil {
		log.Print("avatars: ", err)
	}
	a.avatars = newAvatarStore(defaultAvatarClient(), dir, func() { mygo.RunOnMain(a.refresh) })
}

func (a *app) useDismissals(path string) {
	a.st.dismissedPath = path
	a.st.dismissed = loadDismissals(path)
}

func (a *app) useHiddenTabs(path string) {
	a.st.hiddenTabsPath = path
	a.st.hiddenTabs = loadHiddenTabs(path)
	a.st.tabOrder = loadTabOrder(path)
	a.st.rebuild()
}

func (a *app) ready() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{
		Icon:           trayIcon(),
		IconIsTemplate: true,
		ToolTip:        "Roundup",
	})
	if err != nil {
		log.Fatal("tray: ", err)
	}
	a.tray.OnClick(a.toggle)
	a.tray.OnAppearanceChange(a.updateTray)
	a.tray.OnRightClick(func() {
		a.closePanel()
		a.tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleQuit}}))
		defer a.tray.SetMenu(nil)
		a.tray.PopUpMenu()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
	mygo.Power.OnResume(func() { refreshSources(a.sources) })

	if len(a.sources) > 0 {
		go a.spinUntilLoaded()
	}
	for _, src := range a.sources {
		go a.runSource(src)
	}
}

// spinUntilLoaded animates the tray icon until a source has answered, with tasks or a signed-out session.
func (a *app) spinUntilLoaded() {
	frames := spinnerFrames()
	tick := time.NewTicker(90 * time.Millisecond)
	defer tick.Stop()
	for i := 0; ; i++ {
		done := false
		mygo.RunOnMain(func() {
			done = a.st.loadedAny() || len(a.st.SignedOutIDs()) > 0
			if done {
				a.updateTray()
				return
			}
			if err := a.tray.SetIcon(frames[i%len(frames)], true); err != nil {
				log.Print("tray icon: ", err)
			}
		})
		if done {
			return
		}
		<-tick.C
	}
}

func (a *app) runSource(src task.Source) {
	name := src.Info().ID
	err := src.Run(context.Background(), func(tasks []task.Task) {
		mygo.RunOnMain(func() {
			if err := a.st.Snapshot(name, tasks); err != nil {
				log.Print("dismissals: ", err)
			}
			a.refresh()
		})
	})
	switch {
	case errors.Is(err, task.ErrSignedOut):
		mygo.RunOnMain(func() {
			a.st.SignedOut(name)
			a.refresh()
		})
	case err != nil:
		log.Print("source: ", err)
	}
}

func (a *app) signIn(src task.Source, signer task.SignIn) {
	name := src.Info().ID
	if a.st.source(name).signingIn {
		return
	}
	a.st.SignInStarted(name)
	a.refresh()
	go func() {
		err := signer.SignIn(context.Background())
		mygo.RunOnMain(func() {
			if err != nil {
				a.st.SignInFailed(name, err)
			} else {
				a.st.SignedIn(name)
				go a.runSource(src)
			}
			a.refresh()
		})
	}()
}

func (a *app) refresh() {
	a.updateTray()
	if a.panel != nil {
		a.panel.Invalidate()
	}
}

// updateTray redraws the menu bar readout when what it shows, the menu bar's appearance, or the display it sits on has changed.
func (a *app) updateTray() {
	if a.tray == nil || !(a.st.loadedAny() || len(a.st.SignedOutIDs()) > 0) {
		return
	}
	bounds := a.tray.Bounds()
	scale := float32(mygo.Screen.PrimaryDisplay().ScaleFactor)
	if bounds.Width > 0 {
		scale = float32(mygo.Screen.DisplayMatching(bounds).ScaleFactor)
	}
	if scale <= 0 {
		scale = 2
	}
	shown := trayShown{readout: a.st.Readout(), dark: a.tray.Dark(), height: readoutHeightFor(bounds.Height), scale: scale}
	if shown == a.trayShown {
		return
	}
	icon, highlighted, err := readoutIcons(shown.readout, shown.dark, shown.height, shown.scale)
	if err == nil {
		err = a.tray.SetIcon(icon, false)
	}
	if err == nil {
		err = a.tray.SetHighlightedIcon(highlighted)
	}
	if err != nil {
		log.Print("tray icon: ", err)
		return
	}
	a.trayShown = shown
}

type trayShown struct {
	readout readout
	dark    bool
	height  int
	scale   float32
}

func (a *app) closePanel() {
	if a.closed != nil {
		a.closed()
	}
	if a.panel != nil {
		a.panel.Close()
	}
}

func (a *app) open(tk task.Task) {
	if err := a.openURL(tk.URL); err != nil {
		log.Print(err)
	}
	a.closePanel()
}

func (a *app) dismiss(tk task.Task) {
	if err := a.st.Dismiss(tk); err != nil {
		log.Print("dismissals: ", err)
	}
	for _, src := range a.sources {
		if d, ok := src.(task.Dismisser); ok && src.Info().ID == tk.Source {
			d.Dismiss(tk.Tab, tk.Key)
		}
	}
	a.refresh()
}

func (a *app) toggle() {
	if a.panel != nil {
		a.closePanel()
		return
	}
	a.pops = nil
	a.panel = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:         a.tray,
		Placement:    mygo.PlacementBottom,
		Gap:          6,
		Width:        flyoutWidth,
		Height:       flyoutHeight,
		Focusable:    true,
		Shadow:       true,
		CornerRadius: 12,
		Content:      ui.View(a.view),
	})
	a.panel.OnClosed(func() { a.panel = nil })
	refreshSources(a.sources)
}

func (a *app) view(c *ui.Context) {
	t := c.Theme()
	pal := paletteOf(t)
	c.Root().Background(ui.Transparent)
	height := a.st.mainHeight()
	ui.Column(c).Fill().Background(pal.panel).Children(func() {
		a.strip(c, pal)
		a.line(c, pal)
		for _, src := range a.sources {
			if a.st.source(src.Info().ID).signedOut {
				a.signedOutNotice(c, src)
				a.line(c, pal)
			}
		}
		switch a.st.Mode() {
		case modeList:
			a.body(c, pal, height)
		case modeNoSources:
			a.notice(c, height, a.configHint)
		case modeEmpty:
			a.notice(c, height, "No tasks")
		default:
			a.notice(c, height, loadingTitle)
		}
		a.line(c, pal)
		a.footer(c, pal)
	})
}

// notice fills the body with one muted line, centred.
func (a *app) notice(c *ui.Context, height float32, text string) {
	t := c.Theme()
	ui.Column(c).Height(height).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).Padding(0, 24).Children(func() {
		ui.Text(c, text).FontSize(13).TextColor(t.TextMuted).TextAlign(ui.Center)
	})
}

func (a *app) signedOutNotice(c *ui.Context, src task.Source) {
	t := c.Theme()
	info := src.Info()
	ss := a.st.source(info.ID)
	signer, canSignIn := src.(task.SignIn)
	ui.Column(c).Height(a.st.noticeHeight(info.ID)).Shrink(0).Padding(8, 14).Gap(4).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			a.sourceIcon(c, info.ID, iconSize)
			ui.Text(c, info.Name+" is signed out").FontSize(13).Grow(1).SingleLine()
			if !canSignIn {
				return
			}
			label := "Sign in"
			if ss.signingIn {
				label = "Signing in…"
			}
			ui.Button(c.Key("signin-"+info.ID), label).Disabled(ss.signingIn).OnClick(func() { a.signIn(src, signer) })
		})
		if ss.signInErr != "" {
			ui.Text(c, ss.signInErr).FontSize(12).TextColor(t.TextMuted).SingleLine()
		}
	})
}

// leading draws a row's 28-point round lead: the person's photo with the source badge, or the source on a tile.
func (a *app) leading(c *ui.Context, tk task.Task, pal palette, rowBackground ui.Color) {
	t := c.Theme()
	if tk.Person == "" {
		ui.Row(c).Size(leadSize, leadSize).Radius(leadSize / 2).Background(t.SurfaceHover).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			a.sourceIcon(c, tk.Source, tileIconSize)
		})
		return
	}
	ui.Box(c).Size(leadSize, leadSize).Children(func() {
		ui.Avatar(c, tk.Person, a.photo(tk.AvatarURL)).Size(leadSize, leadSize)
		a.cornerBadge(c, tk, pal, rowBackground)
	})
}

// photo returns the decoded profile photo, or nil while it is loading or when it cannot be shown.
func (a *app) photo(avatarURL string) *ui.Bitmap {
	if bmp, ok := a.bitmaps[avatarURL]; ok {
		return bmp
	}
	data := a.avatars.Get(avatarURL)
	if data == nil {
		return nil
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		bmp = nil
	}
	if a.bitmaps == nil {
		a.bitmaps = map[string]*ui.Bitmap{}
	}
	a.bitmaps[avatarURL] = bmp
	return bmp
}

func trayIcon() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{A: 255}
	for y := range 32 {
		for x := range 32 {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			d := dx*dx + dy*dy
			if d < 13*13 && d > 10*10 || y >= 14 && y <= 17 && x >= 9 && x <= 22 {
				img.Set(x, y, ink)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
