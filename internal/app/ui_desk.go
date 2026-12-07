package app

import (
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mybilibili/internal/lyrics"
)

const (
	deskWidth  = 860
	deskHeight = 148
	deskTopPad = 8
	deskBarH   = 32
)

var deskSupported = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// deskLyrics 复刻 MySpotify 的桌面悬浮歌词独立窗口：
// 置顶透明无边框 Panel 窗，不抢焦点；悬停显示播控与拖动栏；锁定后鼠标穿透，仅顶部中央解锁按钮响应点击。
type deskLyrics struct {
	a       *App
	win     *mygo.Window
	rev     *ui.Signal[uint64]
	shown   bool
	hover   bool
	passing bool
	closing bool

	stopMu sync.Mutex
	stopCh chan struct{}
}

func newDeskLyrics(a *App) *deskLyrics {
	d := &deskLyrics{
		a:   a,
		rev: ui.NewSignal[uint64](0),
	}
	if a.isHeadless || !deskSupported {
		return d
	}
	wa := mygo.Screen.PrimaryDisplay().WorkArea
	d.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         "桌面歌词",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		DisableResize: true,
		StateKey:      "desk-lyrics",
		X:             wa.X + (wa.Width-deskWidth)/2,
		Y:             wa.Y + wa.Height - deskHeight - 28,
		Width:         deskWidth,
		Height:        deskHeight,
		Content:       ui.View(d.view),
	})
	d.win.OnClose(func(e *mygo.CloseEvent) {
		if d.closing {
			return
		}
		e.PreventDefault()
		a.SetDeskEnabled(false)
	})
	d.setEnabled(a.deskCfg.Enabled)
	return d
}

func (d *deskLyrics) Close() {
	if d == nil {
		return
	}
	d.closing = true
	d.stopPolling()
	if d.win != nil {
		d.win.Destroy()
		d.win = nil
	}
}

func (d *deskLyrics) Invalidate() {
	if d != nil && d.win != nil && d.shown {
		d.win.Update(func() {
			d.rev.Update(incU64)
		})
	}
}

func (d *deskLyrics) setEnabled(on bool) {
	if d == nil {
		return
	}
	if d.win == nil {
		d.shown = on
		return
	}
	if on == d.shown {
		return
	}
	d.shown = on
	d.hover = false
	if on {
		d.win.ShowInactive()
		d.updatePointerState()
		d.startPolling()
	} else {
		d.stopPolling()
		d.win.Hide()
	}
}

func (d *deskLyrics) startPolling() {
	d.stopMu.Lock()
	if d.stopCh != nil {
		d.stopMu.Unlock()
		return
	}
	ch := make(chan struct{})
	d.stopCh = ch
	d.stopMu.Unlock()

	go func() {
		ticker := time.NewTicker(120 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ch:
				return
			case <-ticker.C:
				if d.win != nil && d.shown {
					d.win.Update(func() {
						d.updatePointerState()
						d.rev.Update(incU64)
					})
				}
			}
		}
	}()
}

