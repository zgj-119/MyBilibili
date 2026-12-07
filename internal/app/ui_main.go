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

	"mybilibili/internal/bilibili"
	"mybilibili/internal/library"
	"mybilibili/internal/lyrics"
	"mybilibili/internal/player"
)

// View 构建 MyGo 1.0 保留式响应式根视图（仅在窗口打开时执行一次，状态变更通过细粒度信号驱动）。
func (a *App) View() {
	c := ui.Current()
	a.winMu.Lock()
	a.uiCtx = c
	a.winMu.Unlock()
	ui.OnCleanup(func() {
		a.winMu.Lock()
		if a.uiCtx == c {
			a.uiCtx = nil
		}
		a.winMu.Unlock()
	})

	a.registerShortcuts()

	mobileMemo := ui.NewMemo(func() bool {
		return a.isMobileLayoutTracked()
	})
	darkMemo := ui.NewMemo(func() bool {
		_ = a.uiRev.Get()
		if a.themePref == "system" && !a.isHeadless {
			a.darkMode = mygo.Theme.IsDark()
		}
		return a.darkMode
	})

	// 播放进度时钟与视频画轨主线程同步（仅在播放/加载/缓冲期间按需驱动 playRev：
	// 常规播放 250ms 刷新进度条/时间/歌词与音画防漂移，原视频首帧同步或缓冲期间 100ms 轮询；无头测试不空转时钟）
	var cancelPlayPoll func()
	ui.Effect(func() {
		_ = a.playRev.Get()
		vp := a.player.SyncVideoOnMainThread()
		snap := a.player.Snapshot()
		if cancelPlayPoll != nil {
			cancelPlayPoll()
			cancelPlayPoll = nil
		}
		if a.isHeadless {
			return
		}
		if snap.Playing || snap.Loading || snap.Buffering || (snap.VideoMode != player.VideoOff && (!snap.VideoReady || vp == nil)) {
			interval := 250 * time.Millisecond
			if snap.VideoMode != player.VideoOff && (snap.Buffering || !snap.VideoReady || vp == nil) {
				interval = 100 * time.Millisecond
			}
			cancelPlayPoll = c.After(interval, func() {
				a.playRev.Update(incU64)
			})
		}
	})
	ui.OnCleanup(func() {
		if cancelPlayPoll != nil {
			cancelPlayPoll()
		}
	})

	// 同步主题、移动端系统栏颜色及评论可见标记（仅在主题或背景色真正变化时调用 SetTheme）
	type themeState struct {
		dark   bool
		rootBg style.Color
	}
	themeMemo := ui.NewMemo(func() themeState {
		mobile := mobileMemo.Get()
		dark := darkMemo.Get()
		_ = a.uiRev.Get()
		_ = a.coverRev.Get()
		_ = a.playRev.Get()

		pal := paletteFor(dark)
		snap := a.player.Snapshot()

		a.dataMu.Lock()
		a.commentVisible = (!mobile && a.nowPlayingOpen && a.nowPlayingTab == 1) || (mobile && a.commentSheetOpen)
		a.dataMu.Unlock()

		rootBg := pal.Canvas
		if mobile {
			a.syncMobileSystemBars()
			switch {
			case a.hasMobileSheetOpen():
				// Vaul 抽屉展开时底页微缩显露深黑景深底色，状态栏与底层同步切为纯黑以彻底消除浅色顶栏割裂
				rootBg = style.Hex("#050508")
			case a.nowPlayingOpen:
				if snap.VideoMode == player.VideoFullScreen {
					rootBg = style.Hex("#050608")
				} else {
					rootBg = a.mobileNowPlayingTopBg(snap)
				}
			default:
				rootBg = mobilePaletteFor(dark).Canvas
			}
		}
		return themeState{dark: dark, rootBg: rootBg}
	})
	ui.Watch(themeMemo.Get, func(ts, _ themeState) {
		uiTheme := buildUITheme(ts.dark)
		uiTheme.Background = ts.rootBg
		c.SetTheme(uiTheme)
	})

	ui.Box().Style(
		style.Width(style.Fill), style.Height(style.Fill),
		style.Background(func() style.Color { return themeMemo.Get().rootBg }),
	).Children(func() {
		// 主壳层：按 (mobile, dark, nowPlayingOpen) 切换，10Hz 播放进度绝不重建主壳
		type shellKey struct {
			mobile bool
			dark   bool
			npOpen bool
		}
		ui.DynamicOn(func() shellKey {
			_ = a.uiRev.Get()
			return shellKey{
				mobile: mobileMemo.Get(),
				dark:   darkMemo.Get(),
				npOpen: a.nowPlayingOpen,
			}
		}, func(sk shellKey) {
			pal := paletteFor(sk.dark)
			switch {
			case sk.mobile && !sk.npOpen:
				a.renderMobileShell(pal)
			case sk.mobile && sk.npOpen:
				a.renderMobileNowPlaying(pal)
			case !sk.npOpen:
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Row().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
						a.renderSidebar(pal)
						ui.Box().Style(style.Width(1), style.Height(style.Fill), style.NoShrink(true), style.Background(pal.Border))
						ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(style.Fill), style.Overflow(style.Clip)).Children(func() {
							a.renderMainContent(pal)
						})
					})
					a.renderPlayerBar(pal)
				})
				ui.Show(func() bool {
					_ = a.uiRev.Get()
					return a.queueDrawerOpen
				}, func() {
					a.renderQueueDrawer(pal)
				})
			default:
				a.renderNowPlaying(pal)
			}
		})

		// 弹窗与移动端底部抽屉层（仅在开关或主题/端形态变化时挂载）
		ui.Show(func() bool {
			_ = a.uiRev.Get()
			return mobileMemo.Get() && a.commentSheetOpen
		}, func() {
			a.renderMobileCommentsSheet()
		})

		type modalModeKey struct {
			open   bool
			mobile bool
			dark   bool
		}
		ui.DynamicOn(func() modalModeKey {
			_ = a.uiRev.Get()
			return modalModeKey{open: a.loginModalOpen, mobile: mobileMemo.Get(), dark: darkMemo.Get()}
		}, func(k modalModeKey) {
			if !k.open {
				return
			}
			if k.mobile {
				a.renderMobileLoginSheet()
			} else {
				a.renderLoginModal(paletteFor(k.dark))
			}
		})

		ui.DynamicOn(func() modalModeKey {
			_ = a.uiRev.Get()
			return modalModeKey{open: a.lyricModalOpen, mobile: mobileMemo.Get(), dark: darkMemo.Get()}
		}, func(k modalModeKey) {
			if !k.open {
				return
			}
			if k.mobile {
				a.renderMobileLyricSearchSheet()
			} else {
				a.renderLyricSearchModal(paletteFor(k.dark))
			}
		})

		ui.DynamicOn(func() modalModeKey {
			_ = a.uiRev.Get()
			return modalModeKey{open: a.addToPlModalOpen && a.addToPlTrack != nil, mobile: mobileMemo.Get(), dark: darkMemo.Get()}
		}, func(k modalModeKey) {
			if !k.open || a.addToPlTrack == nil {
				return
			}
			tr := *a.addToPlTrack
			if k.mobile {
				a.renderMobileAddToPlaylistSheet(tr)
			} else {
				a.renderAddToPlaylistModal(paletteFor(k.dark), tr)
			}
		})

		ui.Show(func() bool {
			_ = a.uiRev.Get()
			return mobileMemo.Get() && a.mobileNewPlSheetOpen
		}, func() {
			a.renderMobileNewPlaylistSheet()
		})

		ui.DynamicOn(func() modalModeKey {
			_ = a.uiRev.Get()
			return modalModeKey{open: a.renamePlModalOpen, mobile: mobileMemo.Get(), dark: darkMemo.Get()}
		}, func(k modalModeKey) {
			if !k.open {
				return
			}
			pl, ok := a.renamePlaylistTarget()
			if !ok {
				return
			}
			if k.mobile {
				a.renderMobileRenamePlaylistSheet(pl)
			} else {
				a.renderRenamePlaylistModal(paletteFor(k.dark), pl)
			}
		})

		ui.DynamicOn(func() modalModeKey {
			_ = a.uiRev.Get()
			return modalModeKey{open: !mobileMemo.Get() && a.isUpdateModalOpen(), mobile: false, dark: darkMemo.Get()}
		}, func(k modalModeKey) {
			if k.open {
				a.renderDesktopUpdateModal(paletteFor(k.dark))
			}
		})

		// Sonner 轻提示浮层（仅订阅 toastRev + uiRev）
		type toastKey struct {
			msg    string
			mobile bool
			dark   bool
			npOpen bool
		}
		ui.DynamicOn(func() toastKey {
			_ = a.toastRev.Get()
			_ = a.uiRev.Get()
			return toastKey{
				msg:    a.currentToast(),
				mobile: mobileMemo.Get(),
				dark:   darkMemo.Get(),
				npOpen: a.nowPlayingOpen,
			}
		}, func(tk toastKey) {
			if tk.msg != "" {
				a.renderToast(paletteFor(tk.dark), tk.msg, tk.mobile)
			}
		})
	})
}

