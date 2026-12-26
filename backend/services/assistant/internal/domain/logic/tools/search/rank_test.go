package search

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// rankTestZone 测试固定东八区
var rankTestZone = time.FixedZone("UTC+8", 8*60*60)

// rankTestNow 固定当前时间，保证排序结果可复现
func rankTestNow() time.Time {
	return time.Date(2026, 11, 13, 12, 0, 0, 0, rankTestZone)
}

// rankTestDecimal 解析测试用十进制
func rankTestDecimal(value string) common.Decimal {
	return common.RequireFromString(value)
}

// rankTestWeights 与配置默认值一致的七项权重
func rankTestWeights() *RankWeights {
	return &RankWeights{
		Relevance:    rankTestDecimal("0.35"),
		Favorite:     rankTestDecimal("0.15"),
		History:      rankTestDecimal("0.12"),
		Preference:   rankTestDecimal("0.08"),
		Availability: rankTestDecimal("0.20"),
		Timing:       rankTestDecimal("0.10"),
		Repeat:       rankTestDecimal("0.10"),
	}
}

// rankTestHit 构造具备完整场次与票档的节目，默认已开售、7 天内演出、有余量
func rankTestHit(id int64, showTime time.Time) *vo.ProgramHit {
	return &vo.ProgramHit{
		ProgramId:     id,
		Name:          fmt.Sprintf("节目%d", id),
		City:          "上海",
		Venue:         "上海大剧院",
		Artists:       []string{"某剧团"},
		Genres:        []string{"悬疑"},
		Listed:        true,
		SaleStartTime: rankTestNow().Add(-24 * time.Hour),
		ShowTimes:     []*vo.ShowTimeBrief{{ShowTimeId: id, ShowTime: showTime}},
		Categories:    []*vo.CategoryItem{{CategoryId: id*10 + 1, Remain: 5, ShowTimeId: id}},
	}
}

// rankTestIncludeTag 构造包含型标签条件
func rankTestIncludeTag(kind enum.TagKind, value string, source enum.TagSource) *vo.TagCondition {
	return &vo.TagCondition{
		TagFilter: vo.TagFilter{Kind: kind, Value: value, Polarity: enum.TagPolarityInclude},
		Source:    source,
	}
}

// rankTestReasonOf 按节目 ID 取排序解释
func rankTestReasonOf(t *testing.T, reasons []*vo.RankReason, programId int64) *vo.RankReason {
	t.Helper()
	for _, reason := range reasons {
		if reason.ProgramId == programId {
			return reason
		}
	}
	t.Fatalf("未找到节目 %d 的排序解释: %+v", programId, reasons)
	return nil
}

// rankTestIds 提取节目 ID 列表
func rankTestIds(hits []*vo.ProgramHit) []int64 {
	ids := make([]int64, 0, len(hits))
	for _, hit := range hits {
		ids = append(ids, hit.ProgramId)
	}
	return ids
}

// rankTestAssertIds 断言节目顺序
func rankTestAssertIds(t *testing.T, hits []*vo.ProgramHit, want []int64) {
	t.Helper()
	if got := rankTestIds(hits); !reflect.DeepEqual(got, want) {
		t.Fatalf("节目顺序不符: got %v, want %v", got, want)
	}
}

// rankTestAssertNear 断言十进制数值在容差内，用于除法归一化后的权重求和校验
func rankTestAssertNear(t *testing.T, got common.Decimal, want string) {
	t.Helper()
	if got.Sub(rankTestDecimal(want)).Abs().GreaterThan(rankTestDecimal("0.000000001")) {
		t.Fatalf("十进制数值不符: got %s, want %s", got, want)
	}
}

// TestRankRelevance 覆盖相关性分量：空查询、精确命中、包含命中、类型命中与未命中
func TestRankRelevance(t *testing.T) {
	ranker := NewRanker(rankTestWeights(), rankTestNow)
	hit := rankTestHit(9, rankTestNow().Add(72*time.Hour))
	tests := []struct {
		name string
		spec *SearchSpec
		want string
	}{
		{"规格为空记 0", nil, "0"},
		{"查询为空记 0", &SearchSpec{Query: "  "}, "0"},
		{"艺人精确命中记 1.0", &SearchSpec{Query: "某剧团"}, "1"},
		{"节目名精确命中忽略大小写记 1.0", &SearchSpec{Query: "节目9"}, "1"},
		{"节目名包含记 0.8", &SearchSpec{Query: "节目"}, "0.8"},
		{"类型精确命中记 0.6", &SearchSpec{Query: "悬疑"}, "0.6"},
		{"未命中记 0", &SearchSpec{Query: "音乐剧"}, "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, reasons := ranker.Rank(&RankInput{Hits: []*vo.ProgramHit{hit}, Spec: tt.spec})
			if len(reasons) != 1 {
				t.Fatalf("排序解释条数不符: %d", len(reasons))
			}
			if !reasons[0].Relevance.Equal(rankTestDecimal(tt.want)) {
				t.Fatalf("相关性不符: got %s, want %s", reasons[0].Relevance, tt.want)
			}
		})
	}
}

