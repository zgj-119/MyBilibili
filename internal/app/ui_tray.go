package app

import (
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mybilibili/internal/player"
)

const (
	trayPanelWidth     = 336
	trayPanelMaxHeight = 540
	trayQueueRowH      = 40
	trayQueueVisible   = 4
	trayQueueMax       = 50
)

// 迷你播控浮层内部的手风琴展开区（音质选择与待播队列互斥展开）。
const (
	traySubNone = iota
	traySubQuality
	traySubQueue
)

// trayOpenTarget 表示从迷你播控浮层唤出主窗口时要跳到的位置。
type trayOpenTarget int

const (
	trayOpenMain       trayOpenTarget = iota // 仅打开主窗口
	trayOpenNowPlaying                       // 打开主窗口并进入全屏正在播放页
	trayOpenMV                               // 打开主窗口并切到原视频剧场模式
	trayOpenUpdate                           // 打开主窗口并定位到软件更新/弹出更新详情
)

// trayPlayer 是迷你播控浮层用到的播放器能力；运行时即 *player.Controller，无头测试可注入假实现。
type trayPlayer interface {
	Snapshot() player.Snapshot
	TogglePlayPause()
	Previous()
	Next()
	Seek(time.Duration)
	SetVolume(float64)
	ToggleMute()
	CycleLoopMode()
	PlayAt(int)
	EnsureStreamOptions()
	SelectAudioQuality(int)
}

var (
	iconTrayMV    = strokeIcon(`<rect x="2.5" y="4" width="19" height="13" rx="2.5"/><path d="M10.2 8.1v4.8l4-2.4z"/><path d="M8 20.5h8"/>`)
	iconTrayPower = strokeIcon(`<path d="M12 3v8"/><path d="M6.3 6.6a8 8 0 1 0 11.4 0"/>`)
	iconTrayUp    = strokeIcon(`<path d="m6 15 6-6 6 6"/>`)
)

// TrayOptions 由 main 传入：托盘图标与主窗口、退出等只有入口层才持有的动作。
type TrayOptions struct {
	Icon        []byte
	MainVisible func() bool // 主窗口当前是否显示在屏幕上
	ShowMain    func()      // 显示并聚焦主窗口
	HideMain    func()      // 隐藏主窗口（继续后台播放）
	Quit        func()      // 退出应用
}

// trayController 管理系统状态栏图标、左键迷你播控浮层与右键快捷菜单。
// 托盘回调、浮层视图与菜单都在主线程运行；panel 另由 mu 保护，供后台协程刷新浮层时读取。
type trayController struct {
	a    *App
	opts TrayOptions
	tray *mygo.Tray
	// persistentMenu 用于 Linux：AppIndicator 只弹菜单、不回调点击，菜单常驻并在顶部提供「打开迷你播控」。
	persistentMenu bool

	mu        sync.Mutex
	panel     *mygo.Window
	destroyed bool

	// 以下仅主线程读写
	appliedTip string
	menuKey    string
}

// AttachTray 创建系统状态栏图标：左键开关迷你播控浮层，右键弹出快捷菜单（Linux 为常驻菜单）。
// 须在主线程、AttachWindow 之后调用。
func (a *App) AttachTray(opts TrayOptions) error {
	if a.isHeadless {
		return nil
	}
	t := &trayController{a: a, opts: opts, persistentMenu: runtime.GOOS == "linux", appliedTip: "MyBilibili"}
	tr, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "mybilibili-tray",
		Icon:           opts.Icon,
		IconIsTemplate: true,
		ToolTip:        t.appliedTip,
	})
	if err != nil {
		return err
	}
	t.tray = tr
	if t.persistentMenu {
		t.refreshMenu(true)
	} else {
		// 不在 TrayOptions 上固定挂菜单，否则会截走左键点击。
		tr.OnClick(t.TogglePanel)
		tr.OnRightClick(t.popUpMenu)
	}
	a.winMu.Lock()
	a.tray = t
	a.winMu.Unlock()
	t.sync()
	return nil
}

// TogglePanel 打开或关闭迷你播控浮层。
func (t *trayController) TogglePanel() {
	t.mu.Lock()
	p := t.panel
	t.mu.Unlock()
	if p != nil {
		p.Close()
		return
	}
	t.OpenPanel()
}

// trayFlyoutOptions 构造状态栏迷你播控浮层的窗口配置。
// 必须保持 Popover: false：MyGo 的 NSPopover 在锚定托盘图标时会主动调用
// activateIgnoringOtherApps，导致有主窗口的普通桌面应用在点击菜单栏图标时把后台主窗口一并拉到最前。
// 使用非激活面板配合系统毛玻璃材质与连续圆角阴影，既保留毛玻璃质感与点击外部/Esc 收起，又不会唤起主窗口。
func trayFlyoutOptions(tray *mygo.Tray, content mygo.Content) mygo.FlyoutOptions {
	return mygo.FlyoutOptions{
		Tray:         tray,
		Placement:    mygo.PlacementBottom,
		Gap:          6,
		Width:        trayPanelWidth,
		Height:       300,
		FitContent:   true,
		MinWidth:     trayPanelWidth,
		MaxWidth:     trayPanelWidth,
		MaxHeight:    trayPanelMaxHeight,
		Focusable:    true,
		Shadow:       true,
		Popover:      false,
		Vibrancy:     mygo.VibrancyPopover,
		CornerRadius: 12,
		Content:      content,
	}
}

