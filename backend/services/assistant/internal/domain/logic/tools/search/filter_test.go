package search

import (
	"reflect"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

var filterTestZone = time.FixedZone("UTC+8", 8*60*60) // 测试固定东八区

// filterTestPrice 构造价格指针
func filterTestPrice(value string) *common.Decimal {
	price := common.RequireFromString(value)
	return &price
}

// filterTestTimePtr 构造时间指针
func filterTestTimePtr(value time.Time) *time.Time {
	return &value
}

// filterTestExcludeTag 构造排除型标签条件
func filterTestExcludeTag(kind enum.TagKind, value string, source enum.TagSource) *vo.TagCondition {
	return &vo.TagCondition{
		TagFilter: vo.TagFilter{Kind: kind, Value: value, Polarity: enum.TagPolarityExclude},
		Source:    source,
	}
}

// filterTestIds 提取节目 ID 列表
func filterTestIds(hits []*vo.ProgramHit) []int64 {
	ids := make([]int64, 0, len(hits))
	for _, hit := range hits {
		ids = append(ids, hit.ProgramId)
	}
	return ids
}

// filterTestCategoryIds 提取票档 ID 列表
func filterTestCategoryIds(categories []*vo.CategoryItem) []int64 {
	ids := make([]int64, 0, len(categories))
	for _, category := range categories {
		ids = append(ids, category.CategoryId)
	}
	return ids
}

// TestConstraintFilter_ProgramVisible 覆盖节目级四项条件、短路顺序与未指定条件不触发
func TestConstraintFilter_ProgramVisible(t *testing.T) {
	now := filterTestTimeAt(10, 0)
	future := now.Add(2 * time.Hour)
	baseHit := func() *vo.ProgramHit {
		return &vo.ProgramHit{
			ProgramId:  1,
			Name:       "话剧A",
			City:       "上海",
			Venue:      "上海大剧院",
			Genres:     []string{"悬疑"},
			Artists:    []string{"某剧团"},
			ShowTimes:  []*vo.ShowTimeBrief{{ShowTimeId: 1, ShowTime: now.Add(24 * time.Hour)}},
			Categories: []*vo.CategoryItem{{CategoryId: 11, Price: filterTestPrice("100"), Remain: 5, ShowTimeId: 1}},
		}
	}

	tests := []struct {
		name        string
		hit         *vo.ProgramHit
		spec        *SearchSpec
		cities      []string
		wantVisible bool
	}{
		{
			name: "未开售剔除整卡",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.SaleStartTime = future
				return hit
			}(),
			spec: &SearchSpec{},
		},
		{
			name:        "零值开售时间视为已开售",
			hit:         baseHit(),
			spec:        &SearchSpec{},
			wantVisible: true,
		},
		{
			name: "未开售优先于排除标签",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.SaleStartTime = future
				hit.Genres = []string{"恐怖"}
				return hit
			}(),
			spec: &SearchSpec{Tags: []*vo.TagCondition{
				filterTestExcludeTag(enum.TagKindGenre, "恐怖", enum.TagSourceConversation),
			}},
		},
		{
			name: "城市不符剔除整卡",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.City = "北京"
				return hit
			}(),
			cities: []string{"上海", " 杭州 "},
			spec:   &SearchSpec{},
		},
		{
			name: "城市匹配忽略大小写与空白",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.City = " shanghai "
				return hit
			}(),
			cities:      []string{"Shanghai"},
			spec:        &SearchSpec{},
			wantVisible: true,
		},
		{
			name: "未指定城市不触发城市不符",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.City = "北京"
				return hit
			}(),
			spec:        &SearchSpec{},
			wantVisible: true,
		},
		{
			name: "对话排除标签剔除整卡",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Genres = []string{"悬疑", " 恐怖 "}
				return hit
			}(),
			spec: &SearchSpec{Tags: []*vo.TagCondition{
				filterTestExcludeTag(enum.TagKindGenre, "恐怖", enum.TagSourceConversation),
			}},
		},
		{
			name: "包含型标签不参与排除",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Genres = []string{"悬疑"}
				return hit
			}(),
			spec: &SearchSpec{Tags: []*vo.TagCondition{{
				TagFilter: vo.TagFilter{Kind: enum.TagKindGenre, Value: "悬疑", Polarity: enum.TagPolarityInclude},
				Source:    enum.TagSourceConversation,
			}}},
			wantVisible: true,
		},
		{
			name: "记忆排除艺人标签剔除整卡",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Artists = []string{"周杰伦"}
				return hit
			}(),
			spec: &SearchSpec{Tags: []*vo.TagCondition{
				filterTestExcludeTag(enum.TagKindArtist, "周杰伦", enum.TagSourceMemory),
			}},
		},
		{
			name: "场馆标签包含匹配",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Venue = "上海大剧院-大剧场"
				return hit
			}(),
			spec: &SearchSpec{Tags: []*vo.TagCondition{
				filterTestExcludeTag(enum.TagKindVenue, "大剧院", enum.TagSourceMemory),
			}},
		},
		{
			name: "排除标签按内部匹配值命中",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Genres = []string{"悬疑"}
				return hit
			}(),
			spec: &SearchSpec{Tags: []*vo.TagCondition{{
				TagFilter:  vo.TagFilter{Kind: enum.TagKindGenre, Value: "悬疑剧", Polarity: enum.TagPolarityExclude},
				Source:     enum.TagSourceConversation,
				MatchValue: "悬疑",
			}}},
		},
		{
			name: "对话标签与记忆标签同时命中仍剔除",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Venue = "上海大剧院"
				hit.Genres = []string{"悬疑"}
				return hit
			}(),
			spec: &SearchSpec{Tags: []*vo.TagCondition{
				filterTestExcludeTag(enum.TagKindVenue, "大剧院", enum.TagSourceMemory),
				filterTestExcludeTag(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
			}},
		},
		{
			name: "节目级先于票档级判定",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.SaleStartTime = future
				hit.Categories = []*vo.CategoryItem{{CategoryId: 12, Price: filterTestPrice("999"), Remain: 0, ShowTimeId: 1}}
				return hit
			}(),
			spec: &SearchSpec{PriceMax: filterTestPrice("50")},
		},
	}

	filter := NewConstraintFilter()
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			passed := filter.Filter([]*vo.ProgramHit{testCase.hit}, testCase.spec, testCase.cities, now)
			if testCase.wantVisible {
				if len(passed) != 1 || passed[0] != testCase.hit {
					t.Fatalf("节目应保留: got %v", filterTestIds(passed))
				}
				return
			}
			if len(passed) != 0 {
				t.Fatalf("节目应被剔除: got %v", filterTestIds(passed))
			}
		})
	}
}

