package app

import (
	"cmp"
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	colorWhite = style.Hex("#ffffff")
	colorInk   = style.Hex("#0b0b0d")
)

// Palette 采用去边框分层表面层次与 Oklch 活力强调色：
// 深色以黑曜石多层灰拉开空间深度，浅色以微冷浅雾画布承托纯白阴影浮卡。
type Palette struct {
	Dark          bool
	Canvas        style.Color // 主内容底色
	Sidebar       style.Color // 侧边栏底色
	Card          style.Color // 卡片底色
	CardHover     style.Color // 卡片悬停色
	SurfaceRaised style.Color // 分段轨道、键帽与柔和标签底色
	SegmentActive style.Color // 弹簧分段滑块激活底色
	PlayerBar     style.Color // 底部悬浮播放条底色
	Overlay       style.Color // 弹窗遮罩
	Border        style.Color // 极细发丝分割线
	Shadow        style.Color // 浮卡柔和阴影
	Hover         style.Color // 图标按钮悬停圆底
	Press         style.Color // 按下态
	Text          style.Color // 主文字
	TextSecondary style.Color // 次级文字
	TextMuted     style.Color // 弱化文字
	Accent        style.Color // 强调色
	AccentSoft    style.Color // 强调色浅底
	AccentHover   style.Color // 强调色悬停
	BadgeBg       style.Color // 徽标底色
	Danger        style.Color // 警示色
}

func paletteFor(dark bool) Palette {
	if dark {
		accent := style.Oklch(0.67, 0.2, 22)
		return Palette{
			Dark:          true,
			Canvas:        style.Hex("#0F1014"),
			Sidebar:       style.Hex("#15161B"),
			Card:          style.Hex("#1B1C24"),
			CardHover:     style.Hex("#242632"),
			SurfaceRaised: style.Hex("#252734"),
			SegmentActive: style.Hex("#343748"),
			PlayerBar:     style.Hex("#14151B"),
			Overlay:       style.RGBA(0, 0, 0, 0.64),
			Border:        style.RGBA(255, 255, 255, 0.065),
			Shadow:        style.RGBA(0, 0, 0, 0.42),
			Hover:         style.RGBA(255, 255, 255, 0.075),
			Press:         style.RGBA(255, 255, 255, 0.13),
			Text:          style.Hex("#F5F5F8"),
			TextSecondary: style.RGBA(235, 236, 245, 0.68),
			TextMuted:     style.RGBA(225, 228, 240, 0.44),
			Accent:        accent,
			AccentSoft:    accent.Alpha(0.16),
			AccentHover:   style.Oklch(0.72, 0.2, 22),
			BadgeBg:       style.RGBA(255, 255, 255, 0.09),
			Danger:        style.Hex("#FF5C6C"),
		}
	}
	accent := style.Oklch(0.60, 0.21, 24)
	return Palette{
		Dark:          false,
		Canvas:        style.Hex("#F4F5F8"),
		Sidebar:       style.Hex("#ECEDF2"),
		Card:          style.Hex("#FFFFFF"),
		CardHover:     style.Hex("#F8F9FC"),
		SurfaceRaised: style.Hex("#E7E9F0"),
		SegmentActive: style.Hex("#FFFFFF"),
		PlayerBar:     style.Hex("#FFFFFF"),
		Overlay:       style.RGBA(15, 23, 42, 0.36),
		Border:        style.RGBA(15, 23, 42, 0.07),
		Shadow:        style.RGBA(15, 23, 42, 0.08),
		Hover:         style.RGBA(15, 23, 42, 0.055),
		Press:         style.RGBA(15, 23, 42, 0.095),
		Text:          style.Hex("#18181F"),
		TextSecondary: style.RGBA(42, 44, 54, 0.72),
		TextMuted:     style.RGBA(42, 44, 54, 0.48),
		Accent:        accent,
		AccentSoft:    accent.Alpha(0.11),
		AccentHover:   style.Oklch(0.64, 0.21, 24),
		BadgeBg:       style.RGBA(15, 23, 42, 0.06),
		Danger:        style.Hex("#D93F4C"),
	}
}

