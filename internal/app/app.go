package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
	_ "golang.org/x/image/webp"

	"mybilibili/internal/bilibili"
	"mybilibili/internal/cache"
	"mybilibili/internal/comments"
	"mybilibili/internal/dashhls"
	"mybilibili/internal/library"
	"mybilibili/internal/lyrics"
	"mybilibili/internal/player"
	"mybilibili/internal/recommend"
	"mybilibili/internal/updater"
	"mybilibili/internal/webdav"
)

// PageID 标识侧边栏与主内容区的当前视图。
type PageID string

// DiscoverTab 表示首页「发现音乐」的推流频道标签。
type DiscoverTab int

const (
	DiscoverForYou    DiscoverTab = iota // 为你推荐（多路个性化推流）
	DiscoverFollowing                    // 关注更新（关注 UP 主视频动态）
	DiscoverTrending                     // 音乐热门（B 站音乐榜）
)

const (
	PageDiscover    PageID = "discover"
	PageSearch      PageID = "search"
	PageFavorites   PageID = "favorites"
	PageBiliFolders PageID = "bili_folders"
	PageDownloads   PageID = "downloads"
	PagePlaylist    PageID = "playlist"
	PageHistory     PageID = "history"
	PageVideoDetail PageID = "video_detail"
	PageSettings    PageID = "settings"
)

type cachedCover struct {
	bmp      *ui.Bitmap
	backdrop *ui.Bitmap
	accent   s.Color
	raw      []byte
}

func incU64(v uint64) uint64 { return v + 1 }

// App 持有 MyBilibili 全平台运行时状态与 UI 视图构建入口。
type App struct {
	bili        *bilibili.Client
	hls         *dashhls.Server
	cacheMgr    *cache.Manager
	player      *player.Controller
	store       *library.Store
	lyrics      *lyrics.Fetcher
	commentsSvc *comments.Service
	recommender *recommend.Engine
	desk        *deskLyrics
	// trayPlayer 是迷你播控浮层使用的播放器能力（运行时即 player），便于无头测试注入假实现。
	trayPlayer trayPlayer

	winMu      sync.RWMutex
	win        *mygo.Window
	uiCtx      *ui.Context     // 主视图挂载后记录，用于跨 goroutine 通过 Post 派发信号更新
	tray       *trayController // 系统状态栏图标与迷你播控浮层（由 winMu 保护）
	isHeadless bool

	// MyGo 1.0 细粒度响应式信号（仅主 UI 线程读写，跨 goroutine 经 postUI 派发）
	uiRev              *ui.Signal[uint64]
	dataRev            *ui.Signal[uint64]
	playRev            *ui.Signal[uint64]
	coverRev           *ui.Signal[uint64]
	toastRev           *ui.Signal[uint64]
	trayRev            *ui.Signal[uint64]
	discoverRefreshing *ui.Signal[bool]
	volumeSig          *ui.Signal[float64]

	// 页面导航与交互状态（主线程 UI 读取/修改）
	page                 PageID
	prevPage             PageID
	selectedPlaylist     string
	nowPlayingOpen       bool
	nowPlayingTab        int    // 0 歌词, 1 评论, 2 待播队列
	mobileLibTab         int    // 0 喜欢, 1 B站收藏, 2 歌单, 3 离线, 4 历史
	mobileSettingsSub    string // "" 概览 | "appearance" | "playback" | "cache" | "webdav"
	mobileNPLyrics       bool
	mobileNewPlSheetOpen bool
	lastBarStyle         mygo.BarStyle
	// Vaul 风格跟手拖拽抽屉与全屏播放页下拉手势状态
	mobSheetDrag     vaulDragState
	mobNPDrag        vaulDragState
	queueDrawerOpen  bool
	volumeOpen       *ui.Signal[bool]
	audioQualityOpen *ui.Signal[bool]
	npQualityOpen    *ui.Signal[bool]
	accountMenuOpen  *ui.Signal[bool]
	mvLyricsVisible  bool
	searchInput      *ui.Signal[string]
	directLinkInput  *ui.Signal[string]
	newPlaylistName  *ui.Signal[string]
	addToPlModalOpen bool
	addToPlTrack     *bilibili.Track
	// 本地歌单重命名弹窗（桌面端居中弹窗 / 移动端底部抽屉共用）
	renamePlModalOpen    bool
	renamePlID           string
	renamePlInput        *ui.Signal[string]
	renamePlEl           *ui.TextInputElement
	renamePlFocusPending bool
	darkMode             bool
	themePref            string // "dark" | "light" | "system"
	deskCfg              library.DeskSettings
	bgVideoMode          player.VideoMode
	suspended            atomic.Bool

	// WebDAV 多端同步表单与运行状态
	webdavEndpoint    *ui.Signal[string]
	webdavUsername    *ui.Signal[string]
	webdavPassword    *ui.Signal[string]
	webdavRemoteDir   *ui.Signal[string]
	webdavAutoSync    *ui.Signal[bool]
	webdavBusy        bool
	webdavPendingSync bool
	webdavStatus      string
	webdavStatusErr   bool
	autoSyncMu        sync.Mutex
	autoSyncTimer     *time.Timer

	// MySpotify 风格进度条、歌词自动居中滚动与视频控件自动隐藏状态
	barScrub          scrubState
	npScrub           scrubState
	trayScrub         scrubState
	traySubPanel      int // 迷你播控浮层展开区：traySubNone / traySubQuality / traySubQueue
	lyricScroll       *ui.ScrollState
	lastScrolledKey   string
	lastScrolledLine  int
	mvLastPointerMove time.Time

	// 异步数据状态（由 dataMu 保护）
	dataMu                  sync.RWMutex
	toastMsg                string
	toastSeq                uint64
	toastTimer              *time.Timer
	discoverTab             DiscoverTab
	discoverTracks          []bilibili.Track
	discoverSeq             uint64
	discoverLoading         bool
	discoverLoadingMore     bool
	discoverHasMore         bool
	discoverPersonalized    bool
	discoverFollowingOffset string
	discoverErr             string
	lastTasteTrack          *bilibili.Track
	lastTasteAt             time.Time
	searchResults           []bilibili.Track
	searchKeyword           string
	searchOrder             bilibili.SearchOrder
	searchPage              int
	searchTotal             int
	searchHasMore           bool
	searchLoadingMore       bool
	searchSeq               uint64
	searchLoading           bool
	searchErr               string
	detail                  *bilibili.VideoDetail
	detailLoading           bool
	detailErr               string
	user                    *bilibili.UserInfo
	biliFolders             []bilibili.Folder
	biliCollected           []bilibili.Folder
	biliFolderTab           int // 0 收藏夹, 1 订阅合集, 2 稍后再看
	activeFolderID          int64
	activeFolderName        string
	activeFolderList        []bilibili.Track
	activeFolderMore        bool
	activeFolderPage        int
	activeFolderLoad        bool
	toViewTracks            []bilibili.Track
	downloading             map[string]int // trackKey -> 进度 0..100

	// 登录弹窗状态（支持扫码登录与移动端粘贴 Cookie 快捷登录）
	loginModalOpen bool
	loginTab       int // 0 扫码, 1 粘贴 Cookie
	loginQRBmp     *ui.Bitmap
	loginQRURL     string
	loginStatus    string
	cookieStatus   string
	loginCancel    context.CancelFunc
	cookieInput    *ui.Signal[string]
	cookieBusy     bool

	// 歌词与手动搜词弹窗状态
	lyricTrackKey         string
	lyricDoc              *lyrics.Document
	lyricLoading          bool
	lyricOffset           float64
	lyricModalOpen        bool
	lyricModalNetEaseOnly bool
	lyricSearchInput      *ui.Signal[string]
	lyricCandidates       []lyrics.Candidate
	lyricSearching        bool

	// 双源评论界面与异步状态（UI 展开态由主线程读写，异步拉取态由 dataMu 保护）
	commentSheetOpen     bool
	commentExpanded      map[string]bool
	commentFloorOpen     map[string]bool
	commentMobileFloorID string
	commentVisible       bool
	commentTrackKey      string
	commentSource        comments.Source
	commentSourceManual  bool
	commentSort          comments.SortMode
	commentMatchSongID   string
	commentMatchTitle    string
	commentMatchArtist   string
	commentMatchManual   bool
	commentMatchChecked  bool
	commentBiliAID       int64
	commentLoading       bool
	commentLoadingMore   bool
	commentErr           string
	commentTotal         int
	commentHasMore       bool
	commentNextCursor    string
	commentNextPage      int
	commentGuestLimited  bool
	commentItems         []comments.Comment
	commentFloors        map[string]*commentFloorState
	commentSeq           uint64
	commentDebounceTimer *time.Timer

	// 应用内检查更新状态（由 dataMu 保护，支持桌面原生自动更新与 GitHub Releases 双轨）
	updaterSvc           *updater.Service
	updateChecking       bool
	updateInstalling     bool
	updateReadyToRestart bool
	updateProgress       float64
	updateDownloaded     int64
	updateTotal          int64
	updateInfo           *updater.ReleaseInfo
	updateLastChecked    time.Time
	updateStatusText     string
	updateStatusErr      bool
	updateModalOpen      bool
	autoCheckUpdate      bool
	ignoredUpdateVer     string
	updateCancel         context.CancelFunc
	startupUpdateTimer   *time.Timer
	openExternalFn       func(string) error
	relaunchFn           func()

	// 封面位图缓存（使用 B 站缩略图参数限制内存占用，最多 4 并发拉取/解码）
	coverMu      sync.RWMutex
	covers       map[string]*cachedCover
	coverLoading map[string]bool
	coverOrder   []string
	coverSem     chan struct{}

	// 评论头像独立有界 LRU 缓存（最多 80 张缩略图，最多 4 并发拉取，避免撑爆内存）
	avatarMu      sync.RWMutex
	avatars       map[string]*ui.Bitmap
	avatarLoading map[string]bool
	avatarOrder   []string
	avatarSem     chan struct{}
}

