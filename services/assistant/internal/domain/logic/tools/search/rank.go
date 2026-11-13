package search

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// rankRecentWindow 开售时效与近期场次的判定窗口
const rankRecentWindow = 7 * 24 * time.Hour

// 六项基础信号的离散取值
var (
	rankSignalZero  = common.NewFromInt(0)
	rankSignalOne   = common.NewFromInt(1)
	rankSignalHalf  = common.RequireFromString("0.5")
	rankSignalSix   = common.RequireFromString("0.6")
	rankSignalEight = common.RequireFromString("0.8")
)

// RankWeights 七项权重
type RankWeights struct {
	Relevance    common.Decimal // w1 相关性
	Favorite     common.Decimal // w2 收藏命中
	History      common.Decimal // w3 观看历史
	Preference   common.Decimal // w4 抽取偏好
	Availability common.Decimal // w5 可售性
	Timing       common.Decimal // w6 开售时效
	Repeat       common.Decimal // w7 重复惩罚
}

// RankInput 排序入参；Favorite/Watch 为 nil 表示该路来源不可用
type RankInput struct {
	Hits     []*vo.ProgramHit    // 过滤后的候选节目
	Spec     *vo.SearchSpec      // 本轮检索规格
	Favorite *vo.FavoriteSignals // 收藏信号，nil 表示不可用
	Watch    *vo.WatchSignals    // 观看历史信号，nil 表示不可用
}

// Ranker 七信号排序器：持有权重副本与时间函数，保证同一输入同序输出
type Ranker struct {
	weights RankWeights      // 构造时复制的配置权重，排序过程只读
	now     func() time.Time // 时间函数，测试可注入固定时钟
}

// NewRanker 构造排序器；权重与时间函数为必需依赖，缺失视为装配期错误
func NewRanker(weights *RankWeights, now func() time.Time) *Ranker {
	if weights == nil {
		panic("assistant: 排序权重不能为空")
	}
	if now == nil {
		panic("assistant: 排序时间函数不能为空")
	}
	return &Ranker{weights: *weights, now: now}
}

// rankEntry 排序中间态：节目、信号解释与当前得分
type rankEntry struct {
	hit       *vo.ProgramHit
	reason    *vo.RankReason
	baseScore common.Decimal
	score     common.Decimal
	showTime  time.Time
	hasTime   bool
}

// Rank 返回排序后的节目与同序排序解释，不修改入参节目内容
// 基础分按六项信号加权求和，先全序排序；再按序施加同艺人/同场馆重复惩罚并只重排一次
func (r *Ranker) Rank(in *RankInput) ([]*vo.ProgramHit, []*vo.RankReason) {
	hits := make([]*vo.ProgramHit, 0)
	reasons := make([]*vo.RankReason, 0)
	if in == nil || len(in.Hits) == 0 {
		return hits, reasons
	}

	weights := r.weightSet(in)
	now := r.now()
	entries := make([]*rankEntry, 0, len(in.Hits))
	for _, hit := range in.Hits {
		if hit == nil {
			continue
		}
		showTime, hasTime := rankEarliestShowTime(hit)
		reason := &vo.RankReason{
			ProgramId:    hit.ProgramId,
			Relevance:    rankRelevance(hit, in.Spec),
			Favorite:     rankFavorite(hit, in.Favorite),
			History:      rankHistory(hit, in.Watch),
			Preference:   rankPreference(hit, in.Spec),
			Availability: rankAvailability(hit, in.Spec),
			OnSale:       rankOnSale(hit, showTime, hasTime, now),
		}
		baseScore := rankBaseScore(reason, weights)
		entries = append(entries, &rankEntry{
			hit:       hit,
			reason:    reason,
			baseScore: baseScore,
			score:     baseScore,
			showTime:  showTime,
			hasTime:   hasTime,
		})
	}

	slices.SortStableFunc(entries, compareRankEntry)
	r.applyRepeatPenalty(entries, weights)
	slices.SortStableFunc(entries, compareRankEntry)

	for _, entry := range entries {
		hits = append(hits, entry.hit)
		reasons = append(reasons, entry.reason)
	}
	return hits, reasons
}

// weightSet 计算本轮可用权重：缺失信号权重置 0，可降级信号缺失时按系数放大其余非约束权重
// 归一化只作用于本轮计分，不修改配置原始权重
func (r *Ranker) weightSet(in *RankInput) RankWeights {
	weights := r.weights
	if in.Favorite == nil {
		weights.Favorite = rankSignalZero
	}
	if in.Watch == nil {
		weights.History = rankSignalZero
	}
	if !rankNeedNormalize(in) {
		return weights
	}

	originalTotal := r.weights.Relevance.Add(r.weights.Favorite).Add(r.weights.History).Add(r.weights.Preference)
	availableTotal := weights.Relevance.Add(weights.Favorite).Add(weights.History).Add(weights.Preference)
	if availableTotal.IsZero() {
		return weights
	}

	k := originalTotal.Div(availableTotal)
	weights.Relevance = weights.Relevance.Mul(k)
	weights.Favorite = weights.Favorite.Mul(k)
	weights.History = weights.History.Mul(k)
	weights.Preference = weights.Preference.Mul(k)
	return weights
}

