package recommend

import (
	"context"
	"math"
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"mybilibili/internal/bilibili"
	"mybilibili/internal/library"
)

// Provider 抽象推荐引擎所需的 B 站召回接口（*bilibili.Client 直接满足）。
type Provider interface {
	Session() bilibili.Session
	HomeFeed(ctx context.Context, freshIdx int) ([]bilibili.Track, error)
	RelatedVideos(ctx context.Context, bvid string) ([]bilibili.Track, error)
	SearchVideosPage(ctx context.Context, keyword string, page int, order bilibili.SearchOrder) (bilibili.SearchPage, error)
	MusicRanking(ctx context.Context) ([]bilibili.Track, error)
}

// FeedRequest 描述一次「为你推荐」多路召回与重排的上下文输入。
type FeedRequest struct {
	Favorites     []bilibili.Track
	History       []bilibili.Track
	Playlists     []library.Playlist
	SearchHistory []string
	Taste         library.TasteProfile
	ExcludeBVIDs  map[string]struct{}
	BatchSize     int
	FreshIdx      int
	Seed          int64
}

// FeedBatch 表示一页完成个性化重排与多样性打散后的推荐结果。
type FeedBatch struct {
	Tracks       []bilibili.Track
	Personalized bool
	SeedsUsed    int
	HasMore      bool
}

type channelKind int

const (
	chanExplore channelKind = iota
	chanHomeFeed
	chanSearch
	chanRelated
)

type candidate struct {
	track   bilibili.Track
	channel channelKind
	reason  string
	score   float64
	seen    bool
}

type seedTrack struct {
	track  bilibili.Track
	weight float64
	reason string
}

// Engine 实现类 B 站 / X 的多路召回、本地兴趣重排、曝光衰减与多样性打散推流引擎。
type Engine struct {
	provider Provider
	freshSeq atomic.Int64

	rankMu     sync.RWMutex
	rankTracks []bilibili.Track
	rankAt     time.Time
}

// NewEngine 创建个性化推荐引擎。
func NewEngine(provider Provider) *Engine {
	return &Engine{provider: provider}
}

var (
	reBracketNoise = regexp.MustCompile(`【[^】]*】|\[[^\]]*\]|（[^）]*）|\([^)]*\)`)
	reTokenSplit   = regexp.MustCompile(`[\s/\\|·•\-—–_~+:,;!?，。！？、：《》「」『』"']+`)
	stopTokens     = map[string]struct{}{
		"4k": {}, "8k": {}, "60fps": {}, "1080p": {}, "2160p": {}, "hi-res": {}, "hires": {}, "flac": {},
		"mv": {}, "pv": {}, "live": {}, "official": {}, "music": {}, "video": {}, "audio": {}, "cover": {},
		"ver": {}, "version": {}, "feat": {}, "full": {}, "hd": {}, "hq": {}, "lyrics": {}, "lyric": {},
		"官方": {}, "完整版": {}, "高清": {}, "无损": {}, "修复": {}, "音质": {}, "纯享": {}, "现场": {},
		"翻唱": {}, "歌曲": {}, "音乐": {}, "原版": {}, "歌词": {}, "视频": {}, "合集": {}, "精选": {},
		"盘点": {}, "歌单": {}, "专辑": {}, "单曲": {}, "伴奏": {}, "弹唱": {}, "混剪": {}, "推荐": {},
		"bilibili": {}, "b站": {},
	}
)

