package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mybilibili/internal/bilibili"
)

// TestMobileDiscoverPersonalizedFeedE2E 端到端验证移动端首页个性化推流全链路：
// 收藏+搜词画像驱动「为你推荐」多路召回 -> 卡片点击「不感兴趣」即时移除且换一换不再出现 ->
// 点击「加载更多」无限流无重复追加 -> 切「关注更新」未登录引导与登录后动态翻页 -> 切「音乐热门」榜单。
func TestMobileDiscoverPersonalizedFeedE2E(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []string
	)
	recordReq := func(r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/x/frontend/finger/spi", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"data":{"b_3":"B3DISC","b_4":"B4DISC"}}`))
	})
	mux.HandleFunc("/bapis/bilibili.api.ticket.v1.Ticket/GenWebTicket", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"data":{"ticket":"TKDISC","ttl":259200,"nav":{"img":"https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png","sub":"https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png"}}}`))
	})
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"data":{"isLogin":false,"wbi_img":{"img_url":"https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png","sub_url":"https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png"}}}`))
	})
	mux.HandleFunc("/x/web-interface/wbi/index/top/feed/rcmd", func(w http.ResponseWriter, r *http.Request) {
		recordReq(r)
		idx := r.URL.Query().Get("fresh_idx")
		switch idx {
		case "1":
			_, _ = w.Write([]byte(`{"code":0,"data":{"item":[
				{"id":1001,"bvid":"BV1HOMEA0001","cid":11,"goto":"av","title":"个性化首页推荐甲","pic":"//i0.hdslb.com/h1.jpg","duration":240,"owner":{"mid":501,"name":"首页UP甲"},"rcmd_reason":{"content":"2万点赞"}},
				{"id":1002,"bvid":"BV1HOMEA0002","cid":12,"goto":"av","title":"个性化首页推荐乙","pic":"//i0.hdslb.com/h2.jpg","duration":215,"owner":{"mid":502,"name":"首页UP乙"}}
			]}}`))
		case "2":
			_, _ = w.Write([]byte(`{"code":0,"data":{"item":[
				{"id":1003,"bvid":"BV1HOMEB0001","cid":13,"goto":"av","title":"第二批首页新鲜推荐","pic":"//i0.hdslb.com/h3.jpg","duration":260,"owner":{"mid":503,"name":"新鲜UP丙"},"rcmd_reason":{"content":"猜你喜欢"}}
			]}}`))
		default:
			_, _ = w.Write([]byte(`{"code":0,"data":{"item":[
				{"id":1004,"bvid":"BV1HOMEC0001","cid":14,"goto":"av","title":"第三批换一换推荐","pic":"//i0.hdslb.com/h4.jpg","duration":230,"owner":{"mid":504,"name":"换一批UP"}}
			]}}`))
		}
	})
	mux.HandleFunc("/x/web-interface/archive/related", func(w http.ResponseWriter, r *http.Request) {
		recordReq(r)
		_, _ = w.Write([]byte(`{"code":0,"data":[
			{"bvid":"BV1RELJAY01","aid":2001,"cid":21,"title":"花海 无损纯享","pic":"//i0.hdslb.com/r1.jpg","duration":265,"videos":1,"owner":{"mid":601,"name":"华语音乐站"}},
			{"bvid":"BV1RELJAY02","aid":2002,"cid":22,"title":"稻香 现场合唱","pic":"//i0.hdslb.com/r2.jpg","duration":230,"videos":1,"owner":{"mid":602,"name":"现场收音机"}}
		]}`))
	})
	mux.HandleFunc("/x/web-interface/wbi/search/type", func(w http.ResponseWriter, r *http.Request) {
		recordReq(r)
		_, _ = w.Write([]byte(`{"code":0,"data":{"numResults":10,"numPages":1,"result":[
			{"bvid":"BV1JAZZREC1","aid":3001,"title":"深夜爵士钢琴独奏","author":"爵士夜店","mid":701,"pic":"//i0.hdslb.com/j1.jpg","duration":"05:12"}
		]}}`))
	})
	mux.HandleFunc("/x/web-interface/wbi/search/all/v2", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"data":{"result":[]}}`))
	})
	mux.HandleFunc("/x/web-interface/ranking/v2", func(w http.ResponseWriter, r *http.Request) {
		recordReq(r)
		_, _ = w.Write([]byte(`{"code":0,"data":{"list":[
			{"bvid":"BV1RANKTOP1","aid":4001,"cid":41,"title":"音乐区排行榜第一名","pic":"//i0.hdslb.com/rk1.jpg","duration":220,"videos":1,"owner":{"mid":801,"name":"榜单UP"}}
		]}}`))
	})
	mux.HandleFunc("/x/polymer/web-dynamic/v1/feed/all", func(w http.ResponseWriter, r *http.Request) {
		recordReq(r)
		if r.URL.Query().Get("offset") == "OFF2" {
			_, _ = w.Write([]byte(`{"code":0,"data":{"has_more":false,"offset":"","items":[
				{"modules":{"module_author":{"mid":902,"name":"关注音乐人B","pub_time":"昨天"},"module_dynamic":{"major":{"type":"MAJOR_TYPE_ARCHIVE","archive":{"aid":"5002","bvid":"BV1FOLLOW02","title":"关注第二页新单曲","cover":"//i0.hdslb.com/f2.jpg","duration":205}}}}}
			]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"has_more":true,"offset":"OFF2","items":[
			{"modules":{"module_author":{"mid":901,"name":"关注音乐人A","pub_time":"2小时前"},"module_dynamic":{"major":{"type":"MAJOR_TYPE_ARCHIVE","archive":{"aid":"5001","bvid":"BV1FOLLOW01","title":"关注UP主最新首发","cover":"//i0.hdslb.com/f1.jpg","duration":198}}}}}
		]}}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse srv url: %v", err)
	}

	tmp := t.TempDir()
	a, err := New(Options{
		StatePath:       filepath.Join(tmp, "state.json"),
		CacheDir:        filepath.Join(tmp, "cache"),
		Headless:        true,
		SkipAutoRefresh: true,
	})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	t.Cleanup(a.Close)

	a.bili.HTTPClient().Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Host, "hdslb.com") {
			return nil, errors.New("skip cover in offline e2e")
		}
		cloned := req.Clone(req.Context())
		cloned.URL.Scheme = srvURL.Scheme
		cloned.URL.Host = srvURL.Host
		return srv.Client().Transport.RoundTrip(cloned)
	})

	// 写入本地用户偏好种子（1 首收藏 + 1 条搜索历史），驱动「为你推荐」个性化召回
	_, _ = a.store.ToggleFavorite(bilibili.Track{BVID: "BV1SEEDJAY01", CID: 1, Title: "晴天 周杰伦", Artist: "周杰伦"})
	_ = a.store.RecordSearchHistory("爵士钢琴")

	tt := ui.NewTester(a.View, 390, 844)
	go a.LoadDiscover()
	waitUntilFrame(t, tt, 5*time.Second, func() bool {
		a.dataMu.RLock()
		defer a.dataMu.RUnlock()
		return !a.discoverLoading && len(a.discoverTracks) >= 4
	})

	for _, want := range []string{"为你推荐", "关注更新", "音乐热门", "根据你的听歌、收藏与 B 站画像实时推荐", "花海 无损纯享", "深夜爵士钢琴独奏"} {
		if !tt.HasText(want) {
			t.Fatalf("expected discover UI text %q, texts=%q", want, tt.Texts())
		}
	}

	// 1. 点击某张卡片的「不感兴趣」按钮：立即从首页移除并持久化拉黑，且不触发播放
	a.dataMu.RLock()
	targetDislike := a.discoverTracks[0]
	beforeCount := len(a.discoverTracks)
	a.dataMu.RUnlock()
	scrollAndClick(t, tt, "不感兴趣 "+targetDislike.DisplayTitle())
	tt.Frame()
	a.dataMu.RLock()
	afterCount := len(a.discoverTracks)
	stillPresent := false
	for _, tr := range a.discoverTracks {
		if tr.BVID == targetDislike.BVID {
			stillPresent = true
		}
	}
	a.dataMu.RUnlock()
	if stillPresent || afterCount != beforeCount-1 {
		t.Fatalf("expected disliked track %s removed immediately, before=%d after=%d still=%v", targetDislike.BVID, beforeCount, afterCount, stillPresent)
	}
	if _, ok := a.store.TasteProfile().DislikedBVIDs[targetDislike.BVID]; !ok {
		t.Fatalf("expected disliked track %s persisted in TasteProfile", targetDislike.BVID)
	}

	// 2. 点击「加载更多」追加第二批不重复推荐
	scrollAndClick(t, tt, "加载更多")
	waitUntilFrame(t, tt, 5*time.Second, func() bool {
		a.dataMu.RLock()
		defer a.dataMu.RUnlock()
		if a.discoverLoadingMore {
			return false
		}
		for _, tr := range a.discoverTracks {
			if tr.BVID == "BV1HOMEB0001" {
				return true
			}
		}
		return false
	})
	a.dataMu.RLock()
	for _, tr := range a.discoverTracks {
		if tr.BVID == targetDislike.BVID {
			a.dataMu.RUnlock()
			t.Fatalf("disliked track %s reappeared after LoadMoreDiscover", targetDislike.BVID)
		}
	}
	a.dataMu.RUnlock()

	// 3. 滚回顶部切到「关注更新」（未登录状态应引导登录）
	tt.Scroll(ui.Point{X: 195, Y: 420}, 0, 1400)
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("关注更新"); err != nil {
		t.Fatalf("click 关注更新: %v", err)
	}
	waitUntilFrame(t, tt, 5*time.Second, func() bool {
		a.dataMu.RLock()
		defer a.dataMu.RUnlock()
		return a.discoverTab == DiscoverFollowing && !a.discoverLoading
	})
	if !tt.HasText("登录后查看关注更新") || !tt.HasText("登录 B 站") {
		t.Fatalf("expected login prompt on guest Following tab, texts=%q", tt.Texts())
	}

	// 模拟已登录后刷新「关注更新」并点击「加载更多」翻页
	a.bili.SetSession(bilibili.Session{SESSDATA: "SESS", DedeUserID: "999"})
	a.dataMu.Lock()
	a.user = &bilibili.UserInfo{MID: 999, Name: "测试听众"}
	a.dataMu.Unlock()
	go a.LoadDiscover()
	waitUntilFrame(t, tt, 5*time.Second, func() bool {
		a.dataMu.RLock()
		defer a.dataMu.RUnlock()
		return !a.discoverLoading && len(a.discoverTracks) == 1 && a.discoverTracks[0].BVID == "BV1FOLLOW01"
	})
	scrollAndClick(t, tt, "加载更多")
	waitUntilFrame(t, tt, 5*time.Second, func() bool {
		a.dataMu.RLock()
		defer a.dataMu.RUnlock()
		return !a.discoverLoadingMore && len(a.discoverTracks) == 2 && !a.discoverHasMore
	})
	if !tt.HasText("关注第二页新单曲") {
		t.Fatalf("expected page 2 following track visible, texts=%q", tt.Texts())
	}

	// 4. 切换到「音乐热门」确认经典榜单仍可用
	tt.Scroll(ui.Point{X: 195, Y: 420}, 0, 1200)
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("音乐热门"); err != nil {
		t.Fatalf("click 音乐热门: %v", err)
	}
	waitUntilFrame(t, tt, 5*time.Second, func() bool {
		a.dataMu.RLock()
		defer a.dataMu.RUnlock()
		return a.discoverTab == DiscoverTrending && !a.discoverLoading && len(a.discoverTracks) == 1
	})
	if !tt.HasText("音乐区排行榜第一名") {
		t.Fatalf("expected ranking track on 音乐热门 tab, texts=%q", tt.Texts())
	}

	mu.Lock()
	joined := strings.Join(requests, "\n")
	mu.Unlock()
	for _, want := range []string{
		"/x/web-interface/wbi/index/top/feed/rcmd?",
		"/x/web-interface/archive/related?bvid=BV1SEEDJAY01",
		"/x/polymer/web-dynamic/v1/feed/all?type=video",
		"offset=OFF2",
		"/x/web-interface/ranking/v2?",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected discover request trace to contain %q, got:\n%s", want, joined)
		}
	}
}

