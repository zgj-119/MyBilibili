package app

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"mybilibili/internal/bilibili"
	"mybilibili/internal/library"
	"mybilibili/internal/lyrics"
	"mybilibili/internal/player"
)

// mobilePalette 定义移动端专用的分层中性表面色板，彻底去边框化、以明度层次和柔和阴影区分层级。
type mobilePalette struct {
	Dark           bool
	Canvas         style.Color // 页面底色
	Surface        style.Color // 分组卡片与媒体卡片底色
	SurfaceRaised  style.Color // 胶囊输入框、筛选芯片、分段槽与圆形按钮底色
	SegmentActive  style.Color // 分段控件选中滑块底色
	NavBg          style.Color // 底部导航栏底色
	MiniBg         style.Color // 悬浮迷你播放条底色
	SheetBg        style.Color // 底部抽屉底色
	Hairline       style.Color // 极淡发丝分割线
	Text           style.Color // 主文字
	TextSub        style.Color // 次级文字
	TextMuted      style.Color // 弱化提示文字
	Accent         style.Color // 品牌强调色（克制使用）
	AccentSoft     style.Color // 强调色柔和浅底
	ChipActiveBg   style.Color // 高对比度选中筛选胶囊底色
	ChipActiveText style.Color // 高对比度选中筛选胶囊文字色
	Danger         style.Color // 警示色
	Overlay        style.Color // 抽屉背板遮罩
}

func mobilePaletteFor(dark bool) mobilePalette {
	if dark {
		accent := style.Hex("#F25568")
		return mobilePalette{
			Dark:           true,
			Canvas:         style.Hex("#0E0E12"),
			Surface:        style.Hex("#18181F"),
			SurfaceRaised:  style.Hex("#22222C"),
			SegmentActive:  style.Hex("#30303D"),
			NavBg:          style.Hex("#111116"),
			MiniBg:         style.Hex("#22222C"),
			SheetBg:        style.Hex("#1A1A22"),
			Hairline:       style.RGBA(255, 255, 255, 0.06),
			Text:           style.Hex("#F5F5F7"),
			TextSub:        style.Hex("#9A9AA8"),
			TextMuted:      style.Hex("#686876"),
			Accent:         accent,
			AccentSoft:     accent.Alpha(0.15),
			ChipActiveBg:   style.Hex("#F5F5F7"),
			ChipActiveText: style.Hex("#0E0E12"),
			Danger:         style.Hex("#FF6473"),
			Overlay:        style.RGBA(0, 0, 0, 0.64),
		}
	}
	accent := style.Hex("#E4435C")
	return mobilePalette{
		Dark:           false,
		Canvas:         style.Hex("#F3F4F8"),
		Surface:        style.Hex("#FFFFFF"),
		SurfaceRaised:  style.Hex("#E8EAF0"),
		SegmentActive:  style.Hex("#FFFFFF"),
		NavBg:          style.Hex("#FFFFFF"),
		MiniBg:         style.Hex("#FFFFFF"),
		SheetBg:        style.Hex("#FFFFFF"),
		Hairline:       style.RGBA(15, 23, 42, 0.06),
		Text:           style.Hex("#141418"),
		TextSub:        style.Hex("#626270"),
		TextMuted:      style.Hex("#8E8E9C"),
		Accent:         accent,
		AccentSoft:     accent.Alpha(0.11),
		ChipActiveBg:   style.Hex("#141418"),
		ChipActiveText: style.Hex("#FFFFFF"),
		Danger:         style.Hex("#D93848"),
		Overlay:        style.RGBA(15, 23, 42, 0.42),
	}
}

func hapticSelection() {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		mygo.Haptics.Selection()
	}
}

func (a *App) isMobileLayout() bool {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return true
	}
	w := ui.Current().Size().Peek().Width
	return w > 0 && w < 720
}

func (a *App) isMobileLayoutTracked() bool {
	w := ui.Current().Size().Get().Width
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return true
	}
	return w > 0 && w < 720
}

func (a *App) syncMobileSystemBars() {
	if a.isHeadless || (runtime.GOOS != "android" && runtime.GOOS != "ios") {
		return
	}
	desired := mygo.BarStyleLight
	if !a.nowPlayingOpen && !a.darkMode && !a.hasMobileSheetOpen() {
		desired = mygo.BarStyleDark
	}
	if desired != a.lastBarStyle {
		a.lastBarStyle = desired
		mygo.SystemBars.SetStyle(desired)
	}
}

func (a *App) mobileActiveNavTab() int {
	switch a.page {
	case PageDiscover:
		return 0
	case PageSearch:
		return 1
	case PageSettings:
		return 3
	default:
		return 2
	}
}

func (a *App) effectiveMobileLibTab() int {
	switch a.page {
	case PageFavorites:
		return 0
	case PageBiliFolders:
		return 1
	case PagePlaylist:
		return 2
	case PageDownloads:
		return 3
	case PageHistory:
		return 4
	default:
		return a.mobileLibTab
	}
}

func (a *App) selectMobileLibraryTab(tab int) {
	a.mobileLibTab = tab
	switch tab {
	case 0:
		a.page = PageFavorites
	case 1:
		a.page = PageBiliFolders
	case 2:
		a.page = PagePlaylist
		if a.selectedPlaylist == "" {
			pls := a.store.Playlists()
			if len(pls) > 0 {
				a.selectedPlaylist = pls[0].ID
			}
		}
	case 3:
		a.page = PageDownloads
	case 4:
		a.page = PageHistory
	}
	a.bumpUI()
}

func (a *App) hasMobileSheetOpen() bool {
	return a.queueDrawerOpen || a.commentSheetOpen || a.loginModalOpen || a.lyricModalOpen || (a.addToPlModalOpen && a.addToPlTrack != nil) || a.mobileNewPlSheetOpen || a.renamePlModalOpen
}

// ---------------------------------------------------------------------------
// 移动端专用精致基础组件
// ---------------------------------------------------------------------------

func mobCardAttr(mp mobilePalette, radius float32) style.Attr {
	if mp.Dark {
		return style.Of(style.Radius(radius), style.Background(mp.Surface))
	}
	return style.Of(
		style.Radius(radius),
		style.Background(mp.Surface),
		style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 10, Spread: 0, Color: style.RGBA(15, 23, 42, 0.06)}),
	)
}

func mobileSwitch(on bool, label string, onToggle func()) ui.Element {
	sig := ui.NewSignal(on)
	return mobile.Switch(sig, label).OnClick(func() {
		sig.Set(!sig.Peek())
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			mygo.Haptics.Light()
		}
		if onToggle != nil {
			onToggle()
		}
	})
}

func mobCircleIconBtn(icon *ui.SVG, iconSize, boxSize float32, fg, bg style.Color, label string) ui.Element {
	bgCol := bg
	pressBg := fg.Alpha(0.14)
	if bgCol.A > 0 {
		pressBg = bgCol.Alpha(min(float32(1), float32(bgCol.A)/255+0.12))
	} else {
		bgCol = style.Transparent
	}
	b := ui.ButtonBase().Style(
		style.Width(boxSize), style.Height(boxSize), style.Radius(boxSize/2),
		style.Background(bgCol), style.TextColor(fg),
		style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
		style.Pressed(style.Scale(0.90), style.Background(pressBg)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}),
	).FocusRing(false).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(iconSize), style.Height(iconSize))
	})
	return b
}

func mobActionPill(icon *ui.SVG, text string, bg, fg style.Color, height float32) ui.Element {
	b := ui.ButtonBase().Style(
		style.Height(height), style.Padding(0, 14), style.Radius(height/2),
		style.Background(bg), style.TextColor(fg),
		style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
		style.Pressed(style.Scale(0.94)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
	).FocusRing(false).Label(text)
	b.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(5)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(style.Width(13), style.Height(13), style.TextColor(fg))
			}
			ui.Text(text).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(fg), style.NoWrap(true))
		})
	})
	return b
}

func mobChip(text string, active bool, mp mobilePalette) ui.Element {
	bg := mp.SurfaceRaised
	fg := mp.TextSub
	weight := style.Weight(500)
	if active {
		bg = mp.ChipActiveBg
		fg = mp.ChipActiveText
		weight = 700
	}
	b := ui.ButtonBase().Style(
		style.Height(32), style.Padding(0, 14), style.Radius(16), style.NoShrink(true),
		style.Background(bg), style.TextColor(fg),
		style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
		style.Pressed(style.Scale(0.94)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
	).FocusRing(false).Label(text)
	b.Children(func() {
		ui.Text(text).Style(style.FontSize(12.5), style.FontWeight(weight), style.TextColor(fg), style.NoWrap(true))
	})
	return b
}

func mobSegmentedControl(keyPrefix string, labels []string, activeIdx int, mp mobilePalette, onSelect func(int)) {
	n := len(labels)
	if n == 0 {
		return
	}
	if activeIdx < 0 {
		activeIdx = 0
	}
	if activeIdx >= n {
		activeIdx = n - 1
	}

	at := float32(activeIdx)
	track := ui.Row().Key(keyPrefix+"-track").Style(
		style.Width(style.Fill), style.Height(38), style.Padding(3),
		style.Radius(19), style.Background(mp.SurfaceRaised),
	)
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
				p.Fill(ui.Rect{X: sx - 0.5, Y: r.Y + 10, W: 1, H: r.H - 20}, mp.TextMuted.Alpha(0.22*alpha), 0.5)
			}
		}
		pillR := ui.Rect{X: r.X + 3 + at*segW, Y: r.Y + 3, W: segW, H: r.H - 6}
		if !mp.Dark {
			p.Shadow(pillR, 16, 0, 1, 3, 0, style.RGBA(15, 23, 42, 0.10))
			p.Shadow(pillR, 16, 0, 3, 8, 0, style.RGBA(15, 23, 42, 0.06))
		}
		p.Fill(pillR, mp.SegmentActive, 16)
	})
	track.Children(func() {
		for i, lbl := range labels {
			idx := i
			active := idx == activeIdx
			fg := mp.TextSub
			weight := style.Weight(500)
			if active {
				fg = mp.Text
				weight = 700
			}
			seg := ui.ButtonBase().Key(fmt.Sprintf("%s-%d", keyPrefix, idx)).Style(
				style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Radius(16),
				style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
			).FocusRing(false).Label(lbl)
			seg.Children(func() {
				ui.Text(lbl).Style(style.FontSize(13), style.FontWeight(weight), style.TextColor(fg), style.NoWrap(true))
			})
			if onSelect != nil {
				seg.OnClick(func() {
					hapticSelection()
					onSelect(idx)
				})
			}
		}
	})
}

func mobHeroPlayButton(playing bool) ui.Element {
	label := "播放"
	svg := iconPlay
	if playing {
		label = "暂停"
		svg = iconPause
	}
	const box float32 = 64
	const iconSize float32 = 28
	b := ui.ButtonBase().Style(
		style.Width(box), style.Height(box), style.Radius(box/2),
		style.Background(colorWhite), style.TextColor(colorInk),
		style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: style.RGBA(0, 0, 0, 0.36)}),
		style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
		style.Pressed(style.Scale(0.91)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
	).FocusRing(false).Label(label)
	b.Children(func() {
		ui.Icon(svg).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(colorInk))
	})
	return b
}

func mobEmptyState(icon *ui.SVG, title, subtitle, ctaLabel, ctaKey string, onCTA func(), mp mobilePalette) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(48, 24, 32, 24), style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Box().Style(
			style.Width(56), style.Height(56), style.Radius(28),
			style.Background(mp.SurfaceRaised), style.Align(style.Center), style.Justify(style.Center),
		).Children(func() {
			ui.Icon(icon).Style(style.Width(24), style.Height(24), style.TextColor(mp.TextSub))
		})
		ui.Text(title).Style(style.FontSize(15.5), style.FontWeight(700), style.TextColor(mp.Text), style.TextAlign(style.Center))
		if subtitle != "" {
			ui.Text(subtitle).Style(style.FontSize(12.5), style.TextColor(mp.TextSub), style.TextAlign(style.Center), style.MaxWidth(292))
		}
		if ctaLabel != "" && onCTA != nil {
			ui.Box().Style(style.Padding(6, 0, 0, 0)).Children(func() {
				btn := mobActionPill(nil, ctaLabel, mp.Accent, colorWhite, 38)
				if ctaKey != "" {
					btn = btn.Key(ctaKey)
				}
				btn.OnClick(onCTA)
			})
		}
	})
}

func mobSectionHeader(title string, mp mobilePalette) {
	ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.TextSub), style.Padding(0, 4))
}

func mobSettingsFooter(text string, mp mobilePalette) {
	ui.Text(text).Style(style.FontSize(12), style.TextColor(mp.TextMuted), style.Padding(0, 12))
}

func mobIndentedDivider(leftInset float32, mp mobilePalette) {
	ui.Box().Style(style.Width(style.Fill), style.Padding(0, 0, 0, leftInset)).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(0.5), style.Background(mp.Hairline))
	})
}

// ---------------------------------------------------------------------------
// Vaul 风格垂直拖拽手势（底部抽屉与全屏播放页共用，基于窗口坐标防抖动）
// ---------------------------------------------------------------------------

type dragSample struct {
	t time.Time
	y float32
}

type mobVerticalDrag struct {
	c         *ui.Context
	at        *ui.Signal[float32]
	dragging  *ui.Signal[bool]
	maxDist   func() float32
	damp      float32
	onMove    func(pos float32)
	onRelease func(pull, velocity float32)
	startY    float32
	rawPull   float32
	samples   [4]dragSample
	n         int
}

func newMobVerticalDrag(c *ui.Context, damp float32, maxDist func() float32) *mobVerticalDrag {
	return &mobVerticalDrag{
		c:        c,
		at:       ui.NewSignal[float32](0),
		dragging: ui.NewSignal(false),
		maxDist:  maxDist,
		damp:     damp,
	}
}

func (d *mobVerticalDrag) attach(el ui.Element) ui.Element {
	return el.DragAxis(style.Vertical).OnPointer(d.pointer)
}

func (d *mobVerticalDrag) transition() *ui.Transition {
	if d.dragging.Get() {
		return nil
	}
	return &ui.Transition{Animation: ui.Animation{Spring: vaulSheetSpring}, Pose: true, Radius: true, Colors: true}
}

func (d *mobVerticalDrag) sample(t time.Time, y float32) {
	if d.n < len(d.samples) {
		d.samples[d.n] = dragSample{t: t, y: y}
		d.n++
		return
	}
	copy(d.samples[:], d.samples[1:])
	d.samples[len(d.samples)-1] = dragSample{t: t, y: y}
}

func (d *mobVerticalDrag) velocity() float32 {
	if d.n < 2 {
		return 0
	}
	a, b := d.samples[0], d.samples[d.n-1]
	dt := float32(b.t.Sub(a.t).Seconds())
	if dt <= 0.001 {
		return 0
	}
	return (b.y - a.y) / dt
}

func (d *mobVerticalDrag) pointer(ev ui.PointerEvent) {
	y := ev.Window.Y
	now := d.c.Now()
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		d.startY = y
		d.rawPull = 0
		d.n = 0
		d.sample(now, y)
		d.dragging.Set(true)
	case ui.PointerMove:
		if !d.dragging.Peek() {
			return
		}
		d.sample(now, y)
		d.rawPull = y - d.startY
		maxD := float32(600)
		if d.maxDist != nil {
			if m := d.maxDist(); m > 0 {
				maxD = m
			}
		}
		pos := rubberband(d.rawPull, 0, maxD, d.damp)
		d.at.Set(pos)
		if d.onMove != nil {
			d.onMove(pos)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if !d.dragging.Peek() {
			return
		}
		d.sample(now, y)
		pull := d.rawPull
		vel := d.velocity()
		d.rawPull = 0
		d.dragging.Set(false)
		d.at.Set(0)
		if d.onRelease != nil {
			d.onRelease(pull, vel)
		}
	}
}

// vaulDepthReader 计算底部抽屉打开时的背景微缩景深值（0..1，无头模式跳过弹簧直出）。
func (a *App) vaulDepthReader() func() float32 {
	target := ui.NewMemo(func() float32 {
		_ = a.uiRev.Get()
		if !a.hasMobileSheetOpen() {
			return 0
		}
		v := a.mobSheetDrag.open.Get()
		if v <= 0 && !a.mobSheetDrag.held.Get() {
			return 1
		}
		return v
	})
	if a.isHeadless {
		return target.Get
	}
	anim := ui.Spring(target.Get, vaulSheetSpring)
	return anim.Get
}

// ---------------------------------------------------------------------------
// 主壳层（主内容 + 悬浮圆角迷你播放条 + 极简无框底部导航）
// ---------------------------------------------------------------------------

func (a *App) renderMobileShell(pal Palette) {
	mp := mobilePaletteFor(pal.Dark)
	depthVal := a.vaulDepthReader()
	hasTrack := ui.NewMemo(func() bool {
		_ = a.playRev.Get()
		return a.player.Snapshot().Track != nil
	})

	outer := ui.Box().Key("mob-shell-outer").Style(
		style.Width(style.Fill), style.Height(style.Fill),
		style.Background(func() style.Color {
			d := depthVal()
			if d > 0.005 {
				return mp.Canvas.Mix(style.Hex("#050508"), min(float32(1), d))
			}
			return mp.Canvas
		}),
	)

	outer.Children(func() {
		shell := ui.Column().Key("mob-shell-root").Style(
			style.Width(style.Fill), style.Height(style.Fill), style.Background(mp.Canvas),
			ui.LivePose(func() style.Transform {
				d := depthVal()
				if d > 0.005 {
					return style.Transform{Y: 6 * d, Scale: 1 - 0.045*d}
				}
				return style.Transform{Scale: 1}
			}),
			style.Dynamic(func() style.Attr {
				d := depthVal()
				if d > 0.005 {
					return style.Of(style.Radius(18*d), style.Overflow(style.Clip))
				}
				return style.Of(style.Radius(0))
			}),
		)
		shell.Children(func() {
			ui.Box().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
				a.renderMobileMainContent(mp, hasTrack)

				// 悬浮圆角迷你播放条：仅在有播放曲目时挂载，不因 10Hz 播放进度重建
				ui.DynamicOn(hasTrack.Get, func(shown bool) {
					if !shown {
						return
					}
					ui.Box().Style(
						style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(78),
						ui.GradientFill(ui.LinearGradient{From: mp.Canvas.Alpha(0), To: mp.Canvas, Angle: 180}),
					).PassThrough(true)

					ui.Box().Style(style.Position(style.Absolute), style.Left(10), style.Right(10), style.Bottom(8)).Children(func() {
						a.renderMobileMiniPlayer(mp)
					})
				})
			})
			a.renderMobileBottomNav(mp)
		})
	})

	ui.DynamicOn(func() bool {
		_ = a.uiRev.Get()
		return a.queueDrawerOpen
	}, func(open bool) {
		if open {
			a.renderMobileQueueSheet(mp)
		}
	})
}

