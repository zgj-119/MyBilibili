package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mybilibili/internal/bilibili"
	"mybilibili/internal/player"
)

type playIndicator struct {
	bvid    string
	cid     int64
	playing bool
}

func (a *App) currentPlayIndicator() *ui.Memo[playIndicator] {
	return ui.NewMemo(func() playIndicator {
		_ = a.playRev.Get()
		snap := a.player.Snapshot()
		if snap.Track == nil {
			return playIndicator{}
		}
		return playIndicator{
			bvid:    snap.Track.BVID,
			cid:     snap.Track.CID,
			playing: snap.Playing,
		}
	})
}

func (p playIndicator) matches(item bilibili.Track) bool {
	if p.bvid == "" || item.BVID == "" || p.bvid != item.BVID {
		return false
	}
	if p.cid > 0 && item.CID > 0 {
		return p.cid == item.CID
	}
	if item.CID <= 0 {
		return true
	}
	return item.Page <= 1
}

// isCurrentTrack 判断列表条目是否对应当前正在播放的曲目。
// 搜索结果、B 站收藏夹与合集接口不返回 CID（条目 CID == 0），播放器开播后会解析出真实 CID，
// 因此当条目尚未携带 CID 时按 BVID 匹配；双方都有 CID 时严格按 (BVID, CID) 匹配避免多 P 误高亮。
func isCurrentTrack(current *bilibili.Track, item bilibili.Track) bool {
	if current == nil {
		return false
	}
	return (playIndicator{bvid: current.BVID, cid: current.CID}).matches(item)
}

func (a *App) renderMainContent(pal Palette) {
	c := ui.Current()
	titleBar := c.TitleBar()

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 顶部全宽窗口拖拽区，支持双击缩放窗口
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(func() s.Length {
				return s.Px(min(float32(38), max(float32(30), titleBar.Get().Bottom)))
			}),
			s.NoShrink(true), s.Background(pal.Canvas),
		).DragWindow()

		type pageKey struct {
			page PageID
			pl   string
		}
		ui.DynamicOn(func() pageKey {
			_ = a.uiRev.Get()
			pl := ""
			if a.page == PagePlaylist {
				pl = a.selectedPlaylist
			}
			return pageKey{page: a.page, pl: pl}
		}, func(pk pageKey) {
			scrollKey := "main-scroll-" + string(pk.page)
			if pk.pl != "" {
				scrollKey += "-" + pk.pl
			}
			ui.ScrollView().Key(scrollKey).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(6, 28, 36, 28), s.Gap(20)).Children(func() {
					switch pk.page {
					case PageDiscover:
						a.renderDiscoverPage(pal)
					case PageSearch:
						a.renderSearchPage(pal)
					case PageFavorites:
						ui.Dynamic(func() {
							_ = a.dataRev.Get()
							a.renderTrackCollectionPage(pal, "我喜欢的音乐", "所有点亮红心的歌曲都保存在这里", a.store.Favorites(), "")
						})
					case PageBiliFolders:
						a.renderBiliFoldersPage(pal)
					case PageDownloads:
						a.renderDownloadsPage(pal)
					case PagePlaylist:
						a.renderLocalPlaylistPage(pal, pk.pl)
					case PageHistory:
						ui.Dynamic(func() {
							_ = a.dataRev.Get()
							a.renderTrackCollectionPage(pal, "最近播放", "自动记录最近听过的 100 首曲目", a.store.History(), "")
						})
					case PageVideoDetail:
						a.renderVideoDetailPage(pal)
					case PageSettings:
						a.renderSettingsPage(pal)
					}
				})
			})
		})
	})
}

func (a *App) renderDiscoverPage(pal Palette) {
	winSize := ui.Current().Size()
	curPlay := a.currentPlayIndicator()

	// 顶部标题与推流频道切换条（随 dataRev / uiRev 刷新）
	ui.Dynamic(func() {
		_ = a.dataRev.Get()
		_ = a.uiRev.Get()
		a.dataMu.RLock()
		tab := a.discoverTab
		tracks := append([]bilibili.Track(nil), a.discoverTracks...)
		personalized := a.discoverPersonalized
		user := a.user
		a.dataMu.RUnlock()

		subtitle := "听几首歌、收藏或登录 B 站，首页「为你推荐」将实时适应你的口味"
		switch tab {
		case DiscoverForYou:
			if personalized {
				subtitle = "结合你的听歌、收藏、搜索与 B 站画像实时生成的个性化推荐流"
			}
		case DiscoverFollowing:
			if user != nil {
				subtitle = "已关注 UP 主的最新投稿视频 · " + user.Name
			} else {
				subtitle = "登录 B 站即可同步查看关注 UP 主的最新视频动态"
			}
		case DiscoverTrending:
			subtitle = "B 站音乐区全站热门歌曲、翻唱与现场，点击即可听歌或随时切看原视频"
		}

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text("发现音乐").Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.3), s.TextColor(pal.Text))
				ui.Text(subtitle).Style(s.FontSize(13), s.TextColor(pal.TextMuted))
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				if len(tracks) > 0 {
					ui.PrimaryButton("播放全部").Key("disc-play-all").OnClick(func() {
						a.player.PlayQueue(tracks, 0)
					})
				}
				if tab == DiscoverForYou {
					ui.Button("换一换").Key("disc-swap-top").OnClick(func() {
						go a.LoadDiscover()
					})
				}
				iconButton(iconRefresh, 16, pal.TextSecondary, "刷新推荐").Key("disc-refresh").OnClick(func() {
					go a.LoadDiscover()
				})
			})
		})

		// 推流频道切换条：为你推荐 / 关注更新 / 音乐热门
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			for _, opt := range discoverTabOptions {
				o := opt
				deskChip(o.label, tab == o.tab, pal).Key(fmt.Sprintf("disc-tab-%d", o.tab)).OnClick(func() {
					a.SetDiscoverTab(o.tab)
				})
			}
		})
	})

	// 直达栏（持久挂载在 ui.Dynamic 外，刷新推荐不丢输入焦点）
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		submitDirect := func() {
			q := a.directLinkInput.Peek()
			a.directLinkInput.Set("")
			a.RunSearch(q)
		}
		ui.SearchField(a.directLinkInput).
			Placeholder("粘贴 B 站视频链接 / BV / b23.tv 短链，或直接输入歌名与 UP 主搜索…").
			OnSubmit(submitDirect).
			Key("direct-bv").Style(s.Grow(1))
		ui.PrimaryButton("直达 / 搜索").Key("direct-bv-go").OnClick(submitDirect)
	})

	// 卡片网格与底部换一换/加载更多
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
			ui.Row().Style(s.Width(s.Fill), s.Padding(24, 16), s.Radius(14), s.Background(pal.Card), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text("登录后查看关注 UP 主最新投稿").Style(s.FontSize(15), s.FontWeight(700), s.TextColor(pal.Text))
					ui.Text("支持扫码或粘贴 Cookie 登录，同时解锁 B 站个性化首页推流").Style(s.FontSize(12.5), s.TextColor(pal.TextMuted))
				})
				ui.PrimaryButton("登录 B 站").Key("desk-disc-login").OnClick(func() {
					a.OpenLoginModal()
				})
			})
			return
		}
		if loading && len(tracks) == 0 {
			ui.Text("正在加载推荐内容…").Style(s.FontSize(14), s.TextColor(pal.TextMuted))
			return
		}
		if errMsg != "" && len(tracks) == 0 {
			ui.Text(errMsg).Style(s.FontSize(14), s.TextColor(pal.Danger))
			return
		}

		ui.Box().Style(
			s.Width(s.Fill), s.Gap(16),
			s.Dynamic(func() s.Attr {
				cols := 4
				if w := winSize.Get().Width; w > 0 {
					switch {
					case w < 1050:
						cols = 3
					case w >= 1480:
						cols = 5
					}
				}
				return s.Columns(s.Repeat(cols, s.Fr(1)))
			}),
		).Children(func() {
			for i, tr := range tracks {
				a.renderTrackCard(pal, curPlay, tr, i, tab == DiscoverForYou)
			}
		})

		if tab == DiscoverForYou || (tab == DiscoverFollowing && hasMore) {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(10), s.Padding(10, 0, 0, 0)).Children(func() {
				if tab == DiscoverForYou {
					ui.Button("换一换").Key("desk-disc-swap").OnClick(func() {
						go a.LoadDiscover()
					})
				}
				if hasMore {
					lbl := "加载更多"
					if loadingMore {
						lbl = "正在加载…"
					}
					ui.PrimaryButton(lbl).Key("desk-disc-more").OnClick(func() {
						a.LoadMoreDiscover()
					})
				}
			})
		}
	})
}