// TestRankFavoriteAndHistory 覆盖收藏命中与历史偏好分量，含信号不可用、空清单与已看过降权
func TestRankFavoriteAndHistory(t *testing.T) {
	ranker := NewRanker(rankTestWeights(), rankTestNow)
	hit := rankTestHit(9, rankTestNow().Add(72*time.Hour))
	tests := []struct {
		name         string
		favorite     *vo.FavoriteSignals
		watch        *vo.WatchSignals
		wantFavorite string
		wantHistory  string
	}{
		{"两路不可用记 0", nil, nil, "0", "0"},
		{"收藏节目 ID 精确命中记 1.0", &vo.FavoriteSignals{ProgramIds: []int64{9}}, nil, "1", "0"},
		{"收藏艺人命中记 0.6", &vo.FavoriteSignals{Artists: []string{"某剧团"}}, nil, "0.6", "0"},
		{"收藏类型命中记 0.3", &vo.FavoriteSignals{Genres: []string{" 悬疑 "}}, nil, "0.3", "0"},
		{"精确命中优先于艺人、类型", &vo.FavoriteSignals{ProgramIds: []int64{9}, Artists: []string{"某剧团"}, Genres: []string{"悬疑"}}, nil, "1", "0"},
		{"艺人命中优先于类型", &vo.FavoriteSignals{Artists: []string{"某剧团"}, Genres: []string{"悬疑"}}, nil, "0.6", "0"},
		{"ID、艺人、类型均未命中记 0", &vo.FavoriteSignals{ProgramIds: []int64{8}, Artists: []string{"其他"}, Genres: []string{"喜剧"}}, nil, "0", "0"},
		{"已看过同一节目历史记 0", nil, &vo.WatchSignals{ProgramIds: []int64{9}, Genres: []string{"悬疑"}}, "0", "0"},
		{"历史艺人命中记 1.0", nil, &vo.WatchSignals{Artists: []string{"某剧团"}}, "0", "1"},
		{"历史类型命中记 1.0", nil, &vo.WatchSignals{Genres: []string{"悬疑"}}, "0", "1"},
		{"历史未命中记 0", nil, &vo.WatchSignals{Artists: []string{"其他"}}, "0", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, reasons := ranker.Rank(&RankInput{
				Hits:     []*vo.ProgramHit{hit},
				Favorite: tt.favorite,
				Watch:    tt.watch,
			})
			if len(reasons) != 1 {
				t.Fatalf("排序解释条数不符: %d", len(reasons))
			}
			if !reasons[0].Favorite.Equal(rankTestDecimal(tt.wantFavorite)) {
				t.Fatalf("收藏分量不符: got %s, want %s", reasons[0].Favorite, tt.wantFavorite)
			}
			if !reasons[0].History.Equal(rankTestDecimal(tt.wantHistory)) {
				t.Fatalf("历史分量不符: got %s, want %s", reasons[0].History, tt.wantHistory)
			}
		})
	}
}

// TestRankFavoriteTiers 覆盖真实收藏缓存语义下的分档打分：精确 ID 高于艺人、艺人高于类型
func TestRankFavoriteTiers(t *testing.T) {
	ranker := NewRanker(rankTestWeights(), rankTestNow)
	signals := &vo.FavoriteSignals{
		ProgramIds: []int64{1011, 1298},
		Artists:    []string{"于文文", "12.25霉霉专场"},
		Genres:     []string{"演唱会", "流行音乐"},
	}
	hit := func(id int64, artists []string, venue string) *vo.ProgramHit {
		h := rankTestHit(id, rankTestNow().Add(72*time.Hour))
		h.Artists = artists
		h.Genres = []string{"演唱会", "流行音乐"}
		h.Venue = venue
		h.SaleStartTime = rankTestNow().Add(24 * time.Hour)
		return h
	}
	_, reasons := ranker.Rank(&RankInput{
		Hits: []*vo.ProgramHit{
			hit(1011, []string{"于文文"}, "场馆A"),
			hit(1298, []string{"12.25霉霉专场"}, "场馆B"),
			hit(1237, nil, "场馆C"),
			hit(1533, []string{"step.jad依加"}, "场馆D"),
		},
		Favorite: signals,
		Watch:    &vo.WatchSignals{},
	})
	tests := []struct {
		id       int64
		favorite string
		score    string
	}{
		{1011, "1", "0.35"},
		{1298, "1", "0.35"},
		{1237, "0.3", "0.245"},
		{1533, "0.3", "0.245"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("program_%d", tt.id), func(t *testing.T) {
			reason := rankTestReasonOf(t, reasons, tt.id)
			if !reason.Favorite.Equal(rankTestDecimal(tt.favorite)) {
				t.Fatalf("收藏分量不符: got %s, want %s", reason.Favorite, tt.favorite)
			}
			if !reason.Score.Equal(rankTestDecimal(tt.score)) {
				t.Fatalf("最终得分不符: got %s, want %s", reason.Score, tt.score)
			}
		})
	}
}