func (a *App) renderMobileMainContent(mp mobilePalette, hasTrack *ui.Memo[bool]) {
	const topPad float32 = 10
	const padH float32 = 14

	type mobScrollKey struct {
		page       PageID
		libTab     int
		sub        string
		pl         string
		detailBVID string
		folderTab  int
		folderID   int64
	}
	ui.DynamicOn(func() mobScrollKey {
		_ = a.uiRev.Get()
		k := mobScrollKey{
			page:   a.page,
			libTab: a.effectiveMobileLibTab(),
		}
		switch a.page {
		case PagePlaylist:
			k.pl = a.selectedPlaylist
		case PageVideoDetail:
			_ = a.dataRev.Get()
			a.dataMu.RLock()
			if a.detail != nil {
				k.detailBVID = a.detail.BVID
			}
			a.dataMu.RUnlock()
		case PageBiliFolders:
			_ = a.dataRev.Get()
			a.dataMu.RLock()
			k.folderTab = a.biliFolderTab
			k.folderID = a.activeFolderID
			a.dataMu.RUnlock()
		case PageSettings:
			k.sub = a.mobileSettingsSub
		}
		return k
	}, func(k mobScrollKey) {
		scrollKey := fmt.Sprintf("mob-scroll-%s-%d", k.page, k.libTab)
		switch k.page {
		case PagePlaylist:
			scrollKey += "-" + k.pl
		case PageVideoDetail:
			if k.detailBVID != "" {
				scrollKey += "-" + k.detailBVID
			}
		case PageBiliFolders:
			scrollKey += fmt.Sprintf("-%d-%d", k.folderTab, k.folderID)
		case PageSettings:
			scrollKey += "-" + k.sub
		}

		scroll := ui.ScrollView().Key(scrollKey).Style(style.Width(style.Fill), style.Height(style.Fill))
		if k.page == PageDiscover {
			scroll = scroll.PullToRefresh(a.discoverRefreshing, func() {
				a.discoverRefreshing.Set(true)
				go a.LoadDiscover()
			})
		}

		scroll.Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Dynamic(func() style.Attr {
					botPad := float32(24)
					if hasTrack.Get() {
						botPad = 84 // 为悬浮迷你播放条预留舒适滚动余量
					}
					return style.Padding(topPad, padH, botPad, padH)
				}),
				style.Gap(14),
			).Children(func() {
				switch k.page {
				case PageDiscover:
					a.renderMobileDiscoverPage(mp, padH)
				case PageSearch:
					a.renderMobileSearchPage(mp)
				case PageVideoDetail:
					a.renderMobileVideoDetailPage(mp)
				case PageSettings:
					a.renderMobileSettingsPage(mp)
				default:
					a.renderMobileLibraryPage(mp)
				}
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 发现音乐（无框通栏封面卡片 + 一体化胶囊直达栏）
// ---------------------------------------------------------------------------

func (a *App) renderMobileDiscoverPage(mp mobilePalette, padH float32) {
	winSize := ui.Current().Size()
	playInd := a.currentPlayIndicator()

	// 顶部标题与频道切换随 dataRev 更新
	ui.Dynamic(func() {
		_ = a.dataRev.Get()
		a.dataMu.RLock()
		tab := a.discoverTab
		tracks := append([]bilibili.Track(nil), a.discoverTracks...)
		personalized := a.discoverPersonalized
		user := a.user
		a.dataMu.RUnlock()

		subtitle := "听几首歌或点收藏，首页将越用越懂你"
		subColor := mp.TextSub
		switch tab {
		case DiscoverForYou:
			if personalized {
				subtitle = "根据你的听歌、收藏与 B 站画像实时推荐"
				subColor = mp.Accent
			}
		case DiscoverFollowing:
			if user != nil {
				subtitle = "已关注 UP 主的最新投稿 · " + user.Name
				subColor = mp.Accent
			} else {
				subtitle = "登录 B 站查看你关注的 UP 主动态"
			}
		case DiscoverTrending:
			subtitle = "B 站音乐区全站热门榜单"
		}

		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text("发现音乐").Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.4), style.TextColor(mp.Text))
				ui.Text(subtitle).Style(style.FontSize(12), style.TextColor(subColor), style.SingleLine(true))
			})
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				if len(tracks) > 0 {
					mobActionPill(iconPlay, "播放全部", mp.Accent, colorWhite, 34).Key("mob-disc-playall").OnClick(func() {
						a.player.PlayQueue(tracks, 0)
					})
				}
				mobCircleIconBtn(iconRefresh, 16, 34, mp.TextSub, mp.SurfaceRaised, "刷新推荐").Key("mob-disc-refresh").OnClick(func() {
					go a.LoadDiscover()
				})
			})
		})

		ui.ScrollView().Key("mob-disc-tabs").Style(
			style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Gap(8),
		).Children(func() {
			for _, opt := range discoverTabOptions {
				t := opt.tab
				mobChip(opt.label, tab == t, mp).Key(fmt.Sprintf("mob-disc-tab-%d", t)).OnClick(func() {
					hapticSelection()
					a.SetDiscoverTab(t)
				})
			}
		})
	})

	// 单层无框圆角胶囊直达栏：保持在 Dynamic 之外，输入粘贴永不丢失焦点
	barStyle := []style.Attr{
		style.Width(style.Fill), style.Height(40), style.Padding(0, 6, 0, 14),
		style.Radius(20), style.Align(style.Center), style.Gap(8),
	}
	if mp.Dark {
		barStyle = append(barStyle, style.Background(mp.SurfaceRaised))
	} else {
		barStyle = append(barStyle,
			style.Background(mp.Surface),
			style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.RGBA(15, 23, 42, 0.05)}),
		)
	}
	submitDirect := func() {
		q := strings.TrimSpace(a.directLinkInput.Peek())
		if q == "" {
			return
		}
		a.directLinkInput.Set("")
		a.RunSearch(q)
	}
	ui.Row().Style(barStyle...).Children(func() {
		ui.Icon(iconSearch).Style(style.Width(15), style.Height(15), style.TextColor(mp.TextMuted))
		ui.TextInputBase(a.directLinkInput).
			Placeholder("搜歌名、UP主或粘贴 BV / b23.tv 链接…").
			OnSubmit(submitDirect).
			Key("mob-direct-bv").
			Style(style.FontSize(13.5), style.TextColor(mp.Text), style.Grow(1), style.MinWidth(0)).
			FocusRing(false)
		ui.DynamicOn(func() bool {
			return strings.TrimSpace(a.directLinkInput.Get()) != ""
		}, func(hasText bool) {
			if !hasText {
				return
			}
			mobActionPill(nil, "前往", mp.Accent, colorWhite, 28).Key("mob-direct-go").OnClick(submitDirect)
		})
	})

	// 推荐流卡片网格
	ui.Dynamic(func() {
		_ = a.dataRev.Get()
		a.dataMu.RLock()
		tab := a.discoverTab
		tracks := append([]bilibili.Track(nil), a.discoverTracks...)
		loading := a.discoverLoading
		loadingMore := a.discoverLoadingMore
		hasMore := a.discoverHasMore
		errMsg := a.discoverErr
		user := a.user
		a.dataMu.RUnlock()

		if tab == DiscoverFollowing && user == nil && !loading && len(tracks) == 0 {
			mobEmptyState(iconUser, "登录后查看关注更新", "同步你关注的 B 站 UP 主最新视频投稿", "登录 B 站", "mob-disc-login", func() {
				a.OpenLoginModal()
			}, mp)
			return
		}
		if loading && len(tracks) == 0 {
			loadTitle := "正在为你生成个性推荐"
			loadSub := "结合你的收听偏好与 B 站动态实时计算…"
			if tab == DiscoverFollowing {
				loadTitle = "正在加载关注更新"
				loadSub = "拉取你关注的 UP 主最新视频投稿…"
			} else if tab == DiscoverTrending {
				loadTitle = "正在加载热门音乐"
				loadSub = "马上为你呈现 B 站音乐区精选榜单…"
			}
			mobEmptyState(iconRefresh, loadTitle, loadSub, "", "", nil, mp)
			return
		}
		if errMsg != "" && len(tracks) == 0 {
			mobEmptyState(iconRefresh, "加载失败", errMsg, "重试", "mob-disc-retry", func() {
				go a.LoadDiscover()
			}, mp)
			return
		}
		if len(tracks) == 0 {
			mobEmptyState(iconRefresh, "暂无可展示内容", "点击刷新试试获取新一轮推荐", "换一换", "mob-disc-empty-refresh", func() {
				go a.LoadDiscover()
			}, mp)
			return
		}

		w := winSize.Get().Width
		if w <= 0 {
			w = 360
		}
		cols := 2
		if w >= 620 {
			cols = 3
		}
		const gap float32 = 10
		cardW := (w - padH*2 - gap*float32(cols-1)) / float32(cols)
		coverH := max(float32(94), min(float32(150), cardW*0.62)) // 16:10 黄金比例，保留 B 站横版封面构图

		ui.Box().Style(style.Width(style.Fill), style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(gap)).Children(func() {
			for i, tr := range tracks {
				a.renderMobileTrackCard(mp, playInd, tr, i, coverH, tab == DiscoverForYou)
			}
		})

		if tab == DiscoverForYou || (tab == DiscoverFollowing && hasMore) {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Gap(10), style.Padding(8, 0, 0, 0)).Children(func() {
				if tab == DiscoverForYou {
					swapLbl := "换一换"
					if loading {
						swapLbl = "正在换一批…"
					}
					mobActionPill(iconRefresh, swapLbl, mp.SurfaceRaised, mp.Text, 36).Key("mob-disc-swap").OnClick(func() {
						go a.LoadDiscover()
					})
				}
				if hasMore {
					moreLbl := "加载更多"
					if loadingMore {
						moreLbl = "正在加载…"
					}
					mobActionPill(nil, moreLbl, mp.AccentSoft, mp.Accent, 36).Key("mob-disc-more").OnClick(func() {
						a.LoadMoreDiscover()
					})
				}
			})
		}
	})
}

func (a *App) renderMobileTrackCard(mp mobilePalette, playInd *ui.Memo[playIndicator], tr bilibili.Track, idx int, coverH float32, allowDislike bool) {
	isCurrentMemo := ui.NewMemo(func() bool {
		return playInd.Get().matches(tr)
	})

	cardStyle := []style.Attr{
		style.Width(style.Fill), style.MinWidth(0), style.Overflow(style.Clip),
		style.Cursor(style.CursorPointer), mobCardAttr(mp, 12),
	}
	if !a.isHeadless {
		cardStyle = append(cardStyle,
			style.Pressed(style.Scale(0.97)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
		)
	}

	card := ui.Column().Key(fmt.Sprintf("mcard-%d-%s", idx, tr.Key())).
		Style(cardStyle...).
		Role(ui.RoleButton).Label(tr.DisplayTitle()).
		OnClick(func() {
			a.player.PlaySingle(tr)
		})
	card.Children(func() {
		ui.Box().Key(fmt.Sprintf("mcard-cov-%d-%s", idx, tr.Key())).Style(
			style.Width(style.Fill), style.Height(coverH), style.Background(mp.SurfaceRaised), style.Overflow(style.Clip),
		).Children(func() {
			a.renderLiveCover(tr.CoverURL, 26, mp.TextMuted)

			ui.DynamicOn(isCurrentMemo.Get, func(isCur bool) {
				if isCur {
					ui.Row().Style(
						style.Position(style.Absolute), style.Left(6), style.Top(6),
						style.Padding(2, 7), style.Radius(999), style.Background(mp.Accent),
						style.Align(style.Center), style.Gap(3),
					).Children(func() {
						ui.Icon(iconPlay).Style(style.Width(9), style.Height(9), style.TextColor(colorWhite))
						ui.Text("播放中").Style(style.FontSize(9.5), style.FontWeight(700), style.TextColor(colorWhite), style.NoWrap(true))
					})
				} else if src := strings.TrimSpace(tr.Source); src != "" && src != "音乐热门" {
					ui.Box().Style(
						style.Position(style.Absolute), style.Left(6), style.Top(6),
						style.Padding(2, 6), style.Radius(6), style.Background(style.RGBA(0, 0, 0, 0.62)),
					).PassThrough(true).Children(func() {
						ui.Text(src).Style(style.FontSize(9.5), style.FontWeight(600), style.TextColor(colorWhite), style.SingleLine(true), style.MaxWidth(104))
					})
				}
			})

			if allowDislike {
				ui.ButtonBase().Key(fmt.Sprintf("mcard-dis-%d-%s", idx, tr.Key())).Style(
					style.Position(style.Absolute), style.Right(6), style.Top(6),
					style.Width(22), style.Height(22), style.Radius(11),
					style.Background(style.RGBA(0, 0, 0, 0.56)),
					style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
				).FocusRing(false).Label("不感兴趣 " + tr.DisplayTitle()).OnClick(func() {
					a.DislikeDiscoverTrack(tr)
				}).Children(func() {
					ui.Icon(iconClose).Style(style.Width(10), style.Height(10), style.TextColor(colorWhite))
				})
			}

			badge := formatSeconds(tr.Duration)
			if tr.TotalPages > 1 {
				badge = fmt.Sprintf("%dP · %s", tr.TotalPages, badge)
			}
			ui.Box().Style(
				style.Position(style.Absolute), style.Right(6), style.Bottom(6),
				style.Padding(2.5, 8), style.Radius(6), style.Background(style.RGBA(0, 0, 0, 0.66)),
			).PassThrough(true).Children(func() {
				ui.Text(badge).Style(style.FontSize(10), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(colorWhite), style.NoWrap(true))
			})
		})

		ui.Column().Style(style.Width(style.Fill), style.Padding(8, 10, 10, 10), style.Gap(4)).Children(func() {
			ui.Text(tr.DisplayTitle()).Style(
				style.FontSize(13), style.FontWeight(600), style.MaxLines(2),
				style.TextColor(func() style.Color {
					if isCurrentMemo.Get() {
						return mp.Accent
					}
					return mp.Text
				}),
			)
			ui.Text(tr.Artist).Style(style.FontSize(11.5), style.TextColor(mp.TextSub), style.SingleLine(true))
		})
	})
}

// ---------------------------------------------------------------------------
// 搜索页（一体化搜索胶囊 + 出结果自动收起热词 + 宽标题单曲行）
// ---------------------------------------------------------------------------

func formatSearchCountLabel(loaded, total int) string {
	if total >= 1000 && total > loaded {
		return fmt.Sprintf("搜索结果 · 已加载 %d / 1000+", loaded)
	}
	if total > loaded {
		return fmt.Sprintf("搜索结果 · 已加载 %d / %d", loaded, total)
	}
	return fmt.Sprintf("搜索结果 · 共 %d 条", loaded)
}

func (a *App) renderMobileSearchPage(mp mobilePalette) {
	playInd := a.currentPlayIndicator()

	ui.Text("搜索").Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.4), style.TextColor(mp.Text))

	// 一体化无框圆角搜索胶囊：保持在 Dynamic 之外，iOS/Android 输入与中文组合态永不断焦
	barStyle := []style.Attr{
		style.Width(style.Fill), style.Height(42), style.Padding(0, 6, 0, 14),
		style.Radius(21), style.Align(style.Center), style.Gap(8),
	}
	if mp.Dark {
		barStyle = append(barStyle, style.Background(mp.SurfaceRaised))
	} else {
		barStyle = append(barStyle,
			style.Background(mp.Surface),
			style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.RGBA(15, 23, 42, 0.05)}),
		)
	}
	ui.Row().Style(barStyle...).Children(func() {
		ui.Icon(iconSearch).Style(style.Width(16), style.Height(16), style.TextColor(mp.TextMuted))
		ui.TextInputBase(a.searchInput).
			Placeholder("搜歌名、UP主、BV号或 b23.tv 链接…").
			OnSubmit(func() {
				a.RunSearch(a.searchInput.Peek())
			}).
			Key("mob-search").
			Style(style.FontSize(14), style.TextColor(mp.Text), style.Grow(1), style.MinWidth(0)).
			FocusRing(false)
		ui.DynamicOn(func() bool {
			return a.searchInput.Get() != ""
		}, func(hasText bool) {
			if !hasText {
				return
			}
			mobCircleIconBtn(iconClose, 12, 26, mp.Text, mp.TextMuted.Alpha(0.24), "清空搜索").Key("mob-search-clear").OnClick(func() {
				a.ClearSearchResults()
			})
		})
		mobActionPill(nil, "搜索", mp.Accent, colorWhite, 30).Key("mob-search-go").Label("执行搜索").OnClick(func() {
			a.RunSearch(a.searchInput.Peek())
		})
	})

	ui.Dynamic(func() {
		_ = a.dataRev.Get()
		a.dataMu.RLock()
		results := append([]bilibili.Track(nil), a.searchResults...)
		activeKeyword := a.searchKeyword
		order := a.searchOrder
		total := a.searchTotal
		hasMore := a.searchHasMore
		loading := a.searchLoading
		loadingMore := a.searchLoadingMore
		errMsg := a.searchErr
		a.dataMu.RUnlock()

		if activeKeyword != "" || len(results) > 0 {
			ui.ScrollView().Key("mob-search-orders").Style(
				style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Gap(8),
			).Children(func() {
				for _, opt := range searchOrderOptions {
					ord := opt.order
					mobChip(opt.label, order == ord, mp).Key("mob-search-order-" + string(ord)).OnClick(func() {
						a.SetSearchOrder(ord)
					})
				}
			})
		}

		if len(results) == 0 && !loading {
			searchHist := a.store.SearchHistory()
			if len(searchHist) > 0 {
				ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
						mobSectionHeader("最近搜索", mp)
						ui.ButtonBase().Key("mob-shist-clear").Style(
							style.Height(26), style.Padding(0, 8), style.Radius(13),
							style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
						).FocusRing(false).Label("清空搜索历史").OnClick(func() {
							_ = a.store.ClearSearchHistory()
							a.bumpData()
						}).Children(func() {
							ui.Text("清空").Style(style.FontSize(12), style.FontWeight(500), style.TextColor(mp.TextMuted), style.NoWrap(true))
						})
					})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
						for i, kw := range searchHist {
							q := kw
							mobChip(q, false, mp).Key(fmt.Sprintf("mob-shist-%d", i)).OnClick(func() {
								a.RunSearch(q)
							})
						}
					})
				})
			}
		}

		if loading {
			mobEmptyState(iconSearch, "正在搜索 B 站曲库", "为你匹配高清音频与原视频…", "", "", nil, mp)
			return
		}
		if errMsg != "" {
			mobEmptyState(iconSearch, "搜索出错", errMsg, "", "", nil, mp)
			return
		}
		if len(results) == 0 {
			mobEmptyState(iconSearch, "发现想听的音乐", "输入歌名、UP主，或粘贴 BV / b23.tv 链接", "", "", nil, mp)
			return
		}

		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Padding(0, 2)).Children(func() {
			ui.Text(formatSearchCountLabel(len(results), total)).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(mp.TextSub))
			ui.ButtonBase().Key("mob-search-reset").Style(
				style.Height(28), style.Padding(0, 8), style.Radius(14),
				style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
			).FocusRing(false).Label("清除结果").OnClick(func() {
				a.ClearSearchResults()
			}).Children(func() {
				ui.Text("清除结果").Style(style.FontSize(12), style.FontWeight(500), style.TextColor(mp.TextSub), style.NoWrap(true))
			})
		})

		a.renderMobileTrackList(mp, playInd, results, "")

		if hasMore {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(8, 0, 0, 0)).Children(func() {
				lbl := "加载更多"
				if loadingMore {
					lbl = "正在加载…"
				}
				mobActionPill(nil, lbl, mp.SurfaceRaised, mp.Text, 38).Key("mob-search-more").Disabled(loadingMore).OnClick(func() {
					a.LoadMoreSearch()
				})
			})
		} else {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(8, 0, 0, 0)).Children(func() {
				ui.Text("已显示全部搜索结果").Style(style.FontSize(11.5), style.TextColor(mp.TextMuted))
			})
		}
	})
}