// TestConstraintFilter_CategoryVisible 覆盖票档级三项条件、短路顺序与时间窗含时分判定
func TestConstraintFilter_CategoryVisible(t *testing.T) {
	now := filterTestTimeAt(10, 0)
	zone := filterTestZone
	category := func(id int64, price string, remain int32, showTimeId int64) *vo.CategoryItem {
		return &vo.CategoryItem{CategoryId: id, Price: filterTestPrice(price), Remain: remain, ShowTimeId: showTimeId}
	}
	showTime := func(id int64, hour, minute int, day int) *vo.ShowTimeBrief {
		return &vo.ShowTimeBrief{ShowTimeId: id, ShowTime: time.Date(2026, 11, day, hour, minute, 0, 0, zone)}
	}

	tests := []struct {
		name            string
		hit             *vo.ProgramHit
		spec            *SearchSpec
		wantVisible     bool
		wantCategoryIds []int64
	}{
		{
			name: "时间窗含时分只保留该时段票档",
			hit: &vo.ProgramHit{
				ProgramId: 10,
				Name:      "音乐剧B",
				City:      "上海",
				Venue:     "文化广场",
				ShowTimes: []*vo.ShowTimeBrief{
					showTime(1, 14, 0, 14),
					showTime(2, 19, 30, 14),
					showTime(3, 19, 30, 15),
				},
				Categories: []*vo.CategoryItem{
					category(101, "100", 5, 1),
					category(102, "100", 5, 2),
					category(103, "100", 5, 3),
				},
			},
			spec: &SearchSpec{
				DateFrom: filterTestTimePtr(time.Date(2026, 11, 14, 18, 0, 0, 0, zone)),
				DateTo:   filterTestTimePtr(time.Date(2026, 11, 14, 23, 59, 59, 0, zone)),
			},
			wantVisible:     true,
			wantCategoryIds: []int64{102},
		},
		{
			name: "找不到场次视为场次不符",
			hit: &vo.ProgramHit{
				ProgramId:  11,
				Name:       "音乐会C",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 9, 0, 14)},
				Categories: []*vo.CategoryItem{category(201, "100", 5, 2), category(202, "100", 5, 1)},
			},
			spec: &SearchSpec{
				DateFrom: filterTestTimePtr(time.Date(2026, 11, 14, 0, 0, 0, 0, zone)),
				DateTo:   filterTestTimePtr(time.Date(2026, 11, 14, 23, 59, 59, 0, zone)),
			},
			wantVisible:     true,
			wantCategoryIds: []int64{202},
		},
		{
			name: "售罄票档裁剪节目保留",
			hit: &vo.ProgramHit{
				ProgramId:  12,
				Name:       "舞剧D",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(301, "120", 0, 1), category(302, "150", 3, 1)},
			},
			spec:            &SearchSpec{},
			wantVisible:     true,
			wantCategoryIds: []int64{302},
		},
		{
			name: "余量大于0即保留（搜索推荐不涉及张数）",
			hit: &vo.ProgramHit{
				ProgramId:  13,
				Name:       "话剧E",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(401, "100", 1, 1), category(402, "100", 2, 1)},
			},
			spec:            &SearchSpec{},
			wantVisible:     true,
			wantCategoryIds: []int64{401, 402},
		},
		{
			name: "余量为0才裁剪票档",
			hit: &vo.ProgramHit{
				ProgramId:  14,
				Name:       "话剧F",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(501, "100", 0, 1)},
			},
			spec:            &SearchSpec{},
			wantVisible:     false,
			wantCategoryIds: nil,
		},
		{
			name: "超过价格上限裁剪票档",
			hit: &vo.ProgramHit{
				ProgramId:  15,
				Name:       "话剧G",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(601, "100.01", 3, 1), category(602, "100", 3, 1)},
			},
			spec:            &SearchSpec{PriceMax: filterTestPrice("100")},
			wantVisible:     true,
			wantCategoryIds: []int64{602},
		},
		{
			name: "售罄先于超价格上限",
			hit: &vo.ProgramHit{
				ProgramId:  16,
				Name:       "话剧H",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(701, "999", 0, 1)},
			},
			spec:            &SearchSpec{PriceMax: filterTestPrice("50")},
			wantVisible:     false,
			wantCategoryIds: nil,
		},
		{
			name: "全部票档被裁剪节目剔除",
			hit: &vo.ProgramHit{
				ProgramId:  18,
				Name:       "话剧J",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(901, "100", 0, 1), category(902, "100", 0, 1)},
			},
			spec:            &SearchSpec{},
			wantVisible:     false,
			wantCategoryIds: nil,
		},
	}

	filter := NewConstraintFilter()
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			passed := filter.Filter([]*vo.ProgramHit{testCase.hit}, testCase.spec, nil, now)
			if testCase.wantVisible {
				if len(passed) != 1 {
					t.Fatalf("节目应保留: got %v", filterTestIds(passed))
				}
				if got := filterTestCategoryIds(testCase.hit.Categories); !reflect.DeepEqual(got, testCase.wantCategoryIds) {
					t.Fatalf("剩余票档不符: got %v, want %v", got, testCase.wantCategoryIds)
				}
				return
			}
			if len(passed) != 0 {
				t.Fatalf("节目应被剔除: got %v", filterTestIds(passed))
			}
		})
	}
}