// renderTrackIndexCell 渲染桌面端曲目列表左侧序号列：当前曲目以强调色声波图标替代序号，一目了然。
func renderTrackIndexCell(idx int, isCurrent, playing bool, pal Palette) {
	if isCurrent {
		icColor := pal.Accent
		lbl := "正在播放"
		if !playing {
			icColor = pal.Accent.Alpha(0.55)
			lbl = "当前已暂停"
		}
		ui.Row().Style(s.Width(32), s.Align(s.Center), s.Justify(s.End)).Label(lbl).Children(func() {
			ui.Icon(iconEqualizer).Style(s.Width(14), s.Height(14), s.TextColor(icColor))
		})
		return
	}
	ui.Textf("%d", idx+1).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(pal.TextMuted), s.Width(32), s.NoWrap(true), s.TextAlign(s.End))
}

func (a *App) renderTrackCard(pal Palette, curPlay *ui.Memo[playIndicator], tr bilibili.Track, idx int, allowDislike bool) {
	hovered := ui.NewSignal(false)
	isCur := ui.NewMemo(func() bool { return curPlay.Get().matches(tr) })
	playOp := ui.AnimateTo(func() float32 {
		if hovered.Get() || isCur.Get() {
			return 1
		}
		return 0
	}, ui.Snappy)

	cardStyle := []s.Attr{
		s.Width(s.Fill), s.MinWidth(0), s.Padding(10), s.Gap(8), s.Cursor(s.CursorPointer),
		deskCardAttr(pal, 14),
		s.Hover(s.Background(pal.CardHover)),
		s.Dynamic(func() s.Attr {
			if isCur.Get() {
				return s.Of(s.BorderWidth(1.5), s.BorderColor(pal.Accent))
			}
			return s.Of()
		}),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 130 * time.Millisecond}, Colors: true, Pose: true}),
	}
	if !a.isHeadless {
		cardStyle = append(cardStyle, s.Pressed(s.Scale(0.98)))
	}

	ui.Column().Key(fmt.Sprintf("card-%d-%s", idx, tr.Key())).Style(cardStyle...).
		OnHover(func(in bool) { hovered.Set(in) }).
		OnClick(func() { a.player.PlaySingle(tr) }).
		Children(func() {
			ui.Box().Key(fmt.Sprintf("card-cov-%d-%s", idx, tr.Key())).Style(
				s.Width(s.Fill), s.Height(124), s.Radius(10), s.Overflow(s.Clip), s.Background(pal.SurfaceRaised),
			).Children(func() {
				a.renderLiveCover(tr.CoverURL, 26, pal.TextMuted)
				if src := strings.TrimSpace(tr.Source); src != "" && src != "音乐热门" {
					ui.Box().Style(s.Position(s.Absolute), s.Left(6), s.Top(6), s.Padding(2, 6), s.Radius(5), s.Background(s.Hex("#000000").Alpha(0.64))).PassThrough(true).Children(func() {
						ui.Text(src).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(colorWhite), s.SingleLine(true), s.MaxWidth(116))
					})
				}
				if allowDislike {
					ui.Show(func() bool { return a.isHeadless || hovered.Get() }, func() {
						ui.ButtonBase().Key(fmt.Sprintf("card-dis-%d-%s", idx, tr.Key())).Style(
							s.Position(s.Absolute), s.Right(6), s.Top(6), s.Width(24), s.Height(24), s.Radius(12),
							s.Background(s.Hex("#000000").Alpha(0.64)), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
						).FocusRing(false).Label("不感兴趣 "+tr.DisplayTitle()).Tooltip("不感兴趣").OnClick(func() {
							a.DislikeDiscoverTrack(tr)
						}).Children(func() {
							ui.Icon(iconClose).Style(s.Width(11), s.Height(11), s.TextColor(colorWhite))
						})
					})
				}
				ui.Box().Style(s.Position(s.Absolute), s.Right(6), s.Bottom(6), s.Padding(2, 6), s.Radius(5), s.Background(s.Hex("#000000").Alpha(0.70))).PassThrough(true).Children(func() {
					ui.Text(formatSeconds(tr.Duration)).Style(s.FontSize(10), s.FontFeatures("tnum"), s.TextColor(colorWhite), s.NoWrap(true))
				})
				// 悬停或正在播放时浮现轻盈圆角播放指示钮
				ui.Box().Style(
					s.Position(s.Absolute), s.Left(8), s.Bottom(8), s.Width(32), s.Height(32), s.Radius(16),
					s.Background(pal.Accent),
					s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 12, Color: s.RGBA(0, 0, 0, 0.34)}),
					s.Align(s.Center), s.Justify(s.Center),
					ui.LiveOpacity(playOp),
				).PassThrough(true).Children(func() {
					ui.DynamicOn(func() bool {
						st := curPlay.Get()
						return st.matches(tr) && st.playing
					}, func(playing bool) {
						ic := iconPlay
						if playing {
							ic = iconPause
						}
						ui.Icon(ic).Style(s.Width(14), s.Height(14), s.TextColor(colorWhite))
					})
				})
			})

			ui.Text(tr.DisplayTitle()).Style(
				s.FontSize(13), s.FontWeight(600), s.MaxLines(2), s.Height(36),
				s.TextColor(func() s.Color {
					if isCur.Get() {
						return pal.Accent
					}
					return pal.Text
				}),
			)
			ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(tr.Artist).Style(s.FontSize(11.5), s.TextColor(pal.TextMuted), s.SingleLine(true), s.Grow(1))
				if tr.TotalPages > 1 {
					pillBadge(fmt.Sprintf("%dP", tr.TotalPages), "查看全部视频分 P", false, pal.TextSecondary, pal.Canvas).Key(fmt.Sprintf("card-p-%d-%s", idx, tr.Key())).OnClick(func() {
						a.OpenVideoDetail(tr.BVID)
					})
				}
			})
		})
}