// TestMobileDiscoverLiveFeedE2E 在 MYBILI_LIVE=1 下直连真实 B 站验证多路个性化推荐、加载更多与换一换刷新。
func TestMobileDiscoverLiveFeedE2E(t *testing.T) {
	if os.Getenv("MYBILI_LIVE") != "1" {
		t.Skip("set MYBILI_LIVE=1 to run live discover recommendation E2E")
	}
	tmp := t.TempDir()
	a, err := New(Options{
		StatePath:       filepath.Join(tmp, "state.json"),
		CacheDir:        filepath.Join(tmp, "cache"),
		Headless:        true,
		SkipAutoRefresh: true,
	})
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	t.Cleanup(a.Close)

	_, _ = a.store.ToggleFavorite(bilibili.Track{BVID: "BV1BZbSzZEGT", Title: "晴天 周杰伦", Artist: "周杰伦"})
	_ = a.store.RecordSearchHistory("YOASOBI")

	tt := ui.NewTester(a.View, 390, 844)
	go a.LoadDiscover()
	waitUntilFrame(t, tt, 20*time.Second, func() bool {
		a.dataMu.RLock()
		defer a.dataMu.RUnlock()
		return !a.discoverLoading && len(a.discoverTracks) > 0
	})

	a.dataMu.RLock()
	batch1 := append([]bilibili.Track(nil), a.discoverTracks...)
	personalized := a.discoverPersonalized
	a.dataMu.RUnlock()
	if !personalized || len(batch1) < 12 {
		t.Fatalf("expected personalized batch >= 12 tracks, got personalized=%v len=%d", personalized, len(batch1))
	}

	// 加载更多验证无重复增长
	a.LoadMoreDiscover()
	waitUntilFrame(t, tt, 20*time.Second, func() bool {
		a.dataMu.RLock()
		defer a.dataMu.RUnlock()
		return !a.discoverLoadingMore && len(a.discoverTracks) > len(batch1)
	})
	a.dataMu.RLock()
	expanded := append([]bilibili.Track(nil), a.discoverTracks...)
	a.dataMu.RUnlock()
	seen := make(map[string]struct{}, len(expanded))
	for _, tr := range expanded {
		if _, dup := seen[tr.BVID]; dup {
			t.Fatalf("duplicate BVID in expanded discover feed: %s", tr.BVID)
		}
		seen[tr.BVID] = struct{}{}
	}

	// 换一换验证曝光冷却与 freshIdx 轮换带来新内容
	go a.LoadDiscover()
	waitUntilFrame(t, tt, 20*time.Second, func() bool {
		a.dataMu.RLock()
		defer a.dataMu.RUnlock()
		return !a.discoverLoading && len(a.discoverTracks) > 0 && len(a.discoverTracks) <= 18
	})
	a.dataMu.RLock()
	batch2 := append([]bilibili.Track(nil), a.discoverTracks...)
	a.dataMu.RUnlock()
	b1Set := make(map[string]struct{}, len(batch1))
	for _, tr := range batch1 {
		b1Set[tr.BVID] = struct{}{}
	}
	novel := 0
	for _, tr := range batch2 {
		if _, existed := b1Set[tr.BVID]; !existed {
			novel++
		}
	}
	if novel == 0 {
		t.Fatalf("expected fresh items after swap refresh, got 0 novel items")
	}
	t.Logf("Live discover E2E OK: batch1=%d -> expanded=%d -> swap=%d (%d novel vs batch1)", len(batch1), len(expanded), len(batch2), novel)
}