// TestToCards 覆盖首条票档选取、卡片字段、深链格式与无票档剔除
func TestToCards(t *testing.T) {
	zone := filterTestZone
	// 基础节目：两个票档，价格 380 的场次更早，价格 280 的场次更晚
	baseHit := func() *vo.ProgramHit {
		return &vo.ProgramHit{
			ProgramId: 1,
			Name:      "话剧A",
			City:      "上海",
			Venue:     "上海大剧院",
			ShowTimes: []*vo.ShowTimeBrief{
				{ShowTimeId: 11, ShowTime: time.Date(2026, 11, 14, 19, 30, 0, 0, zone)},
				{ShowTimeId: 12, ShowTime: time.Date(2026, 11, 15, 19, 30, 0, 0, zone)},
			},
			Categories: []*vo.CategoryItem{
				{CategoryId: 101, Price: filterTestPrice("380"), Remain: 2, ShowTimeId: 12},
				{CategoryId: 102, Price: filterTestPrice("280"), Remain: 5, ShowTimeId: 11},
			},
		}
	}
	samePrice := func() *vo.ProgramHit {
		return &vo.ProgramHit{
			ProgramId: 2,
			Name:      "音乐会B",
			City:      "北京",
			Venue:     "中山音乐堂",
			ShowTimes: []*vo.ShowTimeBrief{
				{ShowTimeId: 21, ShowTime: time.Date(2026, 11, 14, 14, 0, 0, 0, zone)},
				{ShowTimeId: 22, ShowTime: time.Date(2026, 11, 14, 19, 0, 0, 0, zone)},
			},
			Categories: []*vo.CategoryItem{
				{CategoryId: 201, Price: filterTestPrice("300"), Remain: 4, ShowTimeId: 22},
				{CategoryId: 202, Price: filterTestPrice("300"), Remain: 4, ShowTimeId: 21},
			},
		}
	}

	tests := []struct {
		name string
		hits []*vo.ProgramHit
		want []*vo.ProgramCard
	}{
		{
			name: "价格升序取首条",
			hits: []*vo.ProgramHit{baseHit()},
			want: []*vo.ProgramCard{{
				ProgramCardBase: &vo.ProgramCardBase{
					ProgramId: 1,
					Title:     "话剧A",
					City:      "上海",
					Venue:     "上海大剧院",
					ShowTime:  "2026-11-14 19:30:00",
					MinPrice:  filterTestPrice("280"),
					MaxPrice:  filterTestPrice("380"),
					HasRemain: true,
				},
				DeepLink: "/programs/1",
			}},
		},
		{
			name: "同价按场次时间升序",
			hits: []*vo.ProgramHit{samePrice()},
			want: []*vo.ProgramCard{{
				ProgramCardBase: &vo.ProgramCardBase{
					ProgramId: 2,
					Title:     "音乐会B",
					City:      "北京",
					Venue:     "中山音乐堂",
					ShowTime:  "2026-11-14 14:00:00",
					MinPrice:  filterTestPrice("300"),
					MaxPrice:  filterTestPrice("300"),
					HasRemain: true,
				},
				DeepLink: "/programs/2",
			}},
		},
		{
			name: "同价同场次按票档 ID 升序",
			hits: []*vo.ProgramHit{{
				ProgramId: 3,
				Name:      "话剧C",
				ShowTimes: []*vo.ShowTimeBrief{{ShowTimeId: 31, ShowTime: time.Date(2026, 11, 14, 14, 0, 0, 0, zone)}},
				Categories: []*vo.CategoryItem{
					{CategoryId: 302, Price: filterTestPrice("300"), Remain: 4, ShowTimeId: 31},
					{CategoryId: 301, Price: filterTestPrice("300"), Remain: 4, ShowTimeId: 31},
				},
			}},
			want: []*vo.ProgramCard{{
				ProgramCardBase: &vo.ProgramCardBase{
					ProgramId: 3,
					Title:     "话剧C",
					ShowTime:  "2026-11-14 14:00:00",
					MinPrice:  filterTestPrice("300"),
					MaxPrice:  filterTestPrice("300"),
					HasRemain: true,
				},
				DeepLink: "/programs/3",
			}},
		},
		{
			name: "nil 价格排最后",
			hits: []*vo.ProgramHit{{
				ProgramId: 4,
				Name:      "话剧D",
				ShowTimes: []*vo.ShowTimeBrief{{ShowTimeId: 41, ShowTime: time.Date(2026, 11, 14, 14, 0, 0, 0, zone)}},
				Categories: []*vo.CategoryItem{
					{CategoryId: 401, Remain: 4, ShowTimeId: 41},
					{CategoryId: 402, Price: filterTestPrice("150"), Remain: 4, ShowTimeId: 41},
				},
			}},
			want: []*vo.ProgramCard{{
				ProgramCardBase: &vo.ProgramCardBase{
					ProgramId: 4,
					Title:     "话剧D",
					ShowTime:  "2026-11-14 14:00:00",
					MinPrice:  filterTestPrice("150"),
					MaxPrice:  filterTestPrice("150"),
					HasRemain: true,
				},
				DeepLink: "/programs/4",
			}},
		},
		{
			name: "全部票档无价格时 minPrice 为空",
			hits: []*vo.ProgramHit{{
				ProgramId:  5,
				Name:       "话剧E",
				ShowTimes:  []*vo.ShowTimeBrief{{ShowTimeId: 51, ShowTime: time.Date(2026, 11, 14, 14, 0, 0, 0, zone)}},
				Categories: []*vo.CategoryItem{{CategoryId: 501, Remain: 4, ShowTimeId: 51}},
			}},
			want: []*vo.ProgramCard{{
				ProgramCardBase: &vo.ProgramCardBase{
					ProgramId: 5,
					Title:     "话剧E",
					ShowTime:  "2026-11-14 14:00:00",
					HasRemain: true,
				},
				DeepLink: "/programs/5",
			}},
		},
		{
			name: "找不到场次的票档排最后",
			hits: []*vo.ProgramHit{{
				ProgramId: 6,
				Name:      "话剧F",
				ShowTimes: []*vo.ShowTimeBrief{{ShowTimeId: 61, ShowTime: time.Date(2026, 11, 14, 14, 0, 0, 0, zone)}},
				Categories: []*vo.CategoryItem{
					{CategoryId: 601, Price: filterTestPrice("300"), Remain: 4, ShowTimeId: 99},
					{CategoryId: 602, Price: filterTestPrice("300"), Remain: 4, ShowTimeId: 61},
				},
			}},
			want: []*vo.ProgramCard{{
				ProgramCardBase: &vo.ProgramCardBase{
					ProgramId: 6,
					Title:     "话剧F",
					ShowTime:  "2026-11-14 14:00:00",
					MinPrice:  filterTestPrice("300"),
					MaxPrice:  filterTestPrice("300"),
					HasRemain: true,
				},
				DeepLink: "/programs/6",
			}},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cards := utils.Map(testCase.hits, func(hit *vo.ProgramHit) *vo.ProgramCard {
				return hit.ToCard()
			})
			if len(cards) != len(testCase.want) {
				t.Fatalf("节目卡条数不符: got %d, want %d", len(cards), len(testCase.want))
			}
			for i := range testCase.want {
				if !reflect.DeepEqual(cards[i], testCase.want[i]) {
					t.Fatalf("第 %d 张节目卡不符: got %+v, want %+v", i, cards[i], testCase.want[i])
				}
			}
		})
	}
}