func (a *App) renderSearchPage(pal Palette) {
	ui.Text("搜索").Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.3), s.TextColor(pal.Text))

	// 搜索输入框持久挂载在 ui.Dynamic 外，加载结果/切排序不丢焦点
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.SearchField(a.searchInput).
			Placeholder("搜歌名、UP主、现场 Live，或粘贴 BV / b23.tv 链接…").
			OnSubmit(func() { a.RunSearch(a.searchInput.Peek()) }).
			Key("main-search").Style(s.Grow(1))
		ui.PrimaryButton("搜索").Key("main-search-go").OnClick(func() {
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

		// 排序切换栏（短链解析 loading 期间不展示）
		if activeKeyword != "" || len(results) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				for _, opt := range searchOrderOptions {
					o := opt
					deskChip(o.label, order == o.order, pal).Key("desk-sord-"+string(o.order)).OnClick(func() {
						a.SetSearchOrder(o.order)
					})
				}
			})
		}

		// 本地最近搜索历史
		if searchHist := a.store.SearchHistory(); len(searchHist) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text("最近搜索").Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.TextMuted))
					ui.ButtonBase().Key("desk-shist-clear").Style(
						s.Height(24), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
						s.Cursor(s.CursorPointer), s.Background(s.Transparent), s.Hover(s.Background(pal.Hover)),
					).FocusRing(false).Label("清空搜索历史").OnClick(func() {
						_ = a.store.ClearSearchHistory()
						a.bumpData()
					}).Children(func() {
						ui.Text("清空").Style(s.FontSize(12), s.TextColor(pal.TextMuted), s.NoWrap(true))
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
					for i, kw := range searchHist {
						k := kw
						deskChip(k, false, pal).Key(fmt.Sprintf("desk-shist-%d", i)).OnClick(func() {
							a.RunSearch(k)
						})
					}
				})
			})
		}

		if loading {
			ui.Text("正在搜索 B 站曲库…").Style(s.FontSize(14), s.TextColor(pal.TextMuted))
			return
		}
		if errMsg != "" {
			ui.Text(errMsg).Style(s.FontSize(14), s.TextColor(pal.Danger))
			return
		}
		if len(results) == 0 {
			ui.Text("输入歌名、UP主或粘贴 BV / b23.tv 视频链接开始搜索").Style(s.FontSize(14), s.TextColor(pal.TextMuted))
			return
		}

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(formatSearchCountLabel(len(results), total)).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.TextMuted))
			ui.Button("清除结果").Key("desk-search-reset").OnClick(func() {
				a.ClearSearchResults()
			})
		})

		a.renderTrackList(pal, results, "")

		if hasMore {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(8, 0, 0, 0)).Children(func() {
				lbl := "加载更多"
				if loadingMore {
					lbl = "正在加载…"
				}
				ui.Button(lbl).Key("desk-search-more").Disabled(loadingMore).OnClick(func() {
					a.LoadMoreSearch()
				})
			})
		}
	})
}

func (a *App) renderDownloadsPage(pal Palette) {
	curPlay := a.currentPlayIndicator()

	ui.Dynamic(func() {
		_ = a.dataRev.Get()
		type dlItem struct {
			track   bilibili.Track
			quality string
			size    int64
		}
		var items []dlItem
		var totalBytes int64
		if a.cacheMgr != nil {
			for _, it := range a.cacheMgr.ListPinned() {
				items = append(items, dlItem{track: it.Track, quality: it.QualityLabel, size: it.SizeBytes})
				totalBytes += it.SizeBytes
			}
		}

		tracks := make([]bilibili.Track, 0, len(items))
		for _, it := range items {
			tracks = append(tracks, it.track)
		}

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text("离线下载").Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.3), s.TextColor(pal.Text))
				ui.Textf("共 %d 首 · 占用 %s · 永久保留不被自动清理，无网也能直接播放", len(items), formatBytes(totalBytes)).
					Style(s.FontSize(13), s.TextColor(pal.TextMuted))
			})
			if len(tracks) > 0 {
				ui.PrimaryButton("播放全部").Key("dl-play-all").OnClick(func() {
					a.player.PlayQueue(tracks, 0)
				})
			}
		})

		if len(items) == 0 {
			ui.Column().Style(s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Gap(10), deskCardAttr(pal, 16)).Children(func() {
				ui.Icon(iconDownload).Style(s.Width(32), s.Height(32), s.TextColor(pal.TextMuted))
				ui.Text("还没有离线下载的歌曲").Style(s.FontSize(16), s.FontWeight(700), s.TextColor(pal.Text))
				ui.Text("在任意歌曲列表或全屏播放页点击下载图标，即可把完整音频保存到本地随时离线播放").Style(s.FontSize(13), s.TextColor(pal.TextMuted))
			})
			return
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			for i, it := range items {
				idx := i
				item := it
				tr := item.track
				ui.Row().Key(fmt.Sprintf("dl-%d-%s", idx, tr.Key())).Style(
					s.Width(s.Fill), s.Padding(8, 12), s.Radius(10), s.Align(s.Center), s.Gap(12), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(pal.Hover)),
					s.Dynamic(func() s.Attr {
						if curPlay.Get().matches(tr) {
							return s.Background(pal.AccentSoft)
						}
						return s.Background(s.Transparent)
					}),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 110 * time.Millisecond}, Colors: true}),
				).OnClick(func() {
					a.player.PlaySingle(tr)
				}).Children(func() {
					ui.DynamicOn(func() [2]bool {
						st := curPlay.Get()
						return [2]bool{st.matches(tr), st.playing}
					}, func(st [2]bool) {
						renderTrackIndexCell(idx, st[0], st[1], pal)
					})

					ui.Box().Key(fmt.Sprintf("dl-cov-%d-%s", idx, tr.Key())).Style(
						s.Width(46), s.Height(34), s.Radius(6), s.Overflow(s.Clip), s.Background(pal.SurfaceRaised),
					).Children(func() {
						a.renderLiveCover(tr.CoverURL, 13, pal.TextMuted)
					})

					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(tr.DisplayTitle()).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true), s.TextColor(func() s.Color {
							if curPlay.Get().matches(tr) {
								return pal.Accent
							}
							return pal.Text
						}))
						ui.Text(tr.Subtitle()).Style(s.FontSize(12), s.TextColor(pal.TextMuted), s.SingleLine(true))
					})

					if item.quality != "" {
						ui.Box().Style(s.Padding(2, 7), s.Radius(5), s.Background(pal.BadgeBg)).Children(func() {
							ui.Text(item.quality).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.TextSecondary), s.NoWrap(true))
						})
					}
					ui.Text(formatBytes(item.size)).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(pal.TextMuted), s.Width(68), s.NoWrap(true), s.TextAlign(s.End))
					ui.Text(formatSeconds(tr.Duration)).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(pal.TextMuted), s.Width(66), s.NoWrap(true), s.TextAlign(s.End))

					iconButton(iconNextAdd, 14, pal.TextMuted, "下一首播放").Key(fmt.Sprintf("dl-next-%d", idx)).OnClick(func() {
						a.player.EnqueueNext(tr)
						a.showToast("已加入下一首播放")
					})
					iconButton(iconPlus, 14, pal.TextMuted, "添加到歌单").Key(fmt.Sprintf("dl-add-%d", idx)).OnClick(func() {
						tCopy := tr
						a.addToPlTrack = &tCopy
						a.addToPlModalOpen = true
						a.bumpUI()
					})
					iconButton(iconTrash, 14, pal.TextMuted, "删除离线文件").Key(fmt.Sprintf("dl-rm-%d", idx)).OnClick(func() {
						if a.cacheMgr != nil {
							_ = a.cacheMgr.DeletePinned(tr.Key())
						}
						a.bumpData()
						a.showToast("已删除离线文件")
					})
				})
			}
		})
	})
}