// ---------------------------------------------------------------------------
// 音乐库（单行横向滚动胶囊标签 + 统一空态 + 抽屉新建歌单）
// ---------------------------------------------------------------------------

func (a *App) renderMobileLibraryPage(mp mobilePalette) {
	playInd := a.currentPlayIndicator()
	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		_ = a.dataRev.Get()
		tab := a.effectiveMobileLibTab()

		a.dataMu.RLock()
		user := a.user
		a.dataMu.RUnlock()

		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			ui.Text("音乐库").Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.4), style.TextColor(mp.Text))
			if user != nil {
				ui.Row().Style(
					style.Height(32), style.Padding(0, 10, 0, 5), style.Radius(16),
					style.Background(mp.SurfaceRaised), style.Align(style.Center), style.Gap(6),
				).Children(func() {
					ui.Box().Style(
						style.Width(22), style.Height(22), style.Radius(11), style.Overflow(style.Clip),
						style.Background(mp.Surface), style.Align(style.Center), style.Justify(style.Center),
					).Children(func() {
						a.renderMobileAvatar(user.Avatar, 12, mp.Accent)
					})
					ui.Text(user.Name).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.Text), style.SingleLine(true), style.MaxWidth(120))
				})
			} else if tab != 1 {
				mobActionPill(iconUser, "登录 B 站", mp.SurfaceRaised, mp.Text, 32).Key("mob-lib-login").OnClick(func() {
					a.OpenLoginModal()
				})
			}
		})

		tabs := []struct {
			idx   int
			label string
		}{
			{0, "我喜欢"},
			{1, "B站收藏"},
			{2, "歌单"},
			{3, "离线"},
			{4, "历史"},
		}
		ui.ScrollView().Key("mob-lib-tabs").Style(
			style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Gap(8),
		).Children(func() {
			for _, t := range tabs {
				tabIdx := t.idx
				mobChip(t.label, tab == tabIdx, mp).Key(fmt.Sprintf("mob-lib-tab-%d", tabIdx)).OnClick(func() {
					hapticSelection()
					a.selectMobileLibraryTab(tabIdx)
				})
			}
		})

		switch tab {
		case 0:
			favs := a.store.Favorites()
			if len(favs) == 0 {
				mobEmptyState(iconHeart, "还没有喜欢的音乐", "在播放页点亮红心，即可将心仪歌曲收藏到这里", "", "", nil, mp)
				return
			}
			a.renderMobileCollectionHeader(mp, "我喜欢的音乐", fmt.Sprintf("共 %d 首", len(favs)), favs, "mob-fav-all")
			a.renderMobileTrackList(mp, playInd, favs, "")
		case 1:
			a.renderMobileBiliFolders(mp, playInd)
		case 2:
			a.renderMobilePlaylists(mp, playInd)
		case 3:
			a.renderMobileDownloads(mp, playInd)
		case 4:
			hist := a.store.History()
			if len(hist) == 0 {
				mobEmptyState(iconHistory, "暂无播放记录", "去发现页挑一首歌开始听吧", "", "", nil, mp)
				return
			}
			a.renderMobileCollectionHeader(mp, "最近播放", fmt.Sprintf("共 %d 首", len(hist)), hist, "mob-hist-all")
			a.renderMobileTrackList(mp, playInd, hist, "")
		}
	})
}

func (a *App) renderMobileAvatar(avatarURL string, iconSize float32, fallbackColor style.Color) {
	if avatarURL == "" {
		ui.Icon(iconUser).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(fallbackColor))
		return
	}
	ui.DynamicOn(func() *ui.Bitmap {
		_ = a.coverRev.Get()
		bmp, _ := a.getCover(avatarURL)
		return bmp
	}, func(bmp *ui.Bitmap) {
		if bmp != nil {
			ui.Image(bmp).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
		} else {
			ui.Icon(iconUser).Style(style.Width(iconSize), style.Height(iconSize), style.TextColor(fallbackColor))
		}
	})
}

func (a *App) renderMobileCollectionHeader(mp mobilePalette, title, sub string, tracks []bilibili.Track, btnKey string) {
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(title).Style(style.FontSize(17), style.FontWeight(700), style.TextColor(mp.Text), style.SingleLine(true))
			ui.Text(sub).Style(style.FontSize(12), style.TextColor(mp.TextSub), style.SingleLine(true))
		})
		if len(tracks) > 0 {
			mobActionPill(iconPlay, "播放全部", mp.Accent, colorWhite, 34).Key(btnKey).OnClick(func() {
				a.player.PlayQueue(tracks, 0)
			})
		}
	})
}

func (a *App) renderMobileBiliFolders(mp mobilePalette, playInd *ui.Memo[playIndicator]) {
	a.dataMu.RLock()
	user := a.user
	folders := append([]bilibili.Folder(nil), a.biliFolders...)
	collected := append([]bilibili.Folder(nil), a.biliCollected...)
	tab := a.biliFolderTab
	activeID := a.activeFolderID
	activeName := a.activeFolderName
	activeList := append([]bilibili.Track(nil), a.activeFolderList...)
	activeMore := a.activeFolderMore
	activeLoad := a.activeFolderLoad
	toView := append([]bilibili.Track(nil), a.toViewTracks...)
	a.dataMu.RUnlock()

	if user == nil {
		mobEmptyState(iconFolder, "同步你的 B 站收藏夹与合集", "支持扫码或 Cookie 登录，解锁收藏与高音质", "立即登录", "mob-fld-login", func() {
			a.OpenLoginModal()
		}, mp)
		return
	}

	subLabels := []string{
		fmt.Sprintf("收藏夹 (%d)", len(folders)),
		fmt.Sprintf("订阅合集 (%d)", len(collected)),
		fmt.Sprintf("稍后再看 (%d)", len(toView)),
	}
	mobSegmentedControl("mob-bf-tab", subLabels, tab, mp, func(idx int) {
		a.dataMu.Lock()
		a.biliFolderTab = idx
		a.activeFolderID = 0
		a.activeFolderName = ""
		a.activeFolderList = nil
		a.activeFolderMore = false
		a.dataMu.Unlock()
		a.bumpData()
		if idx == 0 && len(folders) > 0 {
			a.LoadBiliFolder(folders[0].ID, folders[0].Title, false, true)
		} else if idx == 1 && len(collected) > 0 {
			a.LoadBiliFolder(collected[0].ID, collected[0].Title, collected[0].IsSeason, true)
		}
	})

	if tab == 2 {
		if len(toView) == 0 {
			mobEmptyState(iconHistory, "稍后再看是空的", "在 B 站加入稍后再看的视频会出现在这里", "", "", nil, mp)
			return
		}
		a.renderMobileCollectionHeader(mp, "稍后再看", fmt.Sprintf("共 %d 首", len(toView)), toView, "mob-toview-all")
		a.renderMobileTrackList(mp, playInd, toView, "")
		return
	}

	list := folders
	if tab == 1 {
		list = collected
	}
	if len(list) == 0 {
		mobEmptyState(iconFolder, "该分类下暂无内容", "", "", "", nil, mp)
		return
	}

	ui.ScrollView().Key(fmt.Sprintf("mob-fld-strip-%d", tab)).Style(
		style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Gap(8),
	).Children(func() {
		for _, f := range list {
			fld := f
			lbl := fmt.Sprintf("%s (%d)", fld.Title, fld.MediaCount)
			mobChip(lbl, fld.ID == activeID, mp).Key(fmt.Sprintf("mob-fld-%d", fld.ID)).OnClick(func() {
				a.LoadBiliFolder(fld.ID, fld.Title, fld.IsSeason, true)
			})
		}
	})

	if activeName != "" {
		a.renderMobileCollectionHeader(mp, activeName, fmt.Sprintf("已加载 %d 首", len(activeList)), activeList, "mob-fld-play")
	}
	if activeLoad && len(activeList) == 0 {
		mobEmptyState(iconRefresh, "正在加载曲目列表…", "", "", "", nil, mp)
		return
	}
	a.renderMobileTrackList(mp, playInd, activeList, "")
	if activeMore {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(6, 0, 0, 0)).Children(func() {
			lbl := "加载下一页"
			if activeLoad {
				lbl = "正在加载…"
			}
			mobActionPill(nil, lbl, mp.SurfaceRaised, mp.Text, 36).Key("mob-fld-more").OnClick(func() {
				a.LoadBiliFolder(activeID, activeName, false, false)
			})
		})
	}
}

func (a *App) renderMobilePlaylists(mp mobilePalette, playInd *ui.Memo[playIndicator]) {
	pls := a.store.Playlists()
	if len(pls) == 0 {
		mobEmptyState(iconPlaylist, "还没有自建歌单", "创建专属歌单，或通过 WebDAV 同步桌面端", "新建歌单", "mob-pl-empty-new", func() {
			a.mobileNewPlSheetOpen = true
			a.bumpUI()
		}, mp)
		return
	}

	ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
		ui.Textf("自建歌单 (%d)", len(pls)).Style(style.FontSize(17), style.FontWeight(700), style.TextColor(mp.Text))
		mobActionPill(iconPlus, "新建歌单", mp.SurfaceRaised, mp.Text, 32).Key("mob-pl-new").OnClick(func() {
			a.mobileNewPlSheetOpen = true
			a.bumpUI()
		})
	})

	selID := a.selectedPlaylist
	pl := pls[0]
	for _, p := range pls {
		if p.ID == selID {
			pl = p
			break
		}
	}

	ui.ScrollView().Key("mob-pl-strip").Style(
		style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Gap(8),
	).Children(func() {
		for _, item := range pls {
			p := item
			lbl := fmt.Sprintf("%s (%d)", p.Name, len(p.Tracks))
			mobChip(lbl, p.ID == pl.ID, mp).Key("mob-pl-" + p.ID).OnClick(func() {
				a.selectedPlaylist = p.ID
				a.bumpUI()
			})
		}
	})

	ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(pl.Name).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(mp.Text), style.SingleLine(true))
			ui.Textf("共 %d 首", len(pl.Tracks)).Style(style.FontSize(12), style.TextColor(mp.TextSub))
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			if len(pl.Tracks) > 0 {
				mobActionPill(iconPlay, "播放全部", mp.Accent, colorWhite, 34).Key("mob-pl-play").OnClick(func() {
					a.player.PlayQueue(pl.Tracks, 0)
				})
			}
			mobCircleIconBtn(iconEdit, 15, 34, mp.Text, mp.SurfaceRaised, "重命名歌单").Key("mob-pl-rename").OnClick(func() {
				a.openRenamePlaylist(pl)
			})
			mobCircleIconBtn(iconTrash, 15, 34, mp.Danger, mp.SurfaceRaised, "删除歌单").Key("mob-pl-del").OnClick(func() {
				_ = a.store.DeletePlaylist(pl.ID)
				a.selectedPlaylist = ""
				a.bumpUI()
				a.bumpData()
				a.showToast("已删除歌单")
			})
		})
	})

	if len(pl.Tracks) == 0 {
		mobEmptyState(iconPlaylist, "歌单还是空的", "点击任意歌曲右侧 + 号即可添加到此歌单", "", "", nil, mp)
		return
	}
	a.renderMobileTrackList(mp, playInd, pl.Tracks, pl.ID)
}

func (a *App) renderMobileDownloads(mp mobilePalette, playInd *ui.Memo[playIndicator]) {
	if a.cacheMgr == nil {
		return
	}
	pinned := a.cacheMgr.ListPinned()
	tracks := make([]bilibili.Track, 0, len(pinned))
	var totalBytes int64
	for _, it := range pinned {
		tracks = append(tracks, it.Track)
		totalBytes += it.SizeBytes
	}

	if len(pinned) == 0 {
		mobEmptyState(iconDownload, "还没有离线下载的歌曲", "在歌曲列表或播放页点击下载图标，即可永久保存到本地离线播放", "", "", nil, mp)
		return
	}

	a.renderMobileCollectionHeader(
		mp,
		"离线下载",
		fmt.Sprintf("共 %d 首 · 占用 %s · 无网可播", len(pinned), formatBytes(totalBytes)),
		tracks,
		"mob-dl-all",
	)

	ui.Column().Style(
		style.Width(style.Fill), style.Overflow(style.Clip), mobCardAttr(mp, 14),
	).Dividers(style.Rule{Width: 0.5, Color: mp.Hairline}).Children(func() {
		for i, item := range pinned {
			idx := i
			it := item
			tr := it.Track
			curState := ui.NewMemo(func() int {
				ind := playInd.Get()
				if !ind.matches(tr) {
					return 0
				}
				if ind.playing {
					return 2
				}
				return 1
			})

			row := ui.Row().Key(fmt.Sprintf("mob-dl-%d-%s", idx, tr.Key())).Style(
				style.Width(style.Fill), style.Padding(10, 12), style.Align(style.Center),
				style.Gap(10), style.Cursor(style.CursorPointer),
				style.Background(func() style.Color {
					if curState.Get() > 0 {
						return mp.AccentSoft
					}
					return style.Transparent
				}),
			).OnClick(func() {
				a.player.PlaySingle(tr)
			})
			row.Children(func() {
				ui.Box().Style(
					style.Width(54), style.Height(38), style.Radius(8),
					style.Overflow(style.Clip), style.Background(mp.SurfaceRaised),
				).Children(func() {
					a.renderLiveCover(tr.CoverURL, 14, mp.TextMuted)
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(5)).Children(func() {
						ui.DynamicOn(curState.Get, func(st int) {
							if st == 0 {
								return
							}
							icColor, lbl := mp.Accent, "正在播放"
							if st == 1 {
								icColor, lbl = mp.Accent.Alpha(0.55), "当前已暂停"
							}
							ui.Box().Style(style.NoShrink(true)).Label(lbl).Children(func() {
								ui.Icon(iconEqualizer).Style(style.Width(12), style.Height(12), style.TextColor(icColor))
							})
						})
						ui.Text(tr.DisplayTitle()).Style(
							style.FontSize(14), style.FontWeight(600), style.SingleLine(true),
							style.Grow(1), style.MinWidth(0),
							style.TextColor(func() style.Color {
								if curState.Get() > 0 {
									return mp.Accent
								}
								return mp.Text
							}),
						)
					})
					meta := fmt.Sprintf("%s · %s · %s", tr.Artist, formatBytes(it.SizeBytes), formatSeconds(tr.Duration))
					if it.QualityLabel != "" {
						meta = fmt.Sprintf("%s · %s", it.QualityLabel, meta)
					}
					ui.Text(meta).Style(style.FontSize(11.5), style.TextColor(mp.TextSub), style.SingleLine(true))
				})
				mobCircleIconBtn(iconTrash, 15, 32, mp.TextMuted, style.Color{}, "删除离线文件").Key(fmt.Sprintf("mob-dl-del-%d-%s", idx, tr.Key())).OnClick(func() {
					_ = a.cacheMgr.DeletePinned(tr.Key())
					a.bumpData()
					a.showToast("已删除离线下载")
				})
			})
		}
	})
}

// ---------------------------------------------------------------------------
// 视频详情页（多 P / 合集展开）
// ---------------------------------------------------------------------------

func (a *App) renderMobileVideoDetailPage(mp mobilePalette) {
	playInd := a.currentPlayIndicator()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		mobActionPill(nil, "← 返回", mp.SurfaceRaised, mp.Text, 32).Key("mob-detail-back").OnClick(func() {
			if a.prevPage != "" && a.prevPage != PageVideoDetail {
				a.page = a.prevPage
			} else {
				a.page = PageDiscover
			}
			a.bumpUI()
		})
	})

	ui.Dynamic(func() {
		_ = a.dataRev.Get()
		a.dataMu.RLock()
		d := a.detail
		loading := a.detailLoading
		errMsg := a.detailErr
		a.dataMu.RUnlock()

		if loading {
			mobEmptyState(iconRefresh, "正在解析分 P 与合集…", "", "", "", nil, mp)
			return
		}
		if errMsg != "" || d == nil {
			mobEmptyState(iconClose, "加载失败", errMsg, "", "", nil, mp)
			return
		}

		tracks := d.ToTracks()

		ui.Column().Style(style.Width(style.Fill), style.Padding(14), style.Gap(14), mobCardAttr(mp, 16)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Box().Style(
					style.Width(112), style.Height(72), style.Radius(10),
					style.Overflow(style.Clip), style.Background(mp.SurfaceRaised),
				).Children(func() {
					a.renderLiveCover(d.CoverURL, 24, mp.TextMuted)
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Text(d.Title).Style(style.FontSize(15), style.FontWeight(700), style.TextColor(mp.Text), style.MaxLines(2))
					ui.Textf("%s · 共 %dP", d.Artist, len(tracks)).Style(style.FontSize(12), style.TextColor(mp.TextSub), style.SingleLine(true))
				})
			})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
				mobActionPill(iconPlay, "播放全部", mp.Accent, colorWhite, 34).Key("mob-detail-play").OnClick(func() {
					a.player.PlayQueue(tracks, 0)
				})
				mobActionPill(nil, "看原视频", mp.SurfaceRaised, mp.Text, 34).Key("mob-detail-mv").OnClick(func() {
					if len(tracks) > 0 {
						a.player.PlaySingle(tracks[0])
					}
					a.nowPlayingOpen = true
					a.setVideoModeWithWindow(player.VideoCover)
					a.bumpUI()
				})
				mobActionPill(iconPlus, "存为歌单", mp.SurfaceRaised, mp.Text, 34).Key("mob-detail-savepl").OnClick(func() {
					pl, err := a.store.CreatePlaylist(d.Title, tracks)
					if err == nil {
						a.bumpData()
						a.showToast("已保存为本地歌单：" + pl.Name)
					}
				})
			})
		})

		mobSectionHeader(fmt.Sprintf("分 P 曲目列表 (%d)", len(tracks)), mp)
		a.renderMobileTrackList(mp, playInd, tracks, "")

		if d.Season != nil && len(d.Season.Episodes) > 0 {
			mobSectionHeader(fmt.Sprintf("所属合集 · %s (%d)", d.Season.Title, len(d.Season.Episodes)), mp)
			seasonTracks := make([]bilibili.Track, 0, len(d.Season.Episodes))
			for _, ep := range d.Season.Episodes {
				seasonTracks = append(seasonTracks, bilibili.Track{
					BVID:       ep.BVID,
					AID:        ep.AID,
					CID:        ep.CID,
					Title:      ep.Title,
					Artist:     d.Artist,
					ArtistMID:  d.ArtistMID,
					CoverURL:   ep.CoverURL,
					Duration:   ep.Duration,
					Page:       1,
					TotalPages: 1,
					Source:     d.Season.Title,
				})
			}
			a.renderMobileTrackList(mp, playInd, seasonTracks, "")
		}
	})
}

// ---------------------------------------------------------------------------
// 精致移动端曲目列表（16:10 缩略图 + 角标分 P + 超宽歌名空间）
// ---------------------------------------------------------------------------