// TestRankPreference 覆盖抽取偏好分量：无记忆标签、部分命中、全部命中与排除型标签不计入
func TestRankPreference(t *testing.T) {
	ranker := NewRanker(rankTestWeights(), rankTestNow)
	hit := rankTestHit(9, rankTestNow().Add(72*time.Hour))
	tests := []struct {
		name string
		spec *SearchSpec
		want common.Decimal
	}{
		{"规格为空记 0", nil, rankTestDecimal("0")},
		{"无记忆来源包含型标签记 0", &SearchSpec{Tags: []*vo.TagCondition{
			rankTestIncludeTag(enum.TagKindArtist, "某剧团", enum.TagSourceConversation),
		}}, rankTestDecimal("0")},
		{"部分命中记命中比例", &SearchSpec{Tags: []*vo.TagCondition{
			rankTestIncludeTag(enum.TagKindArtist, "某剧团", enum.TagSourceMemory),
			rankTestIncludeTag(enum.TagKindGenre, "喜剧", enum.TagSourceMemory),
		}}, rankTestDecimal("0.5")},
		{"全部命中记 1.0", &SearchSpec{Tags: []*vo.TagCondition{
			rankTestIncludeTag(enum.TagKindArtist, "某剧团", enum.TagSourceMemory),
			rankTestIncludeTag(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
		}}, rankTestDecimal("1")},
		{"排除型记忆标签不计入", &SearchSpec{Tags: []*vo.TagCondition{
			{
				TagFilter: vo.TagFilter{Kind: enum.TagKindArtist, Value: "某剧团", Polarity: enum.TagPolarityExclude},
				Source:    enum.TagSourceMemory,
			},
		}}, rankTestDecimal("0")},
		{"按内部匹配值命中记忆标签", &SearchSpec{Tags: []*vo.TagCondition{
			{
				TagFilter:  vo.TagFilter{Kind: enum.TagKindGenre, Value: "悬疑剧", Polarity: enum.TagPolarityInclude},
				Source:     enum.TagSourceMemory,
				MatchValue: "悬疑",
			},
		}}, rankTestDecimal("1")},
		{"三命中二记三分之二", &SearchSpec{Tags: []*vo.TagCondition{
			rankTestIncludeTag(enum.TagKindArtist, "某剧团", enum.TagSourceMemory),
			rankTestIncludeTag(enum.TagKindGenre, "喜剧", enum.TagSourceMemory),
			rankTestIncludeTag(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
		}}, common.NewFromInt(2).Div(common.NewFromInt(3))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, reasons := ranker.Rank(&RankInput{Hits: []*vo.ProgramHit{hit}, Spec: tt.spec})
			if len(reasons) != 1 {
				t.Fatalf("排序解释条数不符: %d", len(reasons))
			}
			if !reasons[0].Preference.Equal(tt.want) {
				t.Fatalf("抽取偏好分量不符: got %s, want %s", reasons[0].Preference, tt.want)
			}
		})
	}
}

// TestRankAvailability 覆盖可售性分量：未指定张数阈值 1、指定张数阈值与任一票档达标
func TestRankAvailability(t *testing.T) {
	ranker := NewRanker(rankTestWeights(), rankTestNow)
	tests := []struct {
		name    string
		remains []int32
		want    string
	}{
		{"有余量记 1.0", []int32{5}, "1"},
		{"无余量记 0", []int32{0}, "0"},
		{"任一票档有余量记 1.0", []int32{0, 5}, "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hit := rankTestHit(9, rankTestNow().Add(72*time.Hour))
			hit.Categories = make([]*vo.CategoryItem, 0, len(tt.remains))
			for i, remain := range tt.remains {
				hit.Categories = append(hit.Categories, &vo.CategoryItem{
					CategoryId: int64(10 + i),
					Remain:     remain,
					ShowTimeId: 9,
				})
			}
			_, reasons := ranker.Rank(&RankInput{
				Hits: []*vo.ProgramHit{hit},
				Spec: &SearchSpec{},
			})
			if len(reasons) != 1 {
				t.Fatalf("排序解释条数不符: %d", len(reasons))
			}
			if !reasons[0].Availability.Equal(rankTestDecimal(tt.want)) {
				t.Fatalf("可售性分量不符: got %s, want %s", reasons[0].Availability, tt.want)
			}
		})
	}
}