// TestFilterThenToCards_Recompute 断言票档裁剪后 minPrice 与 hasRemain 由可见票档重算
func TestFilterThenToCards_Recompute(t *testing.T) {
	now := filterTestTimeAt(10, 0)
	hit := &vo.ProgramHit{
		ProgramId: 8,
		Name:      "话剧G",
		City:      "上海",
		Venue:     "上海大剧院",
		ShowTimes: []*vo.ShowTimeBrief{{ShowTimeId: 81, ShowTime: time.Date(2026, 11, 14, 19, 30, 0, 0, filterTestZone)}},
		Categories: []*vo.CategoryItem{
			{CategoryId: 811, Price: filterTestPrice("80"), Remain: 0, ShowTimeId: 81},
			{CategoryId: 812, Price: filterTestPrice("260"), Remain: 2, ShowTimeId: 81},
			{CategoryId: 813, Price: filterTestPrice("190"), Remain: 1, ShowTimeId: 81},
		},
	}
	filter := NewConstraintFilter()
	passed := filter.Filter([]*vo.ProgramHit{hit}, &SearchSpec{}, nil, now)
	if len(passed) != 1 {
		t.Fatalf("节目应保留: got %v", filterTestIds(passed))
	}
	cards := utils.Map(passed, func(hit *vo.ProgramHit) *vo.ProgramCard {
		return hit.ToCard()
	})
	want := &vo.ProgramCard{
		ProgramCardBase: &vo.ProgramCardBase{
			ProgramId: 8,
			Title:     "话剧G",
			City:      "上海",
			Venue:     "上海大剧院",
			ShowTime:  "2026-11-14 19:30:00",
			MinPrice:  filterTestPrice("190"),
			MaxPrice:  filterTestPrice("260"),
			HasRemain: true,
		},
		DeepLink: "/programs/8",
	}
	if len(cards) != 1 || !reflect.DeepEqual(cards[0], want) {
		t.Fatalf("重算后的节目卡不符: got %+v, want %+v", cards, want)
	}

	// 全部票档售罄的节目经过滤后被剔除，不再生成节目卡
	soldOut := &vo.ProgramHit{
		ProgramId: 9,
		Name:      "话剧H",
		Categories: []*vo.CategoryItem{
			{CategoryId: 911, Price: filterTestPrice("100"), Remain: 0, ShowTimeId: 91},
			{CategoryId: 912, Price: filterTestPrice("120"), Remain: 0, ShowTimeId: 91},
		},
	}
	passed = filter.Filter([]*vo.ProgramHit{soldOut}, &SearchSpec{}, nil, now)
	if len(passed) != 0 {
		t.Fatalf("全部票档售罄的节目应被剔除: got %v", filterTestIds(passed))
	}
}