func (a *App) registerShortcuts() {
	c := ui.Current()
	ui.Shortcut(0, ui.KeySpace, func() {
		if c.FocusTakesText() {
			return
		}
		if a.player.Snapshot().Track != nil {
			a.player.TogglePlayPause()
		}
	})
	ui.Shortcut(0, ui.KeyBracketLeft, func() {
		if c.FocusTakesText() {
			return
		}
		if a.player.Snapshot().Track != nil {
			a.AdjustLyricOffset(-0.5)
		}
	})
	ui.Shortcut(0, ui.KeyBracketRight, func() {
		if c.FocusTakesText() {
			return
		}
		if a.player.Snapshot().Track != nil {
			a.AdjustLyricOffset(0.5)
		}
	})
	ui.Shortcut(0, ui.KeyM, func() {
		if c.FocusTakesText() {
			return
		}
		if a.player.Snapshot().Track != nil {
			a.toggleVideoMode()
		}
	})
	ui.Shortcut(0, ui.KeyL, func() {
		if c.FocusTakesText() {
			return
		}
		snap := a.player.Snapshot()
		if snap.Track != nil && (snap.VideoMode == player.VideoTheater || snap.VideoMode == player.VideoFullScreen) {
			next := !a.mvLyricsVisible
			a.SetMVLyricsVisible(next)
			if next {
				a.showToast("已显示 MV 叠加歌词")
			} else {
				a.showToast("已隐藏 MV 叠加歌词")
			}
		}
	})

	handleBack := func() {
		if c.FocusTakesText() {
			return
		}
		if a.loginModalOpen {
			a.CloseLoginModal()
			return
		}
		if a.mobileNewPlSheetOpen {
			a.mobileNewPlSheetOpen = false
			a.bumpUI()
			return
		}
		if a.renamePlModalOpen {
			a.closeRenamePlaylist()
			return
		}
		if a.isUpdateModalOpen() {
			a.closeUpdateModal()
			return
		}
		if a.lyricModalOpen {
			a.lyricModalOpen = false
			a.lyricModalNetEaseOnly = false
			a.bumpUI()
			return
		}
		if a.commentSheetOpen {
			if a.commentMobileFloorID != "" {
				a.commentMobileFloorID = ""
			} else {
				a.commentSheetOpen = false
			}
			a.bumpUI()
			return
		}
		if a.addToPlModalOpen {
			a.addToPlModalOpen = false
			a.bumpUI()
			return
		}
		if a.audioQualityOpen.Peek() || a.npQualityOpen.Peek() {
			a.audioQualityOpen.Set(false)
			a.npQualityOpen.Set(false)
			return
		}
		if a.queueDrawerOpen {
			a.queueDrawerOpen = false
			a.bumpUI()
			return
		}
		snap := a.player.Snapshot()
		if snap.VideoMode == player.VideoFullScreen {
			if a.isMobileLayout() {
				a.setVideoModeWithWindow(player.VideoCover)
			} else {
				a.setVideoModeWithWindow(player.VideoTheater)
			}
			return
		}
		if snap.VideoMode == player.VideoTheater {
			a.setVideoModeWithWindow(player.VideoCover)
			return
		}
		if a.nowPlayingOpen {
			if snap.VideoMode != player.VideoOff {
				a.setVideoModeWithWindow(player.VideoOff)
				return
			}
			if a.isMobileLayout() && a.mobileNPLyrics {
				a.mobileNPLyrics = false
				a.bumpUI()
				return
			}
			a.nowPlayingOpen = false
			a.bumpUI()
			return
		}
		if a.page == PageVideoDetail {
			if a.prevPage != "" && a.prevPage != PageVideoDetail {
				a.page = a.prevPage
			} else {
				a.page = PageDiscover
			}
			a.bumpUI()
			return
		}
		if a.isMobileLayout() && a.page == PageSettings && a.mobileSettingsSub != "" {
			a.mobileSettingsSub = ""
			a.bumpUI()
			return
		}
		if a.isMobileLayout() && a.page != PageDiscover {
			a.page = PageDiscover
			a.bumpUI()
		}
	}
	ui.Shortcut(0, ui.KeyEscape, handleBack)
	ui.Shortcut(0, ui.KeyBack, handleBack)
}

func (a *App) toggleVideoMode() {
	snap := a.player.Snapshot()
	if snap.VideoMode == player.VideoOff {
		a.nowPlayingOpen = true
		a.mvLastPointerMove = time.Now()
		a.setVideoModeWithWindow(player.VideoTheater)
		a.bumpUI()
	} else {
		a.setVideoModeWithWindow(player.VideoOff)
	}
}

func (a *App) setVideoModeWithWindow(mode player.VideoMode) {
	a.winMu.RLock()
	w := a.win
	a.winMu.RUnlock()
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		if mode == player.VideoFullScreen {
			mygo.SystemBars.SetHidden(true)
			mygo.SetOrientations(mygo.OrientationLandscape)
		} else {
			mygo.SystemBars.SetHidden(false)
			mygo.SetOrientations(mygo.OrientationAny)
		}
	} else if w != nil {
		if mode == player.VideoFullScreen {
			w.SetFullScreen(true)
		} else if w.IsFullScreen() {
			w.SetFullScreen(false)
		}
	}
	if mode != player.VideoOff {
		a.nowPlayingOpen = true
		a.mvLastPointerMove = time.Now()
		a.bumpUI()
	}
	a.player.SetVideoMode(mode)
}