// TestRankTiming 覆盖开售时效分档：未开售 0、开售 7 天窗口内 1.0、场次 7 天内 0.8、其余与无场次 0.5
func TestRankTiming(t *testing.T) {
	now := rankTestNow()
	ranker := NewRanker(rankTestWeights(), rankTestNow)
	tests := []struct {
		name       string
		saleStart  time.Time
		showTime   time.Time
		noShowTime bool
		want       string
	}{
		{"未开售记 0", now.Add(24 * time.Hour), now.Add(72 * time.Hour), false, "0"},
		{"未开售且场次 7 天内仍记 0", now.Add(2 * time.Hour), now.Add(48 * time.Hour), false, "0"},
		{"开售在 7 天窗口内记 1.0", now.Add(-3 * 24 * time.Hour), now.Add(72 * time.Hour), false, "1"},
		{"开售恰在窗口下界记 1.0", now.Add(-rankRecentWindow), now.Add(72 * time.Hour), false, "1"},
		{"开售超出窗口且场次 7 天内记 0.8", now.Add(-8 * 24 * time.Hour), now.Add(72 * time.Hour), false, "0.8"},
		{"场次较远且开售较早记 0.5", now.Add(-8 * 24 * time.Hour), now.Add(30 * 24 * time.Hour), false, "0.5"},
		{"无任何场次记 0.5", now.Add(-8 * 24 * time.Hour), time.Time{}, true, "0.5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hit := rankTestHit(9, tt.showTime)
			hit.SaleStartTime = tt.saleStart
			if tt.noShowTime {
				hit.ShowTimes = nil
				hit.Categories = nil
			}
			_, reasons := ranker.Rank(&RankInput{Hits: []*vo.ProgramHit{hit}})
			if len(reasons) != 1 {
				t.Fatalf("排序解释条数不符: %d", len(reasons))
			}
			if !reasons[0].OnSale.Equal(rankTestDecimal(tt.want)) {
				t.Fatalf("开售时效分量不符: got %s, want %s", reasons[0].OnSale, tt.want)
			}
		})
	}
}

// TestRankNotOnSaleOnlyLowerWeight 验证未开售仅降权不排除：同等信号下排在已开售之后，其他信号足够强时仍可前置
func TestRankNotOnSaleOnlyLowerWeight(t *testing.T) {
	now := rankTestNow()
	ranker := NewRanker(rankTestWeights(), rankTestNow)
	show := now.Add(72 * time.Hour)
	onSale := rankTestHit(1, show)
	onSale.SaleStartTime = now.Add(-24 * time.Hour)
	upcoming := rankTestHit(2, show)
	upcoming.SaleStartTime = now.Add(24 * time.Hour)

	hits, reasons := ranker.Rank(&RankInput{Hits: []*vo.ProgramHit{upcoming, onSale}})
	rankTestAssertIds(t, hits, []int64{1, 2})
	if !reasons[1].OnSale.IsZero() || !reasons[0].OnSale.Equal(rankTestDecimal("1")) {
		t.Fatalf("开售时效分量不符: 已开售 %s, 未开售 %s", reasons[0].OnSale, reasons[1].OnSale)
	}

	upcoming.Name = "悬疑"
	upcoming.Genres = []string{"悬疑"}
	hits, _ = ranker.Rank(&RankInput{
		Hits: []*vo.ProgramHit{upcoming, onSale},
		Spec: &SearchSpec{Query: "悬疑"},
	})
	rankTestAssertIds(t, hits, []int64{2, 1})
}