// Options 控制应用初始化方式（支持无头测试传入独立路径与禁用系统媒体控制）。
type Options struct {
	StatePath       string
	CacheDir        string
	AppVersion      string
	Headless        bool
	SkipAutoRefresh bool
}

// New 创建并初始化 MyBilibili 应用实例。
func New(opts Options) (*App, error) {
	store, err := library.Open(opts.StatePath)
	if err != nil {
		return nil, err
	}

	cacheMgr, err := cache.Open(opts.CacheDir, store.CacheMaxMB()<<20)
	if err != nil {
		return nil, err
	}

	bili := bilibili.NewClient()
	bili.SetSession(store.Session())

	var hlsSrv *dashhls.Server
	if !opts.Headless {
		hlsSrv, err = dashhls.NewServer(bili.HTTPClient())
		if err != nil {
			return nil, err
		}
	}

	audioEng, videoOp, sysMedia := player.NewPlatformBackends(hlsSrv, !opts.Headless)
	ctrl := player.NewController(bili, hlsSrv, audioEng, videoOp, sysMedia)
	ctrl.SetCacheManager(cacheMgr)
	ctrl.SetVolume(store.Volume())
	ctrl.SetPreferredAudioQuality(store.AudioQualityPref())

	themePref := store.ThemeMode()
	dark := themePref != "light"
	wdCfg := store.WebDAVConfig()

	a := &App{
		bili:               bili,
		hls:                hlsSrv,
		cacheMgr:           cacheMgr,
		player:             ctrl,
		trayPlayer:         ctrl,
		store:              store,
		lyrics:             lyrics.NewFetcher(bili),
		commentsSvc:        comments.NewService(bili),
		recommender:        recommend.NewEngine(bili),
		uiRev:              ui.NewSignal[uint64](0),
		dataRev:            ui.NewSignal[uint64](0),
		playRev:            ui.NewSignal[uint64](0),
		coverRev:           ui.NewSignal[uint64](0),
		toastRev:           ui.NewSignal[uint64](0),
		trayRev:            ui.NewSignal[uint64](0),
		discoverRefreshing: ui.NewSignal(false),
		volumeSig:          ui.NewSignal(store.Volume()),
		volumeOpen:         ui.NewSignal(false),
		audioQualityOpen:   ui.NewSignal(false),
		npQualityOpen:      ui.NewSignal(false),
		accountMenuOpen:    ui.NewSignal(false),
		commentSource:      comments.SourceNetEase,
		commentSort:        comments.SortHot,
		commentExpanded:    make(map[string]bool),
		commentFloorOpen:   make(map[string]bool),
		commentFloors:      make(map[string]*commentFloorState),
		isHeadless:         opts.Headless,
		page:               PageDiscover,
		darkMode:           dark,
		themePref:          themePref,
		mvLyricsVisible:    store.MVLyricsVisible(),
		deskCfg:            store.DeskSettings(),
		mobSheetDrag:       newVaulDragState(),
		mobNPDrag:          newVaulDragState(),
		searchInput:        ui.NewSignal(""),
		directLinkInput:    ui.NewSignal(""),
		newPlaylistName:    ui.NewSignal(""),
		renamePlInput:      ui.NewSignal(""),
		cookieInput:        ui.NewSignal(""),
		lyricSearchInput:   ui.NewSignal(""),
		webdavEndpoint:     ui.NewSignal(wdCfg.Endpoint),
		webdavUsername:     ui.NewSignal(wdCfg.Username),
		webdavPassword:     ui.NewSignal(wdCfg.Password),
		webdavRemoteDir:    ui.NewSignal(wdCfg.RemoteDir),
		webdavAutoSync:     ui.NewSignal(wdCfg.AutoSync),
		barScrub:           newScrubState(),
		npScrub:            newScrubState(),
		trayScrub:          newScrubState(),
		lyricScroll:        ui.NewScrollState(),
		updaterSvc:         updater.NewService(opts.AppVersion),
		autoCheckUpdate:    store.AutoCheckUpdate(),
		ignoredUpdateVer:   store.IgnoredUpdateVersion(),
		openExternalFn:     mygo.Shell.OpenExternal,
		relaunchFn:         func() { mygo.App.Relaunch() },
		lastScrolledLine:   -2,
		mvLastPointerMove:  time.Now(),
		downloading:        make(map[string]int),
		covers:             make(map[string]*cachedCover),
		coverLoading:       make(map[string]bool),
		coverSem:           make(chan struct{}, 4),
		avatars:            make(map[string]*ui.Bitmap),
		avatarLoading:      make(map[string]bool),
		avatarSem:          make(chan struct{}, 4),
	}

	store.SetOnLibraryChange(a.scheduleAutoSync)
	ctrl.SetCallbacks(a.onPlayerChange, a.onTrackStarted)

	if !opts.SkipAutoRefresh {
		go a.bootstrapAsync()
	}
	return a, nil
}

// AttachWindow 绑定主窗口实例并初始化桌面悬浮歌词窗口。
func (a *App) AttachWindow(w *mygo.Window) {
	a.winMu.Lock()
	a.win = w
	a.winMu.Unlock()
	if !a.isHeadless {
		a.player.BindSystemMedia()
		a.desk = newDeskLyrics(a)
	}
}

// HandleSuspend 在移动端切入后台或锁屏时暂停静音原视频画轨解码，
// 同时保持后台音频（Android MediaSessionService / iOS AVAudioSession）持续播放，降低电量消耗。
func (a *App) HandleSuspend() {
	a.suspended.Store(true)
	if a.player == nil {
		return
	}
	snap := a.player.Snapshot()
	if snap.VideoMode != player.VideoOff {
		a.bgVideoMode = snap.VideoMode
		a.player.SetVideoMode(player.VideoOff)
	}
}

// HandleResume 在移动端回到前台时按需恢复此前打开的原视频画轨。
func (a *App) HandleResume() {
	a.suspended.Store(false)
	if a.player == nil || a.bgVideoMode == player.VideoOff {
		return
	}
	mode := a.bgVideoMode
	a.bgVideoMode = player.VideoOff
	if mode == player.VideoFullScreen {
		mode = player.VideoTheater
	}
	a.player.SetVideoMode(mode)
	a.invalidate()
}

// HandleMemoryWarning 在移动端（尤其 iOS 后台保活期间）收到系统低内存警告时，
// 释放非必要封面与评论头像位图缓存：后台仅保留当前曲目封面以防被 Jetsam 终止，
// 前台额外保留少量近期封面/头像避免下一帧全部可见卡片并发重拉反而推高内存。
func (a *App) HandleMemoryWarning() {
	const foregroundKeepRecent = 12
	inBackground := a.suspended.Load()

	keepCoverURL := ""
	if a.player != nil {
		if snap := a.player.Snapshot(); snap.Track != nil {
			keepCoverURL = snap.Track.CoverURL
		}
	}

	a.coverMu.Lock()
	nextCovers := make(map[string]*cachedCover)
	var nextCoverOrder []string
	addCover := func(u string) {
		if u == "" {
			return
		}
		if _, exists := nextCovers[u]; exists {
			return
		}
		if item, ok := a.covers[u]; ok {
			nextCovers[u] = item
			nextCoverOrder = append(nextCoverOrder, u)
		}
	}
	if !inBackground && len(a.coverOrder) > 0 {
		start := len(a.coverOrder) - foregroundKeepRecent
		if start < 0 {
			start = 0
		}
		for _, u := range a.coverOrder[start:] {
			addCover(u)
		}
	}
	addCover(keepCoverURL)
	a.covers = nextCovers
	a.coverOrder = nextCoverOrder
	a.coverMu.Unlock()

	a.avatarMu.Lock()
	if inBackground || len(a.avatarOrder) == 0 {
		a.avatars = make(map[string]*ui.Bitmap)
		a.avatarOrder = nil
	} else {
		nextAvatars := make(map[string]*ui.Bitmap)
		var nextAvatarOrder []string
		start := len(a.avatarOrder) - foregroundKeepRecent
		if start < 0 {
			start = 0
		}
		for _, u := range a.avatarOrder[start:] {
			if bmp, ok := a.avatars[u]; ok {
				if _, exists := nextAvatars[u]; !exists {
					nextAvatars[u] = bmp
					nextAvatarOrder = append(nextAvatarOrder, u)
				}
			}
		}
		a.avatars = nextAvatars
		a.avatarOrder = nextAvatarOrder
	}
	a.avatarMu.Unlock()
}