func (a *App) renderSidebar(pal Palette) {
	titleBar := ui.Current().TitleBar()

	ui.Column().Style(style.Width(232), style.Height(style.Fill), style.Background(pal.Sidebar)).Children(func() {
		// 顶部标题栏拖拽区（适配 macOS 红黄绿交通灯）
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(func() style.Length {
				return style.Px(max(float32(42), titleBar.Get().Height))
			}),
			style.NoShrink(true), style.Padding(0, 16, 4, 16), style.Align(style.End),
		).DragWindow().Children(func() {
			ui.Text("MyBilibili").Style(style.FontSize(16), style.FontWeight(800), style.LetterSpacing(-0.2), style.TextColor(pal.Text))
		})

		ui.ScrollView().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Width(style.Fill), style.Padding(10)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
				// 导航项区
				ui.Dynamic(func() {
					_ = a.uiRev.Get()
					_ = a.dataRev.Get()
					pinnedCount := 0
					if a.cacheMgr != nil {
						pinnedCount = len(a.cacheMgr.ListPinned())
					}
					a.navItem(pal, PageDiscover, iconHome, "发现音乐", 0)
					a.navItem(pal, PageSearch, iconSearch, "搜索", 0)

					ui.Text("音乐库").Style(style.FontSize(11), style.FontWeight(700), style.TextColor(pal.TextMuted), style.Padding(14, 10, 4, 10))
					a.navItem(pal, PageFavorites, iconHeart, "我喜欢的音乐", len(a.store.Favorites()))
					a.navItem(pal, PageBiliFolders, iconFolder, "B 站收藏与合集", 0)
					a.navItem(pal, PageDownloads, iconDownload, "离线下载", pinnedCount)
					a.navItem(pal, PageHistory, iconHistory, "最近播放", 0)
					a.navItem(pal, PageSettings, iconSettings, "外观与设置", 0)
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(pal.Border), style.Margin(10, 8, 8, 8))

				// 我的歌单标题 + 新建歌单输入框（持久挂载不丢焦点）
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Padding(2, 10, 6, 10)).Children(func() {
					ui.Text("我的歌单").Style(style.FontSize(11), style.FontWeight(700), style.TextColor(pal.TextMuted))
				})
				ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Padding(0, 4, 6, 4), style.Align(style.Center)).Children(func() {
					ui.TextInput(a.newPlaylistName).Placeholder("新建歌单…").OnSubmit(func() {
						a.createPlaylistFromInput()
					}).Key("new-pl-input").Style(style.Grow(1))
					iconButton(iconPlus, 14, pal.TextSecondary, "创建歌单").Key("new-pl-btn").OnClick(func() {
						a.createPlaylistFromInput()
					})
				})

				// 自建歌单列表
				ui.Dynamic(func() {
					_ = a.dataRev.Get()
					_ = a.uiRev.Get()
					for _, pl := range a.store.Playlists() {
						a.renderSidebarPlaylistItem(pal, pl)
					}
				})
			})
		})

		// 底部贴边账号栏
		ui.Column().Style(style.Width(style.Fill), style.NoShrink(true)).Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(pal.Border))
			ui.Dynamic(func() {
				_ = a.dataRev.Get()
				a.dataMu.RLock()
				user := a.user
				a.dataMu.RUnlock()

				card := ui.ButtonBase().Key("sidebar-account").Style(
					style.Width(style.Fill), style.Padding(11, 14), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(pal.Hover)),
					style.Dynamic(func() style.Attr {
						if a.accountMenuOpen.Get() {
							return style.Background(pal.Hover)
						}
						return style.Background(style.Transparent)
					}),
				).FocusRing(false).Label("B 站账号").OnClick(func() {
					if user != nil {
						a.accountMenuOpen.Set(!a.accountMenuOpen.Peek())
					} else {
						a.accountMenuOpen.Set(false)
						a.OpenLoginModal()
					}
				})
				card.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
						ui.Box().Style(
							style.Width(28), style.Height(28), style.Radius(14), style.Overflow(style.Clip),
							style.Background(pal.Hover), style.Align(style.Center), style.Justify(style.Center),
						).Children(func() {
							if user != nil && user.Avatar != "" {
								a.renderLiveCover(user.Avatar, 12, pal.TextSecondary)
							} else {
								ui.Icon(iconUser).Style(style.Width(14), style.Height(14), style.TextColor(pal.TextSecondary))
							}
						})
						if user != nil {
							ui.Text(user.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(pal.Text), style.SingleLine(true), style.Grow(1))
						} else {
							ui.Text("登录 B 站").Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.Grow(1))
						}
						ui.Icon(iconChevronsUpDown).Style(style.Width(14), style.Height(14), style.TextColor(pal.TextMuted))
					})
				})

				if user != nil {
					ui.PopoverBase(card, a.accountMenuOpen, func(panel ui.Element) {
						panelBg := style.Hex("#1F212B")
						panelEdge := style.RGBA(255, 255, 255, 0.12)
						if !pal.Dark {
							panelBg = style.Hex("#FFFFFF")
							panelEdge = style.RGBA(15, 23, 42, 0.08)
						}
						panel.Key("sidebar-account-pop").Label("账号操作菜单").Style(
							style.Width(212), style.Padding(8), style.Radius(14),
							style.Background(panelBg), style.BorderWidth(0.5), style.BorderColor(panelEdge),
							style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -4, Color: style.RGBA(0, 0, 0, 0.24)}),
							style.Gap(4),
						)

						status := "已登录 B 站"
						if user.VIPLabel != "" {
							status = user.VIPLabel
						}
						ui.Column().Style(style.Width(style.Fill), style.Padding(4, 8, 6, 8), style.Gap(2)).Children(func() {
							ui.Text(user.Name).Style(style.FontSize(13), style.FontWeight(700), style.TextColor(pal.Text), style.SingleLine(true))
							ui.Text(status).Style(style.FontSize(11), style.TextColor(pal.TextMuted), style.SingleLine(true))
						})
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(pal.Border))

						menuBtn := func(key, title string, danger bool, onClick func()) {
							fg := pal.Text
							if danger {
								fg = pal.Accent
							}
							ui.ButtonBase().Key(key).Style(
								style.Width(style.Fill), style.Padding(7, 8), style.Radius(7), style.Cursor(style.CursorPointer),
								style.Background(style.Transparent), style.Hover(style.Background(pal.Hover)),
							).FocusRing(false).Label(title).OnClick(onClick).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
									ui.Text(title).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(fg), style.SingleLine(true))
								})
							})
						}

						menuBtn("acc-folders", "我的 B 站收藏与合集", false, func() {
							a.accountMenuOpen.Set(false)
							a.page = PageBiliFolders
							a.bumpUI()
						})
						menuBtn("acc-refresh", "刷新账号与收藏", false, func() {
							a.accountMenuOpen.Set(false)
							go a.RefreshAccount()
							a.showToast("正在刷新 B 站账号与收藏夹…")
						})
						menuBtn("acc-logout", "退出登录", true, func() {
							a.accountMenuOpen.Set(false)
							a.Logout()
						})
					}, ui.Placement{Side: ui.SideTop, Offset: 8})
				}
			})
		})
	})
}

func (a *App) navItem(pal Palette, target PageID, icon *ui.SVG, label string, count int) {
	active := a.page == target
	bg, fg, weight := style.Transparent, pal.TextSecondary, style.Weight(500)
	hover := style.Hover(style.Background(pal.Hover), style.TextColor(pal.Text))
	if active {
		bg, fg, weight = pal.AccentSoft, pal.Accent, style.Weight(700)
		hover = style.Of()
	}
	ui.ButtonBase().Key("nav-"+string(target)).Style(
		style.Width(style.Fill), style.Padding(8, 10), style.Radius(9), style.Cursor(style.CursorPointer),
		style.Background(bg), style.TextColor(fg), hover,
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 130 * time.Millisecond}, Colors: true}),
	).FocusRing(false).Label(label).OnClick(func() {
		a.page = target
		a.bumpUI()
		if target == PageBiliFolders && a.bili.Session().LoggedIn() {
			a.dataMu.RLock()
			needLoad := a.user == nil
			a.dataMu.RUnlock()
			if needLoad {
				go a.RefreshAccount()
			}
		}
	}).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Icon(icon).Style(style.Width(16), style.Height(16))
			ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(weight), style.SingleLine(true), style.Grow(1))
			if count > 0 {
				ui.Textf("%d", count).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted))
			} else if target == PageSettings && a.hasVisibleUpdateBadge() {
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(3.5), style.Background(pal.Accent))
			}
		})
	})
}

// renderSidebarPlaylistItem 渲染左侧栏单个歌单行：整行点击进入歌单页，右侧预留固定槽位放置重命名按钮。
func (a *App) renderSidebarPlaylistItem(pal Palette, pl library.Playlist) {
	const editSlot = float32(24)
	active := a.page == PagePlaylist && a.selectedPlaylist == pl.ID
	hovered := ui.NewSignal(false)
	var editEl ui.Element

	shownAnim := ui.AnimateTo(func() float32 {
		if active || hovered.Get() || (editEl != (ui.Element{}) && editEl.FocusWithin()) {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 120 * time.Millisecond})

	bg, fg := style.Transparent, pal.TextSecondary
	hover := style.Hover(style.Background(pal.Hover))
	editHoverBg, editHoverFg := pal.Hover, pal.Text
	if active {
		bg, fg = pal.AccentSoft, pal.Accent
		hover = style.Of()
		editHoverBg, editHoverFg = pal.Accent.Alpha(0.12), pal.Accent
	}

	ui.Box().Key("pl-item-"+pl.ID).Style(style.Width(style.Fill)).OnHover(func(in bool) {
		hovered.Set(in)
	}).Children(func() {
		ui.ButtonBase().Key("pl-nav-"+pl.ID).Style(
			style.Width(style.Fill), style.Padding(8, 10+editSlot+2, 8, 10), style.Radius(8), style.Cursor(style.CursorPointer),
			style.Background(bg), hover,
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
		).FocusRing(false).Label(pl.Name).OnClick(func() {
			a.selectedPlaylist = pl.ID
			a.page = PagePlaylist
			a.bumpUI()
		}).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(9)).Children(func() {
				ui.Icon(iconPlaylist).Style(style.Width(15), style.Height(15), style.TextColor(fg))
				ui.Text(pl.Name).Style(style.FontSize(13), style.TextColor(fg), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				ui.Textf("%d", len(pl.Tracks)).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.NoWrap(true))
			})
		})

		ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(5), style.Justify(style.Center)).PassThrough(true).Children(func() {
			editEl = ui.ButtonBase().Key("pl-rename-"+pl.ID).Style(
				style.Width(editSlot), style.Height(editSlot), style.Radius(6),
				style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
				style.Background(style.Transparent), style.TextColor(pal.TextMuted),
				style.Hover(style.Background(editHoverBg), style.TextColor(editHoverFg)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 110 * time.Millisecond}, Colors: true}),
				ui.LiveOpacity(shownAnim),
			).FocusRing(false).Label("重命名歌单："+pl.Name).Tooltip("重命名").OnClick(func() {
				a.openRenamePlaylist(pl)
			}).Children(func() {
				ui.Icon(iconEdit).Style(style.Width(13), style.Height(13))
			})
		})
	})
}