// OpenPanel 在状态栏图标旁打开迷你播控浮层；已打开时不重复创建。
func (t *trayController) OpenPanel() {
	t.mu.Lock()
	if t.destroyed || t.panel != nil || t.tray == nil {
		t.mu.Unlock()
		return
	}
	t.mu.Unlock()

	a := t.a
	a.resetTrayPanelState()
	p := mygo.NewFlyout(trayFlyoutOptions(t.tray, ui.View(func() {
		a.renderTrayPopover(t.openFromPanel, t.quitFromPanel)
	})))
	t.mu.Lock()
	t.panel = p
	t.mu.Unlock()
	p.OnClosed(func() {
		t.mu.Lock()
		if t.panel == p {
			t.panel = nil
		}
		t.mu.Unlock()
		// 浮层关闭后折叠态归零，下次打开清爽利落；窗口已销毁，不再有任何帧调度。
		a.resetTrayPanelState()
	})
}

// ClosePanel 关闭已打开的迷你播控浮层。
func (t *trayController) ClosePanel() {
	if t == nil {
		return
	}
	t.mu.Lock()
	p := t.panel
	t.mu.Unlock()
	if p != nil {
		p.Close()
	}
}

// Destroy 在应用退出时销毁浮层与托盘图标；可重复调用。
func (t *trayController) Destroy() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.destroyed {
		t.mu.Unlock()
		return
	}
	t.destroyed = true
	p := t.panel
	t.panel = nil
	t.mu.Unlock()
	if p != nil {
		p.Destroy()
	}
	if t.tray != nil {
		t.tray.Destroy()
	}
}

// invalidatePanel 让已打开的浮层刷新响应式信号（可在任意协程调用）。
func (t *trayController) invalidatePanel() {
	if t == nil {
		return
	}
	t.mu.Lock()
	p := t.panel
	t.mu.Unlock()
	if p != nil {
		p.Update(func() {
			t.a.trayRev.Update(incU64)
		})
	}
}

// sync 在主线程按播放状态刷新托盘悬停提示（Linux 同时刷新常驻菜单）。
func (t *trayController) sync() {
	if t == nil || t.tray == nil {
		return
	}
	t.mu.Lock()
	dead := t.destroyed
	t.mu.Unlock()
	if dead {
		return
	}
	if tip := trayToolTip(t.a.trayPlayer.Snapshot()); tip != t.appliedTip {
		t.appliedTip = tip
		t.tray.SetToolTip(tip)
	}
	if t.persistentMenu {
		t.refreshMenu(false)
	}
}

// refreshMenu 在菜单相关状态变化时重建 Linux 常驻菜单。
func (t *trayController) refreshMenu(force bool) {
	key := t.menuStateKey()
	if !force && key == t.menuKey {
		return
	}
	t.menuKey = key
	t.tray.SetMenu(mygo.NewMenu(t.menuItems()))
}

func (t *trayController) menuStateKey() string {
	a := t.a
	a.dataMu.RLock()
	busy := a.webdavBusy
	a.dataMu.RUnlock()
	upd := a.snapshotUpdate()
	updVer := ""
	if upd.info != nil && upd.info.HasUpdate {
		updVer = upd.info.LatestVersion
	}
	return fmt.Sprint(t.mainVisible(), a.deskCfg.Enabled, a.deskCfg.Locked, a.currentWebDAVConfig().Configured(), busy, upd.checking, upd.readyToRestart, updVer)
}

// popUpMenu 右键：先收起浮层，再按当前状态临时挂上菜单弹出，弹完卸下，保证左键仍开关浮层。
func (t *trayController) popUpMenu() {
	t.ClosePanel()
	t.tray.SetMenu(mygo.NewMenu(t.menuItems()))
	defer t.tray.SetMenu(nil)
	t.tray.PopUpMenu()
}

func (t *trayController) mainVisible() bool {
	return t.opts.MainVisible != nil && t.opts.MainVisible()
}

func (t *trayController) toggleMain() {
	if t.mainVisible() {
		if t.opts.HideMain != nil {
			t.opts.HideMain()
		}
	} else if t.opts.ShowMain != nil {
		t.opts.ShowMain()
	}
	if t.persistentMenu && t.tray != nil {
		t.refreshMenu(false)
	}
}