// TestRankNormalize 覆盖可降级信号的权重归一化口径
func TestRankNormalize(t *testing.T) {
	weights := &RankWeights{
		Relevance:    rankTestDecimal("0.40"),
		Favorite:     rankTestDecimal("0.20"),
		History:      rankTestDecimal("0.20"),
		Preference:   rankTestDecimal("0.20"),
		Availability: rankTestDecimal("0.20"),
		Timing:       rankTestDecimal("0.10"),
		Repeat:       rankTestDecimal("0.10"),
	}
	ranker := NewRanker(weights, rankTestNow)
	favorite := &vo.FavoriteSignals{Artists: []string{"某剧团"}}
	watch := &vo.WatchSignals{Genres: []string{"悬疑"}}
	tests := []struct {
		name         string
		favorite     *vo.FavoriteSignals
		watch        *vo.WatchSignals
		wantTotal    string
		wantFavorite string
		wantHistory  string
	}{
		{"两路都可用不归一化", favorite, watch, "1", "0.2", "0.2"},
		{"两路都不可用时归一化", nil, nil, "1", "0", "0"},
		{"观看历史不可用归一化后非约束权重之和不变", favorite, nil, "1", "0.25", "0"},
		{"收藏可用但清单为空不归一化", &vo.FavoriteSignals{}, nil, "0.8", "0.2", "0"},
		{"观看历史可用但清单为空不归一化", nil, &vo.WatchSignals{}, "0.8", "0", "0.2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ranker.weightSet(&RankInput{Favorite: tt.favorite, Watch: tt.watch})
			total := got.Relevance.Add(got.Favorite).Add(got.History).Add(got.Preference)
			rankTestAssertNear(t, total, tt.wantTotal)
			if !got.Favorite.Equal(rankTestDecimal(tt.wantFavorite)) {
				t.Fatalf("收藏权重不符: got %s, want %s", got.Favorite, tt.wantFavorite)
			}
			if !got.History.Equal(rankTestDecimal(tt.wantHistory)) {
				t.Fatalf("历史权重不符: got %s, want %s", got.History, tt.wantHistory)
			}
		})
	}

	// 收藏清单为空时收藏分量必须为 0
	hit := rankTestHit(9, rankTestNow().Add(72*time.Hour))
	_, reasons := ranker.Rank(&RankInput{Hits: []*vo.ProgramHit{hit}, Favorite: &vo.FavoriteSignals{}})
	if !reasons[0].Favorite.IsZero() {
		t.Fatalf("收藏清单为空时收藏分量应为 0: %s", reasons[0].Favorite)
	}

	// 归一化只影响本轮计分，不改写配置权重
	if !weights.Favorite.Equal(rankTestDecimal("0.20")) || !weights.History.Equal(rankTestDecimal("0.20")) {
		t.Fatalf("排序改写了配置权重: %+v", weights)
	}
}

// TestRankNormalizeZeroWeights 覆盖可用权重之和为 0 时跳过归一化、不触发除零
func TestRankNormalizeZeroWeights(t *testing.T) {
	ranker := NewRanker(&RankWeights{}, rankTestNow)
	got := ranker.weightSet(&RankInput{})
	if !got.Relevance.IsZero() || !got.Favorite.IsZero() || !got.History.IsZero() || !got.Preference.IsZero() {
		t.Fatalf("全零权重不应被归一化: %+v", got)
	}
}

// TestRankDeterministic 断言同一输入两次排序的顺序与解释完全一致
func TestRankDeterministic(t *testing.T) {
	now := rankTestNow()
	ranker := NewRanker(rankTestWeights(), rankTestNow)
	in := &RankInput{
		Hits: []*vo.ProgramHit{
			rankTestHit(1, now.Add(48*time.Hour)),
			rankTestHit(2, now.Add(96*time.Hour)),
			rankTestHit(3, now.Add(24*time.Hour)),
		},
		Spec: &SearchSpec{Query: "悬疑", Tags: []*vo.TagCondition{
			rankTestIncludeTag(enum.TagKindArtist, "某剧团", enum.TagSourceMemory),
		}},
		Favorite: &vo.FavoriteSignals{Artists: []string{"某剧团"}},
		Watch:    &vo.WatchSignals{Genres: []string{"悬疑"}},
	}

	firstHits, firstReasons := ranker.Rank(in)
	secondHits, secondReasons := ranker.Rank(in)

	if !reflect.DeepEqual(rankTestIds(firstHits), rankTestIds(secondHits)) {
		t.Fatalf("两次排序顺序不一致: %v / %v", rankTestIds(firstHits), rankTestIds(secondHits))
	}
	if !reflect.DeepEqual(firstReasons, secondReasons) {
		t.Fatalf("两次排序解释不一致: %+v / %+v", firstReasons, secondReasons)
	}
	for i, hit := range firstHits {
		if firstReasons[i].ProgramId != hit.ProgramId {
			t.Fatalf("排序解释与节目未同序: 第 %d 条 hit=%d reason=%d", i, hit.ProgramId, firstReasons[i].ProgramId)
		}
	}
}

// TestRankTieBreak 覆盖平局规则：先演出时间升序，再 programId 升序
func TestRankTieBreak(t *testing.T) {
	now := rankTestNow()
	ranker := NewRanker(rankTestWeights(), rankTestNow)

	t.Run("同分按演出时间升序", func(t *testing.T) {
		hits, _ := ranker.Rank(&RankInput{Hits: []*vo.ProgramHit{
			rankTestHit(1, now.Add(120*time.Hour)),
			rankTestHit(2, now.Add(48*time.Hour)),
		}})
		rankTestAssertIds(t, hits, []int64{2, 1})
	})

	t.Run("同分同场次按 programId 升序", func(t *testing.T) {
		hits, _ := ranker.Rank(&RankInput{Hits: []*vo.ProgramHit{
			rankTestHit(7, now.Add(48*time.Hour)),
			rankTestHit(3, now.Add(48*time.Hour)),
		}})
		rankTestAssertIds(t, hits, []int64{3, 7})
	})
}