func (a *App) renderTrackCollectionPage(pal Palette, title, subtitle string, tracks []bilibili.Track, playlistID string) {
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.3), s.TextColor(pal.Text))
			ui.Text(subtitle).Style(s.FontSize(13), s.TextColor(pal.TextMuted))
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			if len(tracks) > 0 {
				ui.PrimaryButton("播放全部").Key("col-play-all-" + title).OnClick(func() {
					a.player.PlayQueue(tracks, 0)
				})
			}
			if playlistID != "" {
				ui.Button("").Key("rename-pl-"+playlistID).Label("重命名").OnClick(func() {
					if pl, ok := a.playlistByID(playlistID); ok {
						a.openRenamePlaylist(pl)
					}
				}).Children(func() {
					ui.Icon(iconEdit).Style(s.Width(14), s.Height(14))
					ui.Text("重命名").Style(s.SingleLine(true))
				})
				ui.Button("删除歌单").Key("del-pl-" + playlistID).OnClick(func() {
					_ = a.store.DeletePlaylist(playlistID)
					a.page = PageDiscover
					a.bumpUI()
					a.bumpData()
					a.showToast("已删除歌单")
				})
			}
		})
	})

	if len(tracks) == 0 {
		ui.Text("列表里还没有歌曲").Style(s.FontSize(14), s.TextColor(pal.TextMuted))
		return
	}
	a.renderTrackList(pal, tracks, playlistID)
}

func (a *App) renderLocalPlaylistPage(pal Palette, playlistID string) {
	ui.Dynamic(func() {
		_ = a.dataRev.Get()
		for _, pl := range a.store.Playlists() {
			if pl.ID == playlistID {
				a.renderTrackCollectionPage(pal, pl.Name, fmt.Sprintf("本地自建歌单 · 共 %d 首", len(pl.Tracks)), pl.Tracks, pl.ID)
				return
			}
		}
		ui.Text("歌单不存在或已被删除").Style(s.FontSize(14), s.TextColor(pal.TextMuted))
	})
}

func (a *App) renderBiliFoldersPage(pal Palette) {
	ui.Dynamic(func() {
		_ = a.dataRev.Get()
		_ = a.uiRev.Get()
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

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text("B 站收藏与合集").Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.3), s.TextColor(pal.Text))
				ui.Text("直接把 B 站收藏夹、订阅合集和稍后再看当作歌单播放").Style(s.FontSize(13), s.TextColor(pal.TextMuted))
			})
			if user != nil {
				iconButton(iconRefresh, 16, pal.TextSecondary, "刷新账号内容").Key("bf-refresh").OnClick(func() {
					go a.RefreshAccount()
				})
			}
		})

		if user == nil {
			ui.Column().Style(s.Width(s.Fill), s.Padding(32), s.Align(s.Center), s.Gap(12), deskCardAttr(pal, 16)).Children(func() {
				ui.Text("尚未登录 B 站账号").Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(pal.Text))
				ui.Text("扫码登录后即可同步你的个人收藏夹、订阅合集和稍后再看，并解锁大会员高音质").Style(s.FontSize(13), s.TextColor(pal.TextMuted))
				ui.PrimaryButton("扫码登录").Key("bili-page-login").OnClick(func() {
					a.OpenLoginModal()
				})
			})
			return
		}

		tabs := []string{
			fmt.Sprintf("我的收藏夹 (%d)", len(folders)),
			fmt.Sprintf("订阅与合集 (%d)", len(collected)),
			fmt.Sprintf("稍后再看 (%d)", len(toView)),
		}
		deskSpringSegmented("bf-tab", tabs, tab, pal, false, func(target int) {
			a.dataMu.Lock()
			a.biliFolderTab = target
			a.dataMu.Unlock()
			a.bumpUI()
			if target == 0 || target == 1 {
				cand := folders
				if target == 1 {
					cand = collected
				}
				found := false
				for _, f := range cand {
					if f.ID == activeID {
						found = true
						break
					}
				}
				if !found && len(cand) > 0 {
					a.LoadBiliFolder(cand[0].ID, cand[0].Title, cand[0].IsSeason, true)
				}
			}
		}).Style(s.Width(440))

		if tab == 2 {
			a.renderTrackCollectionPage(pal, "稍后再看", fmt.Sprintf("共 %d 条视频", len(toView)), toView, "")
			return
		}

		listFolders := folders
		if tab == 1 {
			listFolders = collected
		}

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			for _, f := range listFolders {
				fld := f
				lbl := fmt.Sprintf("%s (%d)", fld.Title, fld.MediaCount)
				deskChip(lbl, fld.ID == activeID, pal).Key(fmt.Sprintf("bf-chip-%d", fld.ID)).OnClick(func() {
					a.LoadBiliFolder(fld.ID, fld.Title, fld.IsSeason, true)
				})
			}
		})

		if activeName != "" {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
				ui.Textf("%s（已加载 %d 首）", activeName, len(activeList)).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(pal.Text), s.SingleLine(true), s.Grow(1))
				ui.Row().Style(s.Gap(8)).Children(func() {
					if len(activeList) > 0 {
						ui.PrimaryButton("播放全部").Key("fld-play-all").OnClick(func() {
							a.player.PlayQueue(activeList, 0)
						})
						ui.Button("导入为本地歌单").Key("fld-import").OnClick(func() {
							pl, err := a.store.CreatePlaylist(activeName, activeList)
							if err == nil {
								a.bumpData()
								a.showToast(fmt.Sprintf("已导入为本地歌单：%s（%d 首）", pl.Name, len(pl.Tracks)))
							}
						})
					}
				})
			})
		}

		if activeLoad && len(activeList) == 0 {
			ui.Text("正在加载曲目列表…").Style(s.FontSize(13), s.TextColor(pal.TextMuted))
			return
		}
		a.renderTrackList(pal, activeList, "")

		if activeMore {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(8, 0, 0, 0)).Children(func() {
				lbl := "加载下一页"
				if activeLoad {
					lbl = "正在加载…"
				}
				ui.Button(lbl).Key("fld-more").OnClick(func() {
					a.LoadBiliFolder(activeID, activeName, false, false)
				})
			})
		}
	})
}