func (a *App) renderMobileTrackList(mp mobilePalette, playInd *ui.Memo[playIndicator], tracks []bilibili.Track, localPlaylistID string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		for i, item := range tracks {
			idx := i
			tr := item
			hasMultiP := a.page != PageVideoDetail && (tr.TotalPages > 1 || (tr.TotalPages == 0 && tr.Duration >= 10*60))

			curState := ui.NewMemo(func() int {
				ind := playInd.Get()
				if !ind.matches(tr) {
					return 0
				}
				if ind.playing {
					return 2
				}
				return 1
			})

			row := ui.Row().Key(fmt.Sprintf("mtr-%d-%s", idx, tr.Key())).Style(
				style.Width(style.Fill), style.Padding(8, 6), style.Radius(12),
				style.Align(style.Center), style.Gap(10), style.Cursor(style.CursorPointer),
				style.Background(func() style.Color {
					if curState.Get() > 0 {
						return mp.AccentSoft
					}
					return style.Transparent
				}),
			).OnClick(func() {
				a.player.PlaySingle(tr)
			})
			row.Children(func() {
				thumbLabel := "播放 " + tr.DisplayTitle()
				if hasMultiP {
					thumbLabel = "展开视频分 P"
				}
				ui.ButtonBase().Key(fmt.Sprintf("mtr-th-%d-%s", idx, tr.Key())).Style(
					style.Width(58), style.Height(42), style.Radius(8), style.Overflow(style.Clip),
					style.Background(mp.SurfaceRaised), style.Cursor(style.CursorPointer),
				).FocusRing(false).Label(thumbLabel).OnClick(func() {
					if hasMultiP {
						a.OpenVideoDetail(tr.BVID)
					} else {
						a.player.PlaySingle(tr)
					}
				}).Children(func() {
					a.renderLiveCover(tr.CoverURL, 16, mp.TextMuted)
					if hasMultiP {
						pLbl := "分P"
						if tr.TotalPages > 1 {
							pLbl = fmt.Sprintf("%dP", tr.TotalPages)
						}
						ui.Box().Style(
							style.Position(style.Absolute), style.Right(3), style.Bottom(3),
							style.Padding(1, 4), style.Radius(4), style.Background(style.RGBA(0, 0, 0, 0.72)),
						).PassThrough(true).Children(func() {
							ui.Text(pLbl).Style(style.FontSize(9), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(colorWhite), style.NoWrap(true))
						})
					}
				})

				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(5)).Children(func() {
						ui.DynamicOn(curState.Get, func(st int) {
							if st == 0 {
								return
							}
							icColor, lbl := mp.Accent, "正在播放"
							if st == 1 {
								icColor, lbl = mp.Accent.Alpha(0.55), "当前已暂停"
							}
							ui.Box().Style(style.NoShrink(true)).Label(lbl).Children(func() {
								ui.Icon(iconEqualizer).Style(style.Width(12), style.Height(12), style.TextColor(icColor))
							})
						})
						ui.Text(tr.DisplayTitle()).Style(
							style.FontSize(14), style.FontWeight(600), style.SingleLine(true),
							style.Grow(1), style.MinWidth(0),
							style.TextColor(func() style.Color {
								if curState.Get() > 0 {
									return mp.Accent
								}
								return mp.Text
							}),
						)
					})
					sub := tr.Subtitle()
					if tr.Duration > 0 {
						sub = fmt.Sprintf("%s · %s", sub, formatSeconds(tr.Duration))
					}
					ui.Text(sub).Style(style.FontSize(12), style.TextColor(mp.TextSub), style.SingleLine(true))
				})

				ui.Row().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
					if pct, busy := a.downloadPct(tr.Key()); busy {
						ui.Textf("%d%%", pct).Style(style.FontSize(11), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(mp.Accent), style.Padding(0, 6), style.NoWrap(true))
					} else if a.cacheMgr != nil && a.cacheMgr.IsPinned(tr.Key()) {
						ui.Box().Style(style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Icon(iconCheck).Style(style.Width(15), style.Height(15), style.TextColor(mp.Accent))
						})
					} else {
						mobCircleIconBtn(iconDownload, 16, 32, mp.TextMuted, style.Color{}, "离线下载").Key(fmt.Sprintf("mob-tr-dl-%d-%s", idx, tr.Key())).OnClick(func() {
							a.DownloadTrack(tr)
						})
					}

					mobCircleIconBtn(iconPlus, 16, 32, mp.TextMuted, style.Color{}, "添加到歌单").Key(fmt.Sprintf("mob-tr-add-%d-%s", idx, tr.Key())).OnClick(func() {
						tCopy := tr
						a.addToPlTrack = &tCopy
						a.addToPlModalOpen = true
						a.bumpUI()
					})
					if localPlaylistID != "" {
						mobCircleIconBtn(iconTrash, 15, 32, mp.TextMuted, style.Color{}, "移除").Key(fmt.Sprintf("mob-tr-rem-%d-%s", idx, tr.Key())).OnClick(func() {
							_ = a.store.RemoveTrackFromPlaylist(localPlaylistID, tr.Key())
							a.bumpData()
						})
					}
				})
			})
		}
	})
}

// ---------------------------------------------------------------------------
// 移动端专属二级原生设置页（Apple Inset Grouped 风格：一级概览 + 五大精修二级子页）
// ---------------------------------------------------------------------------

func (a *App) renderMobileSettingsPage(mp mobilePalette) {
	if a.mobileSettingsSub != "" {
		a.renderMobileSettingsSubPage(mp)
		return
	}

	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		_ = a.dataRev.Get()
		autoSync := a.webdavAutoSync.Get()

		a.dataMu.RLock()
		user := a.user
		a.dataMu.RUnlock()

		ui.Text("设置").Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.4), style.TextColor(mp.Text))

		// 1. B 站账号置顶卡片
		ui.Row().Style(
			style.Width(style.Fill), style.Padding(14, 16),
			style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(12),
			mobCardAttr(mp, 16),
		).Children(func() {
			ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(12)).Children(func() {
				avatarEdge := style.RGBA(255, 255, 255, 0.10)
				if !mp.Dark {
					avatarEdge = style.RGBA(15, 23, 42, 0.08)
				}
				avatarURL := ""
				col := mp.TextSub
				if user != nil {
					avatarURL = user.Avatar
					col = mp.Accent
				}
				ui.Box().Key("mob-set-avatar").Style(
					style.Width(52), style.Height(52), style.Radius(26), style.Overflow(style.Clip),
					style.Background(mp.SurfaceRaised), style.BorderWidth(1), style.BorderColor(avatarEdge),
					style.Align(style.Center), style.Justify(style.Center),
				).Children(func() {
					a.renderMobileAvatar(avatarURL, 24, col)
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					if user != nil {
						ui.Text(user.Name).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(mp.Text), style.SingleLine(true))
						sub := "已启用收藏夹同步与高音质"
						if user.VIPLabel != "" {
							sub = user.VIPLabel + " · 收藏夹同步与高音质"
						}
						ui.Text(sub).Style(style.FontSize(11.5), style.TextColor(mp.TextSub), style.SingleLine(true))
					} else {
						ui.Text("B 站账号 · 游客模式").Style(style.FontSize(15.5), style.FontWeight(700), style.TextColor(mp.Text), style.SingleLine(true))
						ui.Text("登录后同步收藏夹并解锁高音质").Style(style.FontSize(11.5), style.TextColor(mp.TextSub), style.SingleLine(true))
					}
				})
			})
			if user != nil {
				ui.ButtonBase().Key("mob-set-logout").Style(
					style.Height(30), style.Padding(0, 12), style.Radius(15), style.Background(mp.SurfaceRaised),
					style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
				).FocusRing(false).Label("退出登录").OnClick(func() {
					a.Logout()
				}).Children(func() {
					ui.Text("退出登录").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.Danger), style.NoWrap(true))
				})
			} else {
				mobActionPill(nil, "登录 B 站", mp.Accent, colorWhite, 32).Key("mob-set-login").OnClick(func() {
					a.OpenLoginModal()
				})
			}
		})

		// 2. 分组清爽一级设置菜单
		themeSummary := "深色主题"
		switch a.themePref {
		case "light":
			themeSummary = "浅色主题"
		case "system":
			themeSummary = "跟随系统"
		}

		qualSummary := "自动最高"
		switch a.store.AudioQualityPref() {
		case bilibili.AudioQuality192K:
			qualSummary = "192K 高品质"
		case bilibili.AudioQuality132K:
			qualSummary = "132K 标准"
		case bilibili.AudioQuality64K:
			qualSummary = "64K 流畅"
		}

		cacheSummary := formatBytes(a.store.CacheMaxMB() * 1024 * 1024)
		if a.cacheMgr != nil {
			st := a.cacheMgr.Stats()
			cacheSummary = fmt.Sprintf("%s / %s", formatBytes(st.TempBytes), formatBytes(st.MaxBytes))
		}

		wdCfg := a.store.WebDAVConfig()
		wdSummary := "未配置"
		if wdCfg.Configured() {
			if autoSync {
				wdSummary = "自动同步已开"
			} else {
				wdSummary = "已配置"
			}
		}

		type settingsNavItem struct {
			id      string
			icon    *ui.SVG
			tint    style.Color
			title   string
			summary string
		}

		renderNavGroup := func(header string, items []settingsNavItem) {
			ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				if header != "" {
					ui.Text(header).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.TextMuted), style.Padding(2, 12, 0, 12))
				}
				ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip), mobCardAttr(mp, 16)).Children(func() {
					for idx, item := range items {
						it := item
						if idx > 0 {
							mobIndentedDivider(58, mp)
						}
						ui.Row().Key("mob-set-nav-"+it.id).Style(
							style.Width(style.Fill), style.Height(54), style.Padding(0, 14),
							style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(12),
							style.Cursor(style.CursorPointer),
							style.Pressed(style.Background(mp.SurfaceRaised)),
						).Role(ui.RoleButton).Label(it.title).OnClick(func() {
							hapticSelection()
							a.mobileSettingsSub = it.id
							a.bumpUI()
						}).Children(func() {
							ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(12)).Children(func() {
								ui.Box().Style(
									style.Width(30), style.Height(30), style.Radius(8),
									style.Background(it.tint.Alpha(0.15)),
									style.Align(style.Center), style.Justify(style.Center),
								).Children(func() {
									ui.Icon(it.icon).Style(style.Width(16), style.Height(16), style.TextColor(it.tint))
								})
								ui.Text(it.title).Style(style.FontSize(14.5), style.FontWeight(600), style.TextColor(mp.Text), style.SingleLine(true))
							})
							ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
								ui.Text(it.summary).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(mp.TextSub), style.NoWrap(true))
								ui.Icon(iconChevronRight).Style(style.Width(15), style.Height(15), style.TextColor(mp.TextMuted))
							})
						})
					}
				})
			})
		}

		renderNavGroup("个性化与播放", []settingsNavItem{
			{"appearance", iconSunMoon, style.Hex("#8B5CF6"), "外观主题", themeSummary},
			{"playback", iconMusic, mp.Accent, "播放与音质", qualSummary},
		})

		updSummary := nonEmptyStr(a.updaterSvc.Current(), "检查更新")
		if st := a.snapshotUpdate(); st.readyToRestart {
			updSummary = "待重启"
		} else if st.info != nil && st.info.HasUpdate && st.info.LatestVersion != st.ignoredVersion {
			updSummary = "新版本 " + st.info.LatestVersion
		}

		renderNavGroup("存储与同步", []settingsNavItem{
			{"cache", iconDownload, style.Hex("#3B82F6"), "离线缓存", cacheSummary},
			{"webdav", iconCloud, style.Hex("#10B981"), "WebDAV 多端同步", wdSummary},
			{"update", iconRefresh, style.Hex("#F59E0B"), "软件更新", updSummary},
		})

		ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(16, 0, 4, 0)).Children(func() {
			ui.Text("MyBilibili · 原生 B 站听歌客户端").Style(style.FontSize(11.5), style.TextColor(mp.TextMuted.Alpha(0.72)))
		})
	})
}

func (a *App) renderMobileSettingsSubPage(mp mobilePalette) {
	titles := map[string]string{
		"appearance": "外观主题",
		"playback":   "播放与音质",
		"cache":      "离线缓存",
		"webdav":     "WebDAV 多端同步",
		"update":     "软件更新",
	}
	sub := a.mobileSettingsSub
	title := titles[sub]
	if title == "" {
		return
	}

	ui.Row().Style(style.Width(style.Fill), style.Height(42), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
		mobCircleIconBtn(iconChevronLeft, 20, 34, mp.Text, mp.SurfaceRaised, "返回设置").Key("mob-set-back").OnClick(func() {
			a.mobileSettingsSub = ""
			a.bumpUI()
		})
		ui.Text(title).Style(style.FontSize(17), style.FontWeight(700), style.LetterSpacing(-0.2), style.TextColor(mp.Text), style.SingleLine(true))
		if sub == "webdav" {
			ui.ButtonBase().Key("mob-wd-save").Style(
				style.Height(32), style.Padding(0, 10), style.Radius(16),
				style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
			).FocusRing(false).Label("保存配置").OnClick(func() {
				a.SaveWebDAVSettings()
			}).Children(func() {
				ui.Text("保存").Style(style.FontSize(14.5), style.FontWeight(700), style.TextColor(mp.Accent), style.NoWrap(true))
			})
		} else {
			ui.Box().Style(style.Width(34), style.Height(34))
		}
	})

	switch sub {
	case "appearance":
		a.renderMobileAppearanceSubPage(mp)
	case "playback":
		a.renderMobilePlaybackSubPage(mp)
	case "cache":
		a.renderMobileCacheSubPage(mp)
	case "webdav":
		a.renderMobileWebDAVSubPage(mp)
	case "update":
		a.renderMobileUpdateSubPage(mp)
	}
}

// 二级子页 1：外观主题（iOS「显示与亮度」三列实时迷你界面预览卡）
func (a *App) renderMobileAppearanceSubPage(mp mobilePalette) {
	renderMiniPhone := func(dark bool) {
		canvas := style.Hex("#F3F4F8")
		cardBg := style.Hex("#FFFFFF")
		barBg := style.Hex("#FFFFFF")
		titleLine := style.Hex("#1E1E28").Alpha(0.75)
		subLine := style.Hex("#646478").Alpha(0.35)
		accent := style.Hex("#E4435C")
		if dark {
			canvas = style.Hex("#0E0E12")
			cardBg = style.Hex("#1C1C26")
			barBg = style.Hex("#252532")
			titleLine = style.RGBA(255, 255, 255, 0.72)
			subLine = style.RGBA(255, 255, 255, 0.22)
			accent = style.Hex("#F25568")
		}
		ui.Column().Style(
			style.Width(style.Fill), style.Height(style.Fill), style.Background(canvas),
			style.Padding(8, 7, 7, 7), style.Justify(style.SpaceBetween),
		).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(28), style.Height(4.5), style.Radius(2.5), style.Background(titleLine))
					ui.Box().Style(style.Width(7), style.Height(7), style.Radius(3.5), style.Background(accent))
				})
				ui.Row().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
					for range 2 {
						ui.Column().Style(style.Grow(1), style.Basis(0), style.Gap(3)).Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(24), style.Radius(5), style.Background(cardBg))
							ui.Box().Style(style.Width(style.Fill), style.Height(3.5), style.Radius(2), style.Background(subLine))
						})
					}
				})
				ui.Row().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
					for range 2 {
						ui.Box().Style(style.Grow(1), style.Basis(0), style.Height(20), style.Radius(5), style.Background(cardBg))
					}
				})
			})
			ui.Column().Style(style.Width(style.Fill), style.Padding(4, 5), style.Radius(6), style.Background(barBg), style.Gap(3)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
					ui.Box().Style(style.Width(22), style.Height(3.5), style.Radius(2), style.Background(titleLine))
					ui.Box().Style(style.Width(5), style.Height(5), style.Radius(2.5), style.Background(accent))
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(2), style.Radius(1), style.Background(accent.Alpha(0.75)))
			})
		})
	}

	opts := []struct {
		id    string
		title string
		label string
	}{
		{"dark", "深色", "深色主题"},
		{"light", "浅色", "浅色主题"},
		{"system", "自动", "跟随系统"},
	}

	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Text("显示外观").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.TextMuted), style.Padding(2, 12, 0, 12))
			ui.Row().Style(style.Width(style.Fill), style.Padding(16, 14), style.Gap(12), mobCardAttr(mp, 16)).Children(func() {
				for _, item := range opts {
					opt := item
					active := a.themePref == opt.id
					borderW, borderCol := float32(1), mp.Hairline
					fg, weight := mp.TextSub, style.Weight(500)
					if active {
						borderW, borderCol = 2, mp.Accent
						fg, weight = mp.Text, 700
					}
					ui.Column().Key("mob-theme-card-"+opt.id).Style(
						style.Grow(1), style.Basis(0), style.Align(style.Center), style.Gap(9), style.Cursor(style.CursorPointer),
					).Role(ui.RoleButton).Label(opt.label).Checked(active).OnClick(func() {
						hapticSelection()
						a.applyThemePref(opt.id)
					}).Children(func() {
						ui.Box().Style(
							style.Width(style.Fill), style.Height(120), style.Radius(12), style.Overflow(style.Clip),
							style.BorderWidth(borderW), style.BorderColor(borderCol),
						).Children(func() {
							switch opt.id {
							case "dark":
								renderMiniPhone(true)
							case "light":
								renderMiniPhone(false)
							default:
								ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
									ui.Box().Style(style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Overflow(style.Clip)).Children(func() {
										renderMiniPhone(true)
									})
									ui.Box().Style(style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Overflow(style.Clip)).Children(func() {
										renderMiniPhone(false)
									})
								})
							}
						})
						ui.Text(opt.title).Style(style.FontSize(13.5), style.FontWeight(weight), style.TextColor(fg), style.NoWrap(true))

						if active {
							ui.Box().Style(
								style.Width(20), style.Height(20), style.Radius(10),
								style.Background(mp.Accent), style.Align(style.Center), style.Justify(style.Center),
							).Children(func() {
								ui.Icon(iconCheck).Style(style.Width(12), style.Height(12), style.TextColor(colorWhite))
							})
						} else {
							ui.Box().Style(
								style.Width(20), style.Height(20), style.Radius(10),
								style.BorderWidth(1.5), style.BorderColor(mp.TextMuted.Alpha(0.45)),
							)
						}
					})
				}
			})
			mobSettingsFooter("浅色与深色模式会自动适配系统状态栏图标颜色；全屏播放页始终保持深色封面氛围。", mp)
		})
	})
}

