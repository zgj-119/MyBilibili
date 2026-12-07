package recommend

import (
	"context"
	"fmt"
	"testing"
	"time"

	"mybilibili/internal/bilibili"
	"mybilibili/internal/library"
)

type fakeProvider struct {
	loggedIn bool
	home     map[int][]bilibili.Track
	related  map[string][]bilibili.Track
	search   map[string][]bilibili.Track
	ranking  []bilibili.Track
}

func (f *fakeProvider) Session() bilibili.Session {
	if f.loggedIn {
		return bilibili.Session{SESSDATA: "s", DedeUserID: "1"}
	}
	return bilibili.Session{}
}

func (f *fakeProvider) HomeFeed(_ context.Context, freshIdx int) ([]bilibili.Track, error) {
	return append([]bilibili.Track(nil), f.home[freshIdx]...), nil
}

func (f *fakeProvider) RelatedVideos(_ context.Context, bvid string) ([]bilibili.Track, error) {
	return append([]bilibili.Track(nil), f.related[bvid]...), nil
}

func (f *fakeProvider) SearchVideosPage(_ context.Context, keyword string, _ int, _ bilibili.SearchOrder) (bilibili.SearchPage, error) {
	return bilibili.SearchPage{Tracks: append([]bilibili.Track(nil), f.search[keyword]...)}, nil
}

func (f *fakeProvider) MusicRanking(_ context.Context) ([]bilibili.Track, error) {
	return append([]bilibili.Track(nil), f.ranking...), nil
}

func TestExtractTokens(t *testing.T) {
	toks := ExtractTokens("【4K修复】周杰伦 - 晴天 (Official MV) 高清无损", "周杰伦")
	foundJay, foundSong := false, false
	for _, tok := range toks {
		if tok == "周杰伦" {
			foundJay = true
		}
		if tok == "晴天" {
			foundSong = true
		}
		if tok == "4k" || tok == "高清" || tok == "official" {
			t.Fatalf("stopword leaked into tokens: %v", toks)
		}
	}
	if !foundJay || !foundSong {
		t.Fatalf("expected 周杰伦 and 晴天 in tokens, got %v", toks)
	}
}