// menuItems 按当前状态构建右键快捷菜单（纯构建，不触碰托盘，便于单测）。
func (t *trayController) menuItems() []*mygo.MenuItem {
	a := t.a
	var items []*mygo.MenuItem
	if t.persistentMenu {
		items = append(items,
			&mygo.MenuItem{ID: "tray-open-panel", Label: "打开迷你播控", Click: func(*mygo.MenuItem, *mygo.Window) { t.OpenPanel() }},
			mygo.Separator(),
		)
	}

	mainLabel := "显示主窗口"
	if t.mainVisible() {
		mainLabel = "隐藏主窗口"
	}
	items = append(items,
		&mygo.MenuItem{ID: "tray-main", Label: mainLabel, Click: func(*mygo.MenuItem, *mygo.Window) { t.toggleMain() }},
		mygo.Separator(),
	)

	if deskSupported {
		items = append(items,
			&mygo.MenuItem{
				ID:      "tray-desk",
				Label:   "桌面悬浮歌词",
				Type:    mygo.MenuItemCheckbox,
				Checked: a.deskCfg.Enabled,
				Click:   func(*mygo.MenuItem, *mygo.Window) { a.SetDeskEnabled(!a.deskCfg.Enabled) },
			},
			&mygo.MenuItem{
				ID:       "tray-desk-lock",
				Label:    "锁定桌面歌词",
				Type:     mygo.MenuItemCheckbox,
				Checked:  a.deskCfg.Locked,
				Disabled: !a.deskCfg.Enabled,
				Click:    func(*mygo.MenuItem, *mygo.Window) { a.SetDeskLocked(!a.deskCfg.Locked) },
			},
		)
	}

	a.dataMu.RLock()
	busy := a.webdavBusy
	a.dataMu.RUnlock()
	configured := a.currentWebDAVConfig().Configured()
	syncItem := &mygo.MenuItem{
		ID:       "tray-sync",
		Label:    "立即同步曲库",
		Disabled: !configured || busy,
		// 菜单回调本就在主线程，RunWebDAVSync 内部另起协程做网络同步，不会卡住菜单。
		Click: func(*mygo.MenuItem, *mygo.Window) { a.RunWebDAVSync("sync", false) },
	}
	switch {
	case !configured:
		syncItem.Subtitle = "需先在设置中配置 WebDAV"
	case busy:
		syncItem.Label = "正在同步曲库…"
	}
	upd := a.snapshotUpdate()
	updItem := &mygo.MenuItem{
		ID:       "tray-update",
		Label:    "检查更新",
		Disabled: upd.checking,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			if upd.readyToRestart {
				a.RestartToApplyUpdate()
				return
			}
			t.openFromPanel(trayOpenUpdate)
		},
	}
	switch {
	case upd.readyToRestart:
		updItem.Label = "重启以完成更新"
	case upd.checking:
		updItem.Label = "正在检查更新…"
	case upd.info != nil && upd.info.HasUpdate:
		updItem.Label = "发现新版本 " + upd.info.LatestVersion
	}

	items = append(items,
		syncItem,
		updItem,
		mygo.Separator(),
		&mygo.MenuItem{ID: "tray-quit", Label: "退出 MyBilibili", Click: func(*mygo.MenuItem, *mygo.Window) {
			t.ClosePanel()
			if t.opts.Quit != nil {
				t.opts.Quit()
			}
		}},
	)
	return items
}

// openFromPanel 处理浮层里的「打开主窗口 / 正在播放 / 看 MV」：
// 视图构建期间不直接销毁自身窗口，延后到主线程下一轮再关浮层、唤出主窗口并跳转。
func (t *trayController) openFromPanel(target trayOpenTarget) {
	go mygo.RunOnMain(func() {
		t.ClosePanel()
		if t.opts.ShowMain != nil {
			t.opts.ShowMain()
		}
		t.a.applyTrayOpenTarget(target)
	})
}

func (t *trayController) quitFromPanel() {
	go mygo.RunOnMain(func() {
		t.ClosePanel()
		if t.opts.Quit != nil {
			t.opts.Quit()
		}
	})
}

// applyTrayOpenTarget 让主窗口跳到浮层指定的位置（主线程）。
func (a *App) applyTrayOpenTarget(target trayOpenTarget) {
	if target == trayOpenUpdate {
		a.nowPlayingOpen = false
		a.page = PageSettings
		st := a.snapshotUpdate()
		if st.info != nil && st.info.HasUpdate {
			a.openUpdateModal()
		} else {
			a.CheckForUpdates(false)
		}
		a.invalidate()
		return
	}
	snap := a.player.Snapshot()
	if snap.Track == nil || target == trayOpenMain {
		return
	}
	a.nowPlayingOpen = true
	if target == trayOpenMV && snap.VideoMode != player.VideoTheater && snap.VideoMode != player.VideoFullScreen {
		a.setVideoModeWithWindow(player.VideoTheater)
	}
	a.invalidate()
}

func (a *App) resetTrayPanelState() {
	a.traySubPanel = traySubNone
	a.trayScrub = newScrubState()
	a.trayRev.Update(incU64)
}

// trayToolTip 返回托盘图标悬停提示：有曲目时显示歌名与 UP 主，空闲时只显示应用名。
func trayToolTip(snap player.Snapshot) string {
	if snap.Track == nil {
		return "MyBilibili"
	}
	tip := "MyBilibili — " + snap.Track.DisplayTitle()
	if snap.Track.Artist != "" {
		tip += " · " + snap.Track.Artist
	}
	if !snap.Playing && !snap.Loading && !snap.Buffering {
		tip += "（已暂停）"
	}
	return tip
}

// trayStyle 是浮层在系统毛玻璃材质或自绘表面上的配色。
type trayStyle struct {
	pal      Palette
	surface  style.Color // 浮层底色（毛玻璃下为透明）
	section  style.Color // 分区柔和表面
	chip     style.Color // 胶囊底色
	chipHot  style.Color // 胶囊悬停 / 展开
	divider  style.Color
	hover    style.Color
	playFill style.Color
	playInk  style.Color
}

