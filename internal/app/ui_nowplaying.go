package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mybilibili/internal/lyrics"
	"mybilibili/internal/player"
)

func (a *App) renderNowPlaying(pal Palette) {
	ui.DynamicOn(func() bool {
		_ = a.playRev.Get()
		m := a.player.Snapshot().VideoMode
		return m == player.VideoTheater || m == player.VideoFullScreen
	}, func(stage bool) {
		if stage {
			a.renderVideoStage(pal)
			return
		}
		a.renderNowPlayingDeck(pal)
	})
}

func (a *App) renderNowPlayingDeck(pal Palette) {
	c := ui.Current()
	// 正在播放页恒为深色沉浸画布，统一使用深色高对比度强调色，避免浅色主题下高亮偏暗
	npPal := paletteFor(true)
	textMain := colorWhite
	textSub := s.RGBA(235, 238, 245, 0.78)
	textMuted := s.RGBA(220, 226, 238, 0.52)
	titleBar := c.TitleBar()

	type bgState struct {
		blur   *ui.Bitmap
		accent s.Color
	}
	bgInfo := ui.NewMemo(func() bgState {
		_ = a.playRev.Get()
		_ = a.coverRev.Get()
		snap := a.player.Snapshot()
		if snap.Track == nil {
			return bgState{accent: s.Hex("#282136")}
		}
		_, blur, accent := a.getCoverFull(snap.Track.CoverURL)
		return bgState{blur: blur, accent: accent}
	})

	ui.Box().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			topBg, baseBg := backdropGradientColors(bgInfo.Get().accent)
			return ui.GradientFill(ui.LinearGradient{
				From:  topBg,
				To:    baseBg,
				Angle: 180,
				Oklab: true,
			})
		}),
	).Children(func() {
		// 背景柔焦光晕与暗角统一放在独立的底层 Absolute 容器中，确保绝不遮挡前景控件
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).PassThrough(true).Children(func() {
			ui.DynamicOn(func() *ui.Bitmap {
				return bgInfo.Get().blur
			}, func(blurBmp *ui.Bitmap) {
				if blurBmp != nil {
					ui.Image(blurBmp).Fit(ui.Cover).Style(
						s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
						s.Opacity(0.22),
					).PassThrough(true)
				}
			})
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
				s.Dynamic(func() s.Attr {
					_, baseBg := backdropGradientColors(bgInfo.Get().accent)
					return ui.GradientFill(ui.LinearGradient{
						From:  baseBg.Alpha(0.08),
						To:    baseBg.Alpha(0.74),
						Angle: 180,
					})
				}),
			).PassThrough(true)
		})

		fgStyle := []s.Attr{s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)}
		if !a.isHeadless {
			fgStyle = append(fgStyle,
				s.Enter(s.Y(20), s.Scale(0.985), s.Opacity(0.6)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: vaulSheetSpring}, Pose: true, Opacity: true}),
			)
		}
		ui.Column().Key("desk-np-fg").Style(fgStyle...).Children(func() {
			// 顶栏（兼做窗口拖拽区，自动避让 macOS 红黄绿交通灯与 Windows/Linux 窗口按钮）
			ui.Row().Style(
				s.Width(s.Fill),
				s.Dynamic(func() s.Attr {
					tb := titleBar.Get()
					return s.Of(
						s.Height(max(float32(46), tb.Height)),
						s.Padding(0, max(float32(28), tb.Right+12), 0, max(float32(28), tb.Left+12)),
					)
				}),
				s.Justify(s.SpaceBetween), s.Align(s.Center),
			).DragWindow().Children(func() {
				type npHeadKey struct {
					trackKey  string
					quality   string
					videoMode player.VideoMode
					dlPct     int
					dlBusy    bool
					pinned    bool
					deskOn    bool
				}
				ui.DynamicOn(func() npHeadKey {
					_ = a.playRev.Get()
					_ = a.uiRev.Get()
					_ = a.dataRev.Get()
					snap := a.player.Snapshot()
					k := npHeadKey{
						quality:   snap.AudioQuality,
						videoMode: snap.VideoMode,
						deskOn:    a.deskCfg.Enabled,
					}
					if snap.Track != nil {
						k.trackKey = snap.Track.Key()
						k.dlPct, k.dlBusy = a.downloadPct(k.trackKey)
						k.pinned = a.cacheMgr != nil && a.cacheMgr.IsPinned(k.trackKey)
					}
					return k
				}, func(_ npHeadKey) {
					snap := a.player.Snapshot()

					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						iconButton(iconDown, 18, textMain, "收起播放页").Key("np-close").OnClick(func() {
							if snap.VideoMode != player.VideoOff {
								a.setVideoModeWithWindow(player.VideoOff)
							}
							a.nowPlayingOpen = false
							a.bumpUI()
						})
						if snap.Track != nil && snap.AudioQuality != "" {
							a.renderAudioQualityButton(npPal, snap, true)
						}
					})

					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						if snap.Track != nil {
							if pct, busy := a.downloadPct(snap.Track.Key()); busy {
								ui.Box().Style(s.Padding(3, 8), s.Radius(6), s.Background(colorWhite.Alpha(0.16))).Children(func() {
									ui.Textf("下载 %d%%", pct).Style(s.FontSize(11), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(textMain), s.NoWrap(true))
								})
							} else if a.cacheMgr != nil && a.cacheMgr.IsPinned(snap.Track.Key()) {
								iconButton(iconCheck, 16, npPal.Accent, "已离线下载").Key("np-dl-done").OnClick(func() {
									a.showToast("已离线下载，无网也可播放")
								})
							} else {
								iconButton(iconDownload, 16, textSub, "离线下载当前曲目").Key("np-dl").OnClick(func() {
									a.DownloadTrack(*snap.Track)
								})
							}

							if deskSupported {
								dkColor := textSub
								if a.deskCfg.Enabled {
									dkColor = npPal.Accent
								}
								iconButton(iconDesk, 16, dkColor, "桌面悬浮歌词").Key("np-desk").OnClick(func() {
									a.SetDeskEnabled(!a.deskCfg.Enabled)
								})
							}

							if snap.Track.TotalPages > 1 {
								glassPill(fmt.Sprintf("%dP 分集", snap.Track.TotalPages), "查看全部视频分 P", false).Key("np-pages").OnClick(func() {
									a.nowPlayingOpen = false
									a.OpenVideoDetail(snap.Track.BVID)
								})
							}

							glassPill("封面小窗", "在封面位置播放原视频", snap.VideoMode == player.VideoCover).Key("np-cover-vid").OnClick(func() {
								if snap.VideoMode == player.VideoCover {
									a.setVideoModeWithWindow(player.VideoOff)
								} else {
									a.setVideoModeWithWindow(player.VideoCover)
								}
							})
							glassPill("原视频 MV", "剧场模式看原视频 (M)", false).Key("np-mv").OnClick(func() {
								a.setVideoModeWithWindow(player.VideoTheater)
							})
						}
					})
				})
			})

			// 主体双栏：左封面（或封面位小窗视频）+ 播控，右自动居中滚动歌词 / 双源评论 / 待播队列
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Padding(14, 34, 24, 34), s.Gap(40), s.Align(s.Stretch)).Children(func() {
				// 左栏
				ui.Column().Style(s.Width(410), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(18)).Children(func() {
					// 封面位 / 内嵌小窗视频槽位
					type coverSlotKey struct {
						trackKey string
						coverURL string
						inCover  bool
					}
					ui.DynamicOn(func() coverSlotKey {
						_ = a.playRev.Get()
						snap := a.player.Snapshot()
						tk, cu := "", ""
						if snap.Track != nil {
							tk = snap.Track.Key()
							cu = snap.Track.CoverURL
						}
						return coverSlotKey{
							trackKey: tk,
							coverURL: cu,
							inCover:  snap.VideoMode == player.VideoCover,
						}
					}, func(k coverSlotKey) {
						covKey := "desk-np-cover-empty"
						if k.trackKey != "" {
							covKey = "desk-np-cover-" + k.trackKey
						}
						ui.Box().Key(covKey).Style(
							s.Width(360), s.Height(248), s.Radius(18), s.Overflow(s.Clip),
							s.Background(s.Hex("#14151a")),
							s.Shadow(s.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: 0, Color: s.RGBA(0, 0, 0, 0.50)}),
						).Children(func() {
							if k.inCover {
								ui.DynamicOn(func() player.VideoInstance {
									_ = a.playRev.Get()
									return a.player.VideoInstance()
								}, func(vp player.VideoInstance) {
									if vp != nil {
										vp.Render().Key("cover-video")
									}
								})
								ui.DynamicOn(func() int {
									_ = a.playRev.Get()
									snap := a.player.Snapshot()
									if a.player.VideoInstance() == nil || !snap.VideoReady {
										return 1
									}
									if snap.Loading || snap.Buffering {
										return 2
									}
									return 0
								}, func(ov int) {
									switch ov {
									case 1:
										ui.Box().Style(
											s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
											s.Background(s.Hex("#14151a")),
										).PassThrough(true).Children(func() {
											a.renderOpaqueCover(k.coverURL, 56, npPal.Accent)
											ui.Column().Style(
												s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
												s.Background(s.RGBA(0, 0, 0, 0.45)), s.Align(s.Center), s.Justify(s.Center),
											).Children(func() {
												ui.Text("正在同步原视频画面…").Style(s.FontSize(13), s.TextColor(textMain))
											})
										})
									case 2:
										ui.Column().Style(
											s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
											s.Background(s.RGBA(0, 0, 0, 0.45)), s.Align(s.Center), s.Justify(s.Center),
										).PassThrough(true).Children(func() {
											ui.Text("正在缓冲原视频…").Style(s.FontSize(13), s.TextColor(textMain))
										})
									}
								})
								ui.Row().Style(s.Position(s.Absolute), s.Right(10), s.Bottom(10), s.Gap(4)).Children(func() {
									iconButton(iconFullScreen, 15, textMain, "全屏看原视频").Key("np-cov-full").OnClick(func() {
										a.setVideoModeWithWindow(player.VideoFullScreen)
									})
									iconButton(iconClose, 15, textMain, "切回纯音频").Key("np-cov-off").OnClick(func() {
										a.setVideoModeWithWindow(player.VideoOff)
									})
								})
							} else {
								a.renderLiveCover(k.coverURL, 56, npPal.Accent)
							}
						})
					})

					// 曲目标题 + 喜欢按钮（仅曲目/状态/曲库变动时更新）
					type npTitleKey struct {
						trackKey string
						status   string
						liked    bool
					}
					ui.DynamicOn(func() npTitleKey {
						_ = a.playRev.Get()
						_ = a.dataRev.Get()
						snap := a.player.Snapshot()
						if snap.Track == nil {
							return npTitleKey{}
						}
						tk := snap.Track.Key()
						return npTitleKey{
							trackKey: tk,
							status:   snap.StatusText,
							liked:    a.store.IsFavorite(tk),
						}
					}, func(_ npTitleKey) {
						snap := a.player.Snapshot()
						if snap.Track == nil {
							return
						}
						tr := *snap.Track
						ui.Row().Style(s.Width(s.Fill), s.MaxWidth(360), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(tr.DisplayTitle()).Style(s.FontSize(20), s.FontWeight(800), s.TextColor(textMain), s.MaxLines(2))
								ui.Text(tr.Subtitle()).Style(s.FontSize(13), s.TextColor(textSub), s.SingleLine(true))
								if snap.StatusText != "" {
									ui.Text(snap.StatusText).Style(s.FontSize(12), s.TextColor(npPal.Accent), s.SingleLine(true))
								}
							})
							liked := a.store.IsFavorite(tr.Key())
							hIcon, hColor, hLabel := iconHeart, textSub, "喜欢"
							if liked {
								hIcon, hColor, hLabel = iconHeartFill, npPal.Accent, "取消喜欢"
							}
							iconButton(hIcon, 18, hColor, hLabel).Key("np-like").OnClick(func() {
								_, _ = a.store.ToggleFavorite(tr)
								a.bumpData()
							})
						})
					})

					// 自绘进度条（持久挂载，10Hz 播放仅重绘与更新时间文本）
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(360), s.Gap(6)).Children(func() {
						scrubber(
							&a.npScrub,
							a.playRev,
							func() time.Duration { return a.player.Snapshot().Position },
							func() time.Duration { return a.player.Snapshot().Duration },
							func() float64 { return a.player.Snapshot().Speed },
							func() bool { return a.player.Snapshot().Playing },
							colorWhite.Alpha(0.18),
							colorWhite.Alpha(0.92),
							16,
							func(target time.Duration) {
								if a.player.Snapshot().Track != nil {
									a.player.Seek(target)
								}
							},
						).Key("np-scrub").Style(s.Width(s.Fill))
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(func() string {
								_ = a.playRev.Get()
								return formatDuration(a.player.Snapshot().Position)
							}).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(textMuted), s.NoWrap(true))
							ui.Text(func() string {
								_ = a.playRev.Get()
								return formatDuration(a.player.Snapshot().Duration)
							}).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(textMuted), s.NoWrap(true))
						})
					})

					// 矢量播控按钮排
					type ctrlKey struct {
						playing bool
						loop    player.LoopMode
					}
					ui.DynamicOn(func() ctrlKey {
						_ = a.playRev.Get()
						snap := a.player.Snapshot()
						return ctrlKey{playing: snap.Playing, loop: snap.LoopMode}
					}, func(k ctrlKey) {
						ui.Row().Style(s.Align(s.Center), s.Gap(14)).Children(func() {
							shColor := textMuted
							if k.loop == player.LoopShuffle {
								shColor = pal.Accent
							}
							iconButton(iconShuffle, 17, shColor, "切换播放模式").Key("np-shuffle").OnClick(func() {
								a.player.CycleLoopMode()
							})
							iconButton(iconPrev, 22, textMain, "上一首").Key("np-prev").OnClick(func() {
								a.player.Previous()
							})
							deskHeroPlayButton(k.playing).Key("np-play").OnClick(func() {
								a.player.TogglePlayPause()
							})
							iconButton(iconNext, 22, textMain, "下一首").Key("np-next").OnClick(func() {
								a.player.Next()
							})
							repIcon, repColor := iconRepeat, textMuted
							if k.loop == player.LoopOne {
								repIcon, repColor = iconRepeat1, pal.Accent
							} else if k.loop == player.LoopList {
								repColor = textSub
							}
							iconButton(repIcon, 17, repColor, k.loop.Label()).Key("np-repeat").OnClick(func() {
								a.player.CycleLoopMode()
							})
						})
					})
				})

				// 右栏：自动居中滚动歌词 / 双源评论 / 待播队列
				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.DynamicOn(func() [2]int {
							_ = a.uiRev.Get()
							_ = a.playRev.Get()
							return [2]int{a.nowPlayingTab, len(a.player.Snapshot().Queue)}
						}, func(st [2]int) {
							deskSpringSegmented(
								"np-right-tab",
								[]string{"歌词", "评论", fmt.Sprintf("队列 (%d)", st[1])},
								st[0],
								npPal,
								true,
								func(idx int) {
									a.nowPlayingTab = idx
									a.bumpUI()
								},
								"显示滚动歌词",
								"显示网易云热评与 B 站评论",
								"显示待播队列",
							).Style(s.Width(264))
						})

						ui.Dynamic(func() {
							_ = a.uiRev.Get()
							_ = a.dataRev.Get()
							_ = a.playRev.Get()
							snap := a.player.Snapshot()
							if a.nowPlayingTab != 0 || snap.Track == nil {
								return
							}
							tr := *snap.Track
							a.dataMu.RLock()
							off := a.lyricOffset
							a.dataMu.RUnlock()
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								glassPill("-0.5s", "歌词提前 0.5 秒 ([)", false).Key("lrc-off-minus").OnClick(func() {
									a.AdjustLyricOffset(-0.5)
								})
								ui.Textf("%+.1fs", off).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(textMuted), s.NoWrap(true))
								glassPill("+0.5s", "歌词延后 0.5 秒 (])", false).Key("lrc-off-plus").OnClick(func() {
									a.AdjustLyricOffset(0.5)
								})
								glassPill("B站字幕", "切换为 B 站原视频自带字幕", false).Key("lrc-bili-sub").OnClick(func() {
									a.SwitchToBilibiliSubtitle()
								})
								glassPill("手搜歌词", "手动搜索并更换歌词", false).Key("lrc-manual").OnClick(func() {
									a.OpenLyricSearchModal(tr)
								})
							})
						})
					})

					ui.DynamicOn(func() int {
						_ = a.uiRev.Get()
						return a.nowPlayingTab
					}, func(tab int) {
						switch tab {
						case 0:
							a.renderLyricsPanel(npPal, textMain, textSub, textMuted)
						case 1:
							a.renderDesktopCommentsPanel(npPal, textMain, textSub, textMuted)
						default:
							a.renderNowPlayingQueue(npPal, textMain, textMuted)
						}
					})
				})
			})
		})
	})
}

