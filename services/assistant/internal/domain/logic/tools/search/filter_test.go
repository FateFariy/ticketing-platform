package search

import (
	"reflect"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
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
func filterTestExcludeTag(kind enum.TagKind, value string, source enum.TagSource) vo.TagCondition {
	return vo.TagCondition{
		TagInput: vo.TagInput{Kind: kind, Value: value, Polarity: enum.TagPolarityExclude},
		Source:   source,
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

// filterTestAssertFiltered 断言过滤明细逐项一致（nil 与空切片视为等价）
func filterTestAssertFiltered(t *testing.T, got, want []*vo.FilteredOutCard) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("过滤明细条数不符: got %d %v, want %d %v", len(got), got, len(want), want)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Fatalf("第 %d 条过滤明细不符: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestConstraintFilter_ProgramReasons 覆盖节目级四类原因码、短路顺序与未指定条件不触发
func TestConstraintFilter_ProgramReasons(t *testing.T) {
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
		name       string
		hit        *vo.ProgramHit
		spec       *vo.SearchSpec
		cities     []string
		wantPassed bool
		want       []*vo.FilteredOutCard
	}{
		{
			name: "未开售剔除整卡",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.SaleStartTime = future
				return hit
			}(),
			want: []*vo.FilteredOutCard{{ProgramId: 1, ProgramName: "话剧A", Reason: enum.FilterReasonNotOnSale}},
		},
		{
			name:       "零值开售时间视为已开售",
			hit:        baseHit(),
			wantPassed: true,
		},
		{
			name: "未开售优先于排除标签",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.SaleStartTime = future
				hit.Genres = []string{"恐怖"}
				return hit
			}(),
			spec: &vo.SearchSpec{Tags: []vo.TagCondition{
				filterTestExcludeTag(enum.TagKindGenre, "恐怖", enum.TagSourceConversation),
			}},
			want: []*vo.FilteredOutCard{{ProgramId: 1, ProgramName: "话剧A", Reason: enum.FilterReasonNotOnSale}},
		},
		{
			name: "城市不符剔除整卡",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.City = "北京"
				return hit
			}(),
			cities: []string{"上海", " 杭州 "},
			want:   []*vo.FilteredOutCard{{ProgramId: 1, ProgramName: "话剧A", Reason: enum.FilterReasonCityMismatch}},
		},
		{
			name: "城市匹配忽略大小写与空白",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.City = " shanghai "
				return hit
			}(),
			cities:     []string{"Shanghai"},
			wantPassed: true,
		},
		{
			name: "未指定城市不触发城市不符",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.City = "北京"
				return hit
			}(),
			wantPassed: true,
		},
		{
			name: "对话排除标签剔除整卡",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Genres = []string{"悬疑", " 恐怖 "}
				return hit
			}(),
			spec: &vo.SearchSpec{Tags: []vo.TagCondition{
				filterTestExcludeTag(enum.TagKindGenre, "恐怖", enum.TagSourceConversation),
			}},
			want: []*vo.FilteredOutCard{{
				ProgramId:   1,
				ProgramName: "话剧A",
				Reason:      enum.FilterReasonTagExcludedByConversation,
				Dim:         enum.TagKindGenre,
				Value:       "恐怖",
			}},
		},
		{
			name: "包含型标签不参与排除",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Genres = []string{"悬疑"}
				return hit
			}(),
			spec: &vo.SearchSpec{Tags: []vo.TagCondition{{
				TagInput: vo.TagInput{Kind: enum.TagKindGenre, Value: "悬疑", Polarity: enum.TagPolarityInclude},
				Source:   enum.TagSourceConversation,
			}}},
			wantPassed: true,
		},
		{
			name: "记忆排除艺人标签剔除整卡",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Artists = []string{"周杰伦"}
				return hit
			}(),
			spec: &vo.SearchSpec{Tags: []vo.TagCondition{
				filterTestExcludeTag(enum.TagKindArtist, "周杰伦", enum.TagSourceMemory),
			}},
			want: []*vo.FilteredOutCard{{
				ProgramId:   1,
				ProgramName: "话剧A",
				Reason:      enum.FilterReasonTagExcludedByMemory,
				Dim:         enum.TagKindArtist,
				Value:       "周杰伦",
			}},
		},
		{
			name: "场馆标签包含匹配",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Venue = "上海大剧院-大剧场"
				return hit
			}(),
			spec: &vo.SearchSpec{Tags: []vo.TagCondition{
				filterTestExcludeTag(enum.TagKindVenue, "大剧院", enum.TagSourceMemory),
			}},
			want: []*vo.FilteredOutCard{{
				ProgramId:   1,
				ProgramName: "话剧A",
				Reason:      enum.FilterReasonTagExcludedByMemory,
				Dim:         enum.TagKindVenue,
				Value:       "大剧院",
			}},
		},
		{
			name: "对话标签优先于记忆标签",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.Venue = "上海大剧院"
				hit.Genres = []string{"悬疑"}
				return hit
			}(),
			spec: &vo.SearchSpec{Tags: []vo.TagCondition{
				filterTestExcludeTag(enum.TagKindVenue, "大剧院", enum.TagSourceMemory),
				filterTestExcludeTag(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
			}},
			want: []*vo.FilteredOutCard{{
				ProgramId:   1,
				ProgramName: "话剧A",
				Reason:      enum.FilterReasonTagExcludedByConversation,
				Dim:         enum.TagKindGenre,
				Value:       "悬疑",
			}},
		},
		{
			name: "节目级先于票档级只记一个原因",
			hit: func() *vo.ProgramHit {
				hit := baseHit()
				hit.SaleStartTime = future
				hit.Categories = []*vo.CategoryItem{{CategoryId: 12, Price: filterTestPrice("999"), Remain: 0, ShowTimeId: 1}}
				return hit
			}(),
			spec: &vo.SearchSpec{PriceMax: filterTestPrice("50")},
			want: []*vo.FilteredOutCard{{ProgramId: 1, ProgramName: "话剧A", Reason: enum.FilterReasonNotOnSale}},
		},
	}

	filter := NewConstraintFilter()
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			passed, filteredOut := filter.Filter([]*vo.ProgramHit{testCase.hit}, testCase.spec, testCase.cities, now)
			if testCase.wantPassed {
				if len(passed) != 1 || passed[0] != testCase.hit {
					t.Fatalf("节目应保留: got %v", filterTestIds(passed))
				}
			} else if len(passed) != 0 {
				t.Fatalf("节目应被剔除: got %v", filterTestIds(passed))
			}
			filterTestAssertFiltered(t, filteredOut, testCase.want)
		})
	}
}