// 二级子页 2：播放与音质（Apple Music 勾选音质列表 + 独立 MV 歌词开关卡）
func (a *App) renderMobilePlaybackSubPage(mp mobilePalette) {
	qualOpts := []struct {
		id    int
		label string
		badge string
		desc  string
	}{
		{bilibili.AudioQualityAuto, "自动最高", "Hi-Res", "优先无损 FLAC，按账号权限自动匹配最高音质"},
		{bilibili.AudioQuality192K, "192K 高品质", "", "高码率音频，音质与流量均衡推荐"},
		{bilibili.AudioQuality132K, "132K 标准", "", "日常听歌标准音质，起播加载更快"},
		{bilibili.AudioQuality64K, "64K 流畅", "", "弱网或移动网络下极省流量"},
	}

	ui.Dynamic(func() {
		_ = a.uiRev.Get()
		_ = a.dataRev.Get()
		curQualPref := a.store.AudioQualityPref()

		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Text("默认偏好音质").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.TextMuted), style.Padding(2, 12, 0, 12))
			ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip), mobCardAttr(mp, 16)).Children(func() {
				for idx, item := range qualOpts {
					opt := item
					if idx > 0 {
						mobIndentedDivider(16, mp)
					}
					active := curQualPref == opt.id
					ui.Row().Key(fmt.Sprintf("mob-set-qual-%d", opt.id)).Style(
						style.Width(style.Fill), style.Padding(12, 16),
						style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(12),
						style.Cursor(style.CursorPointer), style.Pressed(style.Background(mp.SurfaceRaised)),
					).Role(ui.RoleButton).Label(opt.label).Checked(active).OnClick(func() {
						hapticSelection()
						a.SetAudioQualityPref(opt.id)
					}).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
							ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
								ui.Text(opt.label).Style(style.FontSize(14.5), style.FontWeight(600), style.TextColor(mp.Text), style.NoWrap(true))
								if opt.badge != "" {
									ui.Box().Style(style.Padding(1.5, 6), style.Radius(5), style.Background(mp.AccentSoft)).Children(func() {
										ui.Text(opt.badge).Style(style.FontSize(10), style.FontWeight(700), style.TextColor(mp.Accent), style.NoWrap(true))
									})
								}
							})
							ui.Text(opt.desc).Style(style.FontSize(11.5), style.TextColor(mp.TextSub), style.MaxLines(2))
						})
						if active {
							ui.Icon(iconCheck).Style(style.Width(18), style.Height(18), style.TextColor(mp.Accent))
						} else {
							ui.Box().Style(style.Width(18), style.Height(18))
						}
					})
				}
			})
			mobSettingsFooter("听歌时可在全屏播放页随时切换当前单曲音质。", mp)
		})

		ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Padding(4, 0, 0, 0)).Children(func() {
			ui.Text("原视频与歌词").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.TextMuted), style.Padding(2, 12, 0, 12))
			ui.Row().Style(
				style.Width(style.Fill), style.Padding(13, 16),
				style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(12),
				mobCardAttr(mp, 16),
			).Children(func() {
				ui.Text("原视频（MV）叠加歌词").Style(style.FontSize(14.5), style.FontWeight(600), style.TextColor(mp.Text), style.Grow(1))
				mobileSwitch(a.mvLyricsVisible, "原视频（MV）叠加歌词", func() {
					a.SetMVLyricsVisible(!a.mvLyricsVisible)
				}).Key("mob-set-mv-lrc")
			})
			mobSettingsFooter("部分 B 站 MV 画面自带内嵌字幕，默认关闭以避免重叠；横屏看视频时也可随时开关。", mp)
		})
	})
}

// 二级子页 3：离线缓存（iOS 存储空间可视化条 + 上限分段 + 独立危险清空行）
func (a *App) renderMobileCacheSubPage(mp mobilePalette) {
	tempColor := style.Hex("#3B82F6")
	pinnedColor := style.Hex("#10B981")
	capValues := []int64{512, 1024, 2048, 5120}
	capLabels := []string{"512 MB", "1 GB", "2 GB", "5 GB"}

	ui.Dynamic(func() {
		_ = a.dataRev.Get()
		var tempBytes, maxBytes, pinnedBytes int64
		var pinnedCount int
		maxBytes = a.store.CacheMaxMB() * 1024 * 1024
		if a.cacheMgr != nil {
			st := a.cacheMgr.Stats()
			tempBytes = st.TempBytes
			maxBytes = st.MaxBytes
			pinnedBytes = st.PinnedBytes
			pinnedCount = st.PinnedCount
		}

		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Text("存储占用").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.TextMuted), style.Padding(2, 12, 0, 12))
			ui.Column().Style(style.Width(style.Fill), style.Padding(16), style.Gap(14), mobCardAttr(mp, 16)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.End)).Children(func() {
					ui.Text("已用缓存空间").Style(style.FontSize(13), style.FontWeight(500), style.TextColor(mp.TextSub))
					ui.Row().Style(style.Align(style.End), style.Gap(4)).Children(func() {
						ui.Text(formatBytes(tempBytes+pinnedBytes)).Style(style.FontSize(19), style.FontWeight(800), style.FontFeatures("tnum"), style.TextColor(mp.Text))
						ui.Text("/ "+formatBytes(maxBytes)).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(mp.TextMuted), style.Padding(0, 0, 2, 0))
					})
				})

				bar := ui.Box().Style(style.Width(style.Fill), style.Height(10), style.Radius(5), style.Background(mp.SurfaceRaised), style.Overflow(style.Clip))
				bar.Draw(func(p *ui.Painter, r ui.Rect) {
					if r.W <= 0 || maxBytes <= 0 {
						return
					}
					denom := float64(max(maxBytes, tempBytes+pinnedBytes))
					x := r.X
					if tempBytes > 0 {
						w := min(r.W, max(float32(8), float32(float64(tempBytes)/denom)*r.W))
						p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, tempColor, r.H/2)
						x += w + 2
					}
					if pinnedBytes > 0 && x < r.X+r.W {
						avail := r.X + r.W - x
						w := min(avail, max(float32(8), float32(float64(pinnedBytes)/denom)*r.W))
						p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, pinnedColor, r.H/2)
					}
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(0.5), style.Background(mp.Hairline))

				ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
							ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(tempColor))
							ui.Text("临时流式缓存").Style(style.FontSize(13.5), style.TextColor(mp.Text))
						})
						ui.Text(formatBytes(tempBytes)).Style(style.FontSize(13.5), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(mp.TextSub))
					})
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
							ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(pinnedColor))
							ui.Text("固定离线下载").Style(style.FontSize(13.5), style.TextColor(mp.Text))
						})
						ui.Textf("%d 首 · %s", pinnedCount, formatBytes(pinnedBytes)).
							Style(style.FontSize(13.5), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(mp.TextSub))
					})
				})
			})
		})

		curMaxMB := a.store.CacheMaxMB()
		capIdx := 1
		for i, mb := range capValues {
			if mb == curMaxMB {
				capIdx = i
				break
			}
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Padding(4, 0, 0, 0)).Children(func() {
			ui.Text("临时缓存上限").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.TextMuted), style.Padding(2, 12, 0, 12))
			mobSegmentedControl("mob-cache-cap", capLabels, capIdx, mp, func(i int) {
				a.SetCacheMaxMB(capValues[i])
			})
			mobSettingsFooter("超出上限时自动按最近最少播放顺序淘汰临时缓存，不影响手动下载的离线歌曲。", mp)
		})

		ui.Box().Style(style.Width(style.Fill), style.Padding(8, 0, 0, 0)).Children(func() {
			disabled := tempBytes == 0
			fg := mp.Danger
			if disabled {
				fg = mp.TextMuted.Alpha(0.55)
			}
			ui.ButtonBase().Key("mob-cache-clear").Style(
				style.Width(style.Fill), style.Height(50),
				style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
				mobCardAttr(mp, 16), style.Pressed(style.Background(mp.SurfaceRaised)),
			).FocusRing(false).Label("清空临时缓存").Disabled(disabled).OnClick(func() {
				a.ClearTempCache()
			}).Children(func() {
				ui.Text("清空临时缓存").Style(style.FontSize(15), style.FontWeight(600), style.TextColor(fg))
			})
		})
	})
}

// 二级子页 4：WebDAV 多端同步（表单输入框常驻不重建，仅状态与按钮随 dataRev 刷新）
func (a *App) renderMobileWebDAVSubPage(mp mobilePalette) {
	// 1. 自动同步独立开关卡（直接绑定信号，流畅切换不丢表单焦点）
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill), style.Padding(13, 16),
			style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(12),
			mobCardAttr(mp, 16),
		).Children(func() {
			ui.Text("自动同步歌单与偏好").Style(style.FontSize(14.5), style.FontWeight(600), style.TextColor(mp.Text), style.Grow(1))
			mobile.Switch(a.webdavAutoSync, "自动同步歌单与偏好").Key("mob-wd-auto").OnClick(func() {
				if runtime.GOOS == "android" || runtime.GOOS == "ios" {
					mygo.Haptics.Light()
				}
				a.ToggleWebDAVAutoSync()
			})
		})
		mobSettingsFooter("支持坚果云、Alist、Nextcloud、NAS；仅同步歌单、收藏与设置，不上传 B 站登录态。", mp)
	})

	// 2. 服务器配置（保持在 Dynamic 之外，输入时不丢键盘）
	ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Padding(4, 0, 0, 0)).Children(func() {
		ui.Text("服务器配置").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.TextMuted), style.Padding(2, 12, 0, 12))
		ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip), mobCardAttr(mp, 16)).Children(func() {
			fields := []struct {
				key         string
				label       string
				placeholder string
				sig         *ui.Signal[string]
				password    bool
			}{
				{"mob-wd-ep", "服务器", "https://dav.jianguoyun.com/dav/", a.webdavEndpoint, false},
				{"mob-wd-user", "用户名", "账号或邮箱", a.webdavUsername, false},
				{"mob-wd-pass", "密码", "应用专用密码", a.webdavPassword, true},
				{"mob-wd-dir", "目录", "/MyBilibili", a.webdavRemoteDir, false},
			}
			for idx, f := range fields {
				if idx > 0 {
					mobIndentedDivider(16, mp)
				}
				ui.Row().Style(style.Width(style.Fill), style.Height(48), style.Padding(0, 16), style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Text(f.label).Style(style.Width(60), style.FontSize(14), style.FontWeight(500), style.TextColor(mp.Text), style.NoWrap(true))
					inp := ui.TextInputBase(f.sig).Placeholder(f.placeholder)
					if f.password {
						inp = inp.Password(true)
					}
					inp.Key(f.key).Style(style.FontSize(13.5), style.TextColor(mp.Text), style.Grow(1), style.MinWidth(0)).FocusRing(false)
				})
			}
		})

		ui.Dynamic(func() {
			_ = a.dataRev.Get()
			a.dataMu.RLock()
			wdBusy := a.webdavBusy
			wdStatus := a.webdavStatus
			wdStatusErr := a.webdavStatusErr
			a.dataMu.RUnlock()
			savedCfg := a.store.WebDAVConfig()

			if !savedCfg.LastSyncAt.IsZero() || wdStatus != "" {
				ui.Column().Style(style.Width(style.Fill), style.Padding(0, 12), style.Gap(2)).Children(func() {
					if !savedCfg.LastSyncAt.IsZero() {
						ui.Text("上次同步："+savedCfg.LastSyncAt.Local().Format("2006-01-02 15:04")).
							Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(mp.TextMuted))
					}
					if wdStatus != "" {
						col := style.Hex("#10B981")
						if wdStatusErr {
							col = mp.Danger
						}
						ui.Text(wdStatus).Style(style.FontSize(12), style.TextColor(col))
					}
				})
			}

			ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Padding(8, 0, 0, 0)).Children(func() {
				syncLbl := "立即双向同步"
				if wdBusy {
					syncLbl = "正在同步…"
				}
				mobActionPill(nil, syncLbl, mp.Accent, colorWhite, 46).Key("mob-wd-sync").Style(style.Width(style.Fill)).Disabled(wdBusy).OnClick(func() {
					a.RunWebDAVSync("sync", false)
				})

				ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip), mobCardAttr(mp, 16)).Children(func() {
					ui.ButtonBase().Key("mob-wd-test").Style(
						style.Width(style.Fill), style.Height(48),
						style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
						style.Pressed(style.Background(mp.SurfaceRaised)),
					).FocusRing(false).Label("测试连接").Disabled(wdBusy).OnClick(func() {
						a.TestWebDAVConnection()
					}).Children(func() {
						ui.Text("测试服务器连接").Style(style.FontSize(14.5), style.FontWeight(600), style.TextColor(style.Hex("#3B82F6")))
					})

					mobIndentedDivider(16, mp)

					ui.ButtonBase().Key("mob-wd-pull").Style(
						style.Width(style.Fill), style.Height(48),
						style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
						style.Pressed(style.Background(mp.SurfaceRaised)),
					).FocusRing(false).Label("从云端恢复").Disabled(wdBusy).OnClick(func() {
						a.RunWebDAVSync("pull", false)
					}).Children(func() {
						ui.Text("从云端覆盖恢复").Style(style.FontSize(14.5), style.FontWeight(600), style.TextColor(mp.Danger))
					})
				})
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 悬浮圆角迷你播放条 + 极简无框底部导航栏
// ---------------------------------------------------------------------------

func (a *App) renderMobileMiniPlayer(mp mobilePalette) {
	type miniKey struct {
		trackKey string
		title    string
		sub      string
		coverURL string
		playing  bool
	}
	meta := ui.NewMemo(func() miniKey {
		_ = a.playRev.Get()
		snap := a.player.Snapshot()
		if snap.Track == nil {
			return miniKey{}
		}
		sub := snap.Track.Artist
		if snap.StatusText != "" {
			sub = snap.StatusText
		} else if snap.AudioQuality != "" {
			sub = fmt.Sprintf("%s · %s", snap.Track.Artist, snap.AudioQuality)
		}
		return miniKey{
			trackKey: snap.Track.Key(),
			title:    snap.Track.DisplayTitle(),
			sub:      sub,
			coverURL: snap.Track.CoverURL,
			playing:  snap.Playing,
		}
	})

	cardStyle := []style.Attr{
		style.Width(style.Fill), style.Height(60), style.Radius(14), style.Overflow(style.Clip),
		style.Background(func() style.Color {
			if !mp.Dark {
				return mp.MiniBg
			}
			_ = a.coverRev.Get()
			k := meta.Get()
			if k.coverURL == "" {
				return mp.MiniBg
			}
			_, coverAccent := a.getCover(k.coverURL)
			return coverAccent.Mix(style.Hex("#1E1E26"), 0.78)
		}),
	}
	if mp.Dark {
		cardStyle = append(cardStyle,
			style.BorderWidth(0.5), style.BorderColor(style.RGBA(255, 255, 255, 0.08)),
			style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: 0, Color: style.RGBA(0, 0, 0, 0.28)}),
		)
	} else {
		cardStyle = append(cardStyle,
			style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: style.RGBA(15, 23, 42, 0.10)}),
		)
	}

	ui.Box().Style(cardStyle...).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 8, 2, 10), style.Align(style.Center), style.Gap(10)).Children(func() {
			var swipeStartY float32
			var swiping bool
			info := ui.Row().Key("mob-mini-open").Style(
				style.Grow(1), style.MinWidth(0), style.Height(style.Fill),
				style.Align(style.Center), style.Gap(10), style.Cursor(style.CursorPointer),
			).Role(ui.RoleButton).Label("展开正在播放").DragAxis(style.Vertical).OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button == 0 {
						swipeStartY = ev.Window.Y
						swiping = true
					}
				case ui.PointerMove:
					if swiping && ev.Window.Y-swipeStartY < -36 {
						swiping = false
						a.nowPlayingOpen = true
						a.bumpUI()
					}
				case ui.PointerRelease, ui.PointerCancel:
					swiping = false
				}
			}).OnClick(func() {
				a.nowPlayingOpen = true
				a.bumpUI()
			})
			info.Children(func() {
				ui.DynamicOn(func() string { return meta.Get().coverURL }, func(coverURL string) {
					ui.Box().Key("mob-mini-cov").Style(
						style.Width(42), style.Height(42), style.Radius(9),
						style.Overflow(style.Clip), style.Background(mp.SurfaceRaised),
					).Children(func() {
						a.renderLiveCover(coverURL, 18, mp.Accent)
					})
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(func() string { return meta.Get().title }).Style(style.FontSize(13.5), style.FontWeight(700), style.TextColor(mp.Text), style.SingleLine(true))
					ui.Text(func() string { return meta.Get().sub }).Style(style.FontSize(11.5), style.TextColor(mp.TextSub), style.SingleLine(true))
				})
			})

			ui.Row().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
				ui.DynamicOn(func() bool { return meta.Get().playing }, func(playing bool) {
					playButton(playing, 20, mp.Text).Key("mob-mini-play").OnClick(func() {
						a.player.TogglePlayPause()
					})
				})
				mobCircleIconBtn(iconNext, 18, 34, mp.Text, style.Color{}, "下一首").Key("mob-mini-next").OnClick(func() {
					a.player.Next()
				})
				mobCircleIconBtn(iconQueue, 17, 34, mp.TextSub, style.Color{}, "待播队列").Key("mob-mini-queue").OnClick(func() {
					a.queueDrawerOpen = !a.queueDrawerOpen
					a.bumpUI()
				})
			})
		})

		// 底部内嵌全宽细圆角进度条：仅重绘不触发布局重建
		trackBg := style.RGBA(255, 255, 255, 0.16)
		if !mp.Dark {
			trackBg = style.RGBA(15, 23, 42, 0.10)
		}
		prog := ui.Box().Style(
			style.Position(style.Absolute), style.Left(12), style.Right(12), style.Bottom(3),
			style.Height(2.5), style.Radius(1.5), style.Overflow(style.Clip),
		).PassThrough(true)
		ui.Effect(func() {
			_ = a.playRev.Get()
			prog.Repaint()
		})
		prog.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, trackBg, r.H/2)
			snap := a.player.Snapshot()
			if snap.Duration <= 0 {
				return
			}
			ratio := float32(min(1, max(0, snap.Position.Seconds()/snap.Duration.Seconds())))
			if ratio > 0 {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * ratio, H: r.H}, mp.Accent, r.H/2)
			}
		})
	})
}