func (a *App) renderLyricsPanel(pal Palette, textMain, textSub, textMuted s.Color) {
	type lrcKey struct {
		trackKey string
		loading  bool
		doc      *lyrics.Document
		offset   float64
	}
	ui.DynamicOn(func() lrcKey {
		_ = a.dataRev.Get()
		_ = a.playRev.Get()
		snap := a.player.Snapshot()
		tk := ""
		if snap.Track != nil {
			tk = snap.Track.Key()
		}
		a.dataMu.RLock()
		loading := a.lyricLoading
		doc := a.lyricDoc
		offset := a.lyricOffset
		a.dataMu.RUnlock()
		return lrcKey{trackKey: tk, loading: loading, doc: doc, offset: offset}
	}, func(k lrcKey) {
		if k.trackKey != "" && k.trackKey != a.lastScrolledKey {
			a.lastScrolledKey = k.trackKey
			a.lastScrolledLine = -2
			a.lyricScroll.ScrollTo(0, 0)
		}

		if k.loading {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Text("正在从网易云音乐、LRCLIB 与 B 站字幕匹配同步歌词…").Style(s.FontSize(14), s.TextColor(textSub))
			})
			return
		}
		if k.doc == nil || len(k.doc.Lines) == 0 {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text("暂未自动匹配到滚动歌词").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(textMain))
				ui.Text("可以点击右上角「手搜歌词」精确匹配，或直接切看原视频画面里的内嵌歌词").Style(s.FontSize(13), s.TextColor(textMuted))
				if k.trackKey != "" {
					ui.PrimaryButton("切看原视频画面").Key("lrc-empty-mv").OnClick(func() {
						a.setVideoModeWithWindow(player.VideoTheater)
					})
				}
			})
			return
		}

		doc := k.doc
		offset := k.offset
		activeLine := ui.NewMemo(func() int {
			_ = a.playRev.Get()
			return lyrics.ActiveIndex(doc.Lines, a.player.Snapshot().Position, offset)
		})
		ui.Watch(activeLine.Get, func(active, _ int) {
			if active < 0 || active == a.lastScrolledLine {
				return
			}
			a.lastScrolledLine = active
			y := float32(120)
			for i := 0; i < active && i < len(doc.Lines); i++ {
				if doc.Lines[i].Trans != "" {
					y += 74
				} else {
					y += 52
				}
			}
			targetY := max(float32(0), y-180)
			a.lyricScroll.ScrollTo(0, targetY, ui.Smooth)
		})

		ui.Textf("歌词来源：%s · 点击任意一句可跳转进度", doc.Source).Style(s.FontSize(11), s.TextColor(textMuted))

		ui.ScrollView().Key("np-lyrics-scroll").Style(s.Grow(1), s.Width(s.Fill)).TrackScroll(a.lyricScroll).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				// 顶部留白，使开头几句也能自然居中
				ui.Box().Style(s.Height(110))

				for i, ln := range doc.Lines {
					idx := i
					line := ln
					ui.Column().Key(fmt.Sprintf("lrc-ln-%d", idx)).Style(
						s.Width(s.Fill), s.Padding(10, 14), s.Radius(12), s.Gap(4), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(colorWhite.Alpha(0.05))),
						s.Dynamic(func() s.Attr {
							if activeLine.Get() == idx {
								return s.Background(colorWhite.Alpha(0.09))
							}
							return s.Background(s.Transparent)
						}),
					).OnClick(func() {
						target := line.Time - time.Duration(offset*float64(time.Second))
						if target < 0 {
							target = 0
						}
						a.player.Seek(target)
					}).Children(func() {
						ui.Text(line.Text).Style(s.Dynamic(func() s.Attr {
							if activeLine.Get() == idx {
								return s.Of(s.FontSize(24), s.FontWeight(800), s.TextColor(textMain))
							}
							return s.Of(s.FontSize(18), s.FontWeight(600), s.TextColor(textSub.Alpha(0.45)))
						}))
						if line.Trans != "" {
							ui.Text(line.Trans).Style(s.FontSize(14), s.TextColor(func() s.Color {
								if activeLine.Get() == idx {
									return textSub
								}
								return textMuted
							}))
						}
					})
				}

				// 底部留白，使结尾几句也能居中显示
				ui.Box().Style(s.Height(220))
			})
		})
	})
}