// Close 释放状态栏图标与迷你播控浮层、播放器、桌面悬浮歌词、自动同步定时器和本地代理资源。
func (a *App) Close() {
	a.winMu.RLock()
	tray := a.tray
	a.winMu.RUnlock()
	tray.Destroy()

	a.autoSyncMu.Lock()
	if a.autoSyncTimer != nil {
		a.autoSyncTimer.Stop()
		a.autoSyncTimer = nil
	}
	a.autoSyncMu.Unlock()
	a.dataMu.Lock()
	if a.toastTimer != nil {
		a.toastTimer.Stop()
		a.toastTimer = nil
	}
	if a.startupUpdateTimer != nil {
		a.startupUpdateTimer.Stop()
		a.startupUpdateTimer = nil
	}
	if a.commentDebounceTimer != nil {
		a.commentDebounceTimer.Stop()
		a.commentDebounceTimer = nil
	}
	updCancel := a.updateCancel
	a.updateCancel = nil
	loginCancel := a.loginCancel
	a.loginCancel = nil
	a.dataMu.Unlock()
	if updCancel != nil {
		updCancel()
	}
	if loginCancel != nil {
		loginCancel()
	}
	if a.desk != nil {
		a.desk.Close()
	}
	if a.player != nil {
		a.player.Close()
	}
	if a.hls != nil {
		_ = a.hls.Close()
	}
}

// postUI 将闭包安全派发到主 UI 线程执行（兼容真实窗口与无头 ui.Tester）。
func (a *App) postUI(fn func()) {
	if fn == nil {
		return
	}
	a.winMu.RLock()
	c := a.uiCtx
	w := a.win
	a.winMu.RUnlock()
	if c != nil {
		c.Post(fn)
		return
	}
	if w != nil {
		w.Update(fn)
	}
}

// bumpUI 在主 UI 线程事件处理中同步刷新导航、弹窗等交互态视图。
func (a *App) bumpUI() {
	a.uiRev.Update(incU64)
}

// bumpData 在主 UI 线程事件处理中同步刷新列表/曲库数据视图。
func (a *App) bumpData() {
	a.dataRev.Update(incU64)
}

func (a *App) syncAuxWindows() {
	a.winMu.RLock()
	w := a.win
	tray := a.tray
	a.winMu.RUnlock()
	if w != nil {
		w.Update(func() { tray.sync() })
	}
	if a.desk != nil {
		a.desk.Invalidate()
	}
	tray.invalidatePanel()
}

// onPlayerChange 仅推送播放态信号（10Hz 进度跳动不会重建任何页面或输入框）。
func (a *App) onPlayerChange() {
	a.postUI(func() {
		if a.player != nil {
			a.volumeSig.Set(a.player.Snapshot().Volume)
		}
		a.playRev.Update(incU64)
	})
	a.syncAuxWindows()
}

// notifyData 从任意 goroutine 触发异步数据区域刷新（不重建外层输入框与导航壳）。
func (a *App) notifyData() {
	a.postUI(func() {
		a.dataRev.Update(incU64)
	})
}

// notifyCover 仅在封面或头像解码完成后通知封面组件淡入，避免列表整体重建。
func (a *App) notifyCover() {
	a.postUI(func() {
		a.coverRev.Update(incU64)
	})
	a.winMu.RLock()
	tray := a.tray
	a.winMu.RUnlock()
	tray.invalidatePanel()
}

func (a *App) invalidate() {
	a.postUI(func() {
		a.uiRev.Update(incU64)
		a.dataRev.Update(incU64)
	})
	a.syncAuxWindows()
}

func (a *App) showToast(msg string) {
	a.dataMu.Lock()
	a.toastSeq++
	seq := a.toastSeq
	a.toastMsg = msg
	if a.toastTimer != nil {
		a.toastTimer.Stop()
	}
	a.toastTimer = time.AfterFunc(2500*time.Millisecond, func() {
		a.dataMu.Lock()
		if a.toastSeq == seq {
			a.toastMsg = ""
		}
		a.dataMu.Unlock()
		a.postUI(func() { a.toastRev.Update(incU64) })
	})
	a.dataMu.Unlock()
	a.postUI(func() { a.toastRev.Update(incU64) })
}

func (a *App) currentToast() string {
	a.dataMu.RLock()
	msg := a.toastMsg
	a.dataMu.RUnlock()
	return msg
}

// openRenamePlaylist 打开歌单重命名弹窗（移动端为底部抽屉），并预填当前名称。
func (a *App) openRenamePlaylist(pl library.Playlist) {
	a.renamePlID = pl.ID
	a.renamePlInput.Set(pl.Name)
	a.renamePlModalOpen = true
	a.renamePlFocusPending = true
	a.bumpUI()
}

func (a *App) closeRenamePlaylist() {
	a.renamePlModalOpen = false
	a.renamePlFocusPending = false
	a.renamePlEl = nil
	a.bumpUI()
}

// submitRenamePlaylist 保存重命名：空名或保存失败时提示错误并保留弹窗，成功后关闭弹窗。
func (a *App) submitRenamePlaylist() bool {
	if _, err := a.store.RenamePlaylist(a.renamePlID, a.renamePlInput.Peek()); err != nil {
		a.showToast(err.Error())
		a.renamePlFocusPending = true // 焦点回到输入框，方便直接重新输入
		a.bumpUI()
		return false
	}
	a.closeRenamePlaylist()
	a.bumpData()
	a.showToast("已重命名歌单")
	return true
}

// renamePlaylistTarget 返回当前正在重命名的歌单；歌单已不存在（如被其他设备同步删除）时返回 false。
func (a *App) renamePlaylistTarget() (library.Playlist, bool) {
	return a.playlistByID(a.renamePlID)
}

func (a *App) playlistByID(id string) (library.Playlist, bool) {
	for _, pl := range a.store.Playlists() {
		if pl.ID == id {
			return pl, true
		}
	}
	return library.Playlist{}, false
}

// SetDeskEnabled 开启或关闭桌面悬浮歌词窗。
func (a *App) SetDeskEnabled(on bool) {
	if on && !deskSupported {
		a.showToast("当前系统暂不支持桌面悬浮歌词穿透")
		return
	}
	a.deskCfg.Enabled = on
	_ = a.store.SaveDeskSettings(a.deskCfg)
	if a.desk != nil {
		a.desk.setEnabled(on)
	}
	a.invalidate()
}

// SetDeskLocked 切换桌面悬浮歌词的锁定穿透状态。
func (a *App) SetDeskLocked(locked bool) {
	a.deskCfg.Locked = locked
	_ = a.store.SaveDeskSettings(a.deskCfg)
	if a.desk != nil {
		a.desk.updatePointerState()
		a.desk.Invalidate()
	}
	a.invalidate()
}

// SetDeskFontSize 设置桌面悬浮歌词字号。
func (a *App) SetDeskFontSize(sz float32) {
	if sz < 18 {
		sz = 18
	}
	if sz > 44 {
		sz = 44
	}
	a.deskCfg.FontSize = sz
	_ = a.store.SaveDeskSettings(a.deskCfg)
	a.invalidate()
}

// SetDeskShowTrans 切换桌面悬浮歌词第二行是否优先显示翻译。
func (a *App) SetDeskShowTrans(show bool) {
	a.deskCfg.ShowTrans = show
	_ = a.store.SaveDeskSettings(a.deskCfg)
	a.invalidate()
}

// SetCacheMaxMB 调整临时缓存空间上限（自动触发 LRU 清理）。
func (a *App) SetCacheMaxMB(mb int64) {
	_ = a.store.SetCacheMaxMB(mb)
	if a.cacheMgr != nil {
		a.cacheMgr.SetMaxBytes(mb << 20)
	}
	a.showToast(fmt.Sprintf("临时缓存上限已设为 %s", formatBytes(mb<<20)))
}

// ClearTempCache 清空临时缓存（不删除已手动下载的离线曲目）。
func (a *App) ClearTempCache() {
	if a.cacheMgr != nil {
		_ = a.cacheMgr.ClearTemp()
	}
	a.showToast("已清空临时音频缓存（已下载离线歌曲已保留）")
}

func (a *App) currentWebDAVConfig() library.WebDAVConfig {
	cfg := library.WebDAVConfig{
		Endpoint:  strings.TrimSpace(a.webdavEndpoint.Peek()),
		Username:  strings.TrimSpace(a.webdavUsername.Peek()),
		Password:  a.webdavPassword.Peek(),
		RemoteDir: strings.TrimSpace(a.webdavRemoteDir.Peek()),
		AutoSync:  a.webdavAutoSync.Peek(),
	}
	cfg.Enabled = cfg.Configured()
	cfg.RemoteDir = cfg.NormalizedRemoteDir()
	return cfg
}

// SaveWebDAVSettings 保存当前界面填写的 WebDAV 服务器配置。
func (a *App) SaveWebDAVSettings() {
	cfg := a.currentWebDAVConfig()
	a.webdavEndpoint.Set(cfg.Endpoint)
	a.webdavUsername.Set(cfg.Username)
	a.webdavRemoteDir.Set(cfg.RemoteDir)
	if err := a.store.SaveWebDAVConfig(cfg); err != nil {
		a.showToast("保存 WebDAV 配置失败：" + err.Error())
		return
	}
	a.bumpData()
	a.showToast("WebDAV 配置已保存")
}

// ToggleWebDAVAutoSync 开关多端自动同步并持久化配置。
func (a *App) ToggleWebDAVAutoSync() {
	next := !a.webdavAutoSync.Peek()
	a.webdavAutoSync.Set(next)
	cfg := a.currentWebDAVConfig()
	_ = a.store.SaveWebDAVConfig(cfg)
	a.bumpData()
	if next {
		a.showToast("已开启 WebDAV 自动同步")
	} else {
		a.showToast("已关闭 WebDAV 自动同步")
	}
}