func (a *App) createPlaylistFromInput() {
	name := strings.TrimSpace(a.newPlaylistName.Peek())
	if name == "" {
		return
	}
	pl, err := a.store.CreatePlaylist(name, nil)
	if err != nil {
		a.showToast(err.Error())
		return
	}
	a.newPlaylistName.Set("")
	a.selectedPlaylist = pl.ID
	a.page = PagePlaylist
	a.bumpUI()
	a.bumpData()
	a.showToast("已创建歌单：" + pl.Name)
}

// renderPlayerBar 桌面端底部播放条（scrubber 与弹窗持久挂载，10Hz 播放仅更新时间文本与自绘进度条）。
func (a *App) renderPlayerBar(pal Palette) {
	barStyle := []style.Attr{style.Width(style.Fill), style.Height(88), style.NoShrink(true), style.Background(pal.PlayerBar)}
	if !pal.Dark {
		barStyle = append(barStyle, style.Shadow(style.BoxShadow{X: 0, Y: -2, Blur: 14, Color: style.RGBA(15, 23, 42, 0.045)}))
	}

	ui.Column().Style(barStyle...).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(pal.Border))
		ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.Padding(4, 20, 6, 20), style.Align(style.Center), style.Gap(16)).Children(func() {
			// 左区：封面 + 曲目信息 + 红心（仅在曲目/状态/红心变化时更新）
			type barLeftKey struct {
				trackKey string
				status   string
				liked    bool
			}
			ui.Row().Style(style.Width(252), style.Align(style.Center), style.Gap(12)).Children(func() {
				ui.DynamicOn(func() barLeftKey {
					_ = a.playRev.Get()
					_ = a.dataRev.Get()
					snap := a.player.Snapshot()
					if snap.Track == nil {
						return barLeftKey{}
					}
					return barLeftKey{
						trackKey: snap.Track.Key(),
						status:   snap.StatusText,
						liked:    a.store.IsFavorite(snap.Track.Key()),
					}
				}, func(_ barLeftKey) {
					snap := a.player.Snapshot()
					if snap.Track == nil {
						ui.Box().Style(style.Width(52), style.Height(52), style.Radius(8), style.Background(pal.Card), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Text("♪").Style(style.FontSize(20), style.TextColor(pal.TextMuted))
						})
						ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
							ui.Text("尚未播放").Style(style.FontSize(13), style.FontWeight(600), style.TextColor(pal.TextSecondary))
							ui.Text("从发现或搜索点歌开始").Style(style.FontSize(11.5), style.TextColor(pal.TextMuted))
						})
						return
					}
					tr := *snap.Track
					ui.ButtonBase().Key("bar-cover-"+tr.Key()).Style(
						style.Width(52), style.Height(52), style.Radius(9), style.Overflow(style.Clip),
						style.Background(pal.SurfaceRaised),
						style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Color: style.RGBA(0, 0, 0, 0.16)}),
						style.Cursor(style.CursorPointer),
						style.Hover(style.Scale(1.04)), style.Pressed(style.Scale(0.94)),
						ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
					).FocusRing(false).Label("展开正在播放").Tooltip("打开全屏播放与歌词").OnClick(func() {
						a.nowPlayingOpen = true
						a.bumpUI()
					}).Children(func() {
						a.renderLiveCover(tr.CoverURL, 20, pal.Accent)
					})

					ui.ButtonBase().Key("bar-info").Style(style.Grow(1), style.MinWidth(0), style.Cursor(style.CursorPointer)).FocusRing(false).Label(tr.DisplayTitle()).OnClick(func() {
						a.nowPlayingOpen = true
						a.bumpUI()
					}).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
							ui.Text(tr.DisplayTitle()).Style(style.FontSize(13.5), style.FontWeight(700), style.TextColor(pal.Text), style.SingleLine(true))
							sub := tr.Subtitle()
							if snap.StatusText != "" {
								sub = snap.StatusText
							}
							ui.Text(sub).Style(style.FontSize(11.5), style.TextColor(pal.TextMuted), style.SingleLine(true))
						})
					})

					liked := a.store.IsFavorite(tr.Key())
					hIcon, hColor, hLabel := iconHeart, pal.TextMuted, "喜欢"
					if liked {
						hIcon, hColor, hLabel = iconHeartFill, pal.Accent, "取消喜欢"
					}
					iconButton(hIcon, 16, hColor, hLabel).Key("bar-like").OnClick(func() {
						nowLiked, _ := a.store.ToggleFavorite(tr)
						a.bumpData()
						if nowLiked {
							a.showToast("已加入我喜欢的音乐")
						} else {
							a.showToast("已取消喜欢")
						}
					})
				})
			})

			// 中区：居中矢量播控 + 自绘丝滑进度条
			ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(6)).Children(func() {
				type barCtrlKey struct {
					playing bool
					loop    player.LoopMode
				}
				ui.DynamicOn(func() barCtrlKey {
					_ = a.playRev.Get()
					snap := a.player.Snapshot()
					return barCtrlKey{playing: snap.Playing, loop: snap.LoopMode}
				}, func(k barCtrlKey) {
					ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
						shuffleColor := pal.TextMuted
						if k.loop == player.LoopShuffle {
							shuffleColor = pal.Accent
						}
						iconButton(iconShuffle, 15, shuffleColor, "切换播放模式").Key("bar-shuffle").OnClick(func() {
							a.player.CycleLoopMode()
						})
						iconButton(iconPrev, 18, pal.Text, "上一首").Key("bar-prev").OnClick(func() {
							a.player.Previous()
						})
						playButton(k.playing, 22, pal.Text).Key("bar-play").OnClick(func() {
							a.player.TogglePlayPause()
						})
						iconButton(iconNext, 18, pal.Text, "下一首").Key("bar-next").OnClick(func() {
							a.player.Next()
						})
						repIcon, repColor := iconRepeat, pal.TextMuted
						if k.loop == player.LoopOne {
							repIcon, repColor = iconRepeat1, pal.Accent
						} else if k.loop == player.LoopList {
							repColor = pal.TextSecondary
						}
						iconButton(repIcon, 15, repColor, k.loop.Label()).Key("bar-repeat").OnClick(func() {
							a.player.CycleLoopMode()
						})
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.MaxWidth(540), style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Text(func() string {
						_ = a.playRev.Get()
						return formatDuration(a.player.Snapshot().Position)
					}).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.Width(56), style.NoWrap(true), style.TextAlign(style.End))
					scrubber(
						&a.barScrub,
						a.playRev,
						func() time.Duration { return a.player.Snapshot().Position },
						func() time.Duration { return a.player.Snapshot().Duration },
						func() float64 { return a.player.Snapshot().Speed },
						func() bool { return a.player.Snapshot().Playing },
						pal.Text.Alpha(0.14),
						pal.Text.Alpha(0.88),
						14,
						func(target time.Duration) {
							if a.player.Snapshot().Track != nil {
								a.player.Seek(target)
							}
						},
					).Key("bar-scrub").Style(style.Grow(1))
					ui.Text(func() string {
						_ = a.playRev.Get()
						return formatDuration(a.player.Snapshot().Duration)
					}).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.Width(56), style.NoWrap(true))
				})
			})

			// 右区：MV / 桌面歌词 / 歌词页 / 音质 / 倍速 / 音量弹窗 / 队列
			ui.Row().Style(style.MinWidth(252), style.Align(style.Center), style.Justify(style.End), style.Gap(6)).Children(func() {
				type barRightKey struct {
					hasTrack bool
					mvOn     bool
					deskOn   bool
					quality  string
					speed    float64
				}
				ui.DynamicOn(func() barRightKey {
					_ = a.playRev.Get()
					_ = a.uiRev.Get()
					snap := a.player.Snapshot()
					return barRightKey{
						hasTrack: snap.Track != nil,
						mvOn:     snap.VideoMode != player.VideoOff,
						deskOn:   a.deskCfg.Enabled,
						quality:  snap.AudioQuality,
						speed:    snap.Speed,
					}
				}, func(k barRightKey) {
					snap := a.player.Snapshot()
					if k.hasTrack {
						pillBadge("MV", "切换原视频 / MV (M)", k.mvOn, pal.Text, pal.Canvas).Key("bar-mv").OnClick(func() {
							a.toggleVideoMode()
						})
					}
					if deskSupported {
						dkColor := pal.TextMuted
						if k.deskOn {
							dkColor = pal.Accent
						}
						iconButton(iconDesk, 16, dkColor, "桌面悬浮歌词").Key("bar-desk").OnClick(func() {
							a.SetDeskEnabled(!a.deskCfg.Enabled)
						})
					}
					if k.hasTrack {
						iconButton(iconLyrics, 16, pal.TextSecondary, "全屏播放与歌词").Key("bar-lrc").OnClick(func() {
							a.nowPlayingOpen = true
							a.nowPlayingTab = 0
							a.bumpUI()
						})
					}
					if k.quality != "" {
						a.renderAudioQualityButton(pal, snap, false)
					}
					speedLbl := fmt.Sprintf("%.2gx", k.speed)
					pillBadge(speedLbl, "切换播放倍速", k.speed != 1.0, pal.TextSecondary, pal.Canvas).Key("bar-speed").OnClick(func() {
						speeds := []float64{0.75, 1.0, 1.25, 1.5, 2.0}
						cur := a.player.Snapshot().Speed
						next := speeds[0]
						for _, sp := range speeds {
							if cur < sp-0.01 {
								next = sp
								break
							}
						}
						a.player.SetSpeed(next)
					})
				})

				// 音量图标按钮 + 竖直弹出滑块（持久挂载，保持弹出稳定）
				a.renderVolumePopover(pal)

				ui.DynamicOn(func() bool {
					_ = a.uiRev.Get()
					return a.queueDrawerOpen
				}, func(open bool) {
					qColor := pal.TextSecondary
					if open {
						qColor = pal.Accent
					}
					iconButton(iconQueue, 16, qColor, "待播队列").Key("bar-queue").OnClick(func() {
						a.queueDrawerOpen = !a.queueDrawerOpen
						a.bumpUI()
					})
				})
			})
		})
	})
}