func (a *App) renderNowPlayingQueue(pal Palette, textMain, textMuted s.Color) {
	type queueKey struct {
		n     int
		index int
		cur   string
	}
	ui.DynamicOn(func() queueKey {
		_ = a.playRev.Get()
		snap := a.player.Snapshot()
		cur := ""
		if snap.Track != nil {
			cur = snap.Track.Key()
		}
		return queueKey{n: len(snap.Queue), index: snap.QueueIndex, cur: cur}
	}, func(_ queueKey) {
		snap := a.player.Snapshot()
		if len(snap.Queue) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(0, 2, 6, 2)).Children(func() {
				glassPill("清空队列", "清空待播队列", false).Key("np-q-clear").OnClick(func() {
					a.player.ClearQueue()
				})
			})
		}
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for i, tr := range snap.Queue {
					idx := i
					active := idx == snap.QueueIndex
					bg := colorWhite.Alpha(0.04)
					fg := textMain
					hover := s.Hover(s.Background(colorWhite.Alpha(0.08)))
					if active {
						bg = pal.Accent.Alpha(0.20)
						fg = pal.AccentHover
						hover = s.Of()
					}
					ui.Row().Key(fmt.Sprintf("np-q-%d-%s", idx, tr.Key())).Style(
						s.Width(s.Fill), s.Padding(10, 12), s.Radius(8), s.Background(bg),
						s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12), s.Cursor(s.CursorPointer),
						hover,
					).OnClick(func() {
						a.player.PlayAt(idx)
					}).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(tr.DisplayTitle()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(fg), s.SingleLine(true))
							ui.Text(tr.Subtitle()).Style(s.FontSize(12), s.TextColor(textMuted), s.SingleLine(true))
						})
						ui.Text(formatSeconds(tr.Duration)).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(textMuted), s.NoWrap(true))
					})
				}
			})
		})
	})
}