// TestRankRepeatPenalty 覆盖同艺人/同场馆重复惩罚：自第 3 条起记录超出条数并只重排一次
func TestRankRepeatPenalty(t *testing.T) {
	t.Run("同艺人第 3、4 条分别记 1、2 并重排一次", func(t *testing.T) {
		now := rankTestNow()
		weights := &RankWeights{
			Availability: rankTestDecimal("0.10"),
			Timing:       rankTestDecimal("0.10"),
			Repeat:       rankTestDecimal("0.12"),
		}
		ranker := NewRanker(weights, rankTestNow)
		build := func(id int64, saleStart, showTime time.Time, remain int32, artist string) *vo.ProgramHit {
			hit := rankTestHit(id, showTime)
			hit.SaleStartTime = saleStart
			hit.Venue = ""
			hit.Artists = []string{artist}
			hit.Categories[0].Remain = remain
			return hit
		}
		earlySale := now.Add(-24 * time.Hour)
		oldSale := now.Add(-30 * 24 * time.Hour)
		hits := []*vo.ProgramHit{
			build(1, earlySale, now.Add(72*time.Hour), 5, "某剧团"),
			build(2, oldSale, now.Add(72*time.Hour), 5, "某剧团"),
			build(3, oldSale, now.Add(30*24*time.Hour), 5, "某剧团"),
			build(4, oldSale, now.Add(72*time.Hour), 0, "某剧团"),
			build(5, oldSale, now.Add(30*24*time.Hour), 0, "另一剧团"),
		}

		sorted, reasons := ranker.Rank(&RankInput{Hits: hits})
		// 基础分顺序为 1、2、3、4、5，惩罚后节目 3 降到节目 5 之后
		rankTestAssertIds(t, sorted, []int64{1, 2, 5, 3, 4})

		for _, tt := range []struct {
			programId int64
			repeat    int
		}{
			{1, 0}, {2, 0}, {3, 1}, {4, 2}, {5, 0},
		} {
			reason := rankTestReasonOf(t, reasons, tt.programId)
			if reason.Repeat != tt.repeat {
				t.Fatalf("节目 %d 超出条数不符: got %d, want %d", tt.programId, reason.Repeat, tt.repeat)
			}
		}
		if !rankTestReasonOf(t, reasons, 3).Score.LessThan(rankTestReasonOf(t, reasons, 5).Score) {
			t.Fatalf("节目 3 受惩罚后得分应低于节目 5")
		}
	})

	t.Run("同场馆第 3 条起计入超出条数", func(t *testing.T) {
		now := rankTestNow()
		ranker := NewRanker(&RankWeights{Repeat: rankTestDecimal("0.10")}, rankTestNow)
		hits := []*vo.ProgramHit{
			rankTestHit(1, now.Add(72*time.Hour)),
			rankTestHit(2, now.Add(72*time.Hour)),
			rankTestHit(3, now.Add(72*time.Hour)),
		}
		for i, artist := range []string{"甲", "乙", "丙"} {
			hits[i].Artists = []string{artist}
		}

		_, reasons := ranker.Rank(&RankInput{Hits: hits})
		if reason := rankTestReasonOf(t, reasons, 3); reason.Repeat != 1 {
			t.Fatalf("同场馆第 3 条超出条数不符: got %d, want 1", reason.Repeat)
		}
		if reason := rankTestReasonOf(t, reasons, 2); reason.Repeat != 0 {
			t.Fatalf("同场馆第 2 条不应计惩罚: got %d", reason.Repeat)
		}
	})
}

// TestRankWatchedProgramKept 断言已看过节目仍在结果中，仅历史分量降为 0
func TestRankWatchedProgramKept(t *testing.T) {
	now := rankTestNow()
	ranker := NewRanker(rankTestWeights(), rankTestNow)
	fresh := rankTestHit(1, now.Add(48*time.Hour))
	watched := rankTestHit(2, now.Add(48*time.Hour))

	hits, reasons := ranker.Rank(&RankInput{
		Hits:  []*vo.ProgramHit{fresh, watched},
		Watch: &vo.WatchSignals{ProgramIds: []int64{2}, Genres: []string{"悬疑"}},
	})

	if len(hits) != 2 {
		t.Fatalf("已看过节目不应被排除: %v", rankTestIds(hits))
	}
	if reason := rankTestReasonOf(t, reasons, 2); !reason.History.IsZero() {
		t.Fatalf("已看过节目历史分量应为 0: %s", reason.History)
	}
	if reason := rankTestReasonOf(t, reasons, 1); !reason.History.Equal(rankTestDecimal("1")) {
		t.Fatalf("未看过的同类型节目历史分量应为 1: %s", reason.History)
	}
}

