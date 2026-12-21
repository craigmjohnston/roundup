package main

import (
	"log"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
)

const (
	tileWidth      = 72
	tileHeight     = 40
	tileRadius     = 12
	tileGlyph      = 18
	tileAvatarIcon = 14
	tileAvatar     = 13
	tileAvatarRing = 16
	tileAvatarOut  = 3
	tileBadgeRing  = 12
	tileBadgeIcon  = 9
	tileBadgeOut   = 3
	iconButtonSize = 28
	tileGap        = 6
)

// allTile is the All tile's id; no tab has an empty id, so it never collides with one.
const allTile = ""

var allIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><rect x="1.5" y="1.5" width="5.5" height="5.5" rx="1.8"/><rect x="9" y="1.5" width="5.5" height="5.5" rx="1.8"/><rect x="1.5" y="9" width="5.5" height="5.5" rx="1.8"/><rect x="9" y="9" width="5.5" height="5.5" rx="1.8"/></svg>`))

// palette is the panel's own colours, which the theme has no names for.
type palette struct {
	panel, tile, raised, line, hover ui.Color
}

func paletteOf(t *ui.Theme) palette {
	if t.Dark {
		return palette{panel: ui.Hex("#232326"), tile: ui.Hex("#2f2f33"), raised: ui.Hex("#48484e"), line: ui.RGBA(255, 255, 255, 0.08), hover: ui.RGBA(255, 255, 255, 0.06)}
	}
	return palette{panel: ui.Hex("#f7f7f9"), tile: ui.Hex("#ebebef"), raised: ui.Hex("#ffffff"), line: ui.RGBA(0, 0, 0, 0.07), hover: ui.RGBA(0, 0, 0, 0.045)}
}

var (
	raiseMotion = ui.Animation{Duration: 250 * time.Millisecond, NonMotion: true}
	pressMotion = ui.Animation{Duration: 120 * time.Millisecond}
	slideMotion = ui.Animation{Duration: 180 * time.Millisecond}
	popFrames   = []ui.Keyframe{{At: 0, Value: 1}, {At: 200 * time.Millisecond, Value: 1.12, Ease: ui.EaseOut}, {At: 500 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(0.3, 1.6, 0.5, 1)}}
)

// strip draws All and a tile for each tab, then the sort button.
func (a *app) strip(c *ui.Context, pal palette) {
	tabs := a.st.Tabs()
	everyShown := a.st.shownTabs() == len(tabs)
	a.lastDrag, a.drag = a.drag, nil
	for id := range a.offsets {
		if !slices.ContainsFunc(tabs, func(t tab) bool { return t.ID == id }) {
			delete(a.offsets, id)
			delete(a.settling, id)
		}
	}
	ui.Row(c).Height(stripHeight).Shrink(0).Padding(10, 10, 8).Gap(tileGap).AlignItems(ui.Center).Children(func() {
		all := a.tile(c, pal, allTile, "All", "Show every source", a.st.AllCount(), everyShown, everyShown, func(ui.Color, bool) {
			ui.Icon(c, allIcon).Size(tileGlyph, tileGlyph)
		})
		if all.Clicked() || all.DoubleClicked() {
			a.showAllTabs()
		}
		var moved *tileMove
		for i, tb := range tabs {
			selected := !tb.Hidden && !everyShown
			tip := "Show only " + tb.Name + ". Shift-click to add " + tb.Name + "."
			if selected {
				tip = "Show only " + tb.Name + ". Shift-click to remove " + tb.Name + "."
			}
			tile := a.tile(c, pal, tb.ID, tb.Name, tip, tb.Count, !tb.Hidden, selected, func(ring ui.Color, off bool) {
				a.tabIcon(c, tb, ring, off)
			})
			if m := a.dragTile(tile, pal, tb.ID, i, len(tabs)); m != nil {
				moved = m
			}
			switch {
			case !tile.Clicked():
			case tile.ClickModifiers()&(ui.Shift|ui.Cmd) != 0:
				a.toggleTab(tb.ID)
			default:
				a.soloTab(tb.ID)
			}
		}
		if moved != nil {
			a.moveTab(moved.id, moved.to)
		}
		ui.Spacer(c)
		a.sortButton(c, pal)
	})
}

// tileDrag is the tab the pointer is dragging, from its index and toward the index it would drop at.
type tileDrag struct {
	id       string
	from, to int
}

// tileMove is a tab dropped at a new index.
type tileMove struct {
	id string
	to int
}

// shiftKey keys a tile's slide so that a drop, which moves every tile, restarts each slide at rest.
type shiftKey struct{ generation int }

func (a *app) dragTile(tile ui.Element, pal palette, id string, i, n int) *tileMove {
	step := float32(tileWidth + tileGap)
	if w := tile.LayoutBounds().W; w > 0 {
		step = w + tileGap
	}
	if a.offsets == nil {
		a.offsets, a.settling = map[string]*ui.Point{}, map[string]bool{}
	}
	off := a.offsets[id]
	if off == nil {
		off = &ui.Point{}
		a.offsets[id] = off
	}
	if a.settling[id] && !tile.Pressed() {
		if x := tile.AnimateTo("settle", 0, ui.Snappy); x != 0 {
			a.lift(tile, pal, 1)
			tile.Translate(x, 0)
			return nil
		}
	}
	delete(a.settling, id)
	tile.Draggable(off, ui.DraggableOptions{Axis: ui.Horizontal, Bounds: &ui.Rect{X: -float32(i) * step, W: float32(n-1) * step}, Rigid: true})
	if _, _, ok := tile.DragEnded(); ok {
		to := min(max(i+int(math.Round(float64(off.X/step))), 0), n-1)
		residual := off.X - float32(to-i)*step
		*off = ui.Point{}
		a.slides++
		if residual != 0 {
			tile.Jump("settle", residual)
			a.settling[id] = true
		}
		return &tileMove{id: id, to: to}
	}
	dragging := tile.Dragging()
	if dragging {
		a.drag = &tileDrag{id: id, from: i, to: min(max(i+int(math.Round(float64(off.X/step))), 0), n-1)}
	}
	a.lift(tile, pal, b2f(dragging))
	if d := a.lastDrag; d != nil && d.id != id {
		var shift float32
		switch {
		case d.to < d.from && i >= d.to && i < d.from:
			shift = step
		case d.to > d.from && i > d.from && i <= d.to:
			shift = -step
		}
		tile.Translate(tile.AnimateTo(shiftKey{a.slides}, shift, slideMotion), 0)
	}
	return nil
}

func (a *app) lift(tile ui.Element, pal palette, held float32) {
	lift := tile.AnimateTo("lift", held, raiseMotion)
	if lift == 0 {
		return
	}
	tile.ZIndex(2).Background(pal.raised)
	tile.Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.22*lift)).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.14*lift))
}

func (a *app) moveTab(id string, to int) {
	if err := a.st.MoveTab(id, to); err != nil {
		log.Print("tab order: ", err)
	}
	a.refresh()
}

// tile draws one raised squircle of the strip and returns it for its clicks.
func (a *app) tile(c *ui.Context, pal palette, id, label, tooltip string, count int, on, raised bool, icon func(ring ui.Color, off bool)) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key("tile-" + id)).Role(ui.RoleToggleButton).Checked(raised).Label(label).Value(plural(count, "task")).Tooltip(tooltip)
	raise := b.AnimateTo("raise", b2f(raised), raiseMotion)
	lit := b.AnimateTo("on", b2f(on || id == allTile), raiseMotion)
	countLit := b.AnimateTo("count", b2f(on), raiseMotion)
	press := float32(1)
	if b.Pressed() {
		press = 0.94
	}
	scale := b.AnimateTo("press", press, pressMotion) * a.pop(b, id, count)
	bg := pal.tile.Mix(pal.raised, raise)
	if !raised && b.Hovered() && a.lastDrag == nil {
		bg = pal.hover.Over(bg)
	}
	b.Width(tileWidth).MinWidth(tileHeight).Height(tileHeight).Shrink(1).Radius(tileRadius).Background(bg).Gap(7).Scale(scale, scale)
	if raise > 0 {
		b.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.12*raise)).Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.06*raise))
	}
	b.Children(func() {
		ui.Row(c).Shrink(0).Opacity(0.35 + 0.65*lit).Children(func() { icon(bg, !on && id != allTile) })
		ui.Text(c, strconv.Itoa(count)).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(t.TextMuted.Mix(t.Text, countLit)).SingleLine()
	})
	return b
}

// pop is the scale of a tile whose count has just risen, which swells and settles; 1 otherwise.
func (a *app) pop(tile ui.Element, id string, count int) float32 {
	if a.pops == nil {
		a.pops = map[string]*countPop{}
	}
	p := a.pops[id]
	if p == nil {
		a.pops[id] = &countPop{last: count}
		return 1
	}
	if count > p.last {
		p.run++
	}
	p.last = count
	if p.run == 0 {
		return 1
	}
	return tile.Keyframes("pop", popFrames, ui.KeyframeOptions{Run: p.run})
}

// countPop is the count a tile last showed, and how many times it has risen while the panel was open.
type countPop struct {
	last int
	run  uint64
}

// tabIcon draws a tab's icon, with the tab's photo, or else its badge icon, small on its lower right.
func (a *app) tabIcon(c *ui.Context, tb tab, ring ui.Color, off bool) {
	if tb.AvatarURL == "" && tb.Badge == "" {
		icon := a.drawIcon(c, tb.IconSource, tb.Icon, tileGlyph)
		if off {
			icon.Grayscale()
		}
		return
	}
	t := c.Theme()
	ui.Box(c).Size(tileGlyph, tileGlyph).Shrink(0).Children(func() {
		if tb.AvatarURL != "" {
			icon := a.drawIcon(c, tb.IconSource, tb.Icon, tileAvatarIcon)
			if off {
				icon.Grayscale()
			}
			ui.Row(c).Absolute().Right(-tileAvatarOut).Bottom(-tileAvatarOut).Size(tileAvatarRing, tileAvatarRing).Radius(tileAvatarRing / 2).Background(ring).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				if bmp := a.photo(tb.AvatarURL); bmp != nil {
					photo := circlePhoto(c, bmp, tileAvatar)
					if off {
						photo.Grayscale()
					}
					return
				}
				ui.Row(c).Size(tileAvatar, tileAvatar).Radius(tileAvatar / 2).Background(t.TextMuted)
			})
			return
		}
		icon := a.drawIcon(c, tb.IconSource, tb.Icon, tileGlyph)
		if off {
			icon.Grayscale()
		}
		ui.Row(c).Absolute().Right(-tileBadgeOut).Bottom(-tileBadgeOut).Size(tileBadgeRing, tileBadgeRing).Radius(tileBadgeRing / 2).Background(ring).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			badge := a.drawIcon(c, tb.IconSource, tb.Badge, tileBadgeIcon)
			if off {
				badge.Grayscale()
			}
		})
	})
}

// circlePhoto draws bmp cropped to a circle of the given size; ui.Avatar always lays its photo out at 2.25 times the font size.
func circlePhoto(c *ui.Context, bmp *ui.Bitmap, size float32) ui.Element {
	return ui.Box(c).Size(size, size).Radius(size / 2).Clip().Shrink(0).Children(func() {
		ui.Image(c, bmp).Fit(ui.Cover).Size(size, size)
	})
}

var sortLabels = []string{"Due date", "Date added"}

func (a *app) sortButton(c *ui.Context, pal palette) {
	t := c.Theme()
	trigger := ui.Row(c.Key("sort")).Size(iconButtonSize, iconButtonSize).Shrink(0).Radius(8).AlignItems(ui.Center).Justify(ui.Center).Label("Sort tasks").Tooltip("Sort tasks")
	if trigger.Hovered() {
		trigger.Background(pal.hover)
	}
	trigger.Children(func() {
		sfsymbols.Symbol(c, "arrow.up.arrow.down").Size(13).Color(t.TextMuted).Weight(sfsymbols.Medium)
	})
	trigger.Menu(func(m *ui.Menu) {
		for i, label := range sortLabels {
			if m.Item(label).Checked(a.sortIndex == i).Chosen() {
				a.sortIndex = i
				a.st.SetSort(sortMode(i))
				a.scroll.Y = 0
			}
		}
	})
}

func (a *app) toggleTab(id string) {
	if err := a.st.ToggleTab(id); err != nil {
		log.Print("hidden tabs: ", err)
	}
	a.refresh()
}

func (a *app) soloTab(id string) {
	if err := a.st.SoloTab(id); err != nil {
		log.Print("hidden tabs: ", err)
	}
	a.refresh()
}

func (a *app) showAllTabs() {
	if err := a.st.ShowAllTabs(); err != nil {
		log.Print("hidden tabs: ", err)
	}
	a.refresh()
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}
