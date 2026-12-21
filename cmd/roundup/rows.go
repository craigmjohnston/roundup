package main

import (
	"slices"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"

	"github.com/craigmjohnston/roundup/task"
)

const (
	readoutGap          = 10
	customBadgeSize     = 17
	customBadgeIconSize = 13
	customBadgeOutset   = 4
	dismissInset        = 6
	dismissPadding      = 4
	tagDotSize          = 7
	tagMaxWidth         = 84
	tagGap              = 4
	tagMarginEnd        = 7
	tagShrink           = 8
	tagMinWidth         = tagDotSize + tagGap + 18
)

func (a *app) taskRow(c *ui.Context, pal palette, tk task.Task) {
	t := c.Theme()
	row := ui.Row(c).Height(rowHeight).Shrink(0).Padding(0, 8).Gap(10).Radius(9).AlignItems(ui.Center)
	hovered := row.Hovered()
	bg := ui.Transparent
	if hovered {
		bg = pal.hover.Over(pal.panel)
		row.Background(bg)
	}
	row.Children(func() {
		a.lead(c, tk, pal, bg)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			title, placeholder := rowTitle(tk)
			text := ui.Text(c, title).FontSize(13)
			if placeholder {
				text = text.TextColor(t.TextMuted)
			}
			text.SingleLine()
			ui.Row(c).AlignItems(ui.Center).Children(func() { a.detailLine(c, tk) })
		})
		if hovered {
			ui.Row(c).Absolute().Top(4).Right(dismissInset).Padding(0, 0, 0, dismissPadding).Background(bg).AlignItems(ui.Center).Children(func() {
				ui.Button(c.Key("dismiss"), "").Label(dismissLabel(tk)).Size(20, 20).Padding(0).Children(func() {
					if tk.Completes {
						sfsymbols.Symbol(c, "checkmark.circle").Size(15)
						return
					}
					ui.Icon(c, closeIcon).Size(10, 10)
				}).OnClick(func() { a.dismiss(tk) })
			})
		}
	})
	if row.Clicked() {
		a.open(tk)
	}
}

func dismissLabel(tk task.Task) string {
	if tk.Completes {
		return "Mark complete"
	}
	return "Dismiss"
}

func muted(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine()
}

func statusCircle(c *ui.Context, st task.Status) {
	t := c.Theme()
	col := toneColor(t, st.Tone)
	bg := col.Alpha(0.16)
	if st.Tone == task.ToneNeutral || st.Tone == "" {
		bg = t.SurfaceHover
	}
	g := styleOf(st.Symbol).lead
	ui.Row(c).Size(leadSize, leadSize).Radius(leadSize / 2).Background(bg).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		sfsymbols.Symbol(c, st.Symbol).Size(g.size).Color(col).Weight(g.weight)
	})
}

// lead draws a row's 28-point round lead: its status circle, or the person's photo, or the source on a tile.
func (a *app) lead(c *ui.Context, tk task.Task, pal palette, rowBackground ui.Color) {
	if tk.Lead == nil {
		a.leading(c, tk, pal, rowBackground)
		return
	}
	ui.Box(c).Size(leadSize, leadSize).Children(func() {
		statusCircle(c, *tk.Lead)
		a.cornerBadge(c, tk, pal, rowBackground)
	})
}

// cornerBadge draws the small mark on a lead's lower-right corner: the task's badge icon, or else its source's.
func (a *app) cornerBadge(c *ui.Context, tk task.Task, pal palette, rowBackground ui.Color) {
	ring := pal.panel
	if rowBackground != ui.Transparent {
		ring = rowBackground
	}
	if tk.Badge != "" {
		ui.Row(c).Absolute().Bottom(-customBadgeOutset).Right(-customBadgeOutset).Size(customBadgeSize, customBadgeSize).Radius(customBadgeSize / 2).Background(ring).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			a.drawIcon(c, tk.Source, tk.Badge, customBadgeIconSize).Radius(3)
		})
		return
	}
	ui.Row(c).Absolute().Bottom(-badgeOutset).Right(-badgeOutset).Size(badgeSize, badgeSize).Radius(badgeSize / 2).Background(ring).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		a.sourceIcon(c, tk.Source, badgeIconSize)
	})
}

// detailLine draws the left of a row's second line, then its readouts, or its due date when it has none.
func (a *app) detailLine(c *ui.Context, tk task.Task) {
	alert := slices.ContainsFunc(tk.Readouts, func(r task.Readout) bool { return r.Alert })
	if tk.Tag != nil {
		tag(c, *tk.Tag, alert)
	}
	if len(tk.Readouts) == 0 {
		muted(c, tk.Detail).Grow(1).Shrink(1).MinWidth(0)
		muted(c, dueLabel(tk.Due, time.Now()))
		return
	}
	if alert {
		muted(c, tk.Detail).Shrink(0)
		ui.Row(c).Grow(1).MinWidth(readoutGap)
	} else {
		muted(c, tk.Detail).Grow(1).Shrink(1).MinWidth(0)
	}
	if i := slices.IndexFunc(tk.Readouts, func(r task.Readout) bool { return r.Clock == task.ClockElapsed }); i >= 0 {
		// The clock waits for its next whole second, so frames drawn for other motion do not hold it back.
		c.After(time.Second - c.Now().Sub(tk.Readouts[i].Since)%time.Second)
	}
	ui.Row(c).Shrink(1).MinWidth(0).Gap(readoutGap).AlignItems(ui.Center).Children(func() {
		for _, ro := range tk.Readouts {
			a.readout(c, ro)
		}
	})
}

// tag draws a row's dot and label, shrinking to make room for an alert readout when yields is set.
func tag(c *ui.Context, tg task.Tag, yields bool) {
	t := c.Theme()
	shrink := float32(0)
	if yields {
		shrink = tagShrink
	}
	ui.Row(c).Shrink(shrink).MinWidth(tagMinWidth).Gap(tagGap).MarginEnd(tagMarginEnd).AlignItems(ui.Center).Children(func() {
		if col, ok := tagDotColor(tg.Color, t.Dark); ok {
			ui.Row(c).Size(tagDotSize, tagDotSize).Radius(tagDotSize / 2).Background(col)
		}
		ui.Text(c, tg.Text).FontSize(10).FontWeight(600).TextColor(t.TextMuted).SingleLine().MaxWidth(tagMaxWidth).Shrink(1).MinWidth(0)
	})
}

func (a *app) readout(c *ui.Context, ro task.Readout) {
	t := c.Theme()
	text := readoutText(ro, c.Now())
	if ro.Symbol == "" {
		muted(c, text).Shrink(0)
		return
	}
	col := toneColor(t, ro.Tone)
	st := styleOf(ro.Symbol)
	ui.Row(c).Shrink(1).MinWidth(0).Gap(st.readoutGap).AlignItems(ui.Center).Children(func() {
		sfsymbols.Symbol(c, ro.Symbol).Size(st.readout.size).Color(col).Weight(st.readout.weight)
		if ro.Alert {
			ui.Text(c, text).FontSize(12).TextColor(col).SingleLine().Shrink(1).MinWidth(0)
			return
		}
		muted(c, text)
	})
}