// TestWebDAVConnection 测试当前配置的 WebDAV 连通性与账号权限。
func (a *App) TestWebDAVConnection() {
	cfg := a.currentWebDAVConfig()
	a.webdavEndpoint.Set(cfg.Endpoint)
	a.webdavUsername.Set(cfg.Username)
	a.webdavRemoteDir.Set(cfg.RemoteDir)
	_ = a.store.SaveWebDAVConfig(cfg)

	a.dataMu.Lock()
	if a.webdavBusy {
		a.dataMu.Unlock()
		return
	}
	a.webdavBusy = true
	a.webdavStatus = "正在测试 WebDAV 连接…"
	a.webdavStatusErr = false
	a.dataMu.Unlock()
	a.notifyData()

	go func() {
		client, err := webdav.NewClient(cfg)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			err = client.TestConnection(ctx)
			cancel()
		}
		a.dataMu.Lock()
		a.webdavBusy = false
		if err != nil {
			a.webdavStatus = err.Error()
			a.webdavStatusErr = true
		} else {
			a.webdavStatus = "连接测试成功，可以正常同步"
			a.webdavStatusErr = false
		}
		msg := a.webdavStatus
		a.dataMu.Unlock()
		a.notifyData()
		a.showToast(msg)
	}()
}

// RunWebDAVSync 执行 WebDAV 同步操作（mode: "sync" 双向合并 | "push" 上传覆盖 | "pull" 云端恢复）。
func (a *App) RunWebDAVSync(mode string, quiet bool) {
	var cfg library.WebDAVConfig
	if quiet {
		cfg = a.store.WebDAVConfig()
		if !cfg.Configured() {
			return
		}
	} else {
		cfg = a.currentWebDAVConfig()
		a.webdavEndpoint.Set(cfg.Endpoint)
		a.webdavUsername.Set(cfg.Username)
		a.webdavRemoteDir.Set(cfg.RemoteDir)
		_ = a.store.SaveWebDAVConfig(cfg)
	}

	actionLabel := "双向同步"
	switch mode {
	case "push":
		actionLabel = "上传覆盖云端"
	case "pull":
		actionLabel = "从云端恢复"
	}

	a.dataMu.Lock()
	if a.webdavBusy {
		// 同步进行期间收到新的双向同步请求时标记补同步，待本轮结束后自动续跑，避免改动被丢弃
		if mode == "" || mode == "sync" {
			a.webdavPendingSync = true
		}
		a.dataMu.Unlock()
		return
	}
	a.webdavBusy = true
	a.webdavPendingSync = false
	a.webdavStatus = "正在执行" + actionLabel + "…"
	a.webdavStatusErr = false
	a.dataMu.Unlock()
	a.notifyData()

	go func() {
		client, err := webdav.NewClient(cfg)
		var res webdav.SyncResult
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			switch mode {
			case "push":
				res, err = client.Push(ctx, a.store)
			case "pull":
				res, err = client.Pull(ctx, a.store)
			default:
				res, err = client.Sync(ctx, a.store)
			}
			cancel()
		}

		a.dataMu.Lock()
		a.webdavBusy = false
		needFollowUp := a.webdavPendingSync
		a.webdavPendingSync = false
		if err != nil {
			a.webdavStatus = err.Error()
			a.webdavStatusErr = true
		} else {
			a.webdavStatus = res.Summary(actionLabel)
			a.webdavStatusErr = false
		}
		msg := a.webdavStatus
		a.dataMu.Unlock()

		a.notifyData()
		if !quiet {
			a.showToast(msg)
		}
		if needFollowUp && err == nil {
			a.RunWebDAVSync("sync", true)
		}
	}()
}

func (a *App) scheduleAutoSync() {
	if a.isHeadless {
		return
	}
	cfg := a.store.WebDAVConfig()
	if !cfg.Configured() || !cfg.AutoSync {
		return
	}
	a.autoSyncMu.Lock()
	if a.autoSyncTimer != nil {
		a.autoSyncTimer.Stop()
	}
	a.autoSyncTimer = time.AfterFunc(5*time.Second, func() {
		a.RunWebDAVSync("sync", true)
	})
	a.autoSyncMu.Unlock()
}

// SetAudioQualityPref 保存默认偏好音质并立即同步给播放器。
func (a *App) SetAudioQualityPref(id int) {
	_ = a.store.SetAudioQualityPref(id)
	a.player.SetPreferredAudioQuality(id)
	a.showToast("默认音质已设为：" + audioPrefLabel(id))
}

// SelectTrackAudioQuality 实时切换当前播放曲目的音质档位。
func (a *App) SelectTrackAudioQuality(opt player.AudioQualityOption) {
	a.audioQualityOpen.Set(false)
	a.npQualityOpen.Set(false)
	a.player.SelectAudioQuality(opt.ID)
	a.showToast("正在切换到 " + opt.Label)
}

// SetMVLyricsVisible 切换原视频（MV）界面是否显示叠加歌词，并持久化保存。
func (a *App) SetMVLyricsVisible(on bool) {
	a.mvLyricsVisible = on
	_ = a.store.SetMVLyricsVisible(on)
	a.invalidate()
}

func audioPrefLabel(id int) string {
	switch id {
	case bilibili.AudioQualityHiRes:
		return "Hi-Res 无损"
	case bilibili.AudioQuality192K:
		return "192K 高品质"
	case bilibili.AudioQuality132K:
		return "132K 标准"
	case bilibili.AudioQuality64K:
		return "64K 流畅"
	default:
		return "自动最高"
	}
}

// DownloadTrack 将指定曲目的最佳纯音频流完整下载到固定离线区（永不被自动清理）。
func (a *App) DownloadTrack(track bilibili.Track) {
	if a.cacheMgr == nil {
		return
	}
	key := track.Key()
	if a.cacheMgr.IsPinned(key) {
		a.showToast("该曲目已离线下载")
		return
	}
	a.dataMu.Lock()
	if _, busy := a.downloading[key]; busy {
		a.dataMu.Unlock()
		return
	}
	a.downloading[key] = 1
	a.dataMu.Unlock()
	a.showToast("开始离线下载：" + track.DisplayTitle())

	go func() {
		defer func() {
			a.dataMu.Lock()
			delete(a.downloading, key)
			a.dataMu.Unlock()
			a.notifyData()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()

		if track.CID <= 0 {
			detail, err := a.bili.VideoDetail(ctx, track.BVID)
			if err != nil {
				a.showToast("离线下载失败：无法获取视频信息")
				return
			}
			track.CID = detail.CID
			if track.Duration <= 0 {
				track.Duration = detail.Duration
			}
			if track.CoverURL == "" {
				track.CoverURL = detail.CoverURL
			}
			if track.Artist == "" {
				track.Artist = detail.Artist
			}
		}

		streams, err := a.bili.PlayURL(ctx, track.BVID, track.CID)
		var chosenAudio *bilibili.AudioStream
		if err == nil && streams != nil {
			chosenAudio = streams.SelectAudio(a.store.AudioQualityPref())
		}
		if err != nil || chosenAudio == nil {
			a.showToast("离线下载失败：无法获取音频流")
			return
		}

		lastPct := 0
		_, err = a.cacheMgr.DownloadPinned(ctx, a.bili.HTTPClient(), track, *chosenAudio, func(done, total int64) {
			if total <= 0 {
				return
			}
			pct := int(done * 100 / total)
			if pct >= lastPct+5 || pct == 100 {
				lastPct = pct
				a.dataMu.Lock()
				a.downloading[key] = pct
				a.dataMu.Unlock()
				a.notifyData()
			}
		})
		if err != nil {
			a.showToast("离线下载失败：" + err.Error())
			return
		}
		a.showToast("离线下载完成：" + track.DisplayTitle())
	}()
}

func (a *App) downloadPct(trackKey string) (int, bool) {
	a.dataMu.RLock()
	pct, ok := a.downloading[trackKey]
	a.dataMu.RUnlock()
	return pct, ok
}

func (a *App) bootstrapAsync() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_ = a.bili.EnsureGuestIdentity(ctx)
	_ = a.store.SaveSession(a.bili.Session())

	go a.LoadDiscover()
	if a.bili.Session().LoggedIn() {
		go a.RefreshAccount()
	}
	if wd := a.store.WebDAVConfig(); wd.Configured() && wd.AutoSync {
		go a.RunWebDAVSync("sync", true)
	}
	if a.store.AutoCheckUpdate() {
		a.dataMu.Lock()
		a.startupUpdateTimer = time.AfterFunc(4*time.Second, func() {
			a.CheckForUpdates(true)
		})
		a.dataMu.Unlock()
	}
}

type discoverTabOption struct {
	tab   DiscoverTab
	label string
}

var discoverTabOptions = []discoverTabOption{
	{tab: DiscoverForYou, label: "为你推荐"},
	{tab: DiscoverFollowing, label: "关注更新"},
	{tab: DiscoverTrending, label: "音乐热门"},
}