func TestPersonalizedFeedDiffersByUserTasteAndRespectsDislikeAndSeen(t *testing.T) {
	prov := &fakeProvider{
		home: map[int][]bilibili.Track{
			1: {
				{BVID: "BV1HOME00001", Title: "首页随机推荐1", Artist: "随机UP1", Source: "猜你喜欢"},
				{BVID: "BV1HOME00002", Title: "首页随机推荐2", Artist: "随机UP2", Source: "猜你喜欢"},
			},
		},
		related: map[string][]bilibili.Track{
			"BV1SEEDJAY01": {
				{BVID: "BV1JAYREL001", Title: "花海 周杰伦", Artist: "杰伦乐迷"},
				{BVID: "BV1JAYREL002", Title: "七里香 现场", Artist: "杰伦乐迷"},
				{BVID: "BV1JAYREL003", Title: "夜曲 钢琴版", Artist: "杰伦乐迷"},
				{BVID: "BV1JAYREL004", Title: "稻香 翻唱", Artist: "吉他小哥"},
				{BVID: "BV1DISLIKED1", Title: "用户不喜欢的视频", Artist: "讨厌UP"},
			},
			"BV1SEEDANIME": {
				{BVID: "BV1ANIMEREL1", Title: "YOASOBI 群青 Live", Artist: "日音站"},
				{BVID: "BV1ANIMEREL2", Title: "米津玄师 Lemon", Artist: "日音电台"},
			},
		},
		search: map[string][]bilibili.Track{
			"爵士钢琴": {
				{BVID: "BV1JAZZ00001", Title: "深夜爵士钢琴独奏", Artist: "爵士酒馆"},
			},
		},
		ranking: []bilibili.Track{
			{BVID: "BV1RANK00001", Title: "榜单热曲1", Artist: "榜单UP1"},
			{BVID: "BV1RANK00002", Title: "榜单热曲2", Artist: "榜单UP2"},
			{BVID: "BV1RANK00003", Title: "榜单热曲3", Artist: "榜单UP3"},
		},
	}

	eng := NewEngine(prov)

	// 用户 A：喜欢周杰伦 + 搜过爵士钢琴，且明确点过 BV1DISLIKED1 不感兴趣
	userABatch, err := eng.BuildForYou(context.Background(), FeedRequest{
		Favorites:     []bilibili.Track{{BVID: "BV1SEEDJAY01", Title: "晴天 周杰伦", Artist: "周杰伦"}},
		SearchHistory: []string{"爵士钢琴"},
		Taste: library.TasteProfile{
			ArtistScores:  map[string]float64{"吉他小哥": 6.0},
			DislikedBVIDs: map[string]time.Time{"BV1DISLIKED1": time.Now()},
		},
		BatchSize: 8,
		FreshIdx:  1,
		Seed:      42,
	})
	if err != nil {
		t.Fatalf("BuildForYou userA: %v", err)
	}
	if !userABatch.Personalized || userABatch.SeedsUsed != 1 {
		t.Fatalf("expected userA personalized with 1 seed, got %+v", userABatch)
	}

	// 验证不感兴趣视频已被彻底屏蔽、同一 UP 主（杰伦乐迷）最多出现 2 次且不相邻
	jayFanCount := 0
	for i, tr := range userABatch.Tracks {
		if tr.BVID == "BV1DISLIKED1" {
			t.Fatalf("disliked BVID leaked into feed")
		}
		if tr.Artist == "杰伦乐迷" {
			jayFanCount++
			if i > 0 && userABatch.Tracks[i-1].Artist == "杰伦乐迷" {
				t.Fatalf("same artist appeared back-to-back at %d: %+v", i, userABatch.Tracks)
			}
		}
	}
	if jayFanCount > 2 {
		t.Fatalf("expected artist diversity cap <=2, got %d", jayFanCount)
	}

	// 用户 B：喜欢日音动漫（完全不同的兴趣）
	userBBatch, err := eng.BuildForYou(context.Background(), FeedRequest{
		History: []bilibili.Track{{BVID: "BV1SEEDANIME", Title: "YOASOBI Idol", Artist: "YOASOBI"}},
		Taste: library.TasteProfile{
			ArtistScores: map[string]float64{"日音站": 5.0},
		},
		BatchSize: 8,
		FreshIdx:  1,
		Seed:      42,
	})
	if err != nil {
		t.Fatalf("BuildForYou userB: %v", err)
	}
	if len(userABatch.Tracks) == 0 || len(userBBatch.Tracks) == 0 {
		t.Fatalf("expected non-empty feeds for both users")
	}
	if userABatch.Tracks[0].BVID == userBBatch.Tracks[0].BVID {
		t.Fatalf("expected distinct top recommendations for different user tastes, both got %s", userABatch.Tracks[0].BVID)
	}

	// 验证曝光冷却：把第一批前 3 条放进 SeenBVIDs 后，未曝光的条目应排到前面
	seen := make([]string, 0, 3)
	for i := 0; i < 3 && i < len(userABatch.Tracks); i++ {
		seen = append(seen, userABatch.Tracks[i].BVID)
	}
	freshBatch, err := eng.BuildForYou(context.Background(), FeedRequest{
		Favorites: []bilibili.Track{{BVID: "BV1SEEDJAY01", Title: "晴天 周杰伦", Artist: "周杰伦"}},
		Taste: library.TasteProfile{
			SeenBVIDs:     seen,
			DislikedBVIDs: map[string]time.Time{"BV1DISLIKED1": time.Now()},
		},
		BatchSize: 8,
		FreshIdx:  1,
		Seed:      42,
	})
	if err != nil {
		t.Fatalf("BuildForYou fresh: %v", err)
	}
	seenMap := map[string]bool{}
	for _, bv := range seen {
		seenMap[bv] = true
	}
	if seenMap[freshBatch.Tracks[0].BVID] {
		t.Fatalf("expected unseen candidate prioritized at top after impression decay, got seen %s (%s)", freshBatch.Tracks[0].BVID, fmt.Sprint(seen))
	}
}