func (a *App) renderAudioQualityButton(pal Palette, snap player.Snapshot, darkTopDown bool) {
	openSig := a.audioQualityOpen
	btnKey, popKey := "bar-qual-btn", "bar-qual-pop"
	bg, hoverBg, fg := pal.BadgeBg, pal.Hover, pal.TextSecondary
	fontSize := float32(10.5)
	padV, padH, radius := float32(3), float32(7), float32(6)
	place := ui.Placement{Side: ui.SideTop, Offset: 10}
	if darkTopDown {
		openSig = a.npQualityOpen
		btnKey, popKey = "np-qual-btn", "np-qual-pop"
		bg, hoverBg, fg = colorWhite.Alpha(0.12), colorWhite.Alpha(0.20), colorWhite
		fontSize, padV, padH, radius = 11, 4, 10, 12
		place = ui.Placement{Side: ui.SideBottom, Offset: 8}
	}

	b := ui.ButtonBase().Key(btnKey).Style(
		style.Padding(padV, padH), style.Radius(radius), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(hoverBg)),
		style.Dynamic(func() style.Attr {
			if openSig.Get() {
				return style.Background(hoverBg)
			}
			return style.Background(bg)
		}),
	).FocusRing(false).Label("切换音质").Tooltip("点击切换当前曲目音质").OnClick(func() {
		next := !openSig.Peek()
		openSig.Set(next)
		if next {
			cur := a.player.Snapshot()
			if cur.OfflinePlaying && len(cur.AvailableQualities) == 0 {
				a.player.EnsureStreamOptions()
			}
		}
	})
	b.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
			ui.Text(snap.AudioQuality).Style(style.FontSize(fontSize), style.FontWeight(600), style.TextColor(fg), style.NoWrap(true))
			ui.Icon(iconDown).Style(style.Width(11), style.Height(11), style.TextColor(fg.Alpha(0.75)))
		})
	})

	ui.PopoverBase(b, openSig, func(panel ui.Element) {
		popPal := pal
		panelBg := style.Hex("#1F212B")
		panelEdge := style.RGBA(255, 255, 255, 0.12)
		if darkTopDown {
			popPal = paletteFor(true)
		} else if !pal.Dark {
			panelBg = style.Hex("#FFFFFF")
			panelEdge = style.RGBA(15, 23, 42, 0.08)
		}

		panel.Key(popKey).Label("切换音质面板").Style(
			style.Width(216), style.Padding(10), style.Radius(12),
			style.Background(panelBg), style.BorderWidth(0.5), style.BorderColor(panelEdge),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: -4, Color: style.RGBA(0, 0, 0, 0.30)}),
			style.Gap(6),
		)

		type qualPopKey struct {
			activeID int
			prefID   int
			optCount int
			offline  bool
		}
		ui.DynamicOn(func() qualPopKey {
			_ = a.playRev.Get()
			cur := a.player.Snapshot()
			return qualPopKey{
				activeID: cur.AudioQualityID,
				prefID:   cur.PreferredAudioID,
				optCount: len(cur.AvailableQualities),
				offline:  cur.OfflinePlaying,
			}
		}, func(_ qualPopKey) {
			cur := a.player.Snapshot()

			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Padding(2, 6, 4, 6)).Children(func() {
				ui.Text("切换音质").Style(style.FontSize(12), style.FontWeight(700), style.TextColor(popPal.Text), style.NoWrap(true))
				ui.Text("默认："+audioPrefLabel(cur.PreferredAudioID)).Style(style.FontSize(10.5), style.TextColor(popPal.TextMuted), style.NoWrap(true))
			})

			if cur.OfflinePlaying {
				ui.Box().Style(style.Width(style.Fill), style.Padding(4, 8), style.Radius(6), style.Background(popPal.AccentSoft)).Children(func() {
					ui.Text("当前正播本地离线文件").Style(style.FontSize(11), style.TextColor(popPal.Accent), style.NoWrap(true))
				})
			}

			if len(cur.AvailableQualities) == 0 {
				msg := "暂无可切换的其他音质"
				if cur.OfflinePlaying {
					msg = "正在获取在线可选音质…"
				}
				ui.Text(msg).Style(style.FontSize(12), style.TextColor(popPal.TextMuted), style.Padding(6, 6))
				return
			}

			ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
				for _, opt := range cur.AvailableQualities {
					o := opt
					active := !cur.OfflinePlaying && cur.AudioQualityID == o.ID
					rowBg, lblColor := style.Transparent, popPal.Text
					rowHover := style.Hover(style.Background(popPal.Hover))
					if active {
						rowBg, lblColor = popPal.AccentSoft, popPal.Accent
						rowHover = style.Of()
					}
					ui.ButtonBase().Key(fmt.Sprintf("%s-opt-%d", popKey, o.ID)).Style(
						style.Width(style.Fill), style.Padding(7, 8), style.Radius(8),
						style.Background(rowBg), rowHover, style.Cursor(style.CursorPointer),
					).FocusRing(false).Label(o.Label).OnClick(func() {
						a.SelectTrackAudioQuality(o)
					}).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(8)).Children(func() {
							ui.Text(o.Label).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(lblColor), style.NoWrap(true))
							ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
								hint := ""
								if o.IsFLAC {
									hint = "FLAC"
								} else if o.Bandwidth > 0 {
									hint = fmt.Sprintf("%dk", o.Bandwidth/1000)
								}
								if hint != "" {
									ui.Text(hint).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(popPal.TextMuted), style.NoWrap(true))
								}
								ui.Box().Style(style.Width(14), style.Height(14), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									if active {
										ui.Icon(iconCheck).Style(style.Width(13), style.Height(13), style.TextColor(popPal.Accent))
									}
								})
							})
						})
					})
				}
			})
		})
	}, place)
}