// SetDiscoverTab 切换首页推流频道（为你推荐 / 关注更新 / 音乐热门）并拉取对应内容。
func (a *App) SetDiscoverTab(tab DiscoverTab) {
	a.dataMu.Lock()
	changed := a.discoverTab != tab
	a.discoverTab = tab
	if changed {
		a.discoverSeq++
		a.discoverTracks = nil
		a.discoverHasMore = false
		a.discoverLoading = false
		a.discoverLoadingMore = false
		a.discoverFollowingOffset = ""
		a.discoverErr = ""
	}
	a.dataMu.Unlock()
	a.invalidate()
	if changed {
		go a.LoadDiscover()
	}
}

func (a *App) buildRecommendRequest(exclude map[string]struct{}) recommend.FeedRequest {
	return recommend.FeedRequest{
		Favorites:     a.store.Favorites(),
		History:       a.store.History(),
		Playlists:     a.store.Playlists(),
		SearchHistory: a.store.SearchHistory(),
		Taste:         a.store.TasteProfile(),
		ExcludeBVIDs:  exclude,
		BatchSize:     18,
	}
}

// LoadDiscover 加载/刷新当前首页推流频道（默认「为你推荐」个性化多路推流）。
func (a *App) LoadDiscover() {
	defer a.postUI(func() { a.discoverRefreshing.Set(false) })

	a.dataMu.Lock()
	tab := a.discoverTab
	a.discoverSeq++
	seq := a.discoverSeq
	a.discoverLoading = true
	a.discoverLoadingMore = false
	a.discoverFollowingOffset = ""
	a.discoverErr = ""
	a.dataMu.Unlock()
	a.notifyData()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	switch tab {
	case DiscoverFollowing:
		page, err := a.bili.FollowingFeed(ctx, "")
		a.dataMu.Lock()
		if a.discoverSeq != seq {
			a.dataMu.Unlock()
			return
		}
		a.discoverLoading = false
		if err != nil {
			if errors.Is(err, bilibili.ErrNotLoggedIn) {
				a.discoverTracks = nil
				a.discoverHasMore = false
				a.discoverErr = ""
			} else {
				a.discoverErr = fmt.Sprintf("加载关注动态失败：%v", err)
			}
		} else {
			a.discoverTracks = page.Tracks
			a.discoverFollowingOffset = page.Offset
			a.discoverHasMore = page.HasMore
		}
		a.dataMu.Unlock()
		a.notifyData()

	case DiscoverTrending:
		tracks, err := a.bili.MusicRanking(ctx)
		a.dataMu.Lock()
		if a.discoverSeq != seq {
			a.dataMu.Unlock()
			return
		}
		a.discoverLoading = false
		if err != nil {
			a.discoverErr = fmt.Sprintf("加载音乐榜单失败：%v", err)
		} else {
			a.discoverTracks = tracks
			a.discoverHasMore = false
		}
		a.dataMu.Unlock()
		a.notifyData()

	default: // DiscoverForYou
		batch, err := a.recommender.BuildForYou(ctx, a.buildRecommendRequest(nil))
		a.dataMu.Lock()
		if a.discoverSeq != seq {
			a.dataMu.Unlock()
			return
		}
		a.discoverLoading = false
		if err != nil {
			a.discoverErr = fmt.Sprintf("加载个性化推荐失败：%v", err)
		} else {
			a.discoverTracks = batch.Tracks
			a.discoverHasMore = batch.HasMore
			a.discoverPersonalized = batch.Personalized
		}
		a.dataMu.Unlock()
		a.notifyData()

		if err == nil && len(batch.Tracks) > 0 {
			bvids := make([]string, 0, len(batch.Tracks))
			for _, tr := range batch.Tracks {
				if tr.BVID != "" {
					bvids = append(bvids, tr.BVID)
				}
			}
			_ = a.store.RecordFeedImpressions(bvids)
		}
	}
}

// LoadMoreDiscover 为当前推流频道追加下一页不重复内容（支持「为你推荐」无限刷与「关注更新」翻页）。
func (a *App) LoadMoreDiscover() {
	a.dataMu.Lock()
	if a.discoverLoading || a.discoverLoadingMore || !a.discoverHasMore {
		a.dataMu.Unlock()
		return
	}
	tab := a.discoverTab
	seq := a.discoverSeq
	offset := a.discoverFollowingOffset
	exclude := make(map[string]struct{}, len(a.discoverTracks))
	for _, tr := range a.discoverTracks {
		if tr.BVID != "" {
			exclude[tr.BVID] = struct{}{}
		}
	}
	a.discoverLoadingMore = true
	a.dataMu.Unlock()
	a.invalidate()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		var (
			nextTracks []bilibili.Track
			nextOffset string
			hasMore    bool
			err        error
		)
		switch tab {
		case DiscoverFollowing:
			page, e := a.bili.FollowingFeed(ctx, offset)
			nextTracks, nextOffset, hasMore, err = page.Tracks, page.Offset, page.HasMore, e
		case DiscoverForYou:
			batch, e := a.recommender.BuildForYou(ctx, a.buildRecommendRequest(exclude))
			nextTracks, hasMore, err = batch.Tracks, batch.HasMore, e
		default:
			a.dataMu.Lock()
			if a.discoverSeq == seq {
				a.discoverLoadingMore = false
				a.discoverHasMore = false
			}
			a.dataMu.Unlock()
			a.notifyData()
			return
		}

		a.dataMu.Lock()
		if a.discoverSeq != seq {
			a.dataMu.Unlock()
			return
		}
		a.discoverLoadingMore = false
		if err != nil {
			a.dataMu.Unlock()
			a.showToast(fmt.Sprintf("加载更多推荐失败：%v", err))
			a.notifyData()
			return
		}
		seen := make(map[string]struct{}, len(a.discoverTracks))
		for _, tr := range a.discoverTracks {
			seen[tr.BVID] = struct{}{}
		}
		added := make([]bilibili.Track, 0, len(nextTracks))
		addedBVs := make([]string, 0, len(nextTracks))
		for _, tr := range nextTracks {
			if tr.BVID == "" {
				continue
			}
			if _, dup := seen[tr.BVID]; dup {
				continue
			}
			seen[tr.BVID] = struct{}{}
			added = append(added, tr)
			addedBVs = append(addedBVs, tr.BVID)
		}
		a.discoverTracks = append(a.discoverTracks, added...)
		if tab == DiscoverFollowing {
			a.discoverFollowingOffset = nextOffset
		}
		a.discoverHasMore = hasMore && len(added) > 0
		a.dataMu.Unlock()
		a.notifyData()

		if tab == DiscoverForYou && len(addedBVs) > 0 {
			_ = a.store.RecordFeedImpressions(addedBVs)
		}
	}()
}

// DislikeDiscoverTrack 处理用户对推荐卡片的「不感兴趣」显式负反馈：立即从列表移除并持久降低同类权重。
func (a *App) DislikeDiscoverTrack(track bilibili.Track) {
	if track.BVID == "" {
		return
	}
	a.dataMu.Lock()
	filtered := make([]bilibili.Track, 0, len(a.discoverTracks))
	for _, tr := range a.discoverTracks {
		if tr.BVID == track.BVID {
			continue
		}
		filtered = append(filtered, tr)
	}
	a.discoverTracks = filtered
	a.dataMu.Unlock()
	a.invalidate()

	_ = a.store.MarkNotInterested(track, recommend.ExtractTokens(track.Title, track.Artist))
	a.showToast("已减少此类推荐")
}

type searchOrderOption struct {
	order bilibili.SearchOrder
	label string
}

var searchOrderOptions = []searchOrderOption{
	{order: bilibili.SearchOrderDefault, label: "综合"},
	{order: bilibili.SearchOrderClick, label: "最多播放"},
	{order: bilibili.SearchOrderPubdate, label: "最新发布"},
	{order: bilibili.SearchOrderStow, label: "最多收藏"},
	{order: bilibili.SearchOrderDM, label: "最多弹幕"},
}

// ClearSearchResults 清空当前搜索结果并作废在途搜索请求。
func (a *App) ClearSearchResults() {
	a.searchInput.Set("")
	a.dataMu.Lock()
	a.searchSeq++
	a.searchKeyword = ""
	a.searchOrder = bilibili.SearchOrderDefault
	a.searchResults = nil
	a.searchPage = 0
	a.searchTotal = 0
	a.searchHasMore = false
	a.searchLoading = false
	a.searchLoadingMore = false
	a.searchErr = ""
	a.dataMu.Unlock()
	a.bumpData()
}

// SetSearchOrder 切换 B 站搜索排序方式并在已有关键词时自动重新拉取第 1 页。
func (a *App) SetSearchOrder(order bilibili.SearchOrder) {
	a.dataMu.Lock()
	changed := a.searchOrder != order
	a.searchOrder = order
	kw := a.searchKeyword
	a.dataMu.Unlock()
	if !changed {
		return
	}
	if kw == "" {
		kw = strings.TrimSpace(a.searchInput.Peek())
	}
	if kw != "" && !bilibili.HasResolvableVideoLink(kw) {
		a.runSearchQuery(kw, order, false)
		return
	}
	a.bumpData()
}