func (d *deskLyrics) stopPolling() {
	d.stopMu.Lock()
	if d.stopCh != nil {
		close(d.stopCh)
		d.stopCh = nil
	}
	d.stopMu.Unlock()
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// updatePointerState 检测鼠标是否停留在桌面歌词窗或中央「解锁」按钮热区，动态切换点击穿透。
func (d *deskLyrics) updatePointerState() {
	if d.win == nil || !d.shown {
		return
	}
	pt := mygo.Screen.CursorScreenPoint()
	b := d.win.Bounds()
	x, y := float32(pt.X-b.X), float32(pt.Y-b.Y)
	inside := x >= 0 && y >= 0 && x < float32(b.Width) && y < float32(b.Height)
	if inside != d.hover {
		d.hover = inside
	}
	const unlockHalf = float32(deskBarH+16) / 2
	onUnlock := inside && abs32(x-float32(b.Width)/2) <= unlockHalf && abs32(y-deskTopPad-deskBarH/2) <= unlockHalf
	locked := d.a.deskCfg.Locked
	pass := locked && !onUnlock
	if pass != d.passing {
		d.passing = pass
		d.win.SetIgnoreMouseEvents(pass)
	}
}

func (d *deskLyrics) view() {
	ui.Dynamic(func() {
		_ = d.rev.Get()
		snap := d.a.player.Snapshot()

		d.a.dataMu.RLock()
		doc := d.a.lyricDoc
		offset := d.a.lyricOffset
		d.a.dataMu.RUnlock()

		cfg := d.a.deskCfg
		accent := paletteFor(true).Accent
		if snap.Track != nil {
			if _, covAccent := d.a.getCover(snap.Track.CoverURL); covAccent.A > 0 {
				accent = covAccent.Mix(colorWhite, 0.35)
			}
		}

		var mainLine, subLine string
		if snap.Track == nil {
			mainLine = "MyBilibili"
			subLine = "开始听歌后，滚动歌词将悬浮显示在这里"
		} else if doc != nil && len(doc.Lines) > 0 {
			idx := lyrics.ActiveIndex(doc.Lines, snap.Position, offset)
			if idx < 0 {
				mainLine = snap.Track.DisplayTitle()
				subLine = snap.Track.Artist
			} else {
				cur := doc.Lines[idx]
				mainLine = cur.Text
				if cfg.ShowTrans && cur.Trans != "" {
					subLine = cur.Trans
				} else if idx+1 < len(doc.Lines) {
					subLine = doc.Lines[idx+1].Text
				}
			}
		} else {
			mainLine = snap.Track.DisplayTitle()
			subLine = snap.Track.Artist
		}

		panelBg := s.Transparent
		if d.hover && !cfg.Locked {
			panelBg = s.RGBA(18, 18, 22, 0.72)
		}

		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Radius(14),
			s.Background(panelBg), s.Padding(deskTopPad, 20, 12, 20),
			s.Align(s.Center), s.Gap(6),
		).Children(func() {
			// 顶部工具栏：未锁定且悬停显示完整控制条（可拖拽移动位置）；锁定且悬停仅在中央显示解锁键。
			ui.Row().Style(s.Width(s.Fill), s.Height(deskBarH), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if !d.hover {
					return
				}
				if cfg.Locked {
					btn := ui.ButtonBase().Key("desk-unlock").Style(
						s.Width(34), s.Height(30), s.Radius(15),
						s.Background(s.RGBA(20, 20, 24, 0.85)),
						s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
						s.Align(s.Center), s.Justify(s.Center),
						s.TextColor(colorWhite), s.Cursor(s.CursorPointer),
					).Label("解锁桌面歌词").Tooltip("点击解锁桌面歌词")
					btn.Children(func() { ui.Icon(iconUnlock).Style(s.Width(15), s.Height(15)) })
					btn.OnClick(func() { d.a.SetDeskLocked(false) })
					return
				}

				ui.Row().Style(
					s.Height(deskBarH), s.Padding(0, 10), s.Radius(16),
					s.Background(s.RGBA(20, 20, 24, 0.82)),
					s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
					s.Align(s.Center), s.Gap(4),
				).DragWindow().Children(func() {
					iconButton(iconPrev, 14, colorWhite, "上一首").Key("desk-prev").OnClick(func() { d.a.player.Previous() })
					playButton(snap.Playing, 15, colorWhite).Key("desk-play").OnClick(func() { d.a.player.TogglePlayPause() })
					iconButton(iconNext, 14, colorWhite, "下一首").Key("desk-next").OnClick(func() { d.a.player.Next() })
					ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.RGBA(255, 255, 255, 0.16)), s.Margin(0, 4, 0, 4))
					iconButton(iconBack, 13, colorWhite.Alpha(0.85), "歌词提前 0.5 秒").Key("desk-off-minus").OnClick(func() { d.a.AdjustLyricOffset(-0.5) })
					iconButton(iconForward, 13, colorWhite.Alpha(0.85), "歌词延后 0.5 秒").Key("desk-off-plus").OnClick(func() { d.a.AdjustLyricOffset(0.5) })
					iconButton(iconLock, 14, colorWhite, "锁定穿透").Key("desk-lock").OnClick(func() { d.a.SetDeskLocked(true) })
					iconButton(iconClose, 14, colorWhite.Alpha(0.85), "关闭桌面歌词").Key("desk-close").OnClick(func() { d.a.SetDeskEnabled(false) })
				})
			})

			fontSize := cfg.FontSize
			if fontSize < 18 {
				fontSize = 28
			}
			dragArea := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(4))
			if !cfg.Locked {
				dragArea.DragWindow()
			}
			dragArea.Children(func() {
				ui.Box().Style(s.Padding(4, 16), s.Radius(10), s.Background(s.RGBA(0, 0, 0, 0.42))).Children(func() {
					ui.Text(mainLine).Style(s.FontSize(fontSize), s.FontWeight(800), s.TextColor(accent), s.TextAlign(s.Center), s.SingleLine(true))
				})
				if subLine != "" {
					ui.Box().Style(s.Padding(2, 12), s.Radius(8), s.Background(s.RGBA(0, 0, 0, 0.34))).Children(func() {
						ui.Text(subLine).Style(s.FontSize(max(13, fontSize*0.56)), s.FontWeight(600), s.TextColor(colorWhite.Alpha(0.9)), s.TextAlign(s.Center), s.SingleLine(true))
					})
				}
			})
		})
	})
}

var (
	iconBack    = strokeIcon(`<path d="m15 18-6-6 6-6"/>`)
	iconForward = strokeIcon(`<path d="m9 18 6-6-6-6"/>`)
)
