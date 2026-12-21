package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
)

var foldMotion = ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.CubicBezier(0.2, 0.8, 0.2, 1)}

// body lists the shown tabs' rows: under a foldout per tab while more than one shown tab has tasks, and bare otherwise.
func (a *app) body(c *ui.Context, pal palette, height float32) {
	headed := a.st.Headed()
	ui.Scroll(c).TrackScroll(&a.scroll).Height(height).Shrink(0).Children(func() {
		ui.Column(c).Padding(bodyPadTop, 6, bodyPadBottom).Children(func() {
			for _, tb := range a.st.listedTabs() {
				if !headed {
					a.rows(c, pal, tb)
					continue
				}
				a.foldout(c, pal, tb)
			}
		})
	})
}

func (a *app) foldout(c *ui.Context, pal palette, tb tab) {
	t := c.Theme()
	open := !a.st.Folded(tb.ID)
	head := ui.ButtonBase(c.Key("fold-" + tb.ID)).Role(ui.RoleDisclosure).Expanded(open).Label(tb.Name)
	progress := head.AnimateTo("open", b2f(open), foldMotion)
	if head.Clicked() {
		a.st.ToggleFold(tb.ID)
		a.refresh()
	}
	head.Height(headingHeight).Shrink(0).Padding(0, 8).Gap(6).Radius(8).Justify(ui.Start).AlignItems(ui.Center)
	if head.Hovered() {
		head.Background(pal.hover)
	}
	head.Children(func() {
		sfsymbols.Symbol(c, "chevron.right").Size(10).Color(t.TextMuted).Weight(sfsymbols.Bold).Transform(ui.Rotation(90 * progress))
		ui.Text(c, tb.Name).FontSize(12).FontWeight(600).SingleLine()
		ui.Text(c, strconv.Itoa(len(tb.Tasks))).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(t.TextMuted).SingleLine()
	})
	if progress == 0 {
		return
	}
	fold := ui.Column(c).Shrink(0)
	if progress < 1 {
		fold.Opacity(progress)
		fold.ClipY().Height(progress * float32(len(tb.Tasks)) * rowHeight)
	}
	fold.Children(func() { a.rows(c, pal, tb) })
}

func (a *app) rows(c *ui.Context, pal palette, tb tab) {
	for _, tk := range tb.Tasks {
		a.taskRow(c.Key([3]string{tb.ID, tk.Source, tk.Key}), pal, tk)
	}
}

// footer says when the tasks last came in, or how many tabs are shown when some are hidden, beside the refresh button.
func (a *app) footer(c *ui.Context, pal palette) {
	t := c.Theme()
	ui.Row(c).Height(footerHeight).Shrink(0).Padding(6, 8, 6, 14).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
			tabs := a.st.Tabs()
			if shown := a.st.shownTabs(); shown < len(tabs) {
				ui.Text(c, fmt.Sprintf("Showing %d of %d sources.", shown, len(tabs))).FontSize(12).TextColor(t.TextMuted).SingleLine()
				link := ui.ButtonBase(c.Key("show-all")).Role(ui.RoleLink)
				link.Children(func() { ui.Text(c, "Show all").FontSize(12).TextColor(t.Accent).SingleLine() })
				if link.Clicked() {
					a.showAllTabs()
				}
				return
			}
			if a.st.updated.IsZero() {
				return
			}
			ui.Text(c, updatedLabel(c.Now().Sub(a.st.updated))).FontSize(12).TextColor(t.TextMuted).SingleLine()
		})
		if len(a.sources) == 0 {
			return
		}
		if len(a.sourcesWithSettings()) > 0 {
			settings := ui.ButtonBase(c.Key("settings")).Size(iconButtonSize, iconButtonSize).Shrink(0).Radius(8).Label("Settings").Tooltip("Settings")
			if settings.Hovered() {
				settings.Background(pal.hover)
			}
			settings.Children(func() {
				sfsymbols.Symbol(c, "gearshape").Size(13).Color(t.TextMuted).Weight(sfsymbols.Medium)
			})
			if settings.Clicked() {
				a.openSettings()
			}
		}
		refresh := ui.ButtonBase(c.Key("refresh")).Size(iconButtonSize, iconButtonSize).Shrink(0).Radius(8).Label("Refresh").Tooltip("Refresh")
		if refresh.Hovered() {
			refresh.Background(pal.hover)
		}
		refresh.Children(func() {
			sfsymbols.Symbol(c, "arrow.clockwise").Size(13).Color(t.TextMuted).Weight(sfsymbols.Medium)
		})
		if refresh.Clicked() {
			refreshSources(a.sources)
		}
	})
}

// updatedLabel says how long ago the tasks came in, to the minute.
func updatedLabel(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "Updated just now"
	case d < time.Hour:
		return "Updated " + plural(int(d/time.Minute), "minute") + " ago"
	case d < 24*time.Hour:
		return "Updated " + plural(int(d/time.Hour), "hour") + " ago"
	}
	return "Updated " + plural(int(d/(24*time.Hour)), "day") + " ago"
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

func (a *app) line(c *ui.Context, pal palette) {
	ui.Row(c).Height(dividerHeight).Shrink(0).Background(pal.line)
}
