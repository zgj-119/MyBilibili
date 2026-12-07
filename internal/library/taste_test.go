package library

import (
	"fmt"
	"path/filepath"
	"testing"

	"mybilibili/internal/bilibili"
)

func TestTasteProfilePersistenceAndBounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	// 收藏与加歌单自动提升 UP 主亲和度
	tr := bilibili.Track{BVID: "BV1TASTE0001", CID: 1, Title: "晴天", Artist: "周杰伦"}
	if liked, err := st.ToggleFavorite(tr); err != nil || !liked {
		t.Fatalf("ToggleFavorite: liked=%v err=%v", liked, err)
	}
	if err := st.RecordTasteSignal("周杰伦", []string{"晴天", "华语"}, 2.0); err != nil {
		t.Fatalf("RecordTasteSignal: %v", err)
	}

	// 不感兴趣拉黑 BVID 并惩罚 UP 主
	bad := bilibili.Track{BVID: "BV1BAD00001", Title: "不想看", Artist: "无关UP"}
	if err := st.MarkNotInterested(bad, []string{"不想看"}); err != nil {
		t.Fatalf("MarkNotInterested: %v", err)
	}

	// 曝光队列有界上限（200 条 FIFO）
	var batch []string
	for i := 0; i < 230; i++ {
		batch = append(batch, fmt.Sprintf("BV1SEEN%05d", i))
	}
	if err := st.RecordFeedImpressions(batch); err != nil {
		t.Fatalf("RecordFeedImpressions: %v", err)
	}

	// 重新从磁盘加载验证完整持久化
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	tp := reopened.TasteProfile()
	if tp.ArtistScores["周杰伦"] < 5.5 {
		t.Fatalf("expected 周杰伦 affinity >= 5.5, got %v", tp.ArtistScores["周杰伦"])
	}
	if _, ok := tp.DislikedBVIDs["BV1BAD00001"]; !ok {
		t.Fatalf("expected BV1BAD00001 in persisted DislikedBVIDs")
	}
	if _, ok := tp.DislikedArtists["无关up"]; !ok {
		t.Fatalf("expected 无关up in persisted DislikedArtists")
	}
	if len(tp.SeenBVIDs) != 200 || tp.SeenBVIDs[0] != "BV1SEEN00030" || tp.SeenBVIDs[199] != "BV1SEEN00229" {
		t.Fatalf("expected FIFO bounded 200 seen BVIDs, got len=%d first=%q last=%q", len(tp.SeenBVIDs), tp.SeenBVIDs[0], tp.SeenBVIDs[len(tp.SeenBVIDs)-1])
	}
}