func (a *App) renderMobileBottomNav(mp mobilePalette) {
	safeArea := ui.Current().SafeArea()
	activeTab := ui.NewMemo(func() int {
		_ = a.uiRev.Get()
		return a.mobileActiveNavTab()
	})
	var pillVal func() float32
	if a.isHeadless {
		pillVal = func() float32 { return float32(activeTab.Get()) }
	} else {
		pillAnim := ui.Spring(func() float32 { return float32(activeTab.Get()) }, navPillSpring.Spring)
		pillVal = pillAnim.Get
	}

	items := []struct {
		idx   int
		label string
		icon  *ui.SVG
		page  PageID
	}{
		{0, "发现", iconHome, PageDiscover},
		{1, "搜索", iconSearch, PageSearch},
		{2, "曲库", iconPlaylist, PageFavorites},
		{3, "设置", iconSettings, PageSettings},
	}

	// 向下延展覆满系统手势导航栏底区，消除底栏与系统条之间的断层
	ui.Column().Style(
		style.Width(style.Fill), style.NoShrink(true), style.Background(mp.NavBg),
		style.Dynamic(func() style.Attr {
			sb := safeArea.Get().Bottom
			return style.Of(style.Padding(0, 0, sb, 0), style.Margin(0, 0, -sb, 0))
		}),
	).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(0.5), style.Background(mp.Hairline))
		navRow := ui.Row().Key("mob-nav-row").Style(style.Width(style.Fill), style.Padding(6, 8, 8, 8), style.Align(style.Center))
		var curPill float32
		ui.Effect(func() {
			curPill = pillVal()
			navRow.Repaint()
		})
		navRow.Draw(func(p *ui.Painter, r ui.Rect) {
			innerW := r.W - 16
			if innerW <= 0 {
				return
			}
			cellW := innerW / float32(len(items))
			cx := r.X + 8 + (curPill+0.5)*cellW
			p.Fill(ui.Rect{X: cx - 24, Y: r.Y + 9, W: 48, H: 28}, mp.AccentSoft, 14)
		})
		navRow.Children(func() {
			for _, item := range items {
				it := item
				isAct := ui.NewMemo(func() bool { return activeTab.Get() == it.idx })
				btn := ui.Column().Key(fmt.Sprintf("mob-nav-%d", it.idx)).Style(
					style.Grow(1), style.MinWidth(0), style.Height(50), style.Padding(3, 0, 0, 0),
					style.Align(style.Center), style.Justify(style.Start), style.Gap(3), style.Cursor(style.CursorPointer),
				).Role(ui.RoleTab).Label(it.label).Checked(isAct).OnClick(func() {
					hapticSelection()
					a.mobileSettingsSub = ""
					if it.idx == 2 {
						a.selectMobileLibraryTab(a.mobileLibTab)
					} else {
						a.page = it.page
						a.bumpUI()
					}
				})
				btn.Children(func() {
					ui.Box().Style(style.Width(48), style.Height(28), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(it.icon).Style(
							style.Width(19), style.Height(19),
							style.TextColor(func() style.Color {
								if isAct.Get() {
									return mp.Accent
								}
								return mp.TextMuted
							}),
						)
					})
					ui.Text(it.label).Style(
						style.FontSize(10.5), style.NoWrap(true),
						style.Dynamic(func() style.Attr {
							if isAct.Get() {
								return style.Of(style.FontWeight(700), style.TextColor(mp.Accent))
							}
							return style.Of(style.FontWeight(500), style.TextColor(mp.TextMuted))
						}),
					)
				})
			}
		})
	})
}

// ---------------------------------------------------------------------------
// 全屏沉浸式播放页（封面氛围光晕 + 顶栏「歌曲 | MV」胶囊 + 纯白圆形主播放按钮）
// ---------------------------------------------------------------------------

func (a *App) mobileNowPlayingTopBg(snap player.Snapshot) style.Color {
	coverAccent := style.Hex("#3A2540")
	if snap.Track != nil {
		_, _, coverAccent = a.getCoverFull(snap.Track.CoverURL)
	}
	topBg, _ := backdropGradientColors(coverAccent)
	return topBg
}

func (a *App) renderMobileNowPlaying(pal Palette) {
	ui.DynamicOn(func() bool {
		_ = a.playRev.Get()
		return a.player.Snapshot().VideoMode == player.VideoFullScreen
	}, func(fullScreen bool) {
		if fullScreen {
			a.renderMobileVideoFullScreen(pal)
			return
		}
		a.renderMobileNowPlayingDeck(pal)
	})
}

func (a *App) renderMobileNowPlayingDeck(pal Palette) {
	c := ui.Current()
	safeArea := c.SafeArea()
	winSize := c.Size()
	npPal := paletteFor(true)
	npMobPal := mobilePaletteFor(true)
	textMain := colorWhite
	textSub := style.RGBA(238, 240, 248, 0.76)
	textMuted := style.RGBA(224, 230, 244, 0.52)
	const padH float32 = 22

	type bgState struct {
		blur   *ui.Bitmap
		accent style.Color
	}
	bgInfo := ui.NewMemo(func() bgState {
		_ = a.playRev.Get()
		_ = a.coverRev.Get()
		snap := a.player.Snapshot()
		if snap.Track == nil {
			return bgState{accent: style.Hex("#3A2540")}
		}
		_, blur, accent := a.getCoverFull(snap.Track.CoverURL)
		return bgState{blur: blur, accent: accent}
	})

	sheetDepthVal := a.vaulDepthReader()
	npDrag := newMobVerticalDrag(c, 160, func() float32 {
		h := winSize.Peek().Height
		if h <= 0 {
			return 780
		}
		return h
	})
	closeNP := func() {
		if a.player.Snapshot().VideoMode != player.VideoOff {
			a.setVideoModeWithWindow(player.VideoOff)
		}
		a.nowPlayingOpen = false
		a.mobNPDrag.reset()
		a.bumpUI()
	}
	npDrag.onRelease = func(pull, vel float32) {
		if pull > 110 || (pull > 24 && vel > 620) {
			hapticSelection()
			closeNP()
		}
	}
	attachNPDrag := func(el ui.Element) ui.Element {
		if a.isHeadless {
			return el
		}
		return npDrag.attach(el)
	}

	// 四向负偏移真正铺满物理屏幕（从顶部状态栏 0px 到底部手势条底边）
	outer := ui.Box().Key("mob-np-outer").Style(
		style.Position(style.Absolute), style.Background(style.Hex("#050508")),
		style.Dynamic(func() style.Attr {
			in := safeArea.Get()
			return style.Of(style.Top(-in.Top), style.Left(-in.Left), style.Right(-in.Right), style.Bottom(-in.Bottom))
		}),
	)

	outer.Children(func() {
		npRoot := ui.Box().Key("mob-np-root").Style(
			style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip),
			style.Dynamic(func() style.Attr {
				topBg, footBg := backdropGradientColors(bgInfo.Get().accent)
				d := sheetDepthVal()
				shift := npDrag.at.Get()
				sc := float32(1)
				yOff := shift
				rad := min(float32(28), max(float32(0), shift)*0.18)
				if d > 0.005 {
					sc = 1 - 0.045*d
					yOff = 6*d + shift
					rad = max(18*d, rad)
				}
				return style.Of(
					ui.GradientFill(ui.LinearGradient{From: topBg, To: footBg, Angle: 180, Oklab: true}),
					style.Scale(sc), style.Y(yOff), style.Radius(rad),
					ui.Animate(npDrag.transition()),
				)
			}),
		)

		npRoot.Children(func() {
			// 底层柔焦氛围层
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true).Children(func() {
				ui.DynamicOn(func() *ui.Bitmap { return bgInfo.Get().blur }, func(blurBmp *ui.Bitmap) {
					if blurBmp != nil {
						ui.Image(blurBmp).Fit(ui.Cover).Style(
							style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
							style.Opacity(0.26),
						).PassThrough(true)
					}
				})
				ui.Box().Style(
					style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0),
					style.Dynamic(func() style.Attr {
						in := safeArea.Get()
						h := winSize.Get().Height
						if h <= 0 {
							h = 780
						}
						_, footBg := backdropGradientColors(bgInfo.Get().accent)
						return style.Of(
							style.Height((h+in.Top+in.Bottom)*0.56),
							ui.GradientFill(ui.LinearGradient{From: footBg.Alpha(0), To: footBg.Alpha(0.78), Angle: 180}),
						)
					}),
				).PassThrough(true)
			})

			// 前景播控主体
			ui.Column().Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Gap(14),
				style.Dynamic(func() style.Attr {
					in := safeArea.Get()
					return style.Padding(in.Top+4, padH+in.Right, in.Bottom+18, padH+in.Left)
				}),
			).Children(func() {
				// 顶部可下拉收起区域：抓手条 + 对称顶栏
				headerZone := attachNPDrag(ui.Column().Key("mob-np-header-drag").Style(style.Width(style.Fill), style.Gap(6)))
				headerZone.Children(func() {
					ui.Box().Style(style.Width(36), style.Height(4), style.Radius(2), style.Background(colorWhite.Alpha(0.26)), style.AlignSelf(style.Center))

					ui.Row().Style(style.Width(style.Fill), style.Height(42), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
						mobCircleIconBtn(iconDown, 20, 38, textMain, colorWhite.Alpha(0.10), "收起播放页").Key("mob-np-close").OnClick(closeNP)

						// 居中「歌曲 | MV」毛玻璃胶囊切换器
						type mvModeKey struct {
							hasTrack bool
							mvOn     bool
						}
						ui.DynamicOn(func() mvModeKey {
							_ = a.playRev.Get()
							snap := a.player.Snapshot()
							return mvModeKey{hasTrack: snap.Track != nil, mvOn: snap.VideoMode != player.VideoOff}
						}, func(mk mvModeKey) {
							if !mk.hasTrack {
								return
							}
							mvAt := float32(0)
							if mk.mvOn {
								mvAt = 1
							}
							segRow := ui.Row().Key("mob-np-mode-seg").Style(
								style.Width(122), style.Height(34), style.Padding(3),
								style.Radius(17), style.Background(colorWhite.Alpha(0.12)),
							)
							segRow.Draw(func(p *ui.Painter, r ui.Rect) {
								segW := (r.W - 6) / 2
								if segW <= 0 {
									return
								}
								p.Fill(ui.Rect{X: r.X + 3 + mvAt*segW, Y: r.Y + 3, W: segW, H: r.H - 6}, colorWhite.Alpha(0.24), 14)
							})
							segRow.Children(func() {
								songFg, songW := textMain, style.Weight(700)
								mvFg, mvW := textSub, style.Weight(500)
								if mk.mvOn {
									songFg, songW = textSub, 500
									mvFg, mvW = textMain, 700
								}
								ui.ButtonBase().Key("mob-np-mode-song").Style(
									style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Radius(14),
									style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
								).FocusRing(false).Label("切回纯音频").OnClick(func() {
									if mk.mvOn {
										hapticSelection()
										a.setVideoModeWithWindow(player.VideoOff)
									}
								}).Children(func() {
									ui.Text("歌曲").Style(style.FontSize(12.5), style.FontWeight(songW), style.TextColor(songFg), style.NoWrap(true))
								})

								ui.ButtonBase().Key("mob-np-mv").Style(
									style.Grow(1), style.Basis(0), style.Height(style.Fill), style.Radius(14),
									style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
								).FocusRing(false).Label("切换原视频画面").OnClick(func() {
									hapticSelection()
									if mk.mvOn {
										a.setVideoModeWithWindow(player.VideoOff)
									} else {
										a.mobileNPLyrics = false
										a.setVideoModeWithWindow(player.VideoCover)
										a.bumpUI()
									}
								}).Children(func() {
									ui.Text("MV").Style(style.FontSize(12.5), style.FontWeight(mvW), style.TextColor(mvFg), style.NoWrap(true))
								})
							})
						})

						mobCircleIconBtn(iconQueue, 18, 38, textMain, colorWhite.Alpha(0.10), "待播队列").Key("mob-np-queue").OnClick(func() {
							a.queueDrawerOpen = !a.queueDrawerOpen
							a.bumpUI()
						})
					})
				})

				// 中央视觉舞台：封面 / 16:9 原视频 OR 全屏滚动歌词（不随播放时钟或视频实例就绪整块重建）
				type stageKey struct {
					lyricsMode bool
					mvOn       bool
					trackKey   string
					coverURL   string
				}
				ui.DynamicOn(func() stageKey {
					_ = a.uiRev.Get()
					_ = a.playRev.Get()
					snap := a.player.Snapshot()
					tk, cu := "", ""
					if snap.Track != nil {
						tk = snap.Track.Key()
						cu = snap.Track.CoverURL
					}
					mvOn := snap.VideoMode != player.VideoOff
					return stageKey{
						lyricsMode: a.mobileNPLyrics && !mvOn,
						mvOn:       mvOn,
						trackKey:   tk,
						coverURL:   cu,
					}
				}, func(sk stageKey) {
					if sk.lyricsMode {
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Width(style.Fill), style.Gap(10)).Children(func() {
							if sk.trackKey != "" {
								ui.ScrollView().Key("mob-lrc-tools").Style(
									style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Gap(8),
								).Children(func() {
									mobActionPill(nil, "-0.5s", colorWhite.Alpha(0.12), textSub, 28).Key("mob-np-lrc-m5").OnClick(func() {
										a.AdjustLyricOffset(-0.5)
									})
									ui.Box().Style(style.Height(28), style.Padding(0, 8), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										ui.Text(func() string {
											_ = a.dataRev.Get()
											a.dataMu.RLock()
											off := a.lyricOffset
											a.dataMu.RUnlock()
											return fmt.Sprintf("%+.1fs", off)
										}).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(textMuted), style.NoWrap(true))
									})
									mobActionPill(nil, "+0.5s", colorWhite.Alpha(0.12), textSub, 28).Key("mob-np-lrc-p5").OnClick(func() {
										a.AdjustLyricOffset(0.5)
									})
									mobActionPill(nil, "B站字幕", colorWhite.Alpha(0.12), textSub, 28).Key("mob-np-lrc-bili").OnClick(func() {
										a.SwitchToBilibiliSubtitle()
									})
									mobActionPill(nil, "手搜歌词", colorWhite.Alpha(0.12), textSub, 28).Key("mob-np-lrc-search").OnClick(func() {
										if tr := a.player.Snapshot().Track; tr != nil {
											a.OpenLyricSearchModal(*tr)
										}
									})
								})
							}
							a.renderLyricsPanel(npPal, textMain, textSub, textMuted)
						})
						return
					}

					stageZone := attachNPDrag(ui.Column().Key("mob-np-stage-drag").Style(
						style.Grow(1), style.Basis(0), style.MinHeight(0), style.Width(style.Fill),
						style.Justify(style.Center), style.Align(style.Center), style.Gap(16),
					))
					stageZone.Children(func() {
						if sk.mvOn {
							ui.Box().Style(
								style.Radius(14), style.Overflow(style.Clip), style.Background(style.Hex("#050608")),
								style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: 0, Color: style.RGBA(0, 0, 0, 0.56)}),
								style.Dynamic(func() style.Attr {
									w := winSize.Get().Width
									if w <= 0 {
										w = 360
									}
									vidW := max(float32(260), w-24)
									return style.Of(style.Width(vidW), style.Height(vidW*9/16))
								}),
							).Children(func() {
								// 原生视频层单独按 VideoInstance 挂载，绝不触发上方遮罩重建
								ui.DynamicOn(func() player.VideoInstance {
									_ = a.playRev.Get()
									return a.player.VideoInstance()
								}, func(vp player.VideoInstance) {
									if vp != nil {
										vp.Render().Key("mob-cover-video")
									}
								})
								// 仅在状态三态（0=正常播放 / 1=首帧同步不透明封面 / 2=缓冲遮罩）变化时切换，彻底杜绝 100ms 轮询导致的封面与视频闪烁
								ui.DynamicOn(func() int {
									_ = a.playRev.Get()
									snap := a.player.Snapshot()
									if a.player.VideoInstance() == nil || !snap.VideoReady {
										return 1
									}
									if snap.Buffering {
										return 2
									}
									return 0
								}, func(ov int) {
									switch ov {
									case 1:
										ui.Box().Style(
											style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
											style.Background(style.Hex("#050608")),
										).PassThrough(true).Children(func() {
											a.renderOpaqueCover(sk.coverURL, 56, npMobPal.Accent)
											ui.Column().Style(
												style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
												style.Background(style.RGBA(0, 0, 0, 0.48)), style.Align(style.Center), style.Justify(style.Center),
											).Children(func() {
												ui.Text("正在同步原视频画面…").Style(style.FontSize(13), style.TextColor(textMain))
											})
										})
									case 2:
										ui.Column().Style(
											style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
											style.Background(style.RGBA(0, 0, 0, 0.45)), style.Align(style.Center), style.Justify(style.Center),
										).PassThrough(true).Children(func() {
											ui.Text("正在缓冲原视频…").Style(style.FontSize(13), style.TextColor(textMain))
										})
									}
								})
								ui.Box().Style(style.Position(style.Absolute), style.Right(10), style.Bottom(10)).Children(func() {
									mobCircleIconBtn(iconFullScreen, 16, 36, textMain, style.RGBA(18, 18, 24, 0.74), "横屏全屏看原视频").Key("mob-np-mv-full").Style(
										style.BorderWidth(0.5), style.BorderColor(style.RGBA(255, 255, 255, 0.24)),
									).OnClick(func() {
										a.setVideoModeWithWindow(player.VideoFullScreen)
									})
								})
							})
						} else {
							covKey := "mob-np-cover"
							if sk.trackKey != "" {
								covKey += "-" + sk.trackKey
							}
							coverCard := attachNPDrag(ui.Box().Key(covKey).Style(
								style.Radius(20), style.Overflow(style.Clip), style.Background(style.Hex("#16161E")),
								style.Shadow(style.BoxShadow{X: 0, Y: 22, Blur: 48, Spread: 0, Color: style.RGBA(0, 0, 0, 0.58)}),
								style.Cursor(style.CursorPointer),
								style.Dynamic(func() style.Attr {
									w := winSize.Get().Width
									if w <= 0 {
										w = 360
									}
									side := max(float32(200), min(max(float32(240), w-padH*2), float32(312)))
									return style.Of(style.Width(side), style.Height(side))
								}),
							)).OnClick(func() {
								a.mobileNPLyrics = true
								a.bumpUI()
							})
							coverCard.Children(func() {
								a.renderLiveCover(sk.coverURL, 56, npMobPal.Accent)
							})
						}

						a.renderMobileMiniLyricPreview(textMain, textMuted)
					})
				})

				// 曲目信息 + 音质 / 分 P + 喜欢 / 评论 / 下载 / 加歌单（仅元数据变动时刷新）
				type infoKey struct {
					trackKey string
					quality  string
					status   string
					liked    bool
					dlPct    int
					dlBusy   bool
					pinned   bool
				}
				ui.DynamicOn(func() infoKey {
					_ = a.playRev.Get()
					_ = a.dataRev.Get()
					snap := a.player.Snapshot()
					if snap.Track == nil {
						return infoKey{}
					}
					tk := snap.Track.Key()
					pct, busy := a.downloadPct(tk)
					return infoKey{
						trackKey: tk,
						quality:  snap.AudioQuality,
						status:   snap.StatusText,
						liked:    a.store.IsFavorite(tk),
						dlPct:    pct,
						dlBusy:   busy,
						pinned:   a.cacheMgr != nil && a.cacheMgr.IsPinned(tk),
					}
				}, func(ik infoKey) {
					snap := a.player.Snapshot()
					if snap.Track == nil {
						return
					}
					tr := *snap.Track
					ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
								ui.Text(tr.DisplayTitle()).Style(style.FontSize(19.5), style.FontWeight(800), style.LetterSpacing(-0.2), style.TextColor(textMain), style.MaxLines(2))
								ui.Text(tr.Subtitle()).Style(style.FontSize(13.5), style.TextColor(textSub), style.SingleLine(true))
							})
							hIcon, hColor := iconHeart, textSub
							if ik.liked {
								hIcon, hColor = iconHeartFill, npMobPal.Accent
							}
							mobCircleIconBtn(hIcon, 21, 38, hColor, style.Color{}, "喜欢").Key("mob-np-like").OnClick(func() {
								_, _ = a.store.ToggleFavorite(tr)
								a.bumpData()
							})
						})

						ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
							ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(6)).Children(func() {
								if ik.quality != "" {
									a.renderAudioQualityButton(npPal, snap, true)
								}
								if tr.TotalPages > 1 {
									mobActionPill(nil, fmt.Sprintf("%dP 分集", tr.TotalPages), colorWhite.Alpha(0.12), textSub, 24).Key("mob-np-pages").OnClick(func() {
										a.nowPlayingOpen = false
										a.mobNPDrag.reset()
										a.OpenVideoDetail(tr.BVID)
									})
								}
								if ik.status != "" {
									ui.Text(ik.status).Style(style.FontSize(11.5), style.TextColor(npMobPal.Accent), style.SingleLine(true))
								}
							})
							ui.Row().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
								mobCircleIconBtn(iconComment, 18, 34, textSub, style.Color{}, "查看评论").Key("mob-np-cmt").OnClick(func() {
									a.commentSheetOpen = true
									a.commentMobileFloorID = ""
									a.bumpUI()
									a.EnsureCommentsLoaded(tr)
								})
								if ik.dlBusy {
									ui.Textf("%d%%", ik.dlPct).Style(style.FontSize(11), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(npMobPal.Accent), style.Padding(0, 6), style.NoWrap(true))
								} else if ik.pinned {
									mobCircleIconBtn(iconCheck, 18, 34, npMobPal.Accent, style.Color{}, "已离线下载").Key("mob-np-dl-done").OnClick(func() {
										a.showToast("已离线下载，无网也可播放")
									})
								} else {
									mobCircleIconBtn(iconDownload, 18, 34, textSub, style.Color{}, "离线下载").Key("mob-np-dl").OnClick(func() {
										a.DownloadTrack(tr)
									})
								}
								mobCircleIconBtn(iconPlus, 18, 34, textSub, style.Color{}, "添加到歌单").Key("mob-np-add").OnClick(func() {
									tCopy := tr
									a.addToPlTrack = &tCopy
									a.addToPlModalOpen = true
									a.bumpUI()
								})
							})
						})
					})
				})

				// 触屏进度条与实时时间戳（常驻不重建）
				ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
					mobScrubber(
						&a.npScrub, a.playRev,
						func() time.Duration { return a.player.Snapshot().Position },
						func() time.Duration { return a.player.Snapshot().Duration },
						func() float64 { return a.player.Snapshot().Speed },
						func() bool { return a.player.Snapshot().Playing },
						colorWhite.Alpha(0.20), colorWhite.Alpha(0.95), 26,
						func(target time.Duration) {
							if a.player.Snapshot().Track != nil {
								a.player.Seek(target)
							}
						},
					).Key("mob-np-scrub").Style(style.Width(style.Fill))
					ui.Row().Style(style.Width(style.Fill), style.Padding(0, 6), style.Justify(style.SpaceBetween)).Children(func() {
						ui.Text(func() string {
							_ = a.playRev.Get()
							return formatDuration(a.player.Snapshot().Position)
						}).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(textMuted), style.NoWrap(true))
						ui.Text(func() string {
							_ = a.playRev.Get()
							return formatDuration(a.player.Snapshot().Duration)
						}).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(textMuted), style.NoWrap(true))
					})
				})

				// 旗舰主播控栏
				type ctrlKey struct {
					loop    player.LoopMode
					playing bool
					lrcOn   bool
				}
				ui.DynamicOn(func() ctrlKey {
					_ = a.playRev.Get()
					_ = a.uiRev.Get()
					snap := a.player.Snapshot()
					return ctrlKey{loop: snap.LoopMode, playing: snap.Playing, lrcOn: a.mobileNPLyrics}
				}, func(ck ctrlKey) {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Padding(4, 4, 0, 4)).Children(func() {
						loopIcon, loopColor := iconRepeat, textSub
						if ck.loop == player.LoopOne {
							loopIcon, loopColor = iconRepeat1, npMobPal.Accent
						} else if ck.loop == player.LoopShuffle {
							loopIcon, loopColor = iconShuffle, npMobPal.Accent
						}
						mobCircleIconBtn(loopIcon, 20, 40, loopColor, style.Color{}, ck.loop.Label()).Key("mob-np-loop").OnClick(func() {
							a.player.CycleLoopMode()
						})
						mobCircleIconBtn(iconPrev, 26, 46, textMain, style.Color{}, "上一首").Key("mob-np-prev").OnClick(func() {
							a.player.Previous()
						})
						mobHeroPlayButton(ck.playing).Key("mob-np-play").OnClick(func() {
							a.player.TogglePlayPause()
						})
						mobCircleIconBtn(iconNext, 26, 46, textMain, style.Color{}, "下一首").Key("mob-np-next").OnClick(func() {
							a.player.Next()
						})
						lrcColor := textSub
						if ck.lrcOn {
							lrcColor = npMobPal.Accent
						}
						mobCircleIconBtn(iconLyrics, 20, 40, lrcColor, style.Color{}, "切换歌词").Key("mob-np-lrc").OnClick(func() {
							if a.player.Snapshot().VideoMode != player.VideoOff {
								a.setVideoModeWithWindow(player.VideoOff)
							}
							a.mobileNPLyrics = !a.mobileNPLyrics
							a.bumpUI()
						})
					})
				})
			})
		})
	})

	ui.DynamicOn(func() bool {
		_ = a.uiRev.Get()
		return a.queueDrawerOpen
	}, func(open bool) {
		if open {
			a.renderMobileQueueSheet(npMobPal)
		}
	})
}