func buildUITheme(dark bool) *ui.Theme {
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
		t.Background = style.Hex("#0F1014")
		t.Surface = style.Hex("#1F202A")
		t.SurfaceHover = style.Hex("#282A37")
		t.SurfacePressed = style.Hex("#313444")
		t.Border = style.RGBA(255, 255, 255, 0.085)
		t.Accent = style.Oklch(0.67, 0.2, 22)
		t.AccentHover = style.Oklch(0.72, 0.2, 22)
		t.AccentPressed = style.Oklch(0.59, 0.2, 22)
		t.AccentText = colorWhite
	} else {
		t = ui.LightTheme()
		t.Background = style.Hex("#F4F5F8")
		t.Surface = style.Hex("#FFFFFF")
		t.SurfaceHover = style.Hex("#F1F2F6")
		t.SurfacePressed = style.Hex("#E6E8EF")
		t.Border = style.RGBA(15, 23, 42, 0.09)
		t.Accent = style.Oklch(0.60, 0.21, 24)
		t.AccentHover = style.Oklch(0.64, 0.21, 24)
		t.AccentPressed = style.Oklch(0.54, 0.21, 24)
		t.AccentText = colorWhite
	}
	t.Radius = 9
	return t
}

// roundButton 复刻 MySpotify 的无边框圆形图标按钮：悬停浮现柔和圆底，按下轻弹缩放。
func roundButton(size float32, color style.Color, label string) ui.Element {
	box := size + 16
	return ui.ButtonBase().Style(
		style.Width(box), style.Height(box), style.Radius(box/2),
		style.Align(style.Center), style.Justify(style.Center),
		style.Cursor(style.CursorPointer),
		style.TextColor(color),
		style.Hover(style.Background(color.Alpha(0.10))),
		style.Pressed(style.Background(color.Alpha(0.16)), style.Scale(0.90)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}),
	).FocusRing(false).Label(label).Tooltip(label)
}

func iconButton(icon *ui.SVG, size float32, color style.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(size), style.Height(size))
	})
	return b
}

// playButton 播放/暂停圆形图标按钮。
func playButton(playing bool, size float32, color style.Color) ui.Element {
	label := "播放"
	ic := iconPlay
	if playing {
		label = "暂停"
		ic = iconPause
	}
	b := roundButton(size, color, label)
	b.Children(func() {
		ui.Icon(ic).Style(style.Width(size), style.Height(size))
	})
	return b
}

// pillBadge 紧凑胶囊徽标按钮（MV、倍速、桌面歌词、多 P 徽标等开关）。
func pillBadge(text, label string, on bool, color, ink style.Color) ui.Element {
	edge, bg, fg := color.Alpha(0.38), style.Transparent, color.Alpha(0.75)
	hoverAttr := style.Hover(style.BorderColor(color.Alpha(0.75)), style.TextColor(color))
	if on {
		edge, bg, fg = color.Alpha(0.95), color.Alpha(0.95), ink
		hoverAttr = style.Hover(style.Background(color))
	}
	b := ui.ButtonBase().Style(
		style.Padding(3, 8), style.Radius(6),
		style.Align(style.Center), style.Justify(style.Center),
		style.Cursor(style.CursorPointer),
		style.BorderWidth(1), style.BorderColor(edge),
		style.Background(bg), style.TextColor(fg),
		hoverAttr,
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
	).FocusRing(false).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Text(text).Style(style.FontSize(11), style.FontWeight(700), style.LetterSpacing(0.3), style.NoWrap(true))
	})
	return b
}

// scrubState 保存自绘进度条的拖动与交互状态。
type scrubState struct {
	v      *ui.Signal[float64]
	held   bool
	active bool
}

func newScrubState() scrubState {
	return scrubState{v: ui.NewSignal(0.0)}
}

// scrubber 桌面端自绘进度条：平时 4px 细线，悬停或拖拽加粗至 6px 并浮现带阴影圆点，播放时按像素精度调度重绘。
func scrubber(st *scrubState, rev *ui.Signal[uint64], posFn, durFn func() time.Duration, rateFn func() float64, playingFn func() bool, track, fill style.Color, height float32, onSeek func(time.Duration)) ui.Element {
	return renderScrubber(st, rev, posFn, durFn, rateFn, playingFn, track, fill, height, false, onSeek)
}

// mobScrubber 移动端专用触控进度条：常驻清晰白色拖动圆点，按住时顺滑放大，便于单手精准拖拽。
func mobScrubber(st *scrubState, rev *ui.Signal[uint64], posFn, durFn func() time.Duration, rateFn func() float64, playingFn func() bool, track, fill style.Color, height float32, onSeek func(time.Duration)) ui.Element {
	return renderScrubber(st, rev, posFn, durFn, rateFn, playingFn, track, fill, height, true, onSeek)
}