// RunSearch 执行 B 站搜索，支持 BV 号、b23.tv 短链与 av 号自动直达视频详情。
func (a *App) RunSearch(keyword string) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return
	}
	if bv := bilibili.ExtractBVID(keyword); bv != "" {
		a.OpenVideoDetail(bv)
		return
	}

	a.dataMu.RLock()
	order := a.searchOrder
	a.dataMu.RUnlock()

	if bilibili.HasResolvableVideoLink(keyword) {
		a.searchInput.Set(keyword)
		a.page = PageSearch
		a.dataMu.Lock()
		a.searchSeq++
		seq := a.searchSeq
		a.searchKeyword = ""
		a.searchResults = nil
		a.searchPage = 0
		a.searchTotal = 0
		a.searchHasMore = false
		a.searchLoadingMore = false
		a.searchLoading = true
		a.searchErr = ""
		a.dataMu.Unlock()
		a.bumpUI()
		a.bumpData()

		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			bv, err := a.bili.ResolveBVID(ctx, keyword)
			a.dataMu.Lock()
			if a.searchSeq != seq {
				a.dataMu.Unlock()
				return
			}
			a.searchLoading = false
			a.dataMu.Unlock()

			if err == nil && bv != "" {
				a.postUI(func() {
					a.dataMu.RLock()
					stale := a.searchSeq != seq
					a.dataMu.RUnlock()
					if stale {
						return
					}
					a.OpenVideoDetail(bv)
				})
				return
			}
			// 仅当短链正常落到非视频页面时，清理链接并用残留标题兜底搜索；超时/取消/拦截错误直接透出。
			if errors.Is(err, bilibili.ErrNoVideoID) {
				if fallback := bilibili.CleanShareFallbackKeyword(keyword); fallback != "" {
					a.postUI(func() {
						a.dataMu.RLock()
						stale := a.searchSeq != seq
						a.dataMu.RUnlock()
						if stale {
							return
						}
						a.runSearchQuery(fallback, order, true)
					})
					return
				}
			}
			a.dataMu.Lock()
			if a.searchSeq == seq {
				a.searchErr = fmt.Sprintf("链接解析失败：%v", err)
			}
			a.dataMu.Unlock()
			a.notifyData()
		}()
		return
	}

	a.runSearchQuery(keyword, order, true)
}

func (a *App) runSearchQuery(keyword string, order bilibili.SearchOrder, recordHistory bool) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return
	}
	if recordHistory {
		_ = a.store.RecordSearchHistory(keyword)
		_ = a.store.RecordTasteSignal("", recommend.ExtractTokens(keyword, keyword), 1.5)
	}

	a.searchInput.Set(keyword)
	a.page = PageSearch
	a.dataMu.Lock()
	a.searchSeq++
	seq := a.searchSeq
	a.searchKeyword = keyword
	a.searchOrder = order
	a.searchPage = 0
	a.searchTotal = 0
	a.searchHasMore = false
	a.searchLoadingMore = false
	a.searchLoading = true
	a.searchErr = ""
	a.dataMu.Unlock()
	a.bumpUI()
	a.bumpData()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
		defer cancel()
		res, err := a.bili.SearchVideosPage(ctx, keyword, 1, order)
		a.dataMu.Lock()
		if a.searchSeq != seq {
			a.dataMu.Unlock()
			return
		}
		a.searchLoading = false
		if err != nil {
			a.searchErr = fmt.Sprintf("搜索失败：%v", err)
		} else {
			a.searchResults = res.Tracks
			a.searchPage = res.Page
			a.searchTotal = res.NumResults
			a.searchHasMore = res.HasMore
		}
		a.dataMu.Unlock()
		a.notifyData()

		if err == nil && len(res.Tracks) > 0 {
			a.enrichSearchPageCounts(seq, 0, res.Tracks)
		}
	}()
}

// LoadMoreSearch 加载当前搜索词的下一页结果并按 BVID 去重追加。
func (a *App) LoadMoreSearch() {
	a.dataMu.Lock()
	if a.searchLoading || a.searchLoadingMore || !a.searchHasMore || a.searchKeyword == "" {
		a.dataMu.Unlock()
		return
	}
	seq := a.searchSeq
	keyword := a.searchKeyword
	order := a.searchOrder
	nextPage := a.searchPage + 1
	if nextPage < 2 {
		nextPage = 2
	}
	a.searchLoadingMore = true
	a.dataMu.Unlock()
	a.invalidate()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
		defer cancel()
		res, err := a.bili.SearchVideosPage(ctx, keyword, nextPage, order)
		a.dataMu.Lock()
		if a.searchSeq != seq {
			a.dataMu.Unlock()
			return
		}
		a.searchLoadingMore = false
		if err != nil {
			a.dataMu.Unlock()
			a.showToast(fmt.Sprintf("加载更多失败：%v", err))
			a.notifyData()
			return
		}

		seen := make(map[string]struct{}, len(a.searchResults))
		for _, tr := range a.searchResults {
			seen[tr.BVID] = struct{}{}
		}
		startIdx := len(a.searchResults)
		added := make([]bilibili.Track, 0, len(res.Tracks))
		for _, tr := range res.Tracks {
			if tr.BVID == "" {
				continue
			}
			if _, ok := seen[tr.BVID]; ok {
				continue
			}
			seen[tr.BVID] = struct{}{}
			added = append(added, tr)
		}
		a.searchResults = append(a.searchResults, added...)
		a.searchPage = res.Page
		if res.NumResults > a.searchTotal {
			a.searchTotal = res.NumResults
		}
		a.searchHasMore = res.HasMore && len(added) > 0
		a.dataMu.Unlock()
		a.notifyData()

		if len(added) > 0 {
			a.enrichSearchPageCounts(seq, startIdx, added)
		}
	}()
}

// shouldProbeMultiP 判断搜索结果中的条目是否可能是多 P 合集长视频，需要后台查询精确分 P 数。
func shouldProbeMultiP(tr bilibili.Track) bool {
	if tr.BVID == "" || tr.TotalPages > 0 {
		return false
	}
	if tr.Duration >= 8*60 {
		return true
	}
	t := strings.ToLower(tr.Title)
	for _, hint := range []string{"分p", "分集", "合集", "歌单", "专辑", "连播", "盘点", "精选"} {
		if strings.Contains(t, hint) {
			return true
		}
	}
	return false
}

// enrichSearchPageCounts 并发补齐搜索结果中长视频/疑似合集的精确分 P 数，使搜索页与收藏夹一样显示 100P/200P 展开按钮。
func (a *App) enrichSearchPageCounts(seq uint64, startIdx int, tracks []bilibili.Track) {
	type job struct {
		idx  int
		bvid string
	}
	jobs := make([]job, 0, len(tracks))
	for i, tr := range tracks {
		if shouldProbeMultiP(tr) {
			jobs = append(jobs, job{idx: startIdx + i, bvid: tr.BVID})
		}
	}
	if len(jobs) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ch := make(chan job, len(jobs))
	for _, j := range jobs {
		ch <- j
	}
	close(ch)

	workers := min(4, len(jobs))
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for j := range ch {
				a.dataMu.RLock()
				stale := a.searchSeq != seq
				a.dataMu.RUnlock()
				if stale || ctx.Err() != nil {
					return
				}
				n, err := a.bili.PageCount(ctx, j.bvid)
				if err != nil || n <= 0 {
					continue
				}
				a.dataMu.Lock()
				if a.searchSeq == seq && j.idx < len(a.searchResults) && a.searchResults[j.idx].BVID == j.bvid {
					a.searchResults[j.idx].TotalPages = n
				}
				a.dataMu.Unlock()
				a.notifyData()
			}
		}()
	}
	wg.Wait()
}

// OpenVideoDetail 打开视频多 P / 合集详情页。
func (a *App) OpenVideoDetail(bvidOrURL string) {
	bv := bilibili.ExtractBVID(bvidOrURL)
	if bv == "" {
		a.showToast("未识别到有效的 B 站 BV 号或视频链接")
		return
	}
	if a.page != PageVideoDetail {
		a.prevPage = a.page
	}
	a.page = PageVideoDetail
	a.dataMu.Lock()
	a.detailLoading = true
	a.detailErr = ""
	a.detail = nil
	a.dataMu.Unlock()
	a.invalidate()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		d, err := a.bili.VideoDetail(ctx, bv)
		a.dataMu.Lock()
		a.detailLoading = false
		if err != nil {
			a.detailErr = fmt.Sprintf("解析视频失败：%v", err)
		} else {
			a.detail = &d
		}
		a.dataMu.Unlock()
		a.notifyData()
	}()
}

// RefreshAccount 拉取当前登录用户信息、个人收藏夹、订阅合集与稍后再看。
func (a *App) RefreshAccount() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	info, err := a.bili.FetchUserInfo(ctx)
	if err != nil {
		a.dataMu.Lock()
		a.user = nil
		a.dataMu.Unlock()
		a.notifyData()
		return
	}
	folders, _ := a.bili.UserFolders(ctx, info.MID)
	collected, _ := a.bili.CollectedFolders(ctx, info.MID)
	toView, _ := a.bili.ToView(ctx)

	a.dataMu.Lock()
	wasLoggedOut := a.user == nil
	a.user = &info
	a.biliFolders = folders
	a.biliCollected = collected
	a.toViewTracks = toView
	discTab := a.discoverTab
	firstID := int64(0)
	firstName := ""
	if len(folders) > 0 && a.activeFolderID == 0 {
		firstID = folders[0].ID
		firstName = folders[0].Title
	}
	a.dataMu.Unlock()
	a.notifyData()

	if wasLoggedOut && (discTab == DiscoverForYou || discTab == DiscoverFollowing) {
		go a.LoadDiscover()
	}
	if firstID > 0 {
		a.LoadBiliFolder(firstID, firstName, false, true)
	}
}