func (a *App) renderMobileMiniLyricPreview(textMain, textMuted style.Color) {
	type lrcPair struct {
		line  string
		trans string
	}
	ui.DynamicOn(func() lrcPair {
		_ = a.playRev.Get()
		_ = a.dataRev.Get()
		a.dataMu.RLock()
		doc := a.lyricDoc
		offset := a.lyricOffset
		a.dataMu.RUnlock()
		if doc == nil || len(doc.Lines) == 0 {
			return lrcPair{}
		}
		snap := a.player.Snapshot()
		line, trans := doc.Lines[0].Text, ""
		if idx := lyrics.ActiveIndex(doc.Lines, snap.Position, offset); idx >= 0 {
			line = doc.Lines[idx].Text
			trans = doc.Lines[idx].Trans
		}
		return lrcPair{line: strings.TrimSpace(line), trans: strings.TrimSpace(trans)}
	}, func(lp lrcPair) {
		if lp.line == "" {
			return
		}
		ui.Column().Key("mob-np-lrc-preview").Style(
			style.Width(style.Fill), style.Padding(4, 10), style.Radius(10),
			style.Align(style.Center), style.Gap(2), style.Cursor(style.CursorPointer),
		).OnClick(func() {
			if a.player.Snapshot().VideoMode == player.VideoOff {
				a.mobileNPLyrics = true
				a.bumpUI()
			}
		}).Children(func() {
			ui.Text(lp.line).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(textMain.Alpha(0.86)), style.TextAlign(style.Center), style.SingleLine(true))
			if lp.trans != "" {
				ui.Text(lp.trans).Style(style.FontSize(11.5), style.TextColor(textMuted), style.TextAlign(style.Center), style.SingleLine(true))
			}
		})
	})
}

func (a *App) renderMobileVideoFullScreen(pal Palette) {
	c := ui.Current()
	safeArea := c.SafeArea()
	textMain := colorWhite
	textSub := style.RGBA(235, 238, 245, 0.80)

	controlsVisible := ui.NewSignal(true)
	var cancelHide func()
	stopTimer := func() {
		if cancelHide != nil {
			cancelHide()
			cancelHide = nil
		}
	}
	ui.OnCleanup(stopTimer)
	scheduleHide := func() {
		stopTimer()
		if a.isHeadless || !a.player.Snapshot().Playing {
			return
		}
		cancelHide = c.After(3500*time.Millisecond, func() {
			if a.player.Snapshot().Playing {
				controlsVisible.Set(false)
			}
		})
	}
	scheduleHide()

	ui.Watch(func() bool {
		_ = a.playRev.Get()
		return a.player.Snapshot().Playing
	}, func(playing, _ bool) {
		if !playing {
			stopTimer()
			controlsVisible.Set(true)
		} else if controlsVisible.Peek() {
			scheduleHide()
		}
	})

	toggleControls := func() {
		if controlsVisible.Peek() && a.player.Snapshot().Playing {
			stopTimer()
			controlsVisible.Set(false)
		} else {
			controlsVisible.Set(true)
			scheduleHide()
		}
	}

	// 四向负偏移铺满物理屏（覆盖 iPhone 横屏灵动岛与底部手势条），播控栏通过 safeArea 内缩避让。
	stage := ui.Box().Key("mob-video-stage").Style(
		style.Position(style.Absolute), style.Background(style.Hex("#050608")),
		style.Dynamic(func() style.Attr {
			in := safeArea.Get()
			return style.Of(style.Top(-in.Top), style.Left(-in.Left), style.Right(-in.Right), style.Bottom(-in.Bottom))
		}),
	).OnClick(toggleControls)

	stage.Children(func() {
		// 原生视频层按 VideoInstance 持久挂载，绝不随控件显隐或时间推进重建
		ui.DynamicOn(func() player.VideoInstance {
			_ = a.playRev.Get()
			return a.player.VideoInstance()
		}, func(vp player.VideoInstance) {
			if vp != nil {
				vp.Render().Key("stage-video")
			}
		})

		// 透明点击承接层位于 NativeView 之上、播控栏之下，确保 iOS AVPlayerLayer 区域点击也能稳定切换播控显示
		ui.Box().Key("mob-video-tap").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		).OnClick(toggleControls)

		ui.DynamicOn(func() bool {
			_ = a.playRev.Get()
			snap := a.player.Snapshot()
			return a.player.VideoInstance() == nil || !snap.VideoReady
		}, func(loading bool) {
			if !loading {
				return
			}
			ui.Column().Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Background(style.Hex("#050608")), style.Align(style.Center), style.Justify(style.Center),
			).PassThrough(true).Children(func() {
				ui.Text("正在加载原视频画面…").Style(style.FontSize(14), style.TextColor(textMain))
			})
		})

		// MV 叠加字幕层
		type mvLrcKey struct {
			show  bool
			text  string
			trans string
		}
		ui.DynamicOn(func() mvLrcKey {
			_ = a.uiRev.Get()
			_ = a.dataRev.Get()
			_ = a.playRev.Get()
			if !a.mvLyricsVisible {
				return mvLrcKey{}
			}
			a.dataMu.RLock()
			doc := a.lyricDoc
			offset := a.lyricOffset
			a.dataMu.RUnlock()
			if doc == nil || len(doc.Lines) == 0 {
				return mvLrcKey{}
			}
			idx := lyrics.ActiveIndex(doc.Lines, a.player.Snapshot().Position, offset)
			if idx < 0 {
				return mvLrcKey{}
			}
			return mvLrcKey{show: true, text: doc.Lines[idx].Text, trans: doc.Lines[idx].Trans}
		}, func(lk mvLrcKey) {
			if !lk.show || strings.TrimSpace(lk.text) == "" {
				return
			}
			ui.Row().Style(
				style.Position(style.Absolute),
				style.Justify(style.Center),
				style.Dynamic(func() style.Attr {
					in := safeArea.Get()
					padL := max(float32(18), in.Left+12)
					padR := max(float32(18), in.Right+12)
					padB := max(float32(14), in.Bottom+8)
					lrcBot := padB + 6
					if controlsVisible.Get() {
						lrcBot = 92 + padB
					}
					return style.Of(
						style.Left(max(float32(24), padL)),
						style.Right(max(float32(24), padR)),
						style.Bottom(lrcBot),
					)
				}),
			).PassThrough(true).Children(func() {
				ui.Column().Style(
					style.Padding(6, 16), style.Radius(12), style.Background(style.RGBA(0, 0, 0, 0.56)),
					style.Align(style.Center), style.Gap(2),
				).Children(func() {
					ui.Text(lk.text).Style(style.FontSize(17), style.FontWeight(700), style.TextColor(textMain), style.TextAlign(style.Center))
					if lk.trans != "" {
						ui.Text(lk.trans).Style(style.FontSize(12.5), style.TextColor(textSub), style.TextAlign(style.Center))
					}
				})
			})
		})

		// 上下渐隐播控栏
		ui.DynamicOn(controlsVisible.Get, func(vis bool) {
			if !vis {
				return
			}
			ui.Row().Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
				style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10),
				ui.GradientFill(ui.LinearGradient{From: style.RGBA(0, 0, 0, 0.78), To: style.RGBA(0, 0, 0, 0), Angle: 180}),
				style.Dynamic(func() style.Attr {
					in := safeArea.Get()
					return style.Padding(max(float32(12), in.Top+8), max(float32(18), in.Right+12), 12, max(float32(18), in.Left+12))
				}),
			).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Grow(1), style.MinWidth(0)).Children(func() {
					mobCircleIconBtn(iconExitFull, 19, 36, textMain, colorWhite.Alpha(0.14), "退出全屏").Key("mob-fs-exit").OnClick(func() {
						a.setVideoModeWithWindow(player.VideoCover)
					})
					ui.Text(func() string {
						_ = a.playRev.Get()
						if tr := a.player.Snapshot().Track; tr != nil {
							return tr.DisplayTitle()
						}
						return ""
					}).Style(style.FontSize(14.5), style.FontWeight(700), style.TextColor(textMain), style.SingleLine(true), style.Grow(1))
				})
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.DynamicOn(func() bool {
						_ = a.uiRev.Get()
						return a.mvLyricsVisible
					}, func(lrcOn bool) {
						lrcBg, lrcFg := colorWhite.Alpha(0.16), textMain
						if lrcOn {
							lrcBg, lrcFg = colorWhite, colorInk
						}
						mobActionPill(nil, "歌词", lrcBg, lrcFg, 28).Key("mob-fs-lrc").OnClick(func() {
							scheduleHide()
							a.SetMVLyricsVisible(!a.mvLyricsVisible)
						})
					})
					mobActionPill(nil, "纯音频", colorWhite.Alpha(0.16), textMain, 28).Key("mob-fs-audio").OnClick(func() {
						a.setVideoModeWithWindow(player.VideoOff)
					})
				})
			})

			ui.Column().Style(
				style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Gap(6),
				ui.GradientFill(ui.LinearGradient{From: style.RGBA(0, 0, 0, 0), To: style.RGBA(0, 0, 0, 0.84), Angle: 180}),
				style.Dynamic(func() style.Attr {
					in := safeArea.Get()
					return style.Padding(14, max(float32(18), in.Right+12), max(float32(14), in.Bottom+8), max(float32(18), in.Left+12))
				}),
			).Children(func() {
				mobScrubber(
					&a.npScrub, a.playRev,
					func() time.Duration { return a.player.Snapshot().Position },
					func() time.Duration { return a.player.Snapshot().Duration },
					func() float64 { return a.player.Snapshot().Speed },
					func() bool { return a.player.Snapshot().Playing },
					colorWhite.Alpha(0.24), colorWhite.Alpha(0.95), 24,
					func(target time.Duration) {
						scheduleHide()
						if a.player.Snapshot().Track != nil {
							a.player.Seek(target)
						}
					},
				).Key("mob-fs-scrub").Style(style.Width(style.Fill))
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
						mobCircleIconBtn(iconPrev, 20, 38, textMain, style.Color{}, "上一首").Key("mob-fs-prev").OnClick(func() {
							scheduleHide()
							a.player.Previous()
						})
						ui.DynamicOn(func() bool {
							_ = a.playRev.Get()
							return a.player.Snapshot().Playing
						}, func(playing bool) {
							playButton(playing, 24, textMain).Key("mob-fs-play").OnClick(func() {
								scheduleHide()
								a.player.TogglePlayPause()
							})
						})
						mobCircleIconBtn(iconNext, 20, 38, textMain, style.Color{}, "下一首").Key("mob-fs-next").OnClick(func() {
							scheduleHide()
							a.player.Next()
						})
					})
					ui.Text(func() string {
						_ = a.playRev.Get()
						snap := a.player.Snapshot()
						return fmt.Sprintf("%s / %s", formatDuration(snap.Position), formatDuration(snap.Duration))
					}).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(textSub), style.NoWrap(true))
				})
			})
		})
	})
}

// ---------------------------------------------------------------------------
// Vaul 风格原生跟手拖拽底部抽屉（弹簧滑入 + 越界橡皮筋 + 速度甩动关闭 + 背景微缩景深）
// ---------------------------------------------------------------------------

func renderMobileBottomSheet[V ui.StringValue](a *App, key string, title V, closeLabel string, maxHeightFrac float32, mp mobilePalette, onClose func(), body func()) {
	c := ui.Current()
	safeArea := c.SafeArea()
	winSize := c.Size()

	sheetMaxH := func() float32 {
		h := winSize.Peek().Height
		if h <= 0 {
			h = 844
		}
		return h * maxHeightFrac
	}
	openSig := ui.NewSignal[float32](1)
	ui.OnCleanup(func() {
		a.mobSheetDrag.reset()
	})

	closeSheet := func() {
		a.mobSheetDrag.reset()
		if onClose != nil {
			onClose()
		}
	}

	drag := newMobVerticalDrag(c, 140, sheetMaxH)
	drag.onMove = func(pos float32) {
		a.mobSheetDrag.held.Set(true)
		dragOpen := float32(1)
		if pos > 0 {
			dragOpen = max(float32(0), 1-pos/max(float32(220), sheetMaxH()))
		}
		openSig.Set(dragOpen)
		a.mobSheetDrag.open.Set(dragOpen)
	}
	drag.onRelease = func(pull, vel float32) {
		a.mobSheetDrag.held.Set(false)
		if pull > 96 || (pull > 24 && vel > 520) {
			hapticSelection()
			closeSheet()
			return
		}
		openSig.Set(1)
		a.mobSheetDrag.open.Set(1)
	}

	// 渲染在全屏 Overlay 层中，确保半透明遮罩通顶盖满状态栏与底部导航条
	ui.Overlay(func() {
		backdrop := ui.Box().Key(key+"-bg").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Dynamic(func() style.Attr {
				overlayAlpha := float32(mp.Overlay.A) / 255 * openSig.Get()
				if a.isHeadless {
					return style.Background(mp.Overlay.Alpha(overlayAlpha))
				}
				return style.Of(
					style.Background(mp.Overlay.Alpha(overlayAlpha)),
					style.Enter(style.Background(mp.Overlay.Alpha(0))),
					ui.Animate(drag.transition()),
				)
			}),
		).Modal().OverlayShortcut(0, ui.KeyEscape, closeSheet).OverlayShortcut(0, ui.KeyBack, closeSheet).OnClick(closeSheet)

		backdrop.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.End)).Children(func() {
				sheetStyle := []style.Attr{
					style.Width(style.Fill), style.Background(mp.SheetBg), style.Gap(14),
					style.Radius(24, 24, 0, 0),
					style.Shadow(style.BoxShadow{X: 0, Y: -8, Blur: 30, Spread: 0, Color: style.RGBA(0, 0, 0, 0.30)}),
					style.Dynamic(func() style.Attr {
						h := winSize.Get().Height
						if h <= 0 {
							h = 844
						}
						sb := safeArea.Get().Bottom
						attrs := []style.Attr{
							style.MaxHeight(h * maxHeightFrac),
							style.Padding(10, 18, max(float32(34), sb+22), 18),
							style.Y(drag.at.Get()),
						}
						if !a.isHeadless {
							attrs = append(attrs,
								style.Enter(style.TranslatePercent(0, 100)),
								ui.Animate(drag.transition()),
							)
						}
						return style.Of(attrs...)
					}),
				}
				sheet := ui.Column().Key(key+"-panel").Style(sheetStyle...).OnClick(func() {}) // 拦截面板内点击，避免误触背板关闭
				if !a.isHeadless {
					sheet = drag.attach(sheet)
				}
				sheet.Children(func() {
					headerGrab := ui.Column().Key(key+"-grab").Style(style.Width(style.Fill), style.Gap(10))
					if !a.isHeadless {
						headerGrab = drag.attach(headerGrab)
					}
					headerGrab.Children(func() {
						ui.Box().Style(style.Width(36), style.Height(4), style.Radius(2), style.Background(mp.TextMuted.Alpha(0.38)), style.AlignSelf(style.Center))
						ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
							ui.Text(title).Style(style.FontSize(17), style.FontWeight(700), style.TextColor(mp.Text))
							mobCircleIconBtn(iconClose, 16, 32, mp.TextSub, mp.SurfaceRaised, closeLabel).Key(key + "-close").OnClick(closeSheet)
						})
					})

					body()
				})
			})
		})
	})
}