func renderScrubber(st *scrubState, rev *ui.Signal[uint64], posFn, durFn func() time.Duration, rateFn func() float64, playingFn func() bool, track, fill style.Color, height float32, mobileStyle bool, onSeek func(time.Duration)) ui.Element {
	if st.v == nil {
		st.v = ui.NewSignal(0.0)
	}
	hot := ui.NewSignal(false)

	sl := ui.SliderBase(st.v, 0.0, func() float64 {
		_ = rev.Get()
		return max(durFn().Seconds(), 1.0)
	}).Style(
		style.Height(height), style.Cursor(style.CursorPointer),
	).FocusRing(false).Label("播放进度")
	ui.OnCleanup(func() {
		st.held = false
		st.active = false
	})
	ui.Effect(func() {
		_ = rev.Get()
		sl.Repaint()
	})

	sl.OnHover(func(in bool) {
		hot.Set(in || st.held)
		sl.Repaint()
	})
	sl.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				st.held = true
				st.active = true
				hot.Set(true)
				sl.Repaint()
			}
		case ui.PointerRelease, ui.PointerCancel:
			if st.held {
				st.held = false
				if st.active {
					st.active = false
					durSec := durFn().Seconds()
					if onSeek != nil && durSec > 0 {
						onSeek(time.Duration(min(st.v.Peek(), max(0, durSec-0.5)) * float64(time.Second)))
					}
				}
				hot.Set(false)
				sl.Repaint()
			}
		}
	})
	sl.OnChange(func() {
		if !st.held && onSeek != nil {
			durSec := durFn().Seconds()
			if durSec > 0 {
				onSeek(time.Duration(min(st.v.Peek(), max(0, durSec-0.5)) * float64(time.Second)))
			}
		}
		sl.Repaint()
	})

	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		durSec := durFn().Seconds()
		at := posFn().Seconds()
		if st.active || st.held {
			at = st.v.Peek()
		}
		frac := float32(0)
		if durSec > 0 {
			frac = float32(min(1, max(0, at/durSec)))
		}
		isHot := hot.Peek() || st.held
		var pad, thick float32
		if mobileStyle {
			pad = 8
			thick = 4
			if st.held {
				thick = 5.5
			}
		} else {
			thick = 4
			if isHot {
				thick = 6
			}
		}
		usableW := max(float32(1), r.W-pad*2)
		startX := r.X + pad
		y := r.Y + (r.H-thick)/2
		head := startX + usableW*frac
		p.Fill(ui.Rect{X: startX, Y: y, W: usableW, H: thick}, track, thick/2)
		if head > startX {
			p.Fill(ui.Rect{X: startX, Y: y, W: max(thick, head-startX), H: thick}, fill, thick/2)
		}
		if mobileStyle {
			knobD := float32(12)
			if st.held {
				knobD = 16
			}
			kr := ui.Rect{X: head - knobD/2, Y: r.Y + (r.H-knobD)/2, W: knobD, H: knobD}
			p.Shadow(kr, knobD/2, 0, 2, 6, 0, style.RGBA(0, 0, 0, 0.36))
			p.Fill(kr, colorWhite, knobD/2)
		} else if isHot {
			const k float32 = 12
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.32))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		if playingFn() && !st.active && durSec > 0 && usableW > 0 {
			spd := max(rateFn(), 0.5)
			perPixel := durSec / float64(usableW*p.Scale()) / spd
			minWait := 50 * time.Millisecond
			if mobileStyle {
				minWait = 60 * time.Millisecond
			}
			p.RepaintAfter(max(minWait, time.Duration(perPixel*float64(time.Second))))
		}
	})
	return sl
}

func volumeIcon(v float64, muted bool) *ui.SVG {
	if muted || v <= 0.001 {
		return iconMute
	}
	if v < 0.45 {
		return iconVolumeLow
	}
	return iconVolume
}