func (a *App) renderVideoDetailPage(pal Palette) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Button("← 返回").Key("det-back").OnClick(func() {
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
			ui.Text("正在解析视频分 P 与合集信息…").Style(s.FontSize(14), s.TextColor(pal.TextMuted))
			return
		}
		if errMsg != "" || d == nil {
			ui.Text(errMsg).Style(s.FontSize(14), s.TextColor(pal.Danger))
			return
		}

		tracks := d.ToTracks()

		ui.Row().Style(s.Width(s.Fill), s.Padding(18), s.Gap(18), s.Align(s.Center), deskCardAttr(pal, 16)).Children(func() {
			ui.Box().Key("det-cov-"+d.BVID).Style(s.Width(180), s.Height(112), s.Radius(10), s.Overflow(s.Clip), s.Background(pal.SurfaceRaised)).Children(func() {
				a.renderLiveCover(d.CoverURL, 28, pal.TextMuted)
			})
			ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
				ui.Text(d.Title).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(pal.Text), s.MaxLines(2))
				ui.Textf("UP 主：%s · 共 %d 个分 P · %s", d.Artist, len(tracks), d.BVID).Style(s.FontSize(13), s.TextColor(pal.TextMuted))
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.PrimaryButton("播放全部").Key("det-play-all").OnClick(func() {
						a.player.PlayQueue(tracks, 0)
					})
					ui.Button("直接看原视频").Key("det-play-mv").OnClick(func() {
						if len(tracks) > 0 {
							a.player.PlaySingle(tracks[0])
						}
						a.setVideoModeWithWindow(player.VideoTheater)
					})
					ui.Button("存为本地歌单").Key("det-save-pl").OnClick(func() {
						pl, err := a.store.CreatePlaylist(d.Title, tracks)
						if err == nil {
							a.bumpData()
							a.showToast("已保存为本地歌单：" + pl.Name)
						}
					})
				})
			})
		})

		ui.Textf("分 P 曲目列表 (%d)", len(tracks)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(pal.Text))
		a.renderTrackList(pal, tracks, "")

		if d.Season != nil && len(d.Season.Episodes) > 0 {
			ui.Textf("所属合集：%s (%d)", d.Season.Title, len(d.Season.Episodes)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(pal.Text))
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
			a.renderTrackList(pal, seasonTracks, "")
		}
	})
}

func (a *App) renderTrackList(pal Palette, tracks []bilibili.Track, localPlaylistID string) {
	curPlay := a.currentPlayIndicator()
	ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
		for i, tr := range tracks {
			idx := i
			track := tr
			ui.Row().Key(fmt.Sprintf("tr-%d-%s", idx, track.Key())).Style(
				s.Width(s.Fill), s.Padding(8, 12), s.Radius(10), s.Align(s.Center), s.Gap(12), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(pal.Hover)),
				s.Dynamic(func() s.Attr {
					if curPlay.Get().matches(track) {
						return s.Background(pal.AccentSoft)
					}
					return s.Background(s.Transparent)
				}),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 110 * time.Millisecond}, Colors: true}),
			).OnClick(func() {
				a.player.PlaySingle(track)
			}).Children(func() {
				ui.DynamicOn(func() [2]bool {
					st := curPlay.Get()
					return [2]bool{st.matches(track), st.playing}
				}, func(st [2]bool) {
					renderTrackIndexCell(idx, st[0], st[1], pal)
				})

				ui.Box().Key(fmt.Sprintf("tr-cov-%d-%s", idx, track.Key())).Style(
					s.Width(46), s.Height(34), s.Radius(6), s.Overflow(s.Clip), s.Background(pal.SurfaceRaised),
				).Children(func() {
					a.renderLiveCover(track.CoverURL, 13, pal.TextMuted)
				})

				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(track.DisplayTitle()).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true), s.TextColor(func() s.Color {
						if curPlay.Get().matches(track) {
							return pal.Accent
						}
						return pal.Text
					}))
					ui.Text(track.Subtitle()).Style(s.FontSize(12), s.TextColor(pal.TextMuted), s.SingleLine(true))
				})

				if a.page != PageVideoDetail {
					if track.TotalPages > 1 {
						pillBadge(fmt.Sprintf("%dP", track.TotalPages), "展开视频分 P", false, pal.TextSecondary, pal.Canvas).Key(fmt.Sprintf("tr-p-%d-%s", idx, track.Key())).OnClick(func() {
							a.OpenVideoDetail(track.BVID)
						})
					} else if track.TotalPages == 0 && track.Duration >= 10*60 {
						pillBadge("分P", "展开视频分 P", false, pal.TextSecondary, pal.Canvas).Key(fmt.Sprintf("tr-p-%d-%s", idx, track.Key())).OnClick(func() {
							a.OpenVideoDetail(track.BVID)
						})
					}
				}

				ui.Text(formatSeconds(track.Duration)).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(pal.TextMuted), s.Width(66), s.NoWrap(true), s.TextAlign(s.End))

				if pct, busy := a.downloadPct(track.Key()); busy {
					ui.Box().Style(s.Padding(2, 7), s.Radius(5), s.Background(pal.AccentSoft)).Children(func() {
						ui.Textf("%d%%", pct).Style(s.FontSize(10.5), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(pal.Accent), s.NoWrap(true))
					})
				} else if a.cacheMgr != nil && a.cacheMgr.IsPinned(track.Key()) {
					iconButton(iconCheck, 14, pal.Accent, "已离线下载").Key(fmt.Sprintf("tr-dl-ok-%d", idx)).OnClick(func() {
						a.showToast("已离线下载，可在左侧离线下载页管理")
					})
				} else {
					iconButton(iconDownload, 14, pal.TextMuted, "离线下载").Key(fmt.Sprintf("tr-dl-%d", idx)).OnClick(func() {
						a.DownloadTrack(track)
					})
				}

				iconButton(iconNextAdd, 14, pal.TextMuted, "下一首播放").Key(fmt.Sprintf("tr-next-%d", idx)).OnClick(func() {
					a.player.EnqueueNext(track)
					a.showToast("已加入下一首播放")
				})
				iconButton(iconPlus, 14, pal.TextMuted, "添加到歌单").Key(fmt.Sprintf("tr-add-%d", idx)).OnClick(func() {
					tCopy := track
					a.addToPlTrack = &tCopy
					a.addToPlModalOpen = true
					a.bumpUI()
				})
				if localPlaylistID != "" {
					iconButton(iconTrash, 14, pal.TextMuted, "从歌单移除").Key(fmt.Sprintf("tr-rm-%d", idx)).OnClick(func() {
						_ = a.store.RemoveTrackFromPlaylist(localPlaylistID, track.Key())
						a.bumpData()
					})
				}
			})
		}
	})
}