func (a *App) renderMobileQueueSheet(mp mobilePalette) {
	winSize := ui.Current().Size()
	titleFn := func() string {
		_ = a.playRev.Get()
		return fmt.Sprintf("待播队列 (%d)", len(a.player.Snapshot().Queue))
	}
	renderMobileBottomSheet(
		a, "mob-q", titleFn, "关闭队列", 0.72, mp,
		func() {
			a.queueDrawerOpen = false
			a.bumpUI()
		},
		func() {
			type mobQueueKey struct {
				n     int
				index int
				cur   string
				head  string
				tail  string
			}
			ui.DynamicOn(func() mobQueueKey {
				_ = a.playRev.Get()
				snap := a.player.Snapshot()
				k := mobQueueKey{n: len(snap.Queue), index: snap.QueueIndex}
				if snap.Track != nil {
					k.cur = snap.Track.Key()
				}
				if len(snap.Queue) > 0 {
					k.head = snap.Queue[0].Key()
					k.tail = snap.Queue[len(snap.Queue)-1].Key()
				}
				return k
			}, func(_ mobQueueKey) {
				snap := a.player.Snapshot()
				if len(snap.Queue) == 0 {
					mobEmptyState(iconQueue, "队列还是空的", "点选任意歌曲即可开始播放", "", "", nil, mp)
					return
				}
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center)).Children(func() {
					ui.ButtonBase().Key("mob-q-clear").Style(
						style.Height(28), style.Padding(0, 10), style.Radius(14),
						style.Background(mp.SurfaceRaised),
						style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
					).FocusRing(false).Label("清空队列").OnClick(func() {
						a.player.ClearQueue()
					}).Children(func() {
						ui.Text("清空队列").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(mp.TextSub), style.NoWrap(true))
					})
				})
				ui.ScrollView().Key("mob-q-scroll").Style(
					style.Width(style.Fill),
					style.Height(func() style.Length {
						h := winSize.Get().Height
						if h <= 0 {
							h = 844
						}
						return style.Px(min(float32(430), max(float32(240), h*0.50)))
					}),
				).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
						for i, item := range snap.Queue {
							idx := i
							tr := item
							active := idx == snap.QueueIndex
							bg, titleColor := style.Transparent, mp.Text
							if active {
								bg, titleColor = mp.AccentSoft, mp.Accent
							}
							ui.Row().Key(fmt.Sprintf("mob-q-%d-%s", idx, tr.Key())).Style(
								style.Width(style.Fill), style.Padding(8), style.Radius(12), style.Background(bg),
								style.Align(style.Center), style.Gap(10), style.Cursor(style.CursorPointer),
							).OnClick(func() {
								a.player.PlayAt(idx)
							}).Children(func() {
								ui.Box().Key(fmt.Sprintf("mob-q-cov-%d-%s", idx, tr.Key())).Style(
									style.Width(44), style.Height(34), style.Radius(7),
									style.Overflow(style.Clip), style.Background(mp.SurfaceRaised),
								).Children(func() {
									a.renderLiveCover(tr.CoverURL, 14, mp.TextMuted)
								})
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
									ui.Text(tr.DisplayTitle()).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(titleColor), style.SingleLine(true))
									ui.Text(tr.Subtitle()).Style(style.FontSize(11.5), style.TextColor(mp.TextSub), style.SingleLine(true))
								})
								mobCircleIconBtn(iconClose, 14, 30, mp.TextMuted, style.Color{}, "移除").Key(fmt.Sprintf("mob-q-rem-%d-%s", idx, tr.Key())).OnClick(func() {
									a.player.RemoveFromQueue(idx)
								})
							})
						}
					})
				})
			})
		},
	)
}

func (a *App) renderMobileLoginSheet() {
	mp := mobilePaletteFor(a.darkMode)
	renderMobileBottomSheet(
		a, "mob-login", "登录 B 站账号", "关闭登录", 0.78, mp,
		func() { a.CloseLoginModal() },
		func() {
			ui.Text("登录后可同步个人收藏夹、订阅合集、稍后再看并解锁高音质").Style(style.FontSize(12.5), style.TextColor(mp.TextSub))

			ui.DynamicOn(func() int {
				_ = a.uiRev.Get()
				return a.loginTab
			}, func(tab int) {
				mobSegmentedControl("mob-login-tab", []string{"扫码登录", "粘贴 Cookie"}, tab, mp, func(idx int) {
					a.loginTab = idx
					a.bumpUI()
				})

				if tab == 0 {
					ui.Dynamic(func() {
						_ = a.dataRev.Get()
						a.dataMu.RLock()
						qr := a.loginQRBmp
						qrURL := a.loginQRURL
						qrStatus := a.loginStatus
						a.dataMu.RUnlock()

						ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(14), style.Padding(6, 0)).Children(func() {
							ui.Box().Style(
								style.Width(196), style.Height(196), style.Radius(16),
								style.Background(colorWhite), style.Padding(12),
								style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: 0, Color: style.RGBA(0, 0, 0, 0.14)}),
							).Children(func() {
								if qr != nil {
									ui.Image(qr).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
								} else {
									ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										ui.Text("正在加载二维码…").Style(style.FontSize(13), style.TextColor(style.Hex("#444444")))
									})
								}
							})

							if qrStatus != "" {
								ui.Text(qrStatus).Style(style.FontSize(12.5), style.TextColor(mp.TextSub), style.TextAlign(style.Center))
							}

							ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
								if qrURL != "" && !a.isHeadless {
									mobActionPill(nil, "复制扫码链接", mp.SurfaceRaised, mp.Text, 40).Key("mob-login-copy").Style(style.Grow(1)).OnClick(func() {
										mygo.Clipboard.WriteText(qrURL)
										a.showToast("已复制登录链接，可发给另一台设备打开")
									})
								}
								mobActionPill(iconRefresh, "刷新二维码", mp.SurfaceRaised, mp.Text, 40).Key("mob-login-refresh").Style(style.Grow(1)).OnClick(func() {
									a.OpenLoginModal()
								})
							})
						})
					})
					return
				}

				// Cookie 输入框保持在 Dynamic 之外，防止状态文字更新时丢焦
				ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Padding(4, 0)).Children(func() {
					ui.Text("在手机浏览器登录 bilibili.com 后，复制 SESSDATA 或完整 Cookie 粘贴到下方：").
						Style(style.FontSize(12.5), style.TextColor(mp.TextSub))

					ui.Row().Style(
						style.Width(style.Fill), style.Height(48), style.Padding(0, 14),
						style.Radius(12), style.Background(mp.SurfaceRaised), style.Align(style.Center),
					).Children(func() {
						ui.TextInputBase(a.cookieInput).
							Placeholder("粘贴 SESSDATA 或完整 Cookie").
							OnSubmit(func() {
								a.dataMu.RLock()
								busy := a.cookieBusy
								a.dataMu.RUnlock()
								if !busy {
									a.LoginWithCookie(a.cookieInput.Peek())
								}
							}).
							Key("mob-cookie-input").
							Style(style.FontSize(13.5), style.TextColor(mp.Text), style.Grow(1), style.MinWidth(0)).
							FocusRing(false)
					})

					ui.Dynamic(func() {
						_ = a.dataRev.Get()
						a.dataMu.RLock()
						cookieStatus := a.cookieStatus
						cookieBusy := a.cookieBusy
						a.dataMu.RUnlock()

						if cookieStatus != "" {
							ui.Text(cookieStatus).Style(style.FontSize(12.5), style.TextColor(mp.Accent), style.TextAlign(style.Center))
						}
						lbl := "验证并登录"
						if cookieBusy {
							lbl = "校验中…"
						}
						mobActionPill(nil, lbl, mp.Accent, colorWhite, 44).Key("mob-login-submit").Style(style.Width(style.Fill)).Disabled(cookieBusy).OnClick(func() {
							a.LoginWithCookie(a.cookieInput.Peek())
						})
					})
				})
			})
		},
	)
}

func (a *App) renderMobileAddToPlaylistSheet(track bilibili.Track) {
	winSize := ui.Current().Size()
	mp := mobilePaletteFor(a.darkMode)
	renderMobileBottomSheet(
		a, "mob-addpl", "添加到歌单", "关闭", 0.56, mp,
		func() {
			a.addToPlModalOpen = false
			a.bumpUI()
		},
		func() {
			ui.Text(track.DisplayTitle()).Style(style.FontSize(13), style.TextColor(mp.TextSub), style.SingleLine(true))
			ui.Dynamic(func() {
				_ = a.dataRev.Get()
				pls := a.store.Playlists()
				if len(pls) == 0 {
					mobEmptyState(iconPlaylist, "还没有自建歌单", "先新建一个歌单再添加歌曲吧", "新建歌单", "mob-addpl-new", func() {
						a.addToPlModalOpen = false
						a.mobileNewPlSheetOpen = true
						a.bumpUI()
					}, mp)
					return
				}
				ui.ScrollView().Key("mob-addpl-scroll").Style(
					style.Width(style.Fill),
					style.Height(func() style.Length {
						h := winSize.Get().Height
						if h <= 0 {
							h = 844
						}
						return style.Px(min(float32(300), h*0.36))
					}),
				).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
						for _, item := range pls {
							pl := item
							ui.Row().Key("mob-pick-pl-"+pl.ID).Style(
								style.Width(style.Fill), style.Padding(12, 14), style.Radius(12),
								style.Background(mp.SurfaceRaised), style.Align(style.Center),
								style.Justify(style.SpaceBetween), style.Gap(10), style.Cursor(style.CursorPointer),
							).OnClick(func() {
								_ = a.store.AddTrackToPlaylist(pl.ID, track)
								a.addToPlModalOpen = false
								a.bumpUI()
								a.bumpData()
								a.showToast("已添加到歌单：" + pl.Name)
							}).Children(func() {
								ui.Text(pl.Name).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(mp.Text), style.SingleLine(true), style.Grow(1))
								ui.Textf("%d 首", len(pl.Tracks)).Style(style.FontSize(12), style.TextColor(mp.TextSub), style.NoWrap(true))
							})
						}
					})
				})
			})
		},
	)
}

func (a *App) renderMobileNewPlaylistSheet() {
	mp := mobilePaletteFor(a.darkMode)
	submit := func() {
		if strings.TrimSpace(a.newPlaylistName.Peek()) != "" {
			a.createPlaylistFromInput()
			a.mobileNewPlSheetOpen = false
			a.bumpUI()
		}
	}
	renderMobileBottomSheet(
		a, "mob-newpl", "新建本地歌单", "关闭", 0.42, mp,
		func() {
			a.mobileNewPlSheetOpen = false
			a.bumpUI()
		},
		func() {
			ui.Row().Style(
				style.Width(style.Fill), style.Height(46), style.Padding(0, 14),
				style.Radius(12), style.Background(mp.SurfaceRaised), style.Align(style.Center),
			).Children(func() {
				ui.TextInputBase(a.newPlaylistName).
					Placeholder("输入歌单名称…").
					OnSubmit(submit).
					Key("mob-new-pl-inp").
					Style(style.FontSize(14), style.TextColor(mp.Text), style.Grow(1), style.MinWidth(0)).
					FocusRing(false)
			})
			mobActionPill(nil, "创建歌单", mp.Accent, colorWhite, 44).Key("mob-newpl-create").Style(style.Width(style.Fill)).OnClick(submit)
		},
	)
}

// renderMobileRenamePlaylistSheet 移动端歌单重命名底部抽屉：预填原名，回车或主色按钮保存，支持拖拽与遮罩关闭。
func (a *App) renderMobileRenamePlaylistSheet(pl library.Playlist) {
	mp := mobilePaletteFor(a.darkMode)
	renderMobileBottomSheet(
		a, "mob-renamepl", "重命名歌单", "关闭", 0.42, mp,
		func() { a.closeRenamePlaylist() },
		func() {
			form := ui.Column().Key("mob-renamepl-form").Style(style.Width(style.Fill), style.Gap(14)).
				OnShortcut(0, ui.KeyEscape, a.closeRenamePlaylist).
				OnShortcut(0, ui.KeyBack, a.closeRenamePlaylist)
			form.Children(func() {
				ui.Textf("当前名称：%s · 共 %d 首", pl.Name, len(pl.Tracks)).Style(style.FontSize(13), style.TextColor(mp.TextSub), style.SingleLine(true))
				ui.Row().Style(
					style.Width(style.Fill), style.Height(46), style.Padding(0, 14),
					style.Radius(12), style.Background(mp.SurfaceRaised), style.Align(style.Center),
				).Children(func() {
					inp := ui.TextInputBase(a.renamePlInput).
						Placeholder("输入新的歌单名称…").
						OnSubmit(func() { a.submitRenamePlaylist() })
					inp.Key("mob-renamepl-inp").Label("新的歌单名称").
						Style(style.FontSize(14), style.TextColor(mp.Text), style.Grow(1), style.MinWidth(0)).
						FocusRing(false).AutoFocus()
					a.renamePlEl = inp
					ui.Watch(a.uiRev.Get, func(_, _ uint64) {
						if a.renamePlFocusPending && a.renamePlEl != nil {
							a.renamePlFocusPending = false
							a.renamePlEl.Focus()
							a.renamePlEl.SetTextSelection(0, math.MaxInt)
						}
					})
				})
				mobActionPill(nil, "保存名称", mp.Accent, colorWhite, 44).Key("mob-renamepl-save").Style(style.Width(style.Fill)).OnClick(func() {
					a.submitRenamePlaylist()
				})
			})
		},
	)
}

func (a *App) renderMobileLyricSearchSheet() {
	winSize := ui.Current().Size()
	mp := mobilePaletteFor(a.darkMode || a.nowPlayingOpen)

	sheetTitle := func() string {
		_ = a.uiRev.Get()
		if a.lyricModalNetEaseOnly {
			return "搜索并绑定网易云歌曲"
		}
		return "搜索并更换歌词"
	}
	renderMobileBottomSheet(
		a, "mob-lrc", sheetTitle, "关闭搜词", 0.86, mp,
		func() {
			a.lyricModalOpen = false
			a.lyricModalNetEaseOnly = false
			a.bumpUI()
		},
		func() {
			// 搜索框保持在 Dynamic 之外，防止输入或检索返回时丢失软键盘焦点
			ui.Row().Style(
				style.Width(style.Fill), style.Height(42), style.Padding(0, 6, 0, 14),
				style.Radius(21), style.Background(mp.SurfaceRaised), style.Align(style.Center), style.Gap(8),
			).Children(func() {
				ui.Icon(iconSearch).Style(style.Width(15), style.Height(15), style.TextColor(mp.TextMuted))
				ui.TextInputBase(a.lyricSearchInput).
					Placeholder("输入歌名或歌手名…").
					OnSubmit(func() {
						a.SearchLyricCandidates(a.lyricSearchInput.Peek())
					}).
					Key("mob-lrc-input").
					Style(style.FontSize(14), style.TextColor(mp.Text), style.Grow(1), style.MinWidth(0)).
					FocusRing(false)
				ui.DynamicOn(func() bool {
					return a.lyricSearchInput.Get() != ""
				}, func(hasText bool) {
					if !hasText {
						return
					}
					mobCircleIconBtn(iconClose, 12, 26, mp.Text, mp.TextMuted.Alpha(0.24), "清空").Key("mob-lrc-clear").OnClick(func() {
						a.lyricSearchInput.Set("")
					})
				})
				mobActionPill(nil, "搜索", mp.Accent, colorWhite, 30).Key("mob-lrc-search").OnClick(func() {
					a.SearchLyricCandidates(a.lyricSearchInput.Peek())
				})
			})

			listHeight := func(maxH float32) style.Attr {
				return style.Height(func() style.Length {
					h := winSize.Get().Height
					if h <= 0 {
						h = 844
					}
					lh := min(float32(360), max(float32(150), h*0.46))
					if maxH > 0 {
						lh = min(lh, maxH)
					}
					return style.Px(lh)
				})
			}

			ui.Dynamic(func() {
				_ = a.dataRev.Get()
				a.dataMu.RLock()
				searching := a.lyricSearching
				cands := append([]lyrics.Candidate(nil), a.lyricCandidates...)
				a.dataMu.RUnlock()

				if searching {
					ui.Column().Style(style.Width(style.Fill), listHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
						ui.Text("正在检索网易云音乐与 LRCLIB…").Style(style.FontSize(13), style.TextColor(mp.TextSub))
					})
					return
				}
				if len(cands) == 0 {
					ui.Column().Style(style.Width(style.Fill), listHeight(160), style.Align(style.Center), style.Justify(style.Center), style.Gap(6)).Children(func() {
						ui.Text("未找到相关歌词").Style(style.FontSize(14), style.FontWeight(600), style.TextColor(mp.Text))
						ui.Text("试试输入更简短的歌名或「歌名 歌手」后点搜索").Style(style.FontSize(12), style.TextColor(mp.TextSub), style.TextAlign(style.Center))
					})
					return
				}

				ui.ScrollView().Key("mob-lrc-cand-scroll").Style(style.Width(style.Fill), listHeight(0)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
						for i, item := range cands {
							cand := item
							ui.Row().Key(fmt.Sprintf("mob-lrc-cand-%d", i)).Style(
								style.Width(style.Fill), style.Padding(10, 12), style.Radius(12),
								style.Background(mp.SurfaceRaised), style.Align(style.Center),
								style.Justify(style.SpaceBetween), style.Gap(10), style.Cursor(style.CursorPointer),
							).Role(ui.RoleButton).Label(cand.Title + " " + cand.Artist).OnClick(func() {
								a.ApplyLyricCandidate(cand)
							}).Children(func() {
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
									ui.Text(cand.Title).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(mp.Text), style.SingleLine(true))
									sub := fmt.Sprintf("%s · %s", cand.Artist, cand.Source)
									if cand.Source == "LRCLIB" && strings.TrimSpace(cand.Synced) != "" {
										sub += " · 同步"
									}
									ui.Text(sub).Style(style.FontSize(11.5), style.TextColor(mp.TextSub), style.SingleLine(true))
								})
								if cand.Duration > 0 {
									ui.Text(formatSeconds(cand.Duration)).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(mp.TextMuted), style.NoWrap(true))
								}
							})
						}
					})
				})
			})
		},
	)
}