func (a *App) renderVolumePopover(pal Palette) {
	volDisplay := ui.NewMemo(func() float64 {
		_ = a.playRev.Get()
		snap := a.player.Snapshot()
		if snap.Muted {
			return 0
		}
		return a.volumeSig.Get()
	})
	applyVol := func(nv float64) {
		a.volumeSig.Set(nv)
		a.player.SetVolume(nv)
		_ = a.store.SetVolume(nv)
	}

	b := ui.ButtonBase().Key("bar-vol-btn").Style(
		style.Width(30), style.Height(30), style.Radius(8),
		style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
		style.Background(style.Transparent), style.TextColor(pal.TextSecondary),
		style.Hover(style.Background(pal.TextSecondary.Alpha(0.11)), style.Scale(1.06)),
		style.Pressed(style.Background(pal.TextSecondary.Alpha(0.18)), style.Scale(0.92)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Colors: true}),
	).FocusRing(false).Label("音量").Tooltip("音量").OnClick(func() {
		a.volumeOpen.Set(!a.volumeOpen.Peek())
	}).OnScroll(func(ev ui.ScrollEvent) bool {
		return handleVolumeScroll(ev, volDisplay.Peek(), applyVol)
	})
	b.Children(func() {
		ui.DynamicOn(func() *ui.SVG {
			_ = a.playRev.Get()
			snap := a.player.Snapshot()
			return volumeIcon(snap.Volume, snap.Muted)
		}, func(ic *ui.SVG) {
			ui.Icon(ic).Style(style.Width(16), style.Height(16))
		})
	})

	ui.PopoverBase(b, a.volumeOpen, func(panel ui.Element) {
		panelBg := style.Hex("#1F212B")
		panelEdge := style.RGBA(255, 255, 255, 0.12)
		if !pal.Dark {
			panelBg = style.Hex("#FFFFFF")
			panelEdge = style.RGBA(15, 23, 42, 0.08)
		}
		panel.Key("bar-vol-pop").Label("音量调节").Style(
			style.Width(50), style.Padding(12, 0), style.Radius(12),
			style.Background(panelBg), style.BorderWidth(0.5), style.BorderColor(panelEdge),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.28)}),
			style.Align(style.Center), style.Gap(8),
		)

		ui.Text(func() string {
			return fmt.Sprintf("%d%%", int(volDisplay.Get()*100+0.5))
		}).Style(style.FontSize(11), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.NoWrap(true))

		sl := ui.SliderBase(a.volumeSig, 0, 1, ui.SliderOptions{Orientation: ui.Vertical}).
			Key("bar-vol-slider").
			Style(style.Width(28), style.Height(112), style.Padding(7, 0), style.Cursor(style.CursorPointer)).
			FocusRing(false).Label("音量")
		sl.OnChange(func() {
			applyVol(a.volumeSig.Peek())
			sl.Repaint()
		})
		ui.Effect(func() {
			_ = volDisplay.Get()
			sl.Repaint()
		})
		sl.Draw(func(p *ui.Painter, r ui.Rect) {
			const (
				trackW float32 = 4
				knobD  float32 = 14
			)
			vol := volDisplay.Peek()
			cx := r.X + r.W/2
			top := r.Y + knobD/2
			bot := r.Y + r.H - knobD/2
			span := max(float32(1), bot-top)
			frac := float32(min(1, max(0, vol)))
			yKnob := bot - frac*span
			p.Fill(ui.Rect{X: cx - trackW/2, Y: top, W: trackW, H: span}, pal.Text.Alpha(0.16), trackW/2)
			if bot-yKnob > 0.5 {
				p.Fill(ui.Rect{X: cx - trackW/2, Y: yKnob, W: trackW, H: bot - yKnob}, pal.Accent, trackW/2)
			}
			knob := ui.Rect{X: cx - knobD/2, Y: yKnob - knobD/2, W: knobD, H: knobD}
			p.Shadow(knob, knobD/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.28))
			p.Fill(knob, colorWhite, knobD/2)
		})

		ui.DynamicOn(func() *ui.SVG {
			_ = a.playRev.Get()
			snap := a.player.Snapshot()
			return volumeIcon(snap.Volume, snap.Muted)
		}, func(ic *ui.SVG) {
			iconButton(ic, 14, pal.TextSecondary, "静音").Key("bar-vol-mute").OnClick(func() {
				a.player.ToggleMute()
			})
		})
	}, ui.Placement{Side: ui.SideTop, Offset: 10})
}

func (a *App) renderQueueDrawer(pal Palette) {
	const topPad float32 = 22
	const drawerW float32 = 360

	scrimAlpha := float32(0.22)
	if pal.Dark {
		scrimAlpha = 0.44
	}
	scrimStyle := []style.Attr{
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Background(style.RGBA(0, 0, 0, scrimAlpha)),
	}
	panelStyle := []style.Attr{
		style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Width(drawerW),
		style.Background(pal.Card), style.BorderWidth(0.5), style.BorderColor(pal.Border),
		style.Shadow(style.BoxShadow{X: -10, Y: 0, Blur: 36, Color: style.RGBA(0, 0, 0, 0.24)}),
		style.Padding(topPad, 16, 16, 16), style.Gap(12),
	}
	if !a.isHeadless {
		scrimStyle = append(scrimStyle,
			style.Enter(style.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: vaulSheetSpring}, Opacity: true}),
		)
		panelStyle = append(panelStyle,
			style.Enter(style.X(drawerW), style.Opacity(0.8)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: vaulSheetSpring}, Pose: true, Opacity: true}),
		)
	}

	ui.Box().Key("desk-queue-layer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
		ui.ButtonBase().Key("desk-queue-scrim").Style(scrimStyle...).FocusRing(false).Label("关闭队列遮罩").OnClick(func() {
			a.queueDrawerOpen = false
			a.bumpUI()
		})
		ui.Column().Key("desk-queue-panel").Style(panelStyle...).OnClick(func() {}).Children(func() {
			type qKey struct {
				n     int
				index int
				cur   string
			}
			ui.DynamicOn(func() qKey {
				_ = a.playRev.Get()
				snap := a.player.Snapshot()
				cur := ""
				if snap.Track != nil {
					cur = snap.Track.Key()
				}
				return qKey{n: len(snap.Queue), index: snap.QueueIndex, cur: cur}
			}, func(_ qKey) {
				snap := a.player.Snapshot()
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).DragWindow().Children(func() {
					ui.Textf("待播队列 (%d)", len(snap.Queue)).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(pal.Text))
					ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
						if len(snap.Queue) > 0 {
							ui.ButtonBase().Key("desk-queue-clear").Style(
								style.Height(26), style.Padding(0, 10), style.Radius(13),
								style.Background(pal.SurfaceRaised), style.Hover(style.Background(pal.Hover)),
								style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
							).FocusRing(false).Label("清空队列").OnClick(func() {
								a.player.ClearQueue()
							}).Children(func() {
								ui.Text("清空").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(pal.TextSecondary), style.NoWrap(true))
							})
						}
						iconButton(iconClose, 15, pal.TextSecondary, "关闭队列").Key("desk-queue-close").OnClick(func() {
							a.queueDrawerOpen = false
							a.bumpUI()
						})
					})
				})
				if len(snap.Queue) == 0 {
					ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
						ui.Icon(iconQueue).Style(style.Width(28), style.Height(28), style.TextColor(pal.TextMuted))
						ui.Text("队列还是空的，点选任意歌曲开始播放").Style(style.FontSize(13), style.TextColor(pal.TextMuted))
					})
					return
				}
				ui.ScrollView().Key("desk-queue-scroll").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
						for i, tr := range snap.Queue {
							idx := i
							track := tr
							active := idx == snap.QueueIndex
							bg, titleColor := style.Transparent, pal.Text
							hover := style.Hover(style.Background(pal.Hover))
							if active {
								bg, titleColor = pal.AccentSoft, pal.Accent
								hover = style.Of()
							}
							ui.Row().Key(fmt.Sprintf("q-item-%d-%s", idx, track.Key())).Style(
								style.Width(style.Fill), style.Padding(7, 8), style.Radius(9),
								style.Align(style.Center), style.Gap(10), style.Cursor(style.CursorPointer),
								style.Background(bg), hover,
								ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
							).OnClick(func() {
								a.player.PlayAt(idx)
							}).Children(func() {
								ui.Box().Key(fmt.Sprintf("q-cov-%d-%s", idx, track.Key())).Style(
									style.Width(36), style.Height(36), style.Radius(7), style.Overflow(style.Clip),
									style.NoShrink(true), style.Background(pal.SurfaceRaised),
								).Children(func() {
									a.renderLiveCover(track.CoverURL, 13, pal.TextMuted)
								})
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
									ui.Text(track.DisplayTitle()).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(titleColor), style.SingleLine(true))
									ui.Text(track.Subtitle()).Style(style.FontSize(11), style.TextColor(pal.TextMuted), style.SingleLine(true))
								})
								iconButton(iconClose, 13, pal.TextMuted, "移除").Key(fmt.Sprintf("q-rm-%d", idx)).OnClick(func() {
									a.player.RemoveFromQueue(idx)
								})
							})
						}
					})
				})
			})
		})
	})
}