// rankNeedNormalize 判定本轮是否触发归一化：
// 两路都可用时不归一化；任一路可用但清单为空（非 nil 空结构）时不归一化
func rankNeedNormalize(in *RankInput) bool {
	if in.Favorite != nil && in.Watch != nil {
		return false
	}
	if in.Favorite != nil && rankFavoriteEmpty(in.Favorite) {
		return false
	}
	if in.Watch != nil && rankWatchEmpty(in.Watch) {
		return false
	}
	return true
}

// rankFavoriteEmpty 判断收藏信号清单是否为空
func rankFavoriteEmpty(signals *vo.FavoriteSignals) bool {
	return len(signals.ProgramIds) == 0 && len(signals.Artists) == 0 && len(signals.Genres) == 0
}

// rankWatchEmpty 判断观看历史信号清单是否为空
func rankWatchEmpty(signals *vo.WatchSignals) bool {
	return len(signals.ProgramIds) == 0 && len(signals.Artists) == 0 && len(signals.Genres) == 0
}

// rankRelevance 相关性：艺人或节目名精确命中 1.0，节目名包含 0.8，类型精确命中 0.6，其余 0
func rankRelevance(hit *vo.ProgramHit, spec *vo.SearchSpec) common.Decimal {
	if spec == nil {
		return rankSignalZero
	}
	query := strings.TrimSpace(spec.Query)
	if query == "" {
		return rankSignalZero
	}
	if rankMatchFold(hit.Artists, query) {
		return rankSignalOne
	}
	if strings.EqualFold(strings.TrimSpace(hit.Name), query) {
		return rankSignalOne
	}
	if utils.ContainsFold(hit.Name, query) {
		return rankSignalEight
	}
	if rankMatchFold(hit.Genres, query) {
		return rankSignalSix
	}
	return rankSignalZero
}

// rankFavorite 收藏命中：任一艺人或类型命中收藏清单记 1.0，信号不可用或未命中记 0
func rankFavorite(hit *vo.ProgramHit, signals *vo.FavoriteSignals) common.Decimal {
	if signals == nil {
		return rankSignalZero
	}
	if rankIntersectFold(hit.Artists, signals.Artists) || rankIntersectFold(hit.Genres, signals.Genres) {
		return rankSignalOne
	}
	return rankSignalZero
}

// rankHistory 历史偏好：同一节目已看过只降权记 0，否则艺人或类型命中记 1.0
func rankHistory(hit *vo.ProgramHit, signals *vo.WatchSignals) common.Decimal {
	if signals == nil {
		return rankSignalZero
	}
	if slices.Contains(signals.ProgramIds, hit.ProgramId) {
		return rankSignalZero
	}
	if rankIntersectFold(hit.Artists, signals.Artists) || rankIntersectFold(hit.Genres, signals.Genres) {
		return rankSignalOne
	}
	return rankSignalZero
}

// rankPreference 抽取偏好：本轮记忆来源的包含型标签命中比例，无此类标签记 0
func rankPreference(hit *vo.ProgramHit, spec *vo.SearchSpec) common.Decimal {
	if spec == nil {
		return rankSignalZero
	}
	matched, total := 0, 0
	for _, tag := range spec.Tags {
		if tag.Polarity != enum.TagPolarityInclude || tag.Source != enum.TagSourceMemory {
			continue
		}
		total++
		if rankTagMatched(hit, tag) {
			matched++
		}
	}
	if total == 0 {
		return rankSignalZero
	}
	return common.NewFromInt(int64(matched)).Div(common.NewFromInt(int64(total)))
}

// rankTagMatched 按标签维度判定节目是否命中该标签取值
func rankTagMatched(hit *vo.ProgramHit, tag vo.TagCondition) bool {
	switch tag.Kind {
	case enum.TagKindArtist:
		return matchTagArtist(hit, tag.Value)
	case enum.TagKindGenre:
		return matchTagGenre(hit, tag.Value)
	case enum.TagKindVenue:
		return matchTagVenue(hit, tag.Value)
	}
	return false
}

// rankAvailability 可售性：任一可见票档余量大于 0 记 1.0；搜索推荐不涉及下单张数
func rankAvailability(hit *vo.ProgramHit, spec *vo.SearchSpec) common.Decimal {
	for _, category := range hit.Categories {
		if category != nil && category.Remain > 0 {
			return rankSignalOne
		}
	}
	return rankSignalZero
}