func trayStyleFor(dark, vibrancy bool) trayStyle {
	pal := paletteFor(dark)
	st := trayStyle{pal: pal, playFill: pal.Text, playInk: pal.Canvas, hover: pal.Hover}
	switch {
	case vibrancy && dark:
		st.section = colorWhite.Alpha(0.075)
		st.chip = colorWhite.Alpha(0.09)
		st.chipHot = colorWhite.Alpha(0.16)
		st.divider = colorWhite.Alpha(0.10)
	case vibrancy:
		st.section = colorWhite.Alpha(0.55)
		st.chip = style.RGBA(15, 23, 42, 0.06)
		st.chipHot = style.RGBA(15, 23, 42, 0.11)
		st.divider = style.RGBA(15, 23, 42, 0.10)
	case dark:
		st.surface = pal.Card
		st.section = colorWhite.Alpha(0.045)
		st.chip = colorWhite.Alpha(0.07)
		st.chipHot = colorWhite.Alpha(0.13)
		st.divider = pal.Border
	default:
		st.surface = style.Hex("#FFFFFF")
		st.section = pal.Canvas
		st.chip = style.RGBA(15, 23, 42, 0.08)
		st.chipHot = style.RGBA(15, 23, 42, 0.13)
		st.divider = pal.Border
	}
	return st
}

func (a *App) bumpTray() {
	a.trayRev.Update(incU64)
}

// renderTrayPopover 渲染状态栏迷你播控卡片（宽 336，随内容自适应高度）。
// onOpen 唤出主窗口并跳到指定位置，onQuit 退出应用；两者都会关闭浮层。
func (a *App) renderTrayPopover(onOpen func(trayOpenTarget), onQuit func()) {
	c := ui.Current()
	vibReader := c.Vibrancy()
	hiddenReader := c.WindowHidden()

	c.Root().Style(style.Background(style.Transparent))
	ui.Shortcut(0, ui.KeySpace, func() {
		if !c.FocusTakesText() && a.trayPlayer.Snapshot().Track != nil {
			a.trayPlayer.TogglePlayPause()
			a.bumpTray()
		}
	})

	// 播放中按 250ms 刷新时间文本，隐藏或销毁时自动停止。
	var cancelTick func()
	ui.Effect(func() {
		_ = a.trayRev.Get()
		_ = a.playRev.Get()
		hidden := hiddenReader.Get()
		snap := a.trayPlayer.Snapshot()
		if cancelTick != nil {
			cancelTick()
			cancelTick = nil
		}
		if (snap.Playing || snap.Loading || snap.Buffering) && !hidden {
			cancelTick = c.After(250*time.Millisecond, func() {
				a.bumpTray()
			})
		}
	})
	ui.OnCleanup(func() {
		if cancelTick != nil {
			cancelTick()
		}
	})

	trayVolSig := ui.NewSignal(0.0)
	trayVolSync := func(snap player.Snapshot) {
		v := snap.Volume
		if snap.Muted {
			v = 0
		}
		trayVolSig.Set(v)
	}
	trayVolSync(a.trayPlayer.Snapshot())
	ui.Watch(func() uint64 {
		return a.trayRev.Get() + a.playRev.Get()
	}, func(_, _ uint64) {
		trayVolSync(a.trayPlayer.Snapshot())
	})

	type themeKey struct {
		dark bool
		vib  bool
	}
	ui.DynamicOn(func() themeKey {
		_ = a.uiRev.Get()
		_ = a.trayRev.Get()
		vib := vibReader.Get()
		dark := a.darkMode
		if vib || a.themePref == "system" {
			dark = c.Theme().Dark
		}
		return themeKey{dark: dark, vib: vib}
	}, func(tk themeKey) {
		st := trayStyleFor(tk.dark, tk.vib)
		pal := st.pal
		c.SetTheme(buildUITheme(tk.dark))

		boxStyle := []style.Attr{style.Width(trayPanelWidth), style.Padding(14, 14, 10, 14), style.Gap(12)}
		switch {
		case tk.vib: // macOS 系统弹出层自带材质、圆角与阴影
		case runtime.GOOS == "windows": // 系统负责圆角与描边
			boxStyle = append(boxStyle, style.Background(st.surface))
		default:
			boxStyle = append(boxStyle, style.Background(st.surface), style.Radius(12), style.BorderWidth(1), style.BorderColor(pal.Border))
		}
		ui.Column().Key("tray-root").Style(boxStyle...).Children(func() {
			a.trayHeader(st, onOpen)
			a.trayTransport(st, onOpen)
			a.trayQuickCard(st, trayVolSig)
			ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(st.divider))
				// 文字按钮自带 8px 内边距，左右外扩让图标与上方内容边缘对齐
				ui.Row().Style(style.AlignSelf(style.Stretch), style.Margin(0, -8, 0, -8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
					trayTextButton(st, iconMiniWin, "打开主窗口", "打开主窗口").Key("tray-open-main").OnClick(func() {
						onOpen(trayOpenMain)
					})
					trayTextButton(st, iconTrayPower, "退出", "退出 MyBilibili").Key("tray-quit").OnClick(func() {
						onQuit()
					})
				})
			})
		})
	})
}