// renderDesktopModal 统一桌面端居中弹窗脚手架（遮罩 + 居中卡片 + 入场微动效 + Esc 关闭）。
func (a *App) renderDesktopModal(pal Palette, keyPrefix, scrimLabel string, maxW, pad, gap float32, onClose func(), content func(), extraCardAttrs ...style.Attr) {
	winSize := ui.Current().Size()
	ui.Box().Key(keyPrefix+"-layer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
		ui.ButtonBase().Key(keyPrefix+"-scrim").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Background(pal.Overlay),
		).FocusRing(false).Label(scrimLabel).OnClick(onClose)

		ui.Column().Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Align(style.Center), style.Justify(style.Center),
		).PassThrough(true).Children(func() {
			cardStyle := []style.Attr{
				style.Width(func() style.Length {
					w := winSize.Get().Width
					mw := maxW
					if w > 0 && w-28 < mw {
						mw = max(float32(280), w-28)
					}
					return style.Px(mw)
				}),
				style.Padding(pad), style.Gap(gap),
				deskCardAttr(pal, 16),
				style.Shadow(style.BoxShadow{X: 0, Y: 20, Blur: 56, Spread: -8, Color: style.RGBA(0, 0, 0, 0.34)}),
			}
			cardStyle = append(cardStyle, extraCardAttrs...)
			if !a.isHeadless {
				cardStyle = append(cardStyle,
					style.Enter(style.Y(14), style.Scale(0.96), style.Opacity(0.45)),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: vaulSheetSpring}, Pose: true, Opacity: true}),
				)
			}
			ui.Column().Key(keyPrefix+"-card").Style(cardStyle...).
				OnClick(func() {}).
				OnShortcut(0, ui.KeyEscape, onClose).
				Children(content)
		})
	})
}

func (a *App) renderLoginModal(pal Palette) {
	a.renderDesktopModal(pal, "desk-login", "关闭登录遮罩", 396, 22, 14, a.CloseLoginModal, func() {
		ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(4)).Children(func() {
			ui.Text("登录 B 站账号").Style(style.FontSize(18), style.FontWeight(800), style.TextColor(pal.Text))
			ui.Text("登录后同步个人收藏夹、订阅合集、稍后再看与高音质").Style(style.FontSize(12), style.TextColor(pal.TextMuted), style.TextAlign(style.Center))
		})

		ui.DynamicOn(func() int {
			_ = a.uiRev.Get()
			return a.loginTab
		}, func(tab int) {
			deskSpringSegmented("desk-login-tab", []string{"扫码登录", "粘贴 Cookie"}, tab, pal, false, func(idx int) {
				a.loginTab = idx
				a.bumpUI()
			}).Style(style.Width(style.Fill))

			if tab == 0 {
				ui.Dynamic(func() {
					_ = a.dataRev.Get()
					a.dataMu.RLock()
					qr := a.loginQRBmp
					qrURL := a.loginQRURL
					status := a.loginStatus
					a.dataMu.RUnlock()

					ui.Box().Style(
						style.Width(200), style.Height(200), style.Radius(14), style.Background(colorWhite), style.Padding(10),
						style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 0.08)}),
					).Children(func() {
						if qr != nil {
							ui.Image(qr).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
						} else {
							ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								ui.Text("正在加载二维码…").Style(style.FontSize(13), style.TextColor(style.Hex("#333333")))
							})
						}
					})
					ui.Text(status).Style(style.FontSize(12.5), style.TextColor(pal.Accent), style.TextAlign(style.Center))
					ui.Row().Style(style.Gap(8), style.Wrap(true), style.Justify(style.Center)).Children(func() {
						if qrURL != "" && !a.isHeadless {
							ui.Button("复制扫码链接").Key("qr-copy").OnClick(func() {
								mygo.Clipboard.WriteText(qrURL)
								a.showToast("已复制登录链接，可发给另一台设备打开")
							})
						}
						ui.Button("刷新二维码").Key("qr-refresh").OnClick(func() {
							a.OpenLoginModal()
						})
						ui.PrimaryButton("关闭").Key("qr-close").OnClick(func() {
							a.CloseLoginModal()
						})
					})
				})
				return
			}

			ui.Text("在浏览器登录 bilibili.com 后复制 Cookie 或 SESSDATA 粘贴到下方：").
				Style(style.FontSize(12), style.TextColor(pal.TextSecondary), style.TextAlign(style.Center))
			ui.TextInput(a.cookieInput).
				Placeholder("SESSDATA=...; bili_jct=...; DedeUserID=...").
				OnSubmit(func() {
					a.dataMu.RLock()
					busy := a.cookieBusy
					a.dataMu.RUnlock()
					if !busy {
						a.LoginWithCookie(a.cookieInput.Peek())
					}
				}).Key("cookie-input").Style(style.Width(style.Fill))

			ui.Dynamic(func() {
				_ = a.dataRev.Get()
				a.dataMu.RLock()
				cookieStatus := a.cookieStatus
				cookieBusy := a.cookieBusy
				a.dataMu.RUnlock()

				if cookieStatus != "" {
					ui.Text(cookieStatus).Style(style.FontSize(12.5), style.TextColor(pal.Accent), style.TextAlign(style.Center))
				}
				ui.Row().Style(style.Gap(8)).Children(func() {
					lbl := "验证并登录"
					if cookieBusy {
						lbl = "校验中…"
					}
					ui.PrimaryButton(lbl).Key("cookie-submit").Disabled(cookieBusy).OnClick(func() {
						a.LoginWithCookie(a.cookieInput.Peek())
					})
					ui.Button("关闭").Key("cookie-close").OnClick(func() {
						a.CloseLoginModal()
					})
				})
			})
		})
	}, style.Align(style.Center), style.Radius(18))
}