// rankEarliestShowTime 取可见票档中最早的场次时间；找不到场次的票档忽略
func rankEarliestShowTime(hit *vo.ProgramHit) (time.Time, bool) {
	var earliest time.Time
	found := false
	for _, category := range hit.Categories {
		if category == nil {
			continue
		}
		showTime, ok := lookupShowTime(hit.ShowTimes, category.ShowTimeId)
		if !ok || showTime.IsZero() {
			continue
		}
		if !found || showTime.Before(earliest) {
			earliest = showTime
			found = true
		}
	}
	return earliest, found
}

// rankOnSale 开售时效：开售时间落在 [Now-7天, Now] 记 1.0；
// 否则最早场次距 Now 不超过 7 天记 0.8；无场次或在售但场次较远记 0.5
func rankOnSale(hit *vo.ProgramHit, showTime time.Time, hasTime bool, now time.Time) common.Decimal {
	if !hit.SaleStartTime.Before(now.Add(-rankRecentWindow)) && !hit.SaleStartTime.After(now) {
		return rankSignalOne
	}
	if hasTime && !showTime.Before(now.Add(-rankRecentWindow)) && !showTime.After(now.Add(rankRecentWindow)) {
		return rankSignalEight
	}
	return rankSignalHalf
}

// rankBaseScore 计算六项信号的加权基础分
func rankBaseScore(reason *vo.RankReason, weights RankWeights) common.Decimal {
	score := weights.Relevance.Mul(reason.Relevance)
	score = score.Add(weights.Favorite.Mul(reason.Favorite))
	score = score.Add(weights.History.Mul(reason.History))
	score = score.Add(weights.Preference.Mul(reason.Preference))
	score = score.Add(weights.Availability.Mul(reason.Availability))
	return score.Add(weights.Timing.Mul(reason.OnSale))
}

// compareRankEntry 全序：得分降序 → 最早场次时间升序（无场次最后）→ programId 升序
func compareRankEntry(left, right *rankEntry) int {
	if order := right.score.Cmp(left.score); order != 0 {
		return order
	}
	if order := compareRankShowTime(left, right); order != 0 {
		return order
	}
	return cmp.Compare(left.hit.ProgramId, right.hit.ProgramId)
}

// compareRankShowTime 演出时间升序，无场次排最后
func compareRankShowTime(left, right *rankEntry) int {
	switch {
	case !left.hasTime && !right.hasTime:
		return 0
	case !left.hasTime:
		return 1
	case !right.hasTime:
		return -1
	}
	return left.showTime.Compare(right.showTime)
}

// applyRepeatPenalty 按基础分顺序统计同艺人/同场馆自第 3 条起的超出条数，
// 一条节目同时命中两类时取较大值；只施加一次惩罚并写回最终得分
func (r *Ranker) applyRepeatPenalty(entries []*rankEntry, weights RankWeights) {
	artistCounts := make(map[string]int, len(entries))
	venueCounts := make(map[string]int, len(entries))
	for _, entry := range entries {
		excess := 0
		artistKeys := rankArtistKeys(entry.hit.Artists)
		for _, key := range artistKeys {
			if prior := artistCounts[key]; prior >= 2 && prior-1 > excess {
				excess = prior - 1
			}
		}
		venueKey := rankKey(entry.hit.Venue)
		if venueKey != "" {
			if prior := venueCounts[venueKey]; prior >= 2 && prior-1 > excess {
				excess = prior - 1
			}
		}
		for _, key := range artistKeys {
			artistCounts[key]++
		}
		if venueKey != "" {
			venueCounts[venueKey]++
		}

		entry.reason.Repeat = int32(excess)
		entry.reason.Score = entry.baseScore.Sub(weights.Repeat.Mul(common.NewFromInt(int64(excess))))
		entry.score = entry.reason.Score
	}
}

// rankArtistKeys 提取艺人的归一键，同一节目内去重，空值不参与统计
func rankArtistKeys(names []string) []string {
	keys := make([]string, 0, len(names))
	for _, name := range names {
		key := rankKey(name)
		if key == "" || slices.Contains(keys, key) {
			continue
		}
		keys = append(keys, key)
	}
	return keys
}

// rankKey 归一键：去首尾空白并转小写
func rankKey(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// rankMatchFold 判断候选切片是否有任一值忽略大小写、去空白后与目标相等
func rankMatchFold(candidates []string, target string) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	return slices.ContainsFunc(candidates, func(candidate string) bool {
		return strings.EqualFold(strings.TrimSpace(candidate), target)
	})
}

// rankIntersectFold 判断两个切片是否有忽略大小写、去空白后相等的取值
func rankIntersectFold(left, right []string) bool {
	return slices.ContainsFunc(left, func(candidate string) bool {
		return rankMatchFold(right, candidate)
	})
}