// trayHeader 正在播放头区：封面 + 歌名/UP 主（点击唤出主窗口）+ 红心。
func (a *App) trayHeader(st trayStyle, onOpen func(trayOpenTarget)) {
	pal := st.pal
	ui.Dynamic(func() {
		_ = a.trayRev.Get()
		_ = a.playRev.Get()
		_ = a.dataRev.Get()
		snap := a.trayPlayer.Snapshot()

		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
			label := "打开 MyBilibili"
			target := trayOpenMain
			if snap.Track != nil {
				label = "打开正在播放"
				target = trayOpenNowPlaying
			}
			ui.ButtonBase().Key("tray-head").Style(
				style.Grow(1), style.MinWidth(0), style.Padding(3), style.Margin(0, 0, 0, -3),
				style.Radius(12), style.Cursor(style.CursorPointer),
				style.Background(style.Transparent),
				style.Hover(style.Background(st.hover)),
				style.Pressed(style.Background(pal.Press)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
			).FocusRing(false).Label(label).Tooltip(label).OnClick(func() {
				onOpen(target)
			}).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
					if snap.Track != nil {
						ui.Box().Key("tray-cover").Style(
							style.Width(52), style.Height(52), style.Radius(9), style.Overflow(style.Clip),
							style.NoShrink(true), style.Background(st.chip),
							style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Color: style.RGBA(0, 0, 0, 0.14)}),
						).Children(func() {
							a.renderLiveCover(snap.Track.CoverURL, 20, pal.TextMuted)
						})
					} else {
						ui.Box().Key("tray-cover").Style(
							style.Width(52), style.Height(52), style.Radius(9), style.Overflow(style.Clip),
							style.NoShrink(true), style.Background(st.chip),
							style.Align(style.Center), style.Justify(style.Center),
						).Children(func() {
							ui.Icon(iconMusic).Style(style.Width(22), style.Height(22), style.TextColor(pal.TextMuted))
						})
					}
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
						title, sub := "尚未播放", "从主窗口挑一首歌开始听吧"
						if snap.Track != nil {
							title, sub = snap.Track.DisplayTitle(), snap.Track.Subtitle()
							if snap.StatusText != "" {
								sub = snap.StatusText
							} else if sub == "" {
								sub = "哔哩哔哩"
							}
						}
						titleColor := pal.Text
						if snap.Track == nil {
							titleColor = pal.TextSecondary
						}
						ui.Text(title).Style(style.FontSize(14), style.FontWeight(700), style.TextColor(titleColor), style.SingleLine(true))
						ui.Text(sub).Style(style.FontSize(12), style.TextColor(pal.TextMuted), style.SingleLine(true))
					})
				})
			})

			if snap.Track != nil {
				tr := *snap.Track
				liked := a.store.IsFavorite(tr.Key())
				icon, color, hLabel := iconHeart, pal.TextSecondary, "喜欢"
				if liked {
					icon, color, hLabel = iconHeartFill, pal.Accent, "取消喜欢"
				}
				iconButton(icon, 17, color, hLabel).Key("tray-like").Style(style.NoShrink(true)).OnClick(func() {
					if nowLiked, err := a.store.ToggleFavorite(tr); err == nil {
						a.bumpData()
						a.bumpTray()
						if nowLiked {
							a.showToast("已加入我喜欢的音乐")
						} else {
							a.showToast("已取消喜欢")
						}
					}
				})
			}
		})
	})
}

// trayTransport 进度条 + 时间 + 核心播控行。
func (a *App) trayTransport(st trayStyle, onOpen func(trayOpenTarget)) {
	pal := st.pal
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		scrubber(
			&a.trayScrub,
			a.trayRev,
			func() time.Duration { return a.trayPlayer.Snapshot().Position },
			func() time.Duration { return a.trayPlayer.Snapshot().Duration },
			func() float64 { return a.trayPlayer.Snapshot().Speed },
			func() bool { return a.trayPlayer.Snapshot().Playing },
			pal.Text.Alpha(0.14),
			pal.Text.Alpha(0.86),
			14,
			func(target time.Duration) {
				if a.trayPlayer.Snapshot().Track != nil {
					a.trayPlayer.Seek(target)
					a.bumpTray()
				}
			},
		).Key("tray-scrub").Style(style.Width(style.Fill)).Disabled(func() bool {
			_ = a.trayRev.Get()
			_ = a.playRev.Get()
			return a.trayPlayer.Snapshot().Track == nil
		})
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text(func() string {
				_ = a.trayRev.Get()
				_ = a.playRev.Get()
				return formatDuration(a.trayPlayer.Snapshot().Position)
			}).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.NoWrap(true))
			ui.Text(func() string {
				_ = a.trayRev.Get()
				_ = a.playRev.Get()
				return formatDuration(a.trayPlayer.Snapshot().Duration)
			}).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.NoWrap(true))
		})
	})

	ui.Dynamic(func() {
		_ = a.trayRev.Get()
		_ = a.playRev.Get()
		snap := a.trayPlayer.Snapshot()
		hasTrack := snap.Track != nil

		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
			loopIcon, loopColor := iconRepeat, pal.TextSecondary
			switch snap.LoopMode {
			case player.LoopOne:
				loopIcon, loopColor = iconRepeat1, pal.Accent
			case player.LoopShuffle:
				loopIcon, loopColor = iconShuffle, pal.Accent
			}
			iconButton(loopIcon, 15, loopColor, "播放模式："+snap.LoopMode.Label()).Key("tray-loop").OnClick(func() {
				a.trayPlayer.CycleLoopMode()
				a.bumpTray()
			})
			iconButton(iconPrev, 18, pal.Text, "上一首").Key("tray-prev").Disabled(!hasTrack).OnClick(func() {
				a.trayPlayer.Previous()
				a.bumpTray()
			})
			trayPlayButton(st, snap.Playing, hasTrack).Key("tray-play").Disabled(!hasTrack).OnClick(func() {
				a.trayPlayer.TogglePlayPause()
				a.bumpTray()
			})
			iconButton(iconNext, 18, pal.Text, "下一首").Key("tray-next").Disabled(!hasTrack).OnClick(func() {
				a.trayPlayer.Next()
				a.bumpTray()
			})
			mvColor := pal.TextSecondary
			if snap.VideoMode != player.VideoOff {
				mvColor = pal.Accent
			}
			iconButton(iconTrayMV, 16, mvColor, "在主窗口看 MV").Key("tray-mv").Disabled(!hasTrack).OnClick(func() {
				onOpen(trayOpenMV)
			})
		})
	})
}