// renderVideoStage 沉浸视频剧场 / 全屏模式：
// 原生 GPU 硬解铺底 + 鼠标静置 3 秒自动淡出上下播控栏并隐藏指针 + 底部居中同步歌词。
func (a *App) renderVideoStage(pal Palette) {
	c := ui.Current()
	textMain := colorWhite
	textSub := s.RGBA(235, 238, 245, 0.78)
	titleBar := c.TitleBar()

	const idleTimeout = 3 * time.Second
	idleSig := ui.NewSignal(false)
	var cancelIdle func()
	resetIdle := func() {
		a.mvLastPointerMove = time.Now()
		idleSig.Set(false)
		if cancelIdle != nil {
			cancelIdle()
		}
		cancelIdle = c.After(idleTimeout, func() {
			idleSig.Set(true)
		})
	}
	resetIdle()
	ui.OnCleanup(func() {
		if cancelIdle != nil {
			cancelIdle()
		}
	})

	controlsVisible := ui.NewMemo(func() bool {
		_ = a.playRev.Get()
		snap := a.player.Snapshot()
		return !snap.Playing || snap.Loading || snap.Buffering || a.npScrub.active || !idleSig.Get()
	})
	ctrlAlpha := ui.AnimateTo(func() float32 {
		if controlsVisible.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 220 * time.Millisecond})
	lyricBottom := ui.AnimateTo(func() float32 {
		if controlsVisible.Get() {
			return 104
		}
		return 34
	}, ui.Smooth)
	curtainAlpha := ui.AnimateTo(func() float32 {
		_ = a.playRev.Get()
		snap := a.player.Snapshot()
		if a.player.VideoInstance() == nil || !snap.VideoReady {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 160 * time.Millisecond})

	stage := ui.Box().Key("mv-stage").Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#050608")),
		s.Dynamic(func() s.Attr {
			if !controlsVisible.Get() {
				return s.Cursor(s.CursorNone)
			}
			return s.Cursor(s.CursorDefault)
		}),
	).OnPointerMove(func(_, _ float32) {
		resetIdle()
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			resetIdle()
		}
	})

	stage.Children(func() {
		// 底层：原生 GPU 硬件解码视频（按视频实例持久挂载，避免 10Hz 闪烁）
		ui.DynamicOn(func() player.VideoInstance {
			_ = a.playRev.Get()
			return a.player.VideoInstance()
		}, func(vp player.VideoInstance) {
			if vp == nil {
				return
			}
			vp.Render().Key("stage-video").OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
					if a.player.Snapshot().VideoMode == player.VideoFullScreen {
						a.setVideoModeWithWindow(player.VideoTheater)
					} else {
						a.setVideoModeWithWindow(player.VideoFullScreen)
					}
				}
			})
		})

		// 首帧定位暗幕遮罩
		ui.Column().Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(s.Hex("#050608")),
			s.Align(s.Center), s.Justify(s.Center),
			ui.LiveOpacity(curtainAlpha),
		).PassThrough(true).Children(func() {
			ui.Box().Style(s.Padding(10, 18), s.Radius(12), s.Background(s.RGBA(255, 255, 255, 0.08))).Children(func() {
				ui.Text(func() string {
					_ = a.playRev.Get()
					if msg := a.player.Snapshot().StatusText; msg != "" {
						return msg
					}
					return "正在加载原视频画面…"
				}).Style(s.FontSize(14), s.TextColor(textMain))
			})
		})

		// 缓冲指示（首帧已就绪但缓冲中时显示）
		ui.Show(func() bool {
			_ = a.playRev.Get()
			snap := a.player.Snapshot()
			return a.player.VideoInstance() != nil && snap.VideoReady && (snap.Loading || snap.Buffering)
		}, func() {
			ui.Column().Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
				s.Align(s.Center), s.Justify(s.Center),
			).PassThrough(true).Children(func() {
				ui.Box().Style(s.Padding(10, 18), s.Radius(12), s.Background(s.RGBA(0, 0, 0, 0.65))).Children(func() {
					ui.Text("正在缓冲原视频…").Style(s.FontSize(14), s.TextColor(textMain))
				})
			})
		})

		// 顶部半透明渐变栏：返回、歌名、模式切换、歌词偏移（静置 3 秒淡出，避让 macOS 红黄绿交通灯）
		ui.Row().Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
			s.Dynamic(func() s.Attr {
				tb := titleBar.Get()
				return s.Of(
					s.Height(max(float32(62), tb.Height+18)),
					s.Padding(10, max(float32(24), tb.Right+12), 10, max(float32(24), tb.Left+12)),
				)
			}),
			s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12),
			ui.GradientFill(ui.LinearGradient{
				From:  s.RGBA(0, 0, 0, 0.78),
				To:    s.RGBA(0, 0, 0, 0),
				Angle: 180,
			}),
			ui.LiveOpacity(ctrlAlpha),
		).PassThrough(func() bool { return !controlsVisible.Get() }).DragWindow().Children(func() {
			ui.Dynamic(func() {
				_ = a.playRev.Get()
				_ = a.uiRev.Get()
				snap := a.player.Snapshot()

				ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
					iconButton(iconDown, 18, textMain, "收起播放页").Key("mv-close").OnClick(func() {
						a.setVideoModeWithWindow(player.VideoOff)
						a.nowPlayingOpen = false
						a.bumpUI()
					})
					if snap.Track != nil {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(snap.Track.DisplayTitle()).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(textMain), s.SingleLine(true))
							sub := snap.Track.Subtitle()
							if snap.VideoQuality != "" {
								sub = fmt.Sprintf("%s · %s", sub, snap.VideoQuality)
							}
							ui.Text(sub).Style(s.FontSize(11.5), s.TextColor(textSub), s.SingleLine(true))
						})
					}
				})

				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					if a.mvLyricsVisible {
						iconButton(iconBack, 15, textSub, "歌词提前 0.5 秒").Key("mv-lrc-minus").OnClick(func() {
							a.AdjustLyricOffset(-0.5)
						})
						iconButton(iconForward, 15, textSub, "歌词延后 0.5 秒").Key("mv-lrc-plus").OnClick(func() {
							a.AdjustLyricOffset(0.5)
						})
					}
					pillBadge("歌词", "显示 / 隐藏 MV 叠加歌词 (L)", a.mvLyricsVisible, textMain, colorInk).Key("mv-lrc-toggle").OnClick(func() {
						a.SetMVLyricsVisible(!a.mvLyricsVisible)
					})
					iconButton(iconMiniWin, 16, textMain, "封面小窗模式").Key("mv-cover-mode").OnClick(func() {
						a.setVideoModeWithWindow(player.VideoCover)
					})
					if snap.VideoMode == player.VideoFullScreen {
						iconButton(iconExitFull, 16, textMain, "退出全屏").Key("mv-exit-full").OnClick(func() {
							a.setVideoModeWithWindow(player.VideoTheater)
						})
					} else {
						iconButton(iconFullScreen, 16, textMain, "沉浸全屏").Key("mv-enter-full").OnClick(func() {
							a.setVideoModeWithWindow(player.VideoFullScreen)
						})
					}
					pillBadge("纯音频", "切回纯音频 (M)", false, textMain, colorInk).Key("mv-audio-only").OnClick(func() {
						a.setVideoModeWithWindow(player.VideoOff)
					})
				})
			})
		})

		// 视频下方居中叠加当前正在唱的同步歌词
		type mvLyricLine struct {
			text  string
			trans string
		}
		ui.DynamicOn(func() mvLyricLine {
			_ = a.uiRev.Get()
			_ = a.dataRev.Get()
			_ = a.playRev.Get()
			if !a.mvLyricsVisible {
				return mvLyricLine{}
			}
			a.dataMu.RLock()
			doc := a.lyricDoc
			offset := a.lyricOffset
			a.dataMu.RUnlock()
			if doc == nil || len(doc.Lines) == 0 {
				return mvLyricLine{}
			}
			if idx := lyrics.ActiveIndex(doc.Lines, a.player.Snapshot().Position, offset); idx >= 0 {
				ln := doc.Lines[idx]
				return mvLyricLine{text: ln.Text, trans: ln.Trans}
			}
			return mvLyricLine{}
		}, func(ln mvLyricLine) {
			if ln.text == "" {
				return
			}
			ui.Column().Style(
				s.Position(s.Absolute), s.Left(48), s.Right(48),
				s.Bottom(func() s.Length { return s.Px(lyricBottom.Get()) }),
				s.Align(s.Center),
			).PassThrough(true).Children(func() {
				ui.Column().Style(s.Padding(8, 18), s.Radius(12), s.Background(s.RGBA(0, 0, 0, 0.58)), s.Align(s.Center), s.Gap(3)).Children(func() {
					ui.Text(ln.text).Style(s.FontSize(18), s.FontWeight(700), s.TextColor(textMain), s.TextAlign(s.Center))
					if ln.trans != "" {
						ui.Text(ln.trans).Style(s.FontSize(13), s.TextColor(textSub), s.TextAlign(s.Center))
					}
				})
			})
		})

		// 底部半透明渐变播控条（静置 3 秒淡出）
		ui.Column().Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
			s.Padding(16, 28, 18, 28), s.Gap(8),
			ui.GradientFill(ui.LinearGradient{
				From:  s.RGBA(0, 0, 0, 0),
				To:    s.RGBA(0, 0, 0, 0.84),
				Angle: 180,
			}),
			ui.LiveOpacity(ctrlAlpha),
		).PassThrough(func() bool { return !controlsVisible.Get() }).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(func() string {
					_ = a.playRev.Get()
					return formatDuration(a.player.Snapshot().Position)
				}).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(textSub), s.Width(58), s.NoWrap(true), s.TextAlign(s.End))
				scrubber(
					&a.npScrub,
					a.playRev,
					func() time.Duration { return a.player.Snapshot().Position },
					func() time.Duration { return a.player.Snapshot().Duration },
					func() float64 { return a.player.Snapshot().Speed },
					func() bool { return a.player.Snapshot().Playing },
					colorWhite.Alpha(0.24),
					colorWhite.Alpha(0.95),
					16,
					func(target time.Duration) {
						if a.player.Snapshot().Track != nil {
							a.player.Seek(target)
						}
					},
				).Key("mv-scrub").Style(s.Grow(1))
				ui.Text(func() string {
					_ = a.playRev.Get()
					return formatDuration(a.player.Snapshot().Duration)
				}).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(textSub), s.Width(58), s.NoWrap(true))
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.DynamicOn(func() bool {
					_ = a.playRev.Get()
					return a.player.Snapshot().Playing
				}, func(playing bool) {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						iconButton(iconPrev, 18, textMain, "上一首").Key("mv-prev").OnClick(func() {
							a.player.Previous()
						})
						playButton(playing, 22, textMain).Key("mv-play").OnClick(func() {
							a.player.TogglePlayPause()
						})
						iconButton(iconNext, 18, textMain, "下一首").Key("mv-next").OnClick(func() {
							a.player.Next()
						})
					})
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.DynamicOn(func() *ui.SVG {
						_ = a.playRev.Get()
						snap := a.player.Snapshot()
						return volumeIcon(snap.Volume, snap.Muted)
					}, func(ic *ui.SVG) {
						iconButton(ic, 16, textMain, "静音").Key("mv-mute").OnClick(func() {
							a.player.ToggleMute()
						})
					})
					ui.Slider(a.volumeSig, 0, 1).Key("vid-vol").Style(s.Width(104)).Label("音量").OnChange(func() {
						v := a.volumeSig.Peek()
						a.player.SetVolume(v)
						_ = a.store.SetVolume(v)
					})
				})
			})
		})
	})
}