// ExtractTokens 从标题和 UP 主/歌手名中提取用于本地兴趣画像的干净主题词。
func ExtractTokens(title, artist string) []string {
	cleaned := reBracketNoise.ReplaceAllString(title, " ")
	rawParts := reTokenSplit.Split(cleaned+" "+artist, -1)
	seen := make(map[string]struct{}, 8)
	out := make([]string, 0, 6)
	for _, p := range rawParts {
		tok := strings.ToLower(strings.TrimSpace(p))
		if tok == "" {
			continue
		}
		if _, isStop := stopTokens[tok]; isStop {
			continue
		}
		runes := []rune(tok)
		if hasCJK(runes) {
			if len(runes) < 2 || len(runes) > 12 {
				continue
			}
		} else {
			if len(runes) < 3 || len(runes) > 20 || isAllDigits(runes) {
				continue
			}
		}
		if _, dup := seen[tok]; dup {
			continue
		}
		seen[tok] = struct{}{}
		out = append(out, tok)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func hasCJK(runes []rune) bool {
	for _, r := range runes {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return true
		}
	}
	return false
}

func isAllDigits(runes []rune) bool {
	for _, r := range runes {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func normalizeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxLen {
		return string(r)
	}
	return string(r[:maxLen]) + "…"
}

func selectSeeds(req FeedRequest, maxSeeds int, rng *rand.Rand) []seedTrack {
	if maxSeeds <= 0 {
		return nil
	}
	byBV := make(map[string]seedTrack)
	add := func(tr bilibili.Track, w float64, reason string) {
		if tr.BVID == "" {
			return
		}
		if _, disliked := req.Taste.DislikedBVIDs[tr.BVID]; disliked {
			return
		}
		if aKey := normalizeKey(tr.Artist); aKey != "" {
			if _, badArtist := req.Taste.DislikedArtists[aKey]; badArtist {
				return
			}
			if sc := req.Taste.ArtistScores[aKey]; sc > 0 {
				w += math.Min(sc*0.25, 2.5)
			}
		}
		if cur, exists := byBV[tr.BVID]; !exists || w > cur.weight {
			byBV[tr.BVID] = seedTrack{track: tr, weight: w, reason: reason}
		}
	}

	// 1. 收藏（最高正向信号，越新权重越高）
	for i, tr := range req.Favorites {
		if i >= 30 {
			break
		}
		decay := math.Pow(0.95, float64(i))
		add(tr, 4.5*decay+0.8, "基于收藏")
	}
	// 2. 最近播放历史（强时效信号）
	for i, tr := range req.History {
		if i >= 25 {
			break
		}
		decay := math.Pow(0.92, float64(i))
		add(tr, 4.0*decay+0.5, "相似推荐")
	}
	// 3. 本地自建歌单
	for _, pl := range req.Playlists {
		for i, tr := range pl.Tracks {
			if i >= 15 {
				break
			}
			add(tr, 2.8, "歌单延伸")
		}
	}

	if len(byBV) == 0 {
		return nil
	}
	pool := make([]seedTrack, 0, len(byBV))
	for _, st := range byBV {
		pool = append(pool, st)
	}
	// 稳定排序后按加权无放回采样，优先覆盖不同 UP 主以扩展用户兴趣面。
	sort.Slice(pool, func(i, j int) bool {
		if pool[i].weight != pool[j].weight {
			return pool[i].weight > pool[j].weight
		}
		return pool[i].track.BVID < pool[j].track.BVID
	})

	picked := make([]seedTrack, 0, maxSeeds)
	usedArtists := make(map[string]struct{}, maxSeeds)
	remaining := append([]seedTrack(nil), pool...)
	for len(picked) < maxSeeds && len(remaining) > 0 {
		// 先在未命中过的 UP 主里按权重抽样，若全重复再放宽。
		cands := make([]int, 0, len(remaining))
		totalW := 0.0
		for idx, st := range remaining {
			ak := normalizeKey(st.track.Artist)
			if ak != "" {
				if _, dup := usedArtists[ak]; dup {
					continue
				}
			}
			cands = append(cands, idx)
			totalW += math.Max(0.1, st.weight)
		}
		if len(cands) == 0 {
			for idx, st := range remaining {
				cands = append(cands, idx)
				totalW += math.Max(0.1, st.weight)
			}
		}
		target := rng.Float64() * totalW
		chosenPos := cands[0]
		acc := 0.0
		for _, idx := range cands {
			acc += math.Max(0.1, remaining[idx].weight)
			if acc >= target {
				chosenPos = idx
				break
			}
		}
		st := remaining[chosenPos]
		picked = append(picked, st)
		if ak := normalizeKey(st.track.Artist); ak != "" {
			usedArtists[ak] = struct{}{}
		}
		remaining = append(remaining[:chosenPos], remaining[chosenPos+1:]...)
	}
	return picked
}

func (e *Engine) cachedRanking(ctx context.Context) ([]bilibili.Track, error) {
	e.rankMu.RLock()
	if len(e.rankTracks) > 0 && time.Since(e.rankAt) < 15*time.Minute {
		cp := append([]bilibili.Track(nil), e.rankTracks...)
		e.rankMu.RUnlock()
		return cp, nil
	}
	e.rankMu.RUnlock()

	tracks, err := e.provider.MusicRanking(ctx)
	if err != nil {
		return nil, err
	}
	e.rankMu.Lock()
	e.rankTracks = append([]bilibili.Track(nil), tracks...)
	e.rankAt = time.Now()
	e.rankMu.Unlock()
	return tracks, nil
}

// BuildForYou 并发执行多路召回（B 站个性推荐流 + 本地行为图谱相关推荐 + 搜索兴趣延伸 + 热门探索），
// 再结合本地兴趣画像、曝光冷却、负反馈屏蔽与 UP 主多样性打散生成一页「为你推荐」流。
func (e *Engine) BuildForYou(ctx context.Context, req FeedRequest) (FeedBatch, error) {
	batchSize := req.BatchSize
	if batchSize <= 0 {
		batchSize = 18
	}
	freshIdx := req.FreshIdx
	if freshIdx <= 0 {
		freshIdx = int(e.freshSeq.Add(1))
	}
	rngSeed := req.Seed
	if rngSeed == 0 {
		rngSeed = time.Now().UnixNano() ^ int64(freshIdx)*7919
	}
	rng := rand.New(rand.NewSource(rngSeed))

	loggedIn := e.provider.Session().LoggedIn()
	seeds := selectSeeds(req, 3, rng)

	// 挑选 1 个近期搜索词做兴趣延伸（随 freshIdx 轮换，避免每次搜同一个词）
	var searchKW string
	var searchPageNum int
	if len(req.SearchHistory) > 0 {
		idx := (freshIdx - 1) % len(req.SearchHistory)
		searchKW = strings.TrimSpace(req.SearchHistory[idx])
		searchPageNum = 1 + ((freshIdx-1)/len(req.SearchHistory))%2
	}

	recallCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	var (
		mu         sync.Mutex
		wg         sync.WaitGroup
		candidates []candidate
		firstErr   error
	)
	addCandidates := func(list []bilibili.Track, ch channelKind, defaultReason string, capN int) {
		mu.Lock()
		defer mu.Unlock()
		n := len(list)
		if capN > 0 && n > capN {
			n = capN
		}
		for i := 0; i < n; i++ {
			tr := list[i]
			if tr.BVID == "" {
				continue
			}
			reason := defaultReason
			if reason == "" {
				reason = tr.Source
			}
			candidates = append(candidates, candidate{
				track:   tr,
				channel: ch,
				reason:  reason,
			})
		}
	}
	setErr := func(err error) {
		if err == nil {
			return
		}
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
	}

	// 召回通道 1：B 站首页个性推流（登录态自带账号画像，每次 freshIdx 换新批次）
	wg.Add(1)
	go func() {
		defer wg.Done()
		list, err := e.provider.HomeFeed(recallCtx, freshIdx)
		if err != nil {
			setErr(err)
			return
		}
		addCandidates(list, chanHomeFeed, "", 16)
	}()

	// 召回通道 2：基于用户收藏 / 听歌历史 / 歌单种子的图谱相关推荐（无需登录也可高度个性化）
	for _, s := range seeds {
		seed := s
		wg.Add(1)
		go func() {
			defer wg.Done()
			list, err := e.provider.RelatedVideos(recallCtx, seed.track.BVID)
			if err != nil {
				setErr(err)
				return
			}
			addCandidates(list, chanRelated, seed.reason, 18)
		}()
	}

	// 召回通道 3：搜索历史兴趣延伸
	if searchKW != "" {
		kw := searchKW
		pg := searchPageNum
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := e.provider.SearchVideosPage(recallCtx, kw, pg, bilibili.SearchOrderDefault)
			if err != nil {
				return
			}
			addCandidates(res.Tracks, chanSearch, "搜过 · "+truncateRunes(kw, 6), 14)
		}()
	}

	// 召回通道 4：音乐区热门探索池（15 分钟内存缓存，保证冷启动体验与防信息茧房探索位）
	wg.Add(1)
	go func() {
		defer wg.Done()
		list, err := e.cachedRanking(recallCtx)
		if err != nil {
			setErr(err)
			return
		}
		addCandidates(list, chanExplore, "音乐热门", 40)
	}()

	wg.Wait()

	personalized := loggedIn || len(seeds) > 0 || searchKW != "" || len(req.Taste.ArtistScores) > 0
	ranked := rankAndDiversify(candidates, req, loggedIn, personalized, batchSize, rng)
	if len(ranked) == 0 && firstErr != nil {
		return FeedBatch{}, firstErr
	}

	return FeedBatch{
		Tracks:       ranked,
		Personalized: personalized,
		SeedsUsed:    len(seeds),
		HasMore:      len(ranked) > 0,
	}, nil
}

func rankAndDiversify(raw []candidate, req FeedRequest, loggedIn, personalized bool, batchSize int, rng *rand.Rand) []bilibili.Track {
	seenSet := make(map[string]struct{}, len(req.Taste.SeenBVIDs))
	for _, bv := range req.Taste.SeenBVIDs {
		seenSet[bv] = struct{}{}
	}
	histSet := make(map[string]struct{}, len(req.History))
	for _, tr := range req.History {
		histSet[tr.BVID] = struct{}{}
	}
	favSet := make(map[string]struct{}, len(req.Favorites))
	for _, tr := range req.Favorites {
		favSet[tr.BVID] = struct{}{}
	}

	// 按 BVID 去重并保留更高分/更强个性化来源的候选
	bestByBV := make(map[string]candidate, len(raw))
	for _, c := range raw {
		bv := c.track.BVID
		if bv == "" {
			continue
		}
		if _, blocked := req.Taste.DislikedBVIDs[bv]; blocked {
			continue
		}
		if _, excluded := req.ExcludeBVIDs[bv]; excluded {
			continue
		}

		score := channelBaseScore(c.channel, loggedIn)

		// UP 主亲和度与负反馈惩罚
		if aKey := normalizeKey(c.track.Artist); aKey != "" {
			if sc, ok := req.Taste.ArtistScores[aKey]; ok {
				score += clampFloat(sc*0.45, -4.5, 5.5)
			}
			if _, dislikedArtist := req.Taste.DislikedArtists[aKey]; dislikedArtist {
				score -= 5.0
			}
		}

		// 标题与搜索主题词亲和度
		toks := ExtractTokens(c.track.Title, c.track.Artist)
		if len(toks) > 0 && len(req.Taste.KeywordScores) > 0 {
			tokScores := make([]float64, 0, len(toks))
			for _, tok := range toks {
				if v, ok := req.Taste.KeywordScores[tok]; ok && v != 0 {
					tokScores = append(tokScores, v)
				}
			}
			sort.Slice(tokScores, func(i, j int) bool { return tokScores[i] > tokScores[j] })
			sum := 0.0
			for i := 0; i < len(tokScores) && i < 3; i++ {
				sum += tokScores[i]
			}
			score += clampFloat(sum*0.35, -2.5, 3.5)
		}

		// 曝光冷却与已听新鲜度惩罚（确保每次「换一换」与重进首页都能刷到新内容）
		if _, seen := seenSet[bv]; seen {
			c.seen = true
			score -= 6.0
		}
		if _, played := histSet[bv]; played {
			score -= 3.0
		}
		if _, faved := favSet[bv]; faved {
			score -= 1.5
		}

		// 轻度随机探索扰动，让同分档内容每次刷新自然轮换
		score += rng.Float64() * 1.4
		c.score = score

		if prev, exists := bestByBV[bv]; !exists || c.score > prev.score || (c.channel > prev.channel && math.Abs(c.score-prev.score) < 0.5) {
			bestByBV[bv] = c
		}
	}

	if len(bestByBV) == 0 {
		return nil
	}

	pool := make([]candidate, 0, len(bestByBV))
	for _, c := range bestByBV {
		pool = append(pool, c)
	}
	sort.Slice(pool, func(i, j int) bool {
		if pool[i].score != pool[j].score {
			return pool[i].score > pool[j].score
		}
		return pool[i].track.BVID < pool[j].track.BVID
	})

	// 多样性打散重排：
	// 1. 同一 UP 主不连续出现，且单批最多出现 2 条（若候选不足再放宽）
	// 2. 在个性化流中保留约 15%~20% 的新鲜探索槽位（来自 HomeFeed/Explore 的陌生未曝光内容），避免信息茧房
	picked := make([]candidate, 0, min(batchSize, len(pool)))
	used := make(map[string]bool, len(pool))
	artistCount := make(map[string]int, batchSize)

	canPick := func(c candidate, strict bool) bool {
		if used[c.track.BVID] {
			return false
		}
		if !strict {
			return true
		}
		ak := normalizeKey(c.track.Artist)
		if ak == "" {
			return true
		}
		if artistCount[ak] >= 2 {
			return false
		}
		if len(picked) > 0 && normalizeKey(picked[len(picked)-1].track.Artist) == ak {
			return false
		}
		return true
	}

	pickFirst := func(pred func(candidate) bool, strict bool) bool {
		for _, c := range pool {
			if !canPick(c, strict) {
				continue
			}
			if pred != nil && !pred(c) {
				continue
			}
			used[c.track.BVID] = true
			if ak := normalizeKey(c.track.Artist); ak != "" {
				artistCount[ak]++
			}
			picked = append(picked, c)
			return true
		}
		return false
	}

	isExploreSlot := func(pos int) bool {
		return personalized && (pos == 5 || pos == 11 || pos == 16)
	}
	isFreshExplore := func(c candidate) bool {
		return !c.seen && (c.channel == chanExplore || c.channel == chanHomeFeed)
	}

	for len(picked) < batchSize && len(picked) < len(pool) {
		pos := len(picked)
		if isExploreSlot(pos) {
			if pickFirst(isFreshExplore, true) {
				continue
			}
		}
		if pickFirst(nil, true) {
			continue
		}
		if !pickFirst(nil, false) {
			break
		}
	}

	out := make([]bilibili.Track, 0, len(picked))
	for _, c := range picked {
		tr := c.track
		if strings.TrimSpace(c.reason) != "" {
			tr.Source = strings.TrimSpace(c.reason)
		}
		out = append(out, tr)
	}
	return out
}

func channelBaseScore(ch channelKind, loggedIn bool) float64 {
	switch ch {
	case chanRelated:
		return 5.2
	case chanHomeFeed:
		if loggedIn {
			return 4.8
		}
		return 3.0
	case chanSearch:
		return 4.0
	default:
		return 2.2
	}
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