// trayQuickCard 音量条 + 快捷胶囊 + 行内展开区（音质 / 接下来播放）。
func (a *App) trayQuickCard(st trayStyle, volSig *ui.Signal[float64]) {
	pal := st.pal
	ui.Column().Style(style.Width(style.Fill), style.Radius(12), style.Background(st.section), style.Padding(6, 10, 10, 10), style.Gap(8)).Children(func() {
		// 音量行（滑块持久挂载，不随播放刷新重建）
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(4)).Children(func() {
			ui.Dynamic(func() {
				_ = a.trayRev.Get()
				_ = a.playRev.Get()
				snap := a.trayPlayer.Snapshot()
				muteLabel := "静音"
				if snap.Muted {
					muteLabel = "取消静音"
				}
				iconButton(volumeIcon(snap.Volume, snap.Muted), 15, pal.TextSecondary, muteLabel).Key("tray-mute").Style(style.Margin(0, 0, 0, -6)).OnClick(func() {
					a.trayPlayer.ToggleMute()
					a.bumpTray()
				})
			})
			a.trayVolumeSlider(st, volSig)
			ui.Text(func() string {
				return fmt.Sprintf("%d%%", int(volSig.Get()*100+0.5))
			}).Style(style.FontSize(11), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.Width(34), style.TextAlign(style.End), style.NoWrap(true))
		})

		// 快捷胶囊 + 行内展开区
		ui.Dynamic(func() {
			_ = a.trayRev.Get()
			_ = a.playRev.Get()
			_ = a.uiRev.Get()
			snap := a.trayPlayer.Snapshot()
			hasQuality := snap.Track != nil && snap.AudioQuality != ""
			subPanel := a.traySubPanel
			if subPanel == traySubQuality && !hasQuality {
				subPanel = traySubNone
			}

			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				if deskSupported {
					trayChip(st, iconDesk, "桌面歌词", "桌面歌词", a.deskCfg.Enabled, false, nil).Key("tray-desk").OnClick(func() {
						a.SetDeskEnabled(!a.deskCfg.Enabled)
						a.bumpTray()
					})
					lockIcon, lockLabel := iconUnlock, "锁定桌面歌词"
					if a.deskCfg.Locked {
						lockIcon, lockLabel = iconLock, "解锁桌面歌词"
					}
					lock := trayChip(st, lockIcon, "", lockLabel, a.deskCfg.Locked, false, nil).Key("tray-desk-lock")
					if !a.deskCfg.Enabled {
						lock.Style(style.BorderWidth(1), style.BorderColor(pal.Text.Alpha(0.12)))
					}
					lock.Disabled(!a.deskCfg.Enabled).OnClick(func() {
						a.SetDeskLocked(!a.deskCfg.Locked)
						a.bumpTray()
					})
				}
				ui.Spacer()
				if hasQuality {
					open := subPanel == traySubQuality
					trayChip(st, nil, snap.AudioQuality, "切换音质", false, open, &open).Key("tray-quality").OnClick(func() {
						a.toggleTraySubPanel(traySubQuality)
						if a.traySubPanel == traySubQuality && len(snap.AvailableQualities) == 0 {
							a.trayPlayer.EnsureStreamOptions()
						}
						a.bumpTray()
					})
				}
				open := subPanel == traySubQueue
				trayChip(st, iconQueue, fmt.Sprintf("%d", len(snap.Queue)), "待播队列", false, open, &open).Key("tray-queue").OnClick(func() {
					a.toggleTraySubPanel(traySubQueue)
					a.bumpTray()
				})
			})

			switch subPanel {
			case traySubQuality:
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(st.divider))
				a.trayQualityList(st, snap)
			case traySubQueue:
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(st.divider))
				a.trayQueueList(st, snap)
			}
		})
	})
}

func (a *App) toggleTraySubPanel(which int) {
	if a.traySubPanel == which {
		a.traySubPanel = traySubNone
	} else {
		a.traySubPanel = which
	}
}