func (a *App) renderSettingsPage(pal Palette) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(860), s.Gap(20)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("外观与设置").Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.3), s.TextColor(pal.Text))
			ui.Text("主题外观、音质偏好、桌面悬浮歌词、缓存空间与多端同步").Style(s.FontSize(13), s.TextColor(pal.TextMuted))
		})

		// 1. B 站账号置顶卡（含真实圆形头像与大会员徽标）
		ui.Dynamic(func() {
			_ = a.dataRev.Get()
			a.dataMu.RLock()
			user := a.user
			a.dataMu.RUnlock()

			ui.Row().Style(s.Width(s.Fill), s.Padding(18, 20), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16), deskCardAttr(pal, 16)).Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(14)).Children(func() {
					ui.Box().Key("desk-set-avatar").Style(
						s.Width(48), s.Height(48), s.Radius(24), s.Overflow(s.Clip), s.NoShrink(true),
						s.Background(pal.SurfaceRaised), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						if user != nil && user.Avatar != "" {
							a.renderLiveCover(user.Avatar, 20, pal.Accent)
						} else {
							col := pal.TextSecondary
							if user != nil {
								col = pal.Accent
							}
							ui.Icon(iconUser).Style(s.Width(22), s.Height(22), s.TextColor(col))
						}
					})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						if user != nil {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(user.Name).Style(s.FontSize(16), s.FontWeight(700), s.TextColor(pal.Text), s.SingleLine(true))
								if user.VIPLabel != "" {
									ui.Box().Style(s.Padding(2, 7), s.Radius(6), s.Background(pal.AccentSoft)).Children(func() {
										ui.Text(user.VIPLabel).Style(s.FontSize(10.5), s.FontWeight(700), s.TextColor(pal.Accent), s.NoWrap(true))
									})
								}
							})
							ui.Text("已启用个人收藏夹同步与账号对应高音质").Style(s.FontSize(12.5), s.TextColor(pal.TextMuted), s.SingleLine(true))
						} else {
							ui.Text("游客模式").Style(s.FontSize(16), s.FontWeight(700), s.TextColor(pal.Text))
							ui.Text("可直接搜索和试听；登录后同步收藏夹并解锁大会员高音质").Style(s.FontSize(12.5), s.TextColor(pal.TextSecondary))
						}
					})
				})
				if user != nil {
					ui.Button("退出登录").Key("settings-logout").OnClick(func() {
						a.Logout()
					})
				} else {
					ui.PrimaryButton("扫码登录").Key("settings-login").OnClick(func() {
						a.OpenLoginModal()
					})
				}
			})
		})

		// 2. 外观主题（三列实时迷你桌面窗口预览卡）
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			a.renderDesktopThemeCard(pal)
		})

		// 3. 播放与音质
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			_ = a.dataRev.Get()
			curQualPref := a.store.AudioQualityPref()
			qualValues := []int{bilibili.AudioQualityAuto, bilibili.AudioQuality192K, bilibili.AudioQuality132K, bilibili.AudioQuality64K}
			qualLabels := []string{"自动最高", "192K 高品质", "132K 标准", "64K 流畅"}
			qualIdx := 0
			for i, id := range qualValues {
				if id == curQualPref {
					qualIdx = i
					break
				}
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text("播放与音质").Style(s.FontSize(12.5), s.FontWeight(700), s.TextColor(pal.TextMuted), s.Padding(0, 0, 0, 4))
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20), s.Gap(14), deskCardAttr(pal, 16)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("默认偏好音质").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(pal.Text))
							ui.Text("「自动最高」在原视频支持且账号有权限时优先播放 Hi-Res 无损，播放时可随时单曲切换").
								Style(s.FontSize(12), s.TextColor(pal.TextMuted))
						})
						deskSpringSegmented("set-qual", qualLabels, qualIdx, pal, false, func(i int) {
							a.SetAudioQualityPref(qualValues[i])
							a.bumpData()
						}).Style(s.Width(380))
					})

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Border))

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("原视频（MV）叠加歌词").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(pal.Text))
							ui.Text("B 站许多 MV 画面自带内嵌字幕，默认关闭以避免重影；观看 MV 时可按 L 键随时开关").
								Style(s.FontSize(12), s.TextColor(pal.TextMuted))
						})
						deskSwitch(a.mvLyricsVisible, "原视频（MV）叠加歌词", pal).Key("set-mv-lrc").OnClick(func() {
							a.SetMVLyricsVisible(!a.mvLyricsVisible)
						})
					})
				})
			})
		})

		// 4. 桌面悬浮歌词
		ui.Dynamic(func() {
			_ = a.uiRev.Get()
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text("桌面悬浮歌词").Style(s.FontSize(12.5), s.FontWeight(700), s.TextColor(pal.TextMuted), s.Padding(0, 0, 0, 4))
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20), s.Gap(14), deskCardAttr(pal, 16)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("开启桌面悬浮歌词").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(pal.Text))
							ui.Text("置顶透明悬浮窗，悬停显示播控并支持自由拖拽位置").Style(s.FontSize(12), s.TextColor(pal.TextMuted))
						})
						deskSwitch(a.deskCfg.Enabled, "桌面悬浮歌词", pal).Key("set-desk-on").OnClick(func() {
							a.SetDeskEnabled(!a.deskCfg.Enabled)
						})
					})

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Border))

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("锁定鼠标穿透").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(pal.Text))
							ui.Text("锁定后鼠标可直接穿透歌词窗操作底层窗口，悬停中央热区可随时解锁").Style(s.FontSize(12), s.TextColor(pal.TextMuted))
						})
						deskSwitch(a.deskCfg.Locked, "锁定鼠标穿透", pal).Key("set-desk-lock").OnClick(func() {
							a.SetDeskLocked(!a.deskCfg.Locked)
						})
					})

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Border))

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Text("悬浮歌词字号").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(pal.Text))
						ui.Row().Style(s.Padding(3), s.Radius(10), s.Background(pal.SurfaceRaised), s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.ButtonBase().Key("set-desk-font-m").Style(
								s.Width(28), s.Height(28), s.Radius(7), s.Align(s.Center), s.Justify(s.Center),
								s.Cursor(s.CursorPointer), s.Background(s.Transparent), s.Hover(s.Background(pal.Hover)),
							).FocusRing(false).Label("减小字号").OnClick(func() {
								a.SetDeskFontSize(a.deskCfg.FontSize - 2)
							}).Children(func() {
								ui.Text("−").Style(s.FontSize(15), s.FontWeight(700), s.TextColor(pal.Text))
							})

							ui.Textf("%.0f pt", a.deskCfg.FontSize).Style(s.FontSize(12.5), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(pal.Text), s.Width(52), s.TextAlign(s.Center), s.NoWrap(true))

							ui.ButtonBase().Key("set-desk-font-p").Style(
								s.Width(28), s.Height(28), s.Radius(7), s.Align(s.Center), s.Justify(s.Center),
								s.Cursor(s.CursorPointer), s.Background(s.Transparent), s.Hover(s.Background(pal.Hover)),
							).FocusRing(false).Label("增大字号").OnClick(func() {
								a.SetDeskFontSize(a.deskCfg.FontSize + 2)
							}).Children(func() {
								ui.Text("+").Style(s.FontSize(15), s.FontWeight(700), s.TextColor(pal.Text))
							})
						})
					})

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Border))

					transIdx := 1
					if a.deskCfg.ShowTrans {
						transIdx = 0
					}
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Text("第二行显示内容").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(pal.Text))
						deskSpringSegmented("set-desk-trans", []string{"优先显示翻译", "显示下一句"}, transIdx, pal, false, func(i int) {
							a.SetDeskShowTrans(i == 0)
						}).Style(s.Width(220))
					})
				})
			})
		})

		// 5. 离线缓存与下载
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
			tempColor := s.Hex("#3B82F6")
			pinnedColor := s.Hex("#10B981")

			capValues := []int64{512, 1024, 2048, 5120}
			capLabels := []string{"512 MB", "1 GB", "2 GB", "5 GB"}
			curMaxMB := a.store.CacheMaxMB()
			capIdx := 1
			for i, mb := range capValues {
				if mb == curMaxMB {
					capIdx = i
					break
				}
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text("离线缓存与下载").Style(s.FontSize(12.5), s.FontWeight(700), s.TextColor(pal.TextMuted), s.Padding(0, 0, 0, 4))
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20), s.Gap(14), deskCardAttr(pal, 16)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.End)).Children(func() {
						ui.Text("已用存储空间").Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(pal.TextSecondary))
						ui.Row().Style(s.Align(s.End), s.Gap(4)).Children(func() {
							ui.Text(formatBytes(tempBytes+pinnedBytes)).Style(s.FontSize(20), s.FontWeight(800), s.FontFeatures("tnum"), s.TextColor(pal.Text))
							ui.Text("/ "+formatBytes(maxBytes)).Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(pal.TextMuted), s.Padding(0, 0, 2, 0))
						})
					})

					ui.Box().Style(s.Width(s.Fill), s.Height(10), s.Radius(5), s.Background(pal.SurfaceRaised), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
						if r.W <= 0 || maxBytes <= 0 {
							return
						}
						denom := float64(max(maxBytes, tempBytes+pinnedBytes))
						x := r.X
						if tempBytes > 0 {
							w := min(max(float32(8), float32(float64(tempBytes)/denom)*r.W), r.W)
							p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, tempColor, r.H/2)
							x += w + 2
						}
						if pinnedBytes > 0 && x < r.X+r.W {
							avail := r.X + r.W - x
							w := min(max(float32(8), float32(float64(pinnedBytes)/denom)*r.W), avail)
							p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, pinnedColor, r.H/2)
						}
					})

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(18)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
								ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(tempColor))
								ui.Textf("临时流式缓存 %s", formatBytes(tempBytes)).Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(pal.TextSecondary))
							})
							ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
								ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(pinnedColor))
								ui.Textf("固定离线下载 %d 首 · %s", pinnedCount, formatBytes(pinnedBytes)).Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(pal.TextSecondary))
							})
						})
						clrFg := pal.Danger
						clrHover := s.Hover(s.Background(pal.Danger.Alpha(0.14)))
						if tempBytes == 0 {
							clrFg = pal.TextMuted.Alpha(0.55)
							clrHover = s.Of()
						}
						ui.ButtonBase().Key("cache-clear-temp").Style(
							s.Height(30), s.Padding(0, 12), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
							s.Cursor(s.CursorPointer), s.Background(pal.SurfaceRaised), clrHover,
						).FocusRing(false).Label("清空临时缓存").Disabled(tempBytes == 0).OnClick(func() {
							a.ClearTempCache()
							a.bumpData()
						}).Children(func() {
							ui.Text("清空临时缓存").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(clrFg), s.NoWrap(true))
						})
					})

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Border))

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("临时缓存上限").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(pal.Text))
							ui.Text("超出上限自动淘汰最久未听曲目，永不清理手动下载的离线歌曲").Style(s.FontSize(12), s.TextColor(pal.TextMuted))
						})
						deskSpringSegmented("cache-cap", capLabels, capIdx, pal, false, func(i int) {
							a.SetCacheMaxMB(capValues[i])
							a.bumpData()
						}).Style(s.Width(300))
					})
				})
			})
		})

		// 6. WebDAV 多端同步卡片
		a.renderWebDAVSettingsCard(pal)

		// 7. 软件更新卡片 + 8. 快捷键速查卡（桌面端）
		a.renderDesktopUpdateSettingsCard(pal)

		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text("常用快捷键").Style(s.FontSize(12.5), s.FontWeight(700), s.TextColor(pal.TextMuted), s.Padding(0, 0, 0, 4))
			shortcuts := []struct {
				keys []string
				desc string
			}{
				{[]string{"Space"}, "播放 / 暂停"},
				{[]string{"M"}, "一键切换 纯音频 / 原视频（MV）"},
				{[]string{"L"}, "原视频（MV）显示 / 隐藏叠加歌词"},
				{[]string{"[", "]"}, "歌词时间轴提前 / 延后 0.5 秒"},
				{[]string{"Esc"}, "退出全屏或关闭弹窗"},
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20), s.Gap(12), deskCardAttr(pal, 16)).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(12)).Children(func() {
					for _, sc := range shortcuts {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MinWidth(62)).Children(func() {
								for _, k := range sc.keys {
									deskKeycap(k, pal)
								}
							})
							ui.Text(sc.desc).Style(s.FontSize(12.5), s.TextColor(pal.TextSecondary), s.SingleLine(true))
						})
					}
				})
			})
		})
	})
}