// filterTestTimeAt 构造 2026-11-14 当天的 UTC+8 时间
func filterTestTimeAt(hour, minute int) time.Time {
	return time.Date(2026, 11, 14, hour, minute, 0, 0, filterTestZone)
}

// filterTestCloneHit 深拷贝命中，避免过滤就地裁剪票档影响对照批次
func filterTestCloneHit(hit *vo.ProgramHit) *vo.ProgramHit {
	clone := *hit
	clone.Categories = make([]*vo.CategoryItem, 0, len(hit.Categories))
	for _, category := range hit.Categories {
		copied := *category
		clone.Categories = append(clone.Categories, &copied)
	}
	return &clone
}

// filterTestHasAffordable 模拟检索层「存在任一票档价格不高于上限」的判定
func filterTestHasAffordable(hit *vo.ProgramHit, priceMax *common.Decimal) bool {
	for _, category := range hit.Categories {
		if category.Price != nil && !category.Price.GreaterThan(*priceMax) {
			return true
		}
	}
	return false
}

// TestConstraintFilter_PushdownPriceSuperset 验证预算下推后的候选集是仅本地过滤时的超集
func TestConstraintFilter_PushdownPriceSuperset(t *testing.T) {
	now := filterTestTimeAt(10, 0)
	spec := &SearchSpec{PriceMax: filterTestPrice("500")}
	hits := func() []*vo.ProgramHit {
		return []*vo.ProgramHit{
			{
				ProgramId: 1, Name: "混合票档",
				Categories: []*vo.CategoryItem{
					{CategoryId: 11, Price: filterTestPrice("400"), Remain: 5},
					{CategoryId: 12, Price: filterTestPrice("600"), Remain: 5},
				},
			},
			{
				ProgramId: 2, Name: "全部超预算",
				Categories: []*vo.CategoryItem{
					{CategoryId: 21, Price: filterTestPrice("600"), Remain: 5},
					{CategoryId: 22, Price: filterTestPrice("800"), Remain: 5},
				},
			},
			{
				ProgramId: 3, Name: "全部命中",
				Categories: []*vo.CategoryItem{
					{CategoryId: 31, Price: filterTestPrice("300"), Remain: 5},
				},
			},
		}
	}

	localPassed := NewConstraintFilter().Filter(hits(), spec, nil, now)

	pushedCandidates := make([]*vo.ProgramHit, 0, len(hits()))
	for _, hit := range hits() {
		if filterTestHasAffordable(hit, spec.PriceMax) {
			pushedCandidates = append(pushedCandidates, filterTestCloneHit(hit))
		}
	}
	if ids := filterTestIds(pushedCandidates); !reflect.DeepEqual(ids, []int64{1, 3}) {
		t.Fatalf("检索层应裁掉全部超预算节目并保持顺序: got %v", ids)
	}

	pushedPassed := NewConstraintFilter().Filter(pushedCandidates, spec, nil, now)
	if got, want := filterTestIds(pushedPassed), filterTestIds(localPassed); !reflect.DeepEqual(got, want) {
		t.Fatalf("下推后通过的节目应为仅本地过滤的超集且顺序一致: got %v, want %v", got, want)
	}
	if got := filterTestCategoryIds(pushedPassed[0].Categories); !reflect.DeepEqual(got, []int64{11}) {
		t.Fatalf("混合票档节目应只保留预算内票档: got %v", got)
	}
}