// trayVolumeSlider 横向自绘音量条：拖拽/点击调节 0..1，滚轮微调，平滑同步主播放器。
func (a *App) trayVolumeSlider(st trayStyle, volSig *ui.Signal[float64]) {
	pal := st.pal
	const knobPad float32 = 7
	hotSig := ui.NewSignal(false)
	held := false
	hotAnim := ui.AnimateTo(func() float32 {
		if hotSig.Get() {
			return 1
		}
		return 0
	}, ui.Snappy)

	applyVol := func(nv float64) {
		volSig.Set(nv)
		a.trayPlayer.SetVolume(nv)
		_ = a.store.SetVolume(nv)
		a.bumpTray()
	}

	sl := ui.SliderBase(volSig, 0, 1).Key("tray-vol").Style(
		style.Grow(1), style.Height(22), style.Padding(0, knobPad), style.Cursor(style.CursorPointer),
	).FocusRing(false).Label("音量")
	sl.OnScroll(func(ev ui.ScrollEvent) bool {
		return handleVolumeScroll(ev, volSig.Peek(), applyVol)
	})
	sl.OnHover(func(in bool) {
		hotSig.Set(in || held)
		sl.Repaint()
	})
	sl.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				held = true
				hotSig.Set(true)
				sl.Repaint()
			}
		case ui.PointerRelease, ui.PointerCancel:
			if held {
				held = false
				hotSig.Set(false)
				sl.Repaint()
			}
		}
	})
	sl.OnChange(func() {
		applyVol(volSig.Peek())
		sl.Repaint()
	})
	ui.Effect(func() {
		_ = volSig.Get()
		_ = hotAnim.Get()
		sl.Repaint()
	})
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		hot := hotAnim.Peek()
		vol := volSig.Peek()
		thick := 4 + 1.5*hot
		x0, x1 := r.X+knobPad, r.X+r.W-knobPad
		span := max(float32(1), x1-x0)
		frac := float32(min(1, max(0, vol)))
		head := x0 + span*frac
		y := r.Y + (r.H-thick)/2
		p.Fill(ui.Rect{X: x0, Y: y, W: span, H: thick}, pal.Text.Alpha(0.14), thick/2)
		if head > x0 {
			p.Fill(ui.Rect{X: x0, Y: y, W: max(thick, head-x0), H: thick}, pal.Text.Alpha(0.82), thick/2)
		}
		k := 10 + 2*hot
		knob := ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}
		p.Shadow(knob, k/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.28))
		p.Fill(knob, colorWhite, k/2)
	})
}

// trayQualityList 行内展开的音质档位列表。
func (a *App) trayQualityList(st trayStyle, snap player.Snapshot) {
	pal := st.pal
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Padding(0, 8, 2, 8)).Children(func() {
			ui.Text("选择音质").Style(style.FontSize(12), style.FontWeight(700), style.TextColor(pal.Text), style.NoWrap(true))
			ui.Text("默认："+audioPrefLabel(snap.PreferredAudioID)).Style(style.FontSize(10.5), style.TextColor(pal.TextMuted), style.NoWrap(true))
		})
		if snap.OfflinePlaying {
			ui.Box().Style(style.Width(style.Fill), style.Padding(4, 8), style.Radius(6), style.Background(pal.AccentSoft)).Children(func() {
				ui.Text("当前正播本地离线文件").Style(style.FontSize(11), style.TextColor(pal.Accent), style.NoWrap(true))
			})
		}
		if len(snap.AvailableQualities) == 0 {
			msg := "暂无可切换的其他音质"
			if snap.OfflinePlaying {
				msg = "正在获取在线可选音质…"
			}
			ui.Text(msg).Style(style.FontSize(12), style.TextColor(pal.TextMuted), style.Padding(6, 8))
			return
		}
		for _, opt := range snap.AvailableQualities {
			o := opt
			active := !snap.OfflinePlaying && snap.AudioQualityID == o.ID
			bg, fg := style.Transparent, pal.Text
			hover := style.Hover(style.Background(st.hover))
			if active {
				bg, fg = pal.AccentSoft, pal.Accent
				hover = style.Of()
			}
			ui.ButtonBase().Key(fmt.Sprintf("tray-q-%d", o.ID)).Style(
				style.Width(style.Fill), style.Padding(6, 8), style.Radius(8), style.Cursor(style.CursorPointer),
				style.Background(bg), hover,
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
			).FocusRing(false).Label(o.Label).Checked(active).OnClick(func() {
				if !active {
					a.trayPlayer.SelectAudioQuality(o.ID)
				}
				a.traySubPanel = traySubNone
				a.bumpTray()
			}).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
					ui.Text(o.Label).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(fg), style.NoWrap(true), style.Grow(1))
					hint := ""
					if o.IsFLAC {
						hint = "FLAC"
					} else if o.Bandwidth > 0 {
						hint = fmt.Sprintf("%d kbps", o.Bandwidth/1000)
					}
					if hint != "" {
						ui.Text(hint).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.NoWrap(true))
					}
					ui.Box().Style(style.Width(14), style.Height(14), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						if active {
							ui.Icon(iconCheck).Style(style.Width(13), style.Height(13), style.TextColor(pal.Accent))
						}
					})
				})
			})
		}
	})
}