func handleVolumeScroll(ev ui.ScrollEvent, cur float64, apply func(float64)) bool {
	v := cur - float64(ev.DY)/400
	if !ev.Precise {
		v = math.Round((cur-0.05*float64(cmp.Compare(ev.DY, 0)))*100) / 100
	}
	apply(min(1, max(0, v)))
	return true
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func formatSeconds(sec int) string {
	if sec <= 0 {
		return "--:--"
	}
	return formatDuration(time.Duration(sec) * time.Second)
}

// deskCardAttr 为桌面端浮卡统一生成去边框分层质感样式属性。
func deskCardAttr(pal Palette, radius float32) style.Attr {
	if pal.Dark {
		return style.Of(
			style.Radius(radius),
			style.Background(pal.Card),
			style.BorderWidth(0.5),
			style.BorderColor(style.RGBA(255, 255, 255, 0.06)),
		)
	}
	return style.Of(
		style.Radius(radius),
		style.Background(pal.Card),
		style.BorderWidth(0.5),
		style.BorderColor(style.RGBA(15, 23, 42, 0.05)),
		style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 12, Spread: 0, Color: style.RGBA(15, 23, 42, 0.055)}),
	)
}

// deskSpringSegmented 桌面端分段胶囊控件。
func deskSpringSegmented(keyPrefix string, labels []string, activeIdx int, pal Palette, glass bool, onSelect func(int), a11yLabels ...string) ui.Element {
	n := len(labels)
	if n == 0 {
		return ui.Box()
	}
	if activeIdx < 0 {
		activeIdx = 0
	}
	if activeIdx >= n {
		activeIdx = n - 1
	}

	trackBg := pal.SurfaceRaised
	pillBg := pal.SegmentActive
	divBase := pal.TextMuted
	divAlpha := float32(0.24)
	if glass {
		trackBg = colorWhite.Alpha(0.11)
		pillBg = colorWhite.Alpha(0.24)
		divBase = colorWhite
		divAlpha = 0.16
	}

	track := ui.Row().Key(keyPrefix + "-track").Style(
		style.Height(34), style.Padding(3), style.Radius(10),
		style.Background(trackBg), style.Align(style.Center),
	)
	at := float32(activeIdx)
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		innerW := r.W - 6
		if innerW <= 0 {
			return
		}
		segW := innerW / float32(n)
		for k := 1; k < n; k++ {
			dist := min(abs32(at-float32(k-1)), abs32(at-float32(k)))
			alpha := min(float32(1), max(float32(0), dist*1.6-0.25))
			if alpha > 0.02 {
				sx := r.X + 3 + float32(k)*segW
				p.Fill(ui.Rect{X: sx - 0.5, Y: r.Y + 9, W: 1, H: r.H - 18}, divBase.Alpha(divAlpha*alpha), 0.5)
			}
		}
		pillR := ui.Rect{X: r.X + 3 + at*segW, Y: r.Y + 3, W: segW, H: r.H - 6}
		if !glass && !pal.Dark {
			p.Shadow(pillR, 7.5, 0, 1, 3, 0, style.RGBA(15, 23, 42, 0.10))
			p.Shadow(pillR, 7.5, 0, 2, 6, 0, style.RGBA(15, 23, 42, 0.05))
		}
		p.Fill(pillR, pillBg, 7.5)
	})
	track.Children(func() {
		for i, lbl := range labels {
			idx := i
			active := idx == activeIdx
			aria := lbl
			if idx < len(a11yLabels) && a11yLabels[idx] != "" {
				aria = a11yLabels[idx]
			}
			fg := pal.TextSecondary
			hoverFg := pal.Text
			weight := style.Weight(500)
			if glass {
				fg = colorWhite.Alpha(0.72)
				hoverFg = colorWhite.Alpha(0.92)
			}
			if active {
				if glass {
					fg = colorWhite
				} else {
					fg = pal.Text
				}
				hoverFg = fg
				weight = 700
			}
			seg := ui.ButtonBase().Key(fmt.Sprintf("%s-%d", keyPrefix, idx)).Style(
				style.Grow(1), style.Basis(0), style.Height(style.Fill),
				style.Padding(0, 12), style.Radius(7.5),
				style.Align(style.Center), style.Justify(style.Center),
				style.Cursor(style.CursorPointer),
				style.TextColor(fg), style.Hover(style.TextColor(hoverFg)),
			).FocusRing(false).Label(aria).Checked(active)
			seg.Children(func() {
				ui.Text(lbl).Style(style.FontSize(12.5), style.FontWeight(weight), style.NoWrap(true))
			})
			if onSelect != nil {
				seg.OnClick(func() { onSelect(idx) })
			}
		}
	})
	return track
}