// TestConstraintFilter_CategoryReasons 覆盖票档级四类原因码、短路顺序与时间窗含时分判定
func TestConstraintFilter_CategoryReasons(t *testing.T) {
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
		spec            *vo.SearchSpec
		wantPassed      bool
		wantCategoryIds []int64
		want            []*vo.FilteredOutCard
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
			spec: &vo.SearchSpec{
				DateFrom: filterTestTimePtr(time.Date(2026, 11, 14, 18, 0, 0, 0, zone)),
				DateTo:   filterTestTimePtr(time.Date(2026, 11, 14, 23, 59, 59, 0, zone)),
			},
			wantPassed:      true,
			wantCategoryIds: []int64{102},
			want: []*vo.FilteredOutCard{
				{ProgramId: 10, ProgramName: "音乐剧B", CategoryId: 101, ShowTimeId: 1, Reason: enum.FilterReasonShowtimeMismatch},
				{ProgramId: 10, ProgramName: "音乐剧B", CategoryId: 103, ShowTimeId: 3, Reason: enum.FilterReasonShowtimeMismatch},
			},
		},
		{
			name: "找不到场次视为场次不符",
			hit: &vo.ProgramHit{
				ProgramId:  11,
				Name:       "音乐会C",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 9, 0, 14)},
				Categories: []*vo.CategoryItem{category(201, "100", 5, 2), category(202, "100", 5, 1)},
			},
			spec: &vo.SearchSpec{
				DateFrom: filterTestTimePtr(time.Date(2026, 11, 14, 0, 0, 0, 0, zone)),
				DateTo:   filterTestTimePtr(time.Date(2026, 11, 14, 23, 59, 59, 0, zone)),
			},
			wantPassed:      true,
			wantCategoryIds: []int64{202},
			want: []*vo.FilteredOutCard{
				{ProgramId: 11, ProgramName: "音乐会C", CategoryId: 201, ShowTimeId: 2, Reason: enum.FilterReasonShowtimeMismatch},
			},
		},
		{
			name: "售罄票档裁剪节目保留",
			hit: &vo.ProgramHit{
				ProgramId:  12,
				Name:       "舞剧D",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(301, "120", 0, 1), category(302, "150", 3, 1)},
			},
			spec:            &vo.SearchSpec{},
			wantPassed:      true,
			wantCategoryIds: []int64{302},
			want: []*vo.FilteredOutCard{
				{ProgramId: 12, ProgramName: "舞剧D", CategoryId: 301, ShowTimeId: 1, Reason: enum.FilterReasonSoldOut},
			},
		},
		{
			name: "余量大于0即保留（搜索推荐不涉及张数）",
			hit: &vo.ProgramHit{
				ProgramId:  13,
				Name:       "话剧E",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(401, "100", 1, 1), category(402, "100", 2, 1)},
			},
			spec:            &vo.SearchSpec{},
			wantPassed:      true,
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
			spec:            &vo.SearchSpec{},
			wantPassed:      false,
			wantCategoryIds: nil,
			want: []*vo.FilteredOutCard{
				{ProgramId: 14, ProgramName: "话剧F", CategoryId: 501, ShowTimeId: 1, Reason: enum.FilterReasonSoldOut},
			},
		},
		{
			name: "超过价格上限裁剪票档",
			hit: &vo.ProgramHit{
				ProgramId:  15,
				Name:       "话剧G",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(601, "100.01", 3, 1), category(602, "100", 3, 1)},
			},
			spec:            &vo.SearchSpec{PriceMax: filterTestPrice("100")},
			wantPassed:      true,
			wantCategoryIds: []int64{602},
			want: []*vo.FilteredOutCard{
				{ProgramId: 15, ProgramName: "话剧G", CategoryId: 601, ShowTimeId: 1, Reason: enum.FilterReasonOverPriceCap},
			},
		},
		{
			name: "售罄先于余量不足与超价",
			hit: &vo.ProgramHit{
				ProgramId:  16,
				Name:       "话剧H",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(701, "999", 0, 1)},
			},
			spec:            &vo.SearchSpec{PriceMax: filterTestPrice("50")},
			wantPassed:      false,
			wantCategoryIds: nil,
			want: []*vo.FilteredOutCard{
				{ProgramId: 16, ProgramName: "话剧H", CategoryId: 701, ShowTimeId: 1, Reason: enum.FilterReasonSoldOut},
			},
		},
		{
			name: "售罄先于超价格上限",
			hit: &vo.ProgramHit{
				ProgramId:  17,
				Name:       "话剧I",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(801, "999", 1, 1)},
			},
			spec:            &vo.SearchSpec{PriceMax: filterTestPrice("50")},
			wantPassed:      false,
			wantCategoryIds: nil,
			want: []*vo.FilteredOutCard{
				{ProgramId: 17, ProgramName: "话剧I", CategoryId: 801, ShowTimeId: 1, Reason: enum.FilterReasonOverPriceCap},
			},
		},
		{
			name: "全部票档被裁剪节目剔除且逐档记明细",
			hit: &vo.ProgramHit{
				ProgramId:  18,
				Name:       "话剧J",
				ShowTimes:  []*vo.ShowTimeBrief{showTime(1, 19, 30, 14)},
				Categories: []*vo.CategoryItem{category(901, "100", 0, 1), category(902, "100", 0, 1)},
			},
			spec:            &vo.SearchSpec{},
			wantPassed:      false,
			wantCategoryIds: nil,
			want: []*vo.FilteredOutCard{
				{ProgramId: 18, ProgramName: "话剧J", CategoryId: 901, ShowTimeId: 1, Reason: enum.FilterReasonSoldOut},
				{ProgramId: 18, ProgramName: "话剧J", CategoryId: 902, ShowTimeId: 1, Reason: enum.FilterReasonSoldOut},
			},
		},
	}

	filter := NewConstraintFilter()
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			passed, filteredOut := filter.Filter([]*vo.ProgramHit{testCase.hit}, testCase.spec, nil, now)
			if testCase.wantPassed {
				if len(passed) != 1 {
					t.Fatalf("节目应保留: got %v", filterTestIds(passed))
				}
				if got := filterTestCategoryIds(testCase.hit.Categories); !reflect.DeepEqual(got, testCase.wantCategoryIds) {
					t.Fatalf("剩余票档不符: got %v, want %v", got, testCase.wantCategoryIds)
				}
			} else if len(passed) != 0 {
				t.Fatalf("节目应被剔除: got %v", filterTestIds(passed))
			}
			filterTestAssertFiltered(t, filteredOut, testCase.want)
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
				ProgramId:  1,
				CategoryId: 102,
				Title:      "话剧A",
				City:       "上海",
				Venue:      "上海大剧院",
				ShowTime:   "2026-11-14 19:30:00",
				MinPrice:   filterTestPrice("280"),
				HasRemain:  true,
				DeepLink:   "/programs/1?categoryId=102",
			}},
		},
		{
			name: "同价按场次时间升序",
			hits: []*vo.ProgramHit{samePrice()},
			want: []*vo.ProgramCard{{
				ProgramId:  2,
				CategoryId: 202,
				Title:      "音乐会B",
				City:       "北京",
				Venue:      "中山音乐堂",
				ShowTime:   "2026-11-14 14:00:00",
				MinPrice:   filterTestPrice("300"),
				HasRemain:  true,
				DeepLink:   "/programs/2?categoryId=202",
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
				ProgramId:  3,
				CategoryId: 301,
				Title:      "话剧C",
				ShowTime:   "2026-11-14 14:00:00",
				MinPrice:   filterTestPrice("300"),
				HasRemain:  true,
				DeepLink:   "/programs/3?categoryId=301",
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
				ProgramId:  4,
				CategoryId: 402,
				Title:      "话剧D",
				ShowTime:   "2026-11-14 14:00:00",
				MinPrice:   filterTestPrice("150"),
				HasRemain:  true,
				DeepLink:   "/programs/4?categoryId=402",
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
				ProgramId:  5,
				CategoryId: 501,
				Title:      "话剧E",
				ShowTime:   "2026-11-14 14:00:00",
				HasRemain:  true,
				DeepLink:   "/programs/5?categoryId=501",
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
				ProgramId:  6,
				CategoryId: 602,
				Title:      "话剧F",
				ShowTime:   "2026-11-14 14:00:00",
				MinPrice:   filterTestPrice("300"),
				HasRemain:  true,
				DeepLink:   "/programs/6?categoryId=602",
			}},
		},
		{
			name: "无票档节目被剔除",
			hits: []*vo.ProgramHit{
				{ProgramId: 7, Name: "空节目"},
				baseHit(),
			},
			want: []*vo.ProgramCard{{
				ProgramId:  1,
				CategoryId: 102,
				Title:      "话剧A",
				City:       "上海",
				Venue:      "上海大剧院",
				ShowTime:   "2026-11-14 19:30:00",
				MinPrice:   filterTestPrice("280"),
				HasRemain:  true,
				DeepLink:   "/programs/1?categoryId=102",
			}},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cards := ToCards(testCase.hits)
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
	passed, filteredOut := filter.Filter([]*vo.ProgramHit{hit}, &vo.SearchSpec{}, nil, now)
	if len(passed) != 1 {
		t.Fatalf("节目应保留: got %v", filterTestIds(passed))
	}
	filterTestAssertFiltered(t, filteredOut, []*vo.FilteredOutCard{
		{ProgramId: 8, ProgramName: "话剧G", CategoryId: 811, ShowTimeId: 81, Reason: enum.FilterReasonSoldOut},
	})
	cards := ToCards(passed)
	want := &vo.ProgramCard{
		ProgramId:  8,
		CategoryId: 813,
		Title:      "话剧G",
		City:       "上海",
		Venue:      "上海大剧院",
		ShowTime:   "2026-11-14 19:30:00",
		MinPrice:   filterTestPrice("190"),
		HasRemain:  true,
		DeepLink:   "/programs/8?categoryId=813",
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
	passed, filteredOut = filter.Filter([]*vo.ProgramHit{soldOut}, &vo.SearchSpec{}, nil, now)
	if len(passed) != 0 {
		t.Fatalf("全部票档售罄的节目应被剔除: got %v", filterTestIds(passed))
	}
	filterTestAssertFiltered(t, filteredOut, []*vo.FilteredOutCard{
		{ProgramId: 9, ProgramName: "话剧H", CategoryId: 911, ShowTimeId: 91, Reason: enum.FilterReasonSoldOut},
		{ProgramId: 9, ProgramName: "话剧H", CategoryId: 912, ShowTimeId: 91, Reason: enum.FilterReasonSoldOut},
	})
	if cards := ToCards(passed); len(cards) != 0 {
		t.Fatalf("无可见票档不应生成节目卡: got %d", len(cards))
	}
}

// TestTruncateFilteredOut 覆盖截断上限、等于上限与非法上限
func TestTruncateFilteredOut(t *testing.T) {
	cards := make([]*vo.FilteredOutCard, 0, 25)
	for i := 1; i <= 25; i++ {
		cards = append(cards, &vo.FilteredOutCard{ProgramId: int64(i), Reason: enum.FilterReasonSoldOut})
	}

	t.Run("少于上限原样返回", func(t *testing.T) {
		got := TruncateFilteredOut(cards[:3], 20)
		if len(got) != 3 || got[2].ProgramId != 3 {
			t.Fatalf("少于上限应原样返回: got %d", len(got))
		}
	})

	t.Run("等于上限原样返回", func(t *testing.T) {
		got := TruncateFilteredOut(cards[:20], FilteredOutModelLimit)
		if len(got) != FilteredOutModelLimit {
			t.Fatalf("等于上限应原样返回: got %d", len(got))
		}
	})

	t.Run("超过上限按到达顺序截断", func(t *testing.T) {
		got := TruncateFilteredOut(cards, FilteredOutModelLimit)
		if len(got) != FilteredOutModelLimit {
			t.Fatalf("应截断到 %d 条: got %d", FilteredOutModelLimit, len(got))
		}
		if got[0].ProgramId != 1 || got[len(got)-1].ProgramId != 20 {
			t.Fatalf("截断应保留前 %d 条: got 首条 %d 末条 %d", FilteredOutModelLimit, got[0].ProgramId, got[len(got)-1].ProgramId)
		}
	})

	t.Run("上限为零返回空切片", func(t *testing.T) {
		got := TruncateFilteredOut(cards, 0)
		if len(got) != 0 || got == nil {
			t.Fatalf("上限为零应返回空切片: got %v", got)
		}
	})

	t.Run("上限为负返回空切片", func(t *testing.T) {
		got := TruncateFilteredOut(cards, -3)
		if len(got) != 0 || got == nil {
			t.Fatalf("上限为负应返回空切片: got %v", got)
		}
	})
}

// filterTestTimeAt 构造 2026-11-14 当天的 UTC+8 时间
func filterTestTimeAt(hour, minute int) time.Time {
	return time.Date(2026, 11, 14, hour, minute, 0, 0, filterTestZone)
}