// trayQueueList 行内展开的「接下来播放」列表：可见 4 行、超出滚动，点击直接切歌。
func (a *App) trayQueueList(st trayStyle, snap player.Snapshot) {
	pal := st.pal
	start := snap.QueueIndex + 1
	if start < 0 {
		start = 0
	}
	upcoming := max(0, len(snap.Queue)-start)
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Padding(0, 8, 2, 8)).Children(func() {
			ui.Text("接下来播放").Style(style.FontSize(12), style.FontWeight(700), style.TextColor(pal.Text), style.NoWrap(true))
			ui.Textf("共 %d 首", upcoming).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.NoWrap(true))
		})
		if upcoming == 0 {
			msg := "已经是最后一首了"
			if len(snap.Queue) == 0 {
				msg = "队列还是空的"
			}
			ui.Text(msg).Style(style.FontSize(12), style.TextColor(pal.TextMuted), style.Padding(6, 8))
			return
		}
		end := min(len(snap.Queue), start+trayQueueMax)
		svStyle := []style.Attr{style.Width(style.Fill)}
		if end-start > trayQueueVisible {
			svStyle = append(svStyle, style.Height(float32(trayQueueVisible*trayQueueRowH)))
		}
		ui.ScrollView().Key("tray-queue-scroll").Style(svStyle...).Children(func() {
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				for i := start; i < end; i++ {
					tr := snap.Queue[i]
					idx := i
					ui.ButtonBase().Key(fmt.Sprintf("tray-qi-%d-%s", idx, tr.Key())).Style(
						style.Width(style.Fill), style.Height(trayQueueRowH), style.Padding(0, 8),
						style.Radius(8), style.Align(style.Center), style.Cursor(style.CursorPointer),
						style.Background(style.Transparent),
						style.Hover(style.Background(st.hover)),
						ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
					).FocusRing(false).Label(tr.DisplayTitle()).OnClick(func() {
						a.trayPlayer.PlayAt(idx)
						a.bumpTray()
					}).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
							ui.Box().Key(fmt.Sprintf("tray-qc-%d", idx)).Style(
								style.Width(32), style.Height(32), style.Radius(6), style.Overflow(style.Clip),
								style.NoShrink(true), style.Background(st.chip),
							).Children(func() {
								a.renderLiveCover(tr.CoverURL, 12, pal.TextMuted)
							})
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
								ui.Text(tr.DisplayTitle()).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(pal.Text), style.SingleLine(true))
								ui.Text(tr.Subtitle()).Style(style.FontSize(11), style.TextColor(pal.TextMuted), style.SingleLine(true))
							})
							ui.Text(formatSeconds(tr.Duration)).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.NoWrap(true), style.NoShrink(true))
						})
					})
				}
			})
		})
	})
}

// trayPlayButton 浮层居中 38×38 圆形主播放/暂停按钮，带悬停/按压缩放反馈。
func trayPlayButton(st trayStyle, playing, enabled bool) ui.Element {
	label := "播放"
	icon := iconPlay
	if playing {
		label = "暂停"
		icon = iconPause
	}
	fill, ink := st.playFill, st.playInk
	if !enabled {
		fill, ink = st.chipHot, st.pal.TextSecondary
	}
	const box, iconSize float32 = 38, 16
	b := ui.ButtonBase().Style(
		style.Width(box), style.Height(box), style.Radius(box/2),
		style.Background(fill), style.TextColor(ink),
		style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
		style.Hover(style.Scale(1.05)),
		style.Pressed(style.Scale(0.91)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}),
	).FocusRing(false).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(ink))
	})
	return b
}

// trayChip 紧凑胶囊开关：可带图标、文字与展开箭头；on 为开启高亮，expanded 非空时显示展开箭头。
func trayChip(st trayStyle, icon *ui.SVG, text, label string, on, open bool, expanded *bool) ui.Element {
	pal := st.pal
	sizeAttr := style.Padding(0, 10)
	if text == "" {
		sizeAttr = style.Width(28)
	}
	bg, fg := st.chip, pal.TextSecondary
	hoverBg, hoverFg := st.chipHot, pal.Text
	switch {
	case on:
		bg, fg = pal.AccentSoft, pal.Accent
		hoverBg, hoverFg = pal.Accent.Alpha(0.22), pal.Accent
	case open:
		bg, fg = st.chipHot, pal.Text
	}
	b := ui.ButtonBase().Style(
		style.Height(28), sizeAttr, style.Radius(14),
		style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
		style.Cursor(style.CursorPointer),
		style.Background(bg), style.TextColor(fg),
		style.Hover(style.Background(hoverBg), style.TextColor(hoverFg)),
		style.Pressed(style.Scale(0.95)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}),
	).FocusRing(false).Label(label).Tooltip(label).Checked(on || open)
	b.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(style.Width(14), style.Height(14), style.TextColor(fg))
			}
			if text != "" {
				ui.Text(text).Style(style.FontSize(11.5), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(fg), style.NoWrap(true))
			}
			if expanded != nil {
				chev := iconDown
				if *expanded {
					chev = iconTrayUp
				}
				ui.Icon(chev).Style(style.Width(11), style.Height(11), style.TextColor(fg.Alpha(0.75)))
			}
		})
	})
	return b
}

// trayTextButton 底栏轻量文字按钮（图标 + 文字，悬停浮现柔和底色）。
func trayTextButton(st trayStyle, icon *ui.SVG, text, label string) ui.Element {
	pal := st.pal
	b := ui.ButtonBase().Style(
		style.Height(28), style.Padding(0, 8), style.Radius(8),
		style.Align(style.Center), style.Cursor(style.CursorPointer),
		style.Background(style.Transparent), style.TextColor(pal.TextSecondary),
		style.Hover(style.Background(st.hover), style.TextColor(pal.Text)),
		style.Pressed(style.Background(pal.Press), style.TextColor(pal.Text)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
	).FocusRing(false).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
			ui.Text(text).Style(style.FontSize(12), style.FontWeight(500), style.NoWrap(true))
		})
	})
	return b
}