func (a *App) renderDesktopThemeCard(pal Palette) {
	renderMiniDesktop := func(dark bool) {
		canvas := s.Hex("#F4F5F8")
		sidebar := s.Hex("#E7E9F0")
		cardBg := s.Hex("#FFFFFF")
		barBg := s.Hex("#FFFFFF")
		lineMain := s.Hex("#18181F").Alpha(0.72)
		lineSub := s.Hex("#4A4D5E").Alpha(0.28)
		accent := s.Hex("#E4435C")
		if dark {
			canvas = s.Hex("#0F1014")
			sidebar = s.Hex("#171820")
			cardBg = s.Hex("#21232E")
			barBg = s.Hex("#161720")
			lineMain = s.RGBA(255, 255, 255, 0.72)
			lineSub = s.RGBA(255, 255, 255, 0.22)
			accent = s.Hex("#F25568")
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(canvas)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(36), s.Height(s.Fill), s.Background(sidebar), s.Padding(8, 6), s.Gap(5)).Children(func() {
					ui.Row().Style(s.Gap(2.5)).Children(func() {
						ui.Box().Style(s.Width(4), s.Height(4), s.Radius(2), s.Background(s.Hex("#FF5F56")))
						ui.Box().Style(s.Width(4), s.Height(4), s.Radius(2), s.Background(s.Hex("#FFBD2E")))
						ui.Box().Style(s.Width(4), s.Height(4), s.Radius(2), s.Background(s.Hex("#27C93F")))
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(4), s.Radius(2), s.Background(accent))
					ui.Box().Style(s.Width(s.Fill), s.Height(3.5), s.Radius(2), s.Background(lineSub))
					ui.Box().Style(s.Width(s.Fill), s.Height(3.5), s.Radius(2), s.Background(lineSub))
				})
				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(8, 8), s.Gap(6)).Children(func() {
					ui.Box().Style(s.Width(42), s.Height(4.5), s.Radius(2), s.Background(lineMain))
					ui.Row().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						for range 3 {
							ui.Box().Style(s.Grow(1), s.Basis(0), s.Height(26), s.Radius(4), s.Background(cardBg))
						}
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						for range 3 {
							ui.Box().Style(s.Grow(1), s.Basis(0), s.Height(22), s.Radius(4), s.Background(cardBg))
						}
					})
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Height(15), s.Background(barBg), s.Padding(3, 8), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Box().Style(s.Width(28), s.Height(3), s.Radius(1.5), s.Background(lineMain))
					ui.Box().Style(s.Width(5), s.Height(5), s.Radius(2.5), s.Background(accent))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Radius(1), s.Background(accent.Alpha(0.75)))
			})
		})
	}

	themeOpts := []struct {
		id    string
		title string
		label string
	}{
		{"dark", "深色主题", "深色主题"},
		{"light", "浅色主题", "浅色主题"},
		{"system", "跟随系统", "跟随系统"},
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text("界面主题").Style(s.FontSize(12.5), s.FontWeight(700), s.TextColor(pal.TextMuted), s.Padding(0, 0, 0, 4))
		ui.Row().Style(s.Width(s.Fill), s.Padding(18), s.Gap(16), deskCardAttr(pal, 16)).Children(func() {
			for _, opt := range themeOpts {
				o := opt
				active := a.themePref == o.id
				idleBorder := pal.Border
				if !pal.Dark {
					idleBorder = s.RGBA(15, 23, 42, 0.13)
				}
				previewBorder := s.Of(s.BorderWidth(1), s.BorderColor(idleBorder), s.Hover(s.BorderWidth(1.5), s.BorderColor(pal.TextMuted.Alpha(0.55))))
				if active {
					previewBorder = s.Of(s.BorderWidth(2), s.BorderColor(pal.Accent))
				}

				ui.Column().Key("theme-"+o.id).Style(s.Grow(1), s.Basis(0), s.Align(s.Center), s.Gap(9), s.Cursor(s.CursorPointer)).
					Role(ui.RoleButton).Label(o.label).Checked(active).
					OnClick(func() { a.applyThemePref(o.id) }).
					Children(func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(96), s.Radius(10), s.Overflow(s.Clip), previewBorder).Children(func() {
							switch o.id {
							case "dark":
								renderMiniDesktop(true)
							case "light":
								renderMiniDesktop(false)
							default:
								ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
									ui.Box().Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
										renderMiniDesktop(true)
									})
									ui.Box().Style(s.Grow(1), s.Basis(0), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
										renderMiniDesktop(false)
									})
								})
							}
						})
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							if active {
								ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.Background(pal.Accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
									ui.Icon(iconCheck).Style(s.Width(10), s.Height(10), s.TextColor(colorWhite))
								})
							} else {
								ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.BorderWidth(1.5), s.BorderColor(pal.TextMuted.Alpha(0.45)))
							}
							fg, w := pal.TextSecondary, s.Weight(500)
							if active {
								fg, w = pal.Text, s.Weight(700)
							}
							ui.Text(o.title).Style(s.FontSize(13), s.FontWeight(w), s.TextColor(fg), s.NoWrap(true))
						})
					})
			}
		})
	})
}