// TestWatchHistoryIntegration_FromPaidOrders 集成验证：
// WatchHistory（由已支付订单推导）→ SignalLoader → Ranker 端到端链路
// 覆盖 change "assistant-watch-history-from-orders" 任务 4.2 的两个场景：
//  1. 用户有已支付订单 → RankReasons 出现非零 history 分量，权重不归一化
//  2. 用户无已支付订单 → WatchSignals 可用但为空，history 分量为 0，权重不归一化
func TestWatchHistoryIntegration_FromPaidOrders(t *testing.T) {
	now := rankTestNow()
	weights := rankTestWeights()
	ranker := NewRanker(weights, rankTestNow)

	// 构造候选节目：节目 1 与节目 2 艺人相同、类型相同；节目 3 是已看过的同一节目
	hit1 := rankTestHit(1, now.Add(72*time.Hour))
	hit2 := rankTestHit(2, now.Add(48*time.Hour))
	hit3 := rankTestHit(3, now.Add(24*time.Hour))
	hits := []*vo.ProgramHit{hit1, hit2, hit3}

	// --- 场景 1：用户有已支付订单 ---
	// 观看历史来源返回已归约信号：看过节目 2，艺人「某剧团」、类型「悬疑」（与 hit1、hit3 一致）
	{
		watchSource := &signalFakeWatch{signals: &vo.WatchSignals{
			ProgramIds: []int64{2},
			Artists:    []string{"某剧团"},
			Genres:     []string{"悬疑"},
		}}
		sigLoader := NewSignalLoader(nil, watchSource, 0)
		signals := sigLoader.Load(context.Background(), 1001)

		if signals.Watch == nil {
			t.Fatal("场景 1：WatchSignals 应为非 nil（来源可用）")
		}
		if len(signals.Watch.ProgramIds) != 1 {
			t.Fatalf("场景 1：应归约出 1 个节目，实际 %d", len(signals.Watch.ProgramIds))
		}
		if len(signals.Watch.Artists) == 0 || len(signals.Watch.Genres) == 0 {
			t.Fatalf("场景 1：应补齐出艺人和类型，实际 Artists=%v Genres=%v",
				signals.Watch.Artists, signals.Watch.Genres)
		}

		// 发起一轮检索（排序）
		_, reasons := ranker.Rank(&RankInput{
			Hits:  hits,
			Watch: signals.Watch,
		})

		// Favorite 路不可用（nil）但 Watch 有数据 → 触发单路缺失归一化
		// 原始非约束权重总和 = 0.35+0.15+0.12+0.08 = 0.70
		// 可用权重总和（Favorite=0）= 0.35+0+0.12+0.08 = 0.55
		// 归一化后总和 = 原始 0.70（保持不变）
		gotWeights := ranker.weightSet(&RankInput{Watch: signals.Watch})
		nonConstTotal := gotWeights.Relevance.Add(gotWeights.Favorite).Add(gotWeights.History).Add(gotWeights.Preference)
		rankTestAssertNear(t, nonConstTotal, "0.70")

		// history_match 非零验证
		// hit1（ProgramId=1）≠ watched ProgramId=[2]，但艺人「某剧团」命中 → History=1
		// hit2（ProgramId=2）在 watched 列表中 → 已看过同一节目 → History=0（只降权）
		// hit3（ProgramId=3）≠ watched ProgramId=[2]，艺人「某剧团」命中 → History=1
		reason1 := rankTestReasonOf(t, reasons, 1)
		if !reason1.History.Equal(rankTestDecimal("1")) {
			t.Fatalf("场景 1：节目 1 应命中观看历史艺人，History=%s want 1", reason1.History)
		}
		reason2 := rankTestReasonOf(t, reasons, 2)
		if !reason2.History.IsZero() {
			t.Fatalf("场景 1：节目 2 是已看过同一节目，History 应为 0，实际 %s", reason2.History)
		}
		reason3 := rankTestReasonOf(t, reasons, 3)
		if !reason3.History.Equal(rankTestDecimal("1")) {
			t.Fatalf("场景 1：节目 3 应命中观看历史艺人，History=%s want 1", reason3.History)
		}
	}

	// --- 场景 2：用户无已支付订单 ---
	// 观看历史来源返回空 ProgramIds（用户所有订单已取消或退款）
	// WatchSignals 应为非 nil 但空结构 → 可用但清单为空 → 权重不归一化
	{
		watchSource := &signalFakeWatch{signals: &vo.WatchSignals{ProgramIds: []int64{}}}
		sigLoader := NewSignalLoader(nil, watchSource, 0)
		signals := sigLoader.Load(context.Background(), 1002)

		if signals.Watch == nil {
			t.Fatal("场景 2：WatchSignals 应为非 nil（来源可用），只是清单为空")
		}
		if !signals.Watch.Empty() {
			t.Fatalf("场景 2：WatchSignals 应判定为空: %+v", signals.Watch)
		}

		// 发起一轮检索
		_, reasons := ranker.Rank(&RankInput{
			Hits:  hits,
			Watch: signals.Watch, // 非 nil 但 Empty()
		})

		// 权重不归一化：Watch 非 nil 且 Empty() → needNormalize() = false
		gotWeights := ranker.weightSet(&RankInput{Watch: signals.Watch})
		nonConstTotal := gotWeights.Relevance.Add(gotWeights.Favorite).Add(gotWeights.History).Add(gotWeights.Preference)
		rankTestAssertNear(t, nonConstTotal, "0.55") // 同场景 1，不归一化

		// history 分量全部为 0（没有观看历史的艺人/类型可以命中）
		for _, reason := range reasons {
			if !reason.History.IsZero() {
				t.Fatalf("场景 2：节目 %d 的 History 应为 0（无已支付订单），实际 %s", reason.ProgramId, reason.History)
			}
		}
	}
}