// LoadBiliFolder 加载某个 B 站收藏夹或订阅合集的曲目列表（按 has_more 支持加载更多）。
func (a *App) LoadBiliFolder(id int64, name string, isSeason bool, reset bool) {
	a.dataMu.Lock()
	if a.activeFolderLoad {
		a.dataMu.Unlock()
		return
	}
	page := a.activeFolderPage + 1
	if reset {
		page = 1
		a.activeFolderID = id
		a.activeFolderName = name
		a.activeFolderList = nil
		a.activeFolderMore = false
	}
	a.activeFolderLoad = true
	a.dataMu.Unlock()
	a.invalidate()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if isSeason {
			tracks, err := a.bili.SeasonResources(ctx, id)
			a.dataMu.Lock()
			a.activeFolderLoad = false
			if err == nil && a.activeFolderID == id {
				a.activeFolderList = tracks
				a.activeFolderMore = false
			}
			a.dataMu.Unlock()
			a.notifyData()
			return
		}
		res, err := a.bili.FolderResources(ctx, id, page)
		a.dataMu.Lock()
		a.activeFolderLoad = false
		if err == nil && a.activeFolderID == id {
			a.activeFolderList = append(a.activeFolderList, res.Tracks...)
			a.activeFolderMore = res.HasMore
			a.activeFolderPage = page
		}
		a.dataMu.Unlock()
		a.notifyData()
	}()
}

// OpenLoginModal 打开 B 站扫码登录弹窗并启动二维码生成与轮询。
func (a *App) OpenLoginModal() {
	a.dataMu.Lock()
	prevCancel := a.loginCancel
	ctx, cancel := context.WithCancel(context.Background())
	a.loginCancel = cancel
	a.loginQRBmp = nil
	a.loginQRURL = ""
	a.loginStatus = "正在生成登录二维码…"
	a.cookieStatus = ""
	a.dataMu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}
	a.loginModalOpen = true
	a.bumpUI()
	a.bumpData()

	go func() {
		defer cancel()
		qrSess, err := a.bili.CreateQRCode(ctx)
		if err != nil {
			a.dataMu.Lock()
			a.loginStatus = fmt.Sprintf("二维码生成失败：%v", err)
			a.dataMu.Unlock()
			a.notifyData()
			return
		}
		pngBytes, err := qrcode.Encode(qrSess.URL, qrcode.Medium, 240)
		if err != nil {
			a.dataMu.Lock()
			a.loginStatus = fmt.Sprintf("二维码渲染失败：%v", err)
			a.dataMu.Unlock()
			a.notifyData()
			return
		}
		img, _, err := image.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			return
		}
		bmp := ui.NewBitmap(img)
		a.dataMu.Lock()
		a.loginQRBmp = bmp
		a.loginQRURL = qrSess.URL
		a.loginStatus = "请打开手机 B 站客户端扫描二维码"
		a.dataMu.Unlock()
		a.notifyData()

		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				res, err := a.bili.PollQRCode(ctx, qrSess.QRCodeKey)
				if err != nil {
					continue
				}
				switch res.Status {
				case bilibili.QRCodeConfirmed:
					_ = a.store.SaveSession(res.Session)
					if a.commentsSvc != nil {
						a.commentsSvc.InvalidateCache()
					}
					a.dataMu.Lock()
					a.loginStatus = "登录成功！"
					a.dataMu.Unlock()
					a.postUI(func() {
						a.loginModalOpen = false
						a.uiRev.Update(incU64)
						a.dataRev.Update(incU64)
					})
					go a.RefreshAccount()
					return
				case bilibili.QRCodeExpired:
					a.dataMu.Lock()
					a.loginStatus = "二维码已过期，请点击下方刷新"
					a.dataMu.Unlock()
					a.notifyData()
					return
				default:
					a.dataMu.Lock()
					a.loginStatus = res.Message
					a.dataMu.Unlock()
					a.notifyData()
				}
			}
		}
	}()
}

// LoginWithCookie 使用粘贴的 B 站 Cookie 或 SESSDATA 完成登录校验并保存会话。
func (a *App) LoginWithCookie(raw string) {
	parsed := bilibili.ParseCookieSession(raw)
	if parsed.SESSDATA == "" {
		a.dataMu.Lock()
		a.cookieStatus = "未识别到有效的 SESSDATA，请粘贴完整 Cookie 或 SESSDATA 值"
		a.dataMu.Unlock()
		a.notifyData()
		return
	}
	a.dataMu.Lock()
	if a.cookieBusy {
		a.dataMu.Unlock()
		return
	}
	a.cookieBusy = true
	a.cookieStatus = "正在校验 B 站账号凭据…"
	a.dataMu.Unlock()
	a.notifyData()

	go func() {
		prev := a.bili.Session()
		merged := prev
		merged.SESSDATA = parsed.SESSDATA
		if parsed.BiliJCT != "" {
			merged.BiliJCT = parsed.BiliJCT
		}
		if parsed.DedeUserID != "" {
			merged.DedeUserID = parsed.DedeUserID
		}
		if parsed.DedeUserIDCkMd5 != "" {
			merged.DedeUserIDCkMd5 = parsed.DedeUserIDCkMd5
		}
		a.bili.SetSession(merged)

		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		info, err := a.bili.FetchUserInfo(ctx)
		if err != nil {
			a.bili.SetSession(prev)
			a.dataMu.Lock()
			a.cookieBusy = false
			a.cookieStatus = fmt.Sprintf("Cookie 校验失败：%v", err)
			a.dataMu.Unlock()
			a.notifyData()
			return
		}

		_ = a.store.SaveSession(a.bili.Session())
		if a.commentsSvc != nil {
			a.commentsSvc.InvalidateCache()
		}
		a.dataMu.Lock()
		a.cookieBusy = false
		a.cookieStatus = "登录成功：" + info.Name
		loginCancel := a.loginCancel
		a.loginCancel = nil
		a.dataMu.Unlock()
		if loginCancel != nil {
			loginCancel()
		}
		a.postUI(func() {
			a.cookieInput.Set("")
			a.loginModalOpen = false
			a.uiRev.Update(incU64)
			a.dataRev.Update(incU64)
		})
		a.showToast("已登录 B 站账号：" + info.Name)
		go a.RefreshAccount()
	}()
}

// CloseLoginModal 关闭登录弹窗并停止轮询。
func (a *App) CloseLoginModal() {
	a.dataMu.Lock()
	loginCancel := a.loginCancel
	a.loginCancel = nil
	a.dataMu.Unlock()
	if loginCancel != nil {
		loginCancel()
	}
	a.loginModalOpen = false
	a.bumpUI()
}

// Logout 退出登录并清空本地保存的登录态（保留游客指纹）。
func (a *App) Logout() {
	a.bili.ClearLogin()
	_ = a.store.SaveSession(a.bili.Session())
	a.dataMu.Lock()
	a.user = nil
	a.biliFolders = nil
	a.biliCollected = nil
	a.activeFolderList = nil
	a.toViewTracks = nil
	a.dataMu.Unlock()
	if a.commentsSvc != nil {
		a.commentsSvc.InvalidateCache()
	}
	a.showToast("已退出 B 站账号")
}

func (a *App) onTrackStarted(track bilibili.Track) {
	_ = a.store.RecordHistory(track)

	// 根据听歌停留时长自动学习正向/跳过偏好信号，持续进化首页「为你推荐」流。
	now := time.Now()
	a.dataMu.Lock()
	prev := a.lastTasteTrack
	prevAt := a.lastTasteAt
	cp := track
	a.lastTasteTrack = &cp
	a.lastTasteAt = now
	a.dataMu.Unlock()

	if prev != nil && prev.BVID != "" && prev.BVID != track.BVID {
		elapsed := now.Sub(prevAt)
		if elapsed >= 25*time.Second {
			_ = a.store.RecordTasteSignal(prev.Artist, recommend.ExtractTokens(prev.Title, prev.Artist), 2.0)
		} else if elapsed > time.Second && elapsed < 10*time.Second {
			_ = a.store.RecordTasteSignal(prev.Artist, recommend.ExtractTokens(prev.Title, prev.Artist), -0.6)
		}
	}
	_ = a.store.RecordTasteSignal(track.Artist, recommend.ExtractTokens(track.Title, track.Artist), 1.0)

	a.loadLyricsForTrack(track)
	a.scheduleCommentsForTrack(track)
	if track.CoverURL != "" {
		a.ensureCover(track.CoverURL, track.Key())
	}
}

func (a *App) loadLyricsForTrack(track bilibili.Track) {
	key := track.Key()
	offset := a.store.LyricOffset(key)

	a.dataMu.Lock()
	a.lyricTrackKey = key
	a.lyricLoading = true
	a.lyricDoc = nil
	a.lyricOffset = offset
	a.dataMu.Unlock()
	a.invalidate()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		var doc *lyrics.Document
		if binding, ok := a.store.NetEaseBinding(key); ok {
			if boundDoc, err := a.lyrics.FetchNetEaseLyricByID(ctx, binding.SongID, binding.Title, binding.Artist); err == nil && boundDoc != nil && len(boundDoc.Lines) > 0 {
				doc = boundDoc
			}
		}
		if doc == nil {
			doc, _ = a.lyrics.FetchForTrack(ctx, track, a.store.CustomNoiseWords())
		}
		a.dataMu.Lock()
		if a.lyricTrackKey == key {
			a.lyricLoading = false
			a.lyricDoc = doc
		}
		a.dataMu.Unlock()
		a.notifyData()
		a.syncAuxWindows()
	}()
}