func (a *App) renderWebDAVSettingsCard(pal Palette) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text("WebDAV 多端同步").Style(s.FontSize(12.5), s.FontWeight(700), s.TextColor(pal.TextMuted), s.Padding(0, 0, 0, 4))
		ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20), s.Gap(14), deskCardAttr(pal, 16)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(16)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text("开启自动同步").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(pal.Text))
					ui.Text("同步自建歌单、我喜欢的音乐、最近播放与歌词偏移（兼容坚果云、Alist、Nextcloud、NAS；绝不上传 B 站登录态）").
						Style(s.FontSize(12), s.TextColor(pal.TextMuted))
				})
				ui.DynamicOn(a.webdavAutoSync.Get, func(on bool) {
					deskSwitch(on, "WebDAV 自动同步", pal).Key("wd-auto").OnClick(func() {
						a.ToggleWebDAVAutoSync()
					})
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Border))

			// 输入表单持久挂载，同步状态变化不会导致输入框丢焦点
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text("服务器地址").Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(pal.TextSecondary), s.Width(74), s.NoWrap(true))
					ui.TextInput(a.webdavEndpoint).Placeholder("例如 https://dav.jianguoyun.com/dav/").Key("wd-endpoint").Style(s.Grow(1))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text("用户名").Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(pal.TextSecondary), s.Width(74), s.NoWrap(true))
					ui.TextInput(a.webdavUsername).Placeholder("账号或邮箱").Key("wd-user").Style(s.Grow(1))
					ui.Text("密码").Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(pal.TextSecondary), s.Width(40), s.NoWrap(true))
					ui.TextInput(a.webdavPassword).Password(true).Placeholder("应用专用密码").Key("wd-pass").Style(s.Grow(1))
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text("远端目录").Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(pal.TextSecondary), s.Width(74), s.NoWrap(true))
					ui.TextInput(a.webdavRemoteDir).Placeholder("/MyBilibili").Key("wd-dir").Style(s.Grow(1))
					ui.Button("保存配置").Key("wd-save").OnClick(func() {
						a.SaveWebDAVSettings()
					})
				})
			})

			ui.Dynamic(func() {
				_ = a.dataRev.Get()
				a.dataMu.RLock()
				busy := a.webdavBusy
				statusText := a.webdavStatus
				statusErr := a.webdavStatusErr
				a.dataMu.RUnlock()
				savedCfg := a.store.WebDAVConfig()

				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					syncLbl := "立即双向同步"
					if busy {
						syncLbl = "正在同步…"
					}
					ui.PrimaryButton(syncLbl).Key("wd-sync").Disabled(busy).OnClick(func() {
						a.RunWebDAVSync("sync", false)
					})
					ui.Button("测试连接").Key("wd-test").Disabled(busy).OnClick(func() {
						a.TestWebDAVConnection()
					})
					ui.Button("上传覆盖云端").Key("wd-push").Disabled(busy).OnClick(func() {
						a.RunWebDAVSync("push", false)
					})
					ui.Button("从云端恢复").Key("wd-pull").Disabled(busy).OnClick(func() {
						a.RunWebDAVSync("pull", false)
					})
				})

				if !savedCfg.LastSyncAt.IsZero() || statusText != "" {
					ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center), s.Wrap(true)).Children(func() {
						if !savedCfg.LastSyncAt.IsZero() {
							ui.Text("上次同步："+savedCfg.LastSyncAt.Local().Format("2006-01-02 15:04:05")).
								Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(pal.TextMuted))
						}
						if statusText != "" {
							stColor := updateSuccessColor(pal.Dark)
							if statusErr {
								stColor = pal.Danger
							}
							ui.Text(statusText).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(stColor))
						}
					})
				}
			})
		})
	})
}

func (a *App) applyThemePref(mode string) {
	a.themePref = mode
	switch mode {
	case "light":
		a.darkMode = false
	case "dark":
		a.darkMode = true
	default:
		if !a.isHeadless {
			a.darkMode = mygo.Theme.IsDark()
		}
	}
	_ = a.store.SetThemeMode(mode)
	a.bumpUI()
	a.syncAuxWindows()
}