// TestFinalizeRankingMainCityFirstAndTruncate 断言热门城市扩大时本城节目前置、同城保持原序并按条数上界截断
func TestFinalizeRankingMainCityFirstAndTruncate(t *testing.T) {
	// 交错排列：邻城、本城、邻城、本城、邻城、本城、邻城、邻城
	cities := []string{"苏州", "上海", "嘉兴", "上海", "南通", "上海", "杭州", "宁波"}
	hits := make([]*vo.ProgramHit, 0, len(cities))
	reasons := make([]*vo.RankReason, 0, len(cities))
	for i, city := range cities {
		programId := int64(i + 1)
		hits = append(hits, &vo.ProgramHit{ProgramId: programId, City: city})
		reasons = append(reasons, &vo.RankReason{ProgramId: programId})
	}
	spec := &SearchSpec{Cities: []string{"上海"}}
	relaxation := &vo.Relaxation{Steps: []*vo.RelaxStep{{Dim: relaxHotCities}}}

	m := &Orchestrator{searchLimit: 6}
	grouped, groupedReasons := m.finalizeRanking(hits, reasons, spec, relaxation)

	wantCities := []string{"上海", "上海", "上海", "苏州", "嘉兴", "南通"}
	if len(grouped) != len(wantCities) {
		t.Fatalf("应按上界截断为 %d 条，实际 %d 条", len(wantCities), len(grouped))
	}
	for i, city := range wantCities {
		if grouped[i].City != city || groupedReasons[i].ProgramId != grouped[i].ProgramId {
			t.Fatalf("第 %d 条分组或理由错位: city=%s reason=%d", i, grouped[i].City, groupedReasons[i].ProgramId)
		}
	}
	// 未截断时本城 3 条热门城市 5 条，顺序为全部本城在前、其余保持排序相对顺序
	m.searchLimit = 20
	all, _ := m.finalizeRanking(hits, reasons, spec, relaxation)
	wantOrder := []string{"上海", "上海", "上海", "苏州", "嘉兴", "南通", "杭州", "宁波"}
	for i, city := range wantOrder {
		if all[i].City != city {
			t.Fatalf("未截断时的城市顺序不符: 第 %d 条为 %s，期望 %s", i, all[i].City, city)
		}
	}
}

// TestFinalizeRankingMultipleMainCities 断言用户给出多个城市时，命中任一城市都算本城并同组前置
func TestFinalizeRankingMultipleMainCities(t *testing.T) {
	cities := []string{"苏州", "上海", "嘉兴", "北京", "南通", "上海", "杭州", "北京"}
	hits := make([]*vo.ProgramHit, 0, len(cities))
	reasons := make([]*vo.RankReason, 0, len(cities))
	for i, city := range cities {
		programId := int64(i + 1)
		hits = append(hits, &vo.ProgramHit{ProgramId: programId, City: city})
		reasons = append(reasons, &vo.RankReason{ProgramId: programId})
	}
	spec := &SearchSpec{Cities: []string{"上海", "北京"}}
	relaxation := &vo.Relaxation{Steps: []*vo.RelaxStep{{Dim: relaxHotCities}}}
	m := &Orchestrator{searchLimit: 20}
	grouped, groupedReasons := m.finalizeRanking(hits, reasons, spec, relaxation)
	wantOrder := []string{"上海", "北京", "上海", "北京", "苏州", "嘉兴", "南通", "杭州"}
	for i, city := range wantOrder {
		if grouped[i].City != city || groupedReasons[i].ProgramId != grouped[i].ProgramId {
			t.Fatalf("第 %d 条分组或理由错位: city=%s reason=%d", i, grouped[i].City, groupedReasons[i].ProgramId)
		}
	}
}