// deskSwitch 桌面端 macOS 风格拨动开关。
func deskSwitch(checked bool, label string, pal Palette) ui.Element {
	trackCol := pal.Text.Alpha(0.18)
	if !pal.Dark {
		trackCol = style.RGBA(15, 23, 42, 0.16)
	}
	pos := float32(0)
	if checked {
		pos = 1
		trackCol = pal.Accent
	}
	b := ui.ButtonBase().Style(
		style.Width(42), style.Height(24), style.Radius(12),
		style.NoShrink(true), style.Cursor(style.CursorPointer),
	).FocusRing(false).Label(label).Tooltip(label).Checked(checked)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, trackCol, r.H/2)
		const pad float32 = 2.5
		knobD := r.H - pad*2
		travel := r.W - pad*2 - knobD
		knob := ui.Rect{X: r.X + pad + travel*pos, Y: r.Y + pad, W: knobD, H: knobD}
		p.Shadow(knob, knobD/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.22))
		p.Fill(knob, colorWhite, knobD/2)
	})
	return b
}

// deskChip 桌面端轻盈圆角胶囊标签（用于搜索历史、收藏夹筛选、排序与频道切换等）。
func deskChip(text string, active bool, pal Palette) ui.Element {
	bg, fg, weight := pal.SurfaceRaised, pal.TextSecondary, style.Weight(500)
	hoverAttr := style.Hover(style.Background(pal.Hover), style.TextColor(pal.Text))
	if active {
		bg, fg, weight = pal.Accent, colorWhite, 600
		hoverAttr = style.Hover(style.Background(pal.AccentHover))
	}
	b := ui.ButtonBase().Style(
		style.Height(30), style.Padding(0, 13), style.Radius(15),
		style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
		style.Cursor(style.CursorPointer),
		style.Background(bg), style.TextColor(fg),
		hoverAttr,
		style.Pressed(style.Scale(0.95)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true, Pose: true}),
	).FocusRing(false).Label(text).Checked(active)
	b.Children(func() {
		ui.Text(text).Style(style.FontSize(12.5), style.FontWeight(weight), style.NoWrap(true))
	})
	return b
}

// glassPill 用于全屏深色播放页的无边框毛玻璃胶囊按钮。
func glassPill(text, label string, on bool) ui.Element {
	bg, fg := colorWhite.Alpha(0.11), colorWhite.Alpha(0.86)
	hoverAttr := style.Hover(style.Background(colorWhite.Alpha(0.20)), style.TextColor(colorWhite))
	if on {
		bg, fg = colorWhite.Alpha(0.94), colorInk
		hoverAttr = style.Hover(style.Background(colorWhite))
	}
	b := ui.ButtonBase().Style(
		style.Padding(5, 11), style.Radius(999),
		style.Align(style.Center), style.Justify(style.Center),
		style.Cursor(style.CursorPointer),
		style.Background(bg), style.TextColor(fg),
		hoverAttr,
		style.Pressed(style.Scale(0.94)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true, Pose: true}),
	).FocusRing(false).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Text(text).Style(style.FontSize(11.5), style.FontWeight(600), style.NoWrap(true))
	})
	return b
}

// deskHeroPlayButton 全屏播放页居中白色圆形主播放/暂停按钮，带悬停放大与按压回弹。
func deskHeroPlayButton(playing bool) ui.Element {
	label := "播放"
	ic := iconPlay
	if playing {
		label = "暂停"
		ic = iconPause
	}
	const box float32 = 52
	const iconSize float32 = 24
	b := ui.ButtonBase().Style(
		style.Width(box), style.Height(box), style.Radius(box/2),
		style.Background(colorWhite), style.TextColor(colorInk),
		style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: style.RGBA(0, 0, 0, 0.34)}),
		style.Align(style.Center), style.Justify(style.Center),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Scale(1.05)),
		style.Pressed(style.Scale(0.91)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
	).FocusRing(false).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(ic).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(colorInk))
	})
	return b
}

// deskKeycap 渲染带立体层次的键盘键帽徽标（用于设置页快捷键速查卡）。
func deskKeycap(key string, pal Palette) {
	bg, edge := pal.SurfaceRaised, pal.Border
	if !pal.Dark {
		bg = style.Hex("#F3F4F8")
		edge = style.RGBA(15, 23, 42, 0.14)
	}
	ui.Box().Style(
		style.MinWidth(26), style.Height(24), style.Padding(0, 8), style.Radius(6),
		style.Background(bg), style.BorderWidth(1), style.BorderColor(edge),
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: edge}),
		style.Align(style.Center), style.Justify(style.Center),
	).Children(func() {
		ui.Text(key).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(pal.Text), style.NoWrap(true))
	})
}

func formatBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