func (a *App) renderLyricSearchModal(pal Palette) {
	winSize := ui.Current().Size()
	modalPal := pal
	modalTheme := buildUITheme(pal.Dark)
	if a.nowPlayingOpen {
		modalPal = paletteFor(true)
		modalTheme = buildUITheme(true)
	}
	closeModal := func() {
		a.lyricModalOpen = false
		a.lyricModalNetEaseOnly = false
		a.bumpUI()
	}

	ui.Box().Key("desk-lrc-layer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
		ui.ButtonBase().Key("desk-lrc-scrim").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Background(modalPal.Overlay),
		).FocusRing(false).Label("关闭搜词遮罩").OnClick(closeModal)

		ui.Column().Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Align(style.Center), style.Justify(style.Center),
		).PassThrough(true).Children(func() {
			themedStyle := []style.Attr{
				style.Radius(16), style.Overflow(style.Clip), style.Background(style.Transparent),
				style.Shadow(style.BoxShadow{X: 0, Y: 20, Blur: 56, Spread: -8, Color: style.RGBA(0, 0, 0, 0.38)}),
			}
			if !a.isHeadless {
				themedStyle = append(themedStyle,
					style.Enter(style.Y(14), style.Scale(0.96), style.Opacity(0.45)),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: vaulSheetSpring}, Pose: true, Opacity: true}),
				)
			}
			ui.Themed(modalTheme).Key("desk-lrc-card").Style(themedStyle...).Children(func() {
				ui.Column().Style(
					style.Width(func() style.Length {
						w := winSize.Get().Width
						mw := float32(520)
						if w > 0 && w-28 < mw {
							mw = max(float32(280), w-28)
						}
						return style.Px(mw)
					}),
					style.MaxHeight(func() style.Length {
						h := winSize.Get().Height
						mh := float32(520)
						if h > 0 && h-80 < mh {
							mh = max(float32(300), h-80)
						}
						return style.Px(mh)
					}),
					style.Padding(20), style.Gap(12), deskCardAttr(modalPal, 16),
				).OnClick(func() {}).OnShortcut(0, ui.KeyEscape, closeModal).Children(func() {
					modalTitle := "手动搜索并更换歌词"
					if a.lyricModalNetEaseOnly {
						modalTitle = "搜索并绑定网易云歌曲"
					}
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
						ui.Text(modalTitle).Style(style.FontSize(16), style.FontWeight(700), style.TextColor(modalPal.Text))
						iconButton(iconClose, 15, modalPal.TextSecondary, "关闭").Key("desk-lrc-close").Style(style.Margin(0, -6, 0, 0)).OnClick(closeModal)
					})
					// 输入框持久挂载，候选结果更新不丢焦点
					ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
						ui.TextInput(a.lyricSearchInput).Placeholder("输入歌名或歌手名…").OnSubmit(func() {
							a.SearchLyricCandidates(a.lyricSearchInput.Peek())
						}).Key("lrc-search-input").Style(style.Grow(1))
						ui.PrimaryButton("搜索").Key("lrc-search-go").OnClick(func() {
							a.SearchLyricCandidates(a.lyricSearchInput.Peek())
						})
					})

					ui.Dynamic(func() {
						_ = a.dataRev.Get()
						a.dataMu.RLock()
						searching := a.lyricSearching
						cands := append([]lyrics.Candidate(nil), a.lyricCandidates...)
						a.dataMu.RUnlock()

						if searching {
							searchMsg := "正在检索网易云音乐与 LRCLIB…"
							if a.lyricModalNetEaseOnly {
								searchMsg = "正在检索网易云音乐歌曲…"
							}
							ui.Text(searchMsg).Style(style.FontSize(13), style.TextColor(modalPal.TextMuted))
							return
						}
						if len(cands) == 0 {
							emptyMsg := "未找到匹配歌词，试试换个更简短的歌名或歌手名"
							if a.lyricModalNetEaseOnly {
								emptyMsg = "未找到匹配歌曲，试试换个更简短的歌名或歌手名"
							}
							ui.Text(emptyMsg).Style(style.FontSize(13), style.TextColor(modalPal.TextMuted))
							return
						}

						ui.ScrollView().Key("desk-lrc-cand-scroll").Style(
							style.Width(style.Fill),
							style.Height(func() style.Length {
								h := winSize.Get().Height
								mh := float32(520)
								if h > 0 && h-80 < mh {
									mh = max(float32(300), h-80)
								}
								return style.Px(min(float32(340), max(float32(180), mh-150)))
							}),
						).Children(func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
								for i, cand := range cands {
									cnd := cand
									ui.Row().Key(fmt.Sprintf("lrc-cand-%d", i)).Style(
										style.Width(style.Fill), style.Padding(10, 12), style.Radius(10),
										style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(10),
										style.Cursor(style.CursorPointer),
										style.Background(modalPal.Canvas),
										style.Hover(style.Background(modalPal.SurfaceRaised)),
										ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 110 * time.Millisecond}, Colors: true}),
									).OnClick(func() {
										a.ApplyLyricCandidate(cnd)
									}).Children(func() {
										ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
											ui.Text(cnd.Title).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(modalPal.Text), style.SingleLine(true))
											ui.Textf("%s · %s", cnd.Artist, cnd.Source).Style(style.FontSize(12), style.TextColor(modalPal.TextMuted), style.SingleLine(true))
										})
										ui.Text(formatSeconds(cnd.Duration)).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(modalPal.TextMuted), style.NoWrap(true))
									})
								}
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) renderAddToPlaylistModal(pal Palette, track bilibili.Track) {
	closeModal := func() {
		a.addToPlModalOpen = false
		a.bumpUI()
	}
	a.renderDesktopModal(pal, "desk-addpl", "关闭歌单遮罩", 388, 20, 12, closeModal, func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			ui.Text("添加到歌单").Style(style.FontSize(16), style.FontWeight(700), style.TextColor(pal.Text))
			iconButton(iconClose, 15, pal.TextSecondary, "关闭").Key("desk-addpl-close").OnClick(closeModal)
		})
		ui.Text(track.DisplayTitle()).Style(style.FontSize(13), style.TextColor(pal.TextSecondary), style.SingleLine(true))
		ui.Dynamic(func() {
			_ = a.dataRev.Get()
			pls := a.store.Playlists()
			if len(pls) == 0 {
				ui.Text("还没有自建歌单，请先在左侧栏输入名称新建一个歌单。").Style(style.FontSize(13), style.TextColor(pal.TextMuted))
				return
			}
			listH := min(float32(300), float32(len(pls)*48))
			ui.ScrollView().Key("desk-addpl-scroll").Style(style.Width(style.Fill), style.Height(listH)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
					for _, pl := range pls {
						p := pl
						ui.Row().Key("pick-pl-"+p.ID).Style(
							style.Width(style.Fill), style.Padding(10, 12), style.Radius(10),
							style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(10),
							style.Cursor(style.CursorPointer),
							style.Background(pal.Canvas), style.Hover(style.Background(pal.SurfaceRaised)),
							ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 110 * time.Millisecond}, Colors: true}),
						).OnClick(func() {
							_ = a.store.AddTrackToPlaylist(p.ID, track)
							a.addToPlModalOpen = false
							a.bumpUI()
							a.bumpData()
							a.showToast("已添加到歌单：" + p.Name)
						}).Children(func() {
							ui.Text(p.Name).Style(style.FontSize(14), style.FontWeight(500), style.TextColor(pal.Text), style.SingleLine(true), style.Grow(1))
							ui.Textf("%d 首", len(p.Tracks)).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(pal.TextMuted), style.NoWrap(true))
						})
					}
				})
			})
		})
	})
}

// renderRenamePlaylistModal 桌面端歌单重命名居中弹窗：与「添加到歌单」弹窗共用同一卡片脚手架。
func (a *App) renderRenamePlaylistModal(pal Palette, pl library.Playlist) {
	a.renderDesktopModal(pal, "desk-renamepl", "关闭重命名遮罩", 380, 20, 14, a.closeRenamePlaylist, func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			ui.Text("重命名歌单").Style(style.FontSize(16), style.FontWeight(700), style.TextColor(pal.Text))
			iconButton(iconClose, 15, pal.TextSecondary, "关闭").Key("desk-renamepl-close").Style(style.Margin(0, -6, 0, 0)).OnClick(a.closeRenamePlaylist)
		})
		ui.Textf("当前名称：%s · 共 %d 首", pl.Name, len(pl.Tracks)).Style(style.FontSize(12.5), style.TextColor(pal.TextMuted), style.SingleLine(true))
		inp := ui.TextInput(a.renamePlInput).Placeholder("输入新的歌单名称…").OnSubmit(func() {
			a.submitRenamePlaylist()
		})
		inp.Key("renamepl-input").Label("新的歌单名称").Style(style.Width(style.Fill)).AutoFocus()
		a.renamePlEl = inp
		ui.Watch(a.uiRev.Get, func(_, _ uint64) {
			if a.renamePlFocusPending && a.renamePlEl != nil {
				a.renamePlFocusPending = false
				a.renamePlEl.Focus()
				a.renamePlEl.SetTextSelection(0, math.MaxInt)
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8)).Children(func() {
			ui.Button("取消").Key("renamepl-cancel").OnClick(a.closeRenamePlaylist)
			ui.PrimaryButton("保存").Key("renamepl-save").OnClick(func() {
				a.submitRenamePlaylist()
			})
		})
	})
}

func (a *App) renderToast(pal Palette, msg string, mobile bool) {
	safeArea := ui.Current().SafeArea()

	isErr := strings.Contains(msg, "失败") || strings.Contains(msg, "错误") ||
		strings.Contains(msg, "无效") || strings.Contains(msg, "无法") ||
		strings.Contains(msg, "不能为空") || strings.Contains(msg, "未找到")

	tint, badgeIcon := pal.Accent, iconCheck
	if isErr {
		tint, badgeIcon = pal.Danger, iconClose
	}

	darkStyle := pal.Dark || a.nowPlayingOpen
	bg, fg := style.Hex("#FFFFFF"), style.Hex("#141418")
	borderCol, shadowCol, badgeBg := style.RGBA(15, 23, 42, 0.08), style.RGBA(15, 23, 42, 0.14), tint.Alpha(0.14)
	if darkStyle {
		bg, fg = style.Hex("#1F212B"), style.Hex("#F5F5F8")
		borderCol, shadowCol, badgeBg = style.RGBA(255, 255, 255, 0.12), style.RGBA(0, 0, 0, 0.42), tint.Alpha(0.22)
	}

	ui.Overlay(func() {
		holderStyle := []style.Attr{
			style.Position(style.Absolute), style.Left(16), style.Right(16), style.Justify(style.Center),
		}
		enterY := float32(-10)
		if mobile {
			holderStyle = append(holderStyle, style.Top(func() style.Length {
				return style.Px(max(float32(18), safeArea.Get().Top+10))
			}))
		} else {
			enterY = 12
			if a.nowPlayingOpen {
				holderStyle = append(holderStyle, style.Bottom(24))
			} else {
				holderStyle = append(holderStyle, style.Bottom(102))
			}
		}

		pillStyle := []style.Attr{
			style.Padding(8, 14, 8, 10), style.Radius(999),
			style.Background(bg), style.BorderWidth(0.5), style.BorderColor(borderCol),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Color: shadowCol}),
			style.Align(style.Center), style.Gap(8),
		}
		if !a.isHeadless {
			pillStyle = append(pillStyle,
				style.Enter(style.Y(enterY), style.Scale(0.94), style.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Opacity: true}),
			)
		}

		ui.Row().Style(holderStyle...).PassThrough(true).Children(func() {
			ui.Row().Key("app-toast-"+msg).Style(pillStyle...).Children(func() {
				ui.Box().Style(style.Width(18), style.Height(18), style.Radius(9), style.Background(badgeBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(badgeIcon).Style(style.Width(11), style.Height(11), style.TextColor(tint))
				})
				ui.Text(msg).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(fg), style.MaxLines(2))
			})
		})
	})
}