// AdjustLyricOffset 以 0.5 秒步进微调当前单曲的歌词时间轴并落盘记住。
func (a *App) AdjustLyricOffset(delta float64) {
	snap := a.player.Snapshot()
	if snap.Track == nil {
		return
	}
	key := snap.Track.Key()
	a.dataMu.Lock()
	a.lyricOffset += delta
	off := a.lyricOffset
	a.dataMu.Unlock()
	_ = a.store.SetLyricOffset(key, off)
	a.showToast(fmt.Sprintf("歌词偏移已调整为 %+.1f 秒", off))
}

// SwitchToBilibiliSubtitle 一键将当前歌词切换回 B 站原视频自带字幕。
func (a *App) SwitchToBilibiliSubtitle() {
	snap := a.player.Snapshot()
	if snap.Track == nil {
		return
	}
	track := *snap.Track
	key := track.Key()
	a.dataMu.Lock()
	a.lyricLoading = true
	a.dataMu.Unlock()
	a.invalidate()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		doc, err := a.lyrics.FetchBilibiliSubtitle(ctx, track.BVID, track.CID)
		toast := ""
		a.dataMu.Lock()
		if a.lyricTrackKey == key {
			a.lyricLoading = false
			if err == nil && doc != nil && len(doc.Lines) > 0 {
				a.lyricDoc = doc
			} else {
				toast = "该视频没有可用的 B 站自带字幕"
			}
		}
		a.dataMu.Unlock()
		if toast != "" {
			a.showToast(toast)
		}
		a.notifyData()
		a.syncAuxWindows()
	}()
}

// SearchLyricCandidates 手动搜索替换歌词。
func (a *App) SearchLyricCandidates(keyword string) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return
	}
	a.dataMu.Lock()
	a.lyricSearching = true
	a.lyricCandidates = nil
	a.dataMu.Unlock()
	a.invalidate()

	neteaseOnly := a.lyricModalNetEaseOnly
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var cands []lyrics.Candidate
		if neteaseOnly {
			cands, _ = a.lyrics.SearchNetEase(ctx, keyword, 12)
		} else {
			cands, _ = a.lyrics.SearchCandidates(ctx, keyword)
		}
		a.dataMu.Lock()
		a.lyricSearching = false
		a.lyricCandidates = cands
		a.dataMu.Unlock()
		a.notifyData()
	}()
}

// cleanLyricQuery 生成适合填入「手搜歌词」输入框的干净默认搜索词（自动剔除序号、噪声词与泛搬运 UP 名）。
func cleanLyricQuery(tr bilibili.Track) string {
	song, artist := lyrics.CleanTitle(tr.DisplayTitle(), tr.Artist, nil)
	q := strings.TrimSpace(song)
	if artist != "" && artist != strings.TrimSpace(tr.Artist) && !strings.Contains(strings.ToLower(q), strings.ToLower(artist)) {
		q = strings.TrimSpace(q + " " + artist)
	}
	if q == "" {
		return strings.TrimSpace(tr.DisplayTitle())
	}
	return q
}

// ApplyLyricCandidate 应用用户手动选择的歌曲/歌词候选（命中网易云时自动持久化绑定，供歌词与评论共用）。
func (a *App) ApplyLyricCandidate(cand lyrics.Candidate) {
	fromComments := a.lyricModalNetEaseOnly
	a.lyricModalOpen = false
	a.lyricModalNetEaseOnly = false

	snap := a.player.Snapshot()
	a.dataMu.Lock()
	key := a.lyricTrackKey
	if key == "" && snap.Track != nil {
		key = snap.Track.Key()
	}
	if !fromComments {
		a.lyricLoading = true
	}
	a.dataMu.Unlock()
	a.invalidate()

	// 若选中了网易云歌曲，持久化绑定到当前曲目（并随 WebDAV 同步），使歌词与网易云评论共享同一准确绑定。
	if cand.Source == "网易云音乐" && strings.TrimSpace(cand.ID) != "" && key != "" {
		_ = a.store.SetNetEaseBinding(key, library.NetEaseBinding{
			SongID: strings.TrimSpace(cand.ID),
			Title:  strings.TrimSpace(cand.Title),
			Artist: strings.TrimSpace(cand.Artist),
		})
		if a.commentsSvc != nil {
			a.commentsSvc.InvalidateCache()
		}
		if snap.Track != nil && snap.Track.Key() == key {
			a.dataMu.Lock()
			a.commentMatchSongID = strings.TrimSpace(cand.ID)
			a.commentMatchTitle = strings.TrimSpace(cand.Title)
			a.commentMatchArtist = strings.TrimSpace(cand.Artist)
			a.commentMatchManual = true
			a.commentMatchChecked = true
			sort := a.commentSort
			visible := a.commentVisible || fromComments
			a.dataMu.Unlock()
			if visible {
				a.loadCommentsForTrack(*snap.Track, comments.SourceNetEase, sort, true)
			}
		}
	}

	if fromComments {
		a.showToast("已绑定网易云歌曲：" + cand.Title)
		// 静默同步该网易云歌曲的歌词（仅在有同步歌词时替换，不打断用户当前阅读评论）。
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			doc, err := a.lyrics.LoadCandidate(ctx, cand)
			if err != nil || doc == nil || len(doc.Lines) == 0 {
				return
			}
			a.dataMu.Lock()
			if a.lyricTrackKey == key {
				a.lyricDoc = doc
			}
			a.dataMu.Unlock()
			a.notifyData()
			a.syncAuxWindows()
		}()
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		doc, err := a.lyrics.LoadCandidate(ctx, cand)
		toast := ""
		a.dataMu.Lock()
		if a.lyricTrackKey == key {
			a.lyricLoading = false
			if err == nil && doc != nil {
				a.lyricDoc = doc
				if len(doc.Lines) > 0 {
					toast = "已切换歌词：" + cand.Title
				} else {
					toast = "该版本暂无滚动歌词，可换选其他候选"
				}
			}
		}
		a.dataMu.Unlock()
		if toast != "" {
			a.showToast(toast)
		}
		a.notifyData()
		a.syncAuxWindows()
	}()
}

func (a *App) getCover(rawURL string) (*ui.Bitmap, s.Color) {
	bmp, _, accent := a.getCoverFull(rawURL)
	return bmp, accent
}

func (a *App) getCoverFull(rawURL string) (*ui.Bitmap, *ui.Bitmap, s.Color) {
	if rawURL == "" {
		return nil, nil, s.Hex("#2a2a30")
	}
	a.coverMu.RLock()
	if item, ok := a.covers[rawURL]; ok {
		a.coverMu.RUnlock()
		return item.bmp, item.backdrop, item.accent
	}
	loading := a.coverLoading[rawURL]
	a.coverMu.RUnlock()

	if !loading && !a.isHeadless {
		a.ensureCover(rawURL, "")
	}
	return nil, nil, s.Hex("#2a2a30")
}

func (a *App) ensureCover(rawURL string, artworkTrackKey string) {
	if rawURL == "" {
		return
	}
	a.coverMu.Lock()
	if item, ok := a.covers[rawURL]; ok {
		raw := item.raw
		a.coverMu.Unlock()
		if artworkTrackKey != "" && len(raw) > 0 {
			a.player.SetArtwork(artworkTrackKey, raw)
		}
		return
	}
	if a.coverLoading[rawURL] {
		a.coverMu.Unlock()
		return
	}
	a.coverLoading[rawURL] = true
	a.coverMu.Unlock()

	go func() {
		defer func() {
			a.coverMu.Lock()
			delete(a.coverLoading, rawURL)
			a.coverMu.Unlock()
		}()
		if a.coverSem != nil {
			a.coverSem <- struct{}{}
			defer func() { <-a.coverSem }()
		}

		fetchURL := rawURL
		if strings.HasPrefix(fetchURL, "http://") {
			fetchURL = "https://" + strings.TrimPrefix(fetchURL, "http://")
		}
		if strings.Contains(fetchURL, "hdslb.com") && !strings.Contains(fetchURL, "@") {
			if strings.Contains(fetchURL, "/bfs/face/") {
				fetchURL += "@160w_160h_1c.jpg"
			} else {
				fetchURL += "@400w_250h_1c.jpg"
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fetchURL, nil)
		if err != nil {
			return
		}
		req.Header.Set("User-Agent", bilibili.DefaultUserAgent)
		req.Header.Set("Referer", bilibili.DefaultReferer)
		resp, err := a.bili.HTTPClient().Do(req)
		if err != nil {
			return
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			return
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return
		}
		accent := extractDominantAccent(img)
		bmp := ui.NewBitmap(img)
		backdrop := blurCoverBackdrop(img)

		a.coverMu.Lock()
		if len(a.coverOrder) >= 120 {
			evict := a.coverOrder[0]
			a.coverOrder = a.coverOrder[1:]
			delete(a.covers, evict)
		}
		a.covers[rawURL] = &cachedCover{bmp: bmp, backdrop: backdrop, accent: accent, raw: data}
		a.coverOrder = append(a.coverOrder, rawURL)
		a.coverMu.Unlock()

		if artworkTrackKey != "" {
			a.player.SetArtwork(artworkTrackKey, data)
		}
		a.notifyCover()
	}()
}
