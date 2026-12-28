package persistence

import (
	"context"
	"database/sql/driver"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/program/internal/error"
)

var (
	lastSQL string   // 记录 sqlmock 实际收到的完整 SQL，供断言 SQL 形状
	sqlLog  []string // 按执行顺序记录全部 SQL，供断言首条反查语句
)

// newTestDB 用 sqlmock 构造不连真实数据库的 GORM 实例，并记录实际 SQL
func newTestDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	lastSQL = ""
	sqlLog = nil
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(
		sqlmock.QueryMatcherFunc(func(_, actual string) error {
			lastSQL = actual
			sqlLog = append(sqlLog, actual)
			return nil
		}),
	))
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		SkipDefaultTransaction: true,
		NamingStrategy:         schema.NamingStrategy{SingularTable: true},
	})
	if err != nil {
		t.Fatalf("构造 gorm.DB 失败: %v", err)
	}
	return db, mock
}

func programRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "title", "city", "venue", "genres", "artists",
		"listed", "sale_start_time", "limit_per_user", "image_url", "min_price", "max_price",
	}).AddRow(
		int64(1001), "春日音乐剧", "上海", "上海大剧院", `["话剧"]`, `["周深"]`,
		int32(1), time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC), int32(2),
		"https://cdn.example.com/programs/1001.jpg", 380.00, 1280.00,
	)
}

func detailRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "title", "city", "venue", "genres", "artists",
		"listed", "sale_start_time", "limit_per_user", "image_url", "min_price", "max_price", "description",
	}).AddRow(
		int64(1001), "春日音乐剧", "上海", "上海大剧院", `["话剧"]`, `["周深"]`,
		int32(0), time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC), int32(2),
		"https://cdn.example.com/programs/1001.jpg", 380.00, 1280.00, "简介",
	)
}

func emptyDetailRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "title", "city", "venue", "genres", "artists",
		"listed", "sale_start_time", "limit_per_user", "image_url", "min_price", "max_price", "description",
	})
}

func assertSQL(t *testing.T, fragments ...string) {
	t.Helper()
	assertSQLAt(t, len(sqlLog)-1, fragments...)
}

func assertSQLAt(t *testing.T, index int, fragments ...string) {
	t.Helper()
	if index < 0 || index >= len(sqlLog) {
		t.Fatalf("SQL 序号 %d 越界，共 %d 条", index, len(sqlLog))
	}
	for _, fragment := range fragments {
		if !strings.Contains(sqlLog[index], fragment) {
			t.Fatalf("第 %d 条 SQL 缺少片段 %q，实际: %s", index, fragment, sqlLog[index])
		}
	}
}

func expectMet(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestSearchPrograms_EmptyCondition 验证空条件只带 listed / deleted 与固定排序上限
func TestSearchPrograms_EmptyCondition(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(".*").WillReturnRows(programRows())

	got, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(got) != 1 || got[0].ID != 1001 || !slices.Equal(got[0].Genres, []string{"话剧"}) {
		t.Fatalf("扫描结果不符合预期: %+v", got)
	}
	if total != 1 {
		t.Fatalf("期望 total=1，实际 %d", total)
	}
	assertSQL(t, "FROM `program`", "WHERE listed = 1", "`program`.`deleted` = ?",
		"ORDER BY sale_start_time DESC, id DESC", "LIMIT ?")
	if strings.Contains(lastSQL, "LIKE") || strings.Contains(lastSQL, "EXISTS") {
		t.Fatalf("空条件不应追加过滤: %s", lastSQL)
	}
	expectMet(t, mock)
}

// TestSearchPrograms_MultiValueOr 验证类型元素级匹配、场馆与艺人包含匹配的多值 OR 展开
func TestSearchPrograms_MultiValueOr(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(".*").WillReturnRows(programRows())

	_, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{
		Genres: []string{"话剧", "音乐会"}, Venues: []string{"大剧院", "音乐厅"},
		Artists: []string{"周深"}, Page: 1, PageSize: 20,
	})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("期望 total=1，实际 %d", total)
	}
	assertSQL(t, "JSON_CONTAINS(genres, JSON_QUOTE(?)) OR JSON_CONTAINS(genres, JSON_QUOTE(?))",
		"venue LIKE ? OR venue LIKE ?", "CAST(artists AS CHAR) LIKE ?", "LIMIT ?")
	expectMet(t, mock)
}

// TestSearchPrograms_Keyword 验证 keyword 同时匹配标题、简介、艺人与类型
func TestSearchPrograms_Keyword(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(".*").WillReturnRows(programRows())

	_, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{Keyword: "周深", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("期望 total=1，实际 %d", total)
	}
	assertSQL(t, "(title LIKE ? OR description LIKE ? OR CAST(artists AS CHAR) LIKE ? OR CAST(genres AS CHAR) LIKE ?)", "LIMIT ?")
	expectMet(t, mock)
}

// TestSearchPrograms_DateWindow 验证演出时间窗改为独立反查节目 ID，主查询以 id IN 收敛
func TestSearchPrograms_DateWindow(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))
	from := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 7, 31, 23, 59, 59, 0, time.UTC)

	// 1. 场次维度反查节目 ID（去重，自动带软删）
	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"program_id"}).AddRow(int64(1001)))
	// 2. 命中总数；3. 分页明细
	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(".*").WillReturnRows(programRows())

	_, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{DateFrom: from, DateTo: to, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("期望 total=1，实际 %d", total)
	}
	assertSQL(t, "FROM `program`", "id IN (", "`program`.`deleted` = ?", "LIMIT ?")
	if strings.Contains(lastSQL, "EXISTS") {
		t.Fatalf("不应再出现 EXISTS 子查询: %s", lastSQL)
	}
	expectMet(t, mock)
}

// TestSearchPrograms_NotBefore 验证注入时钟下界与显式时间窗取较大值，反查排除过期与无场次节目
func TestSearchPrograms_NotBefore(t *testing.T) {
	cases := []struct {
		name      string
		from      time.Time
		to        time.Time
		wantLower time.Time
	}{
		{
			name:      "无时间窗时以 now 为下界",
			wantLower: time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "dateFrom 早于 now 时取 now",
			from:      time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
			to:        time.Date(2026, 7, 31, 23, 59, 59, 0, time.UTC),
			wantLower: time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC),
		},
		{
			name:      "dateFrom 晚于 now 时取 dateFrom",
			from:      time.Date(2026, 7, 5, 0, 0, 0, 0, time.UTC),
			to:        time.Date(2026, 7, 31, 23, 59, 59, 0, time.UTC),
			wantLower: time.Date(2026, 7, 5, 0, 0, 0, 0, time.UTC),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newTestDB(t)
			repo := newProgramRepository(infra.NewTxManager(db))
			now := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)

			args := []driver.Value{tc.wantLower}
			if !tc.to.IsZero() {
				args = append(args, tc.to)
			}
			args = append(args, int64(0))
			mock.ExpectQuery(".*").WithArgs(args...).
				WillReturnRows(sqlmock.NewRows([]string{"program_id"}).AddRow(int64(1001)))
			mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
			mock.ExpectQuery(".*").WillReturnRows(programRows())

			_, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{
				NotBefore: now, DateFrom: tc.from, DateTo: tc.to, Page: 1, PageSize: 10,
			})
			if err != nil {
				t.Fatalf("检索失败: %v", err)
			}
			if total != 1 {
				t.Fatalf("期望 total=1，实际 %d", total)
			}
			assertSQLAt(t, 0, "SELECT DISTINCT `program_id` FROM `program_show`",
				"show_time >= ?", "`program_show`.`deleted` = ?")
			assertSQL(t, "FROM `program`", "id IN (", "LIMIT ?")
			if strings.Contains(lastSQL, "EXISTS") {
				t.Fatalf("不应再出现 EXISTS 子查询: %s", lastSQL)
			}
			expectMet(t, mock)
		})
	}
}

// TestSearchPrograms_NotBeforeNoMatch 验证无未过期场次（含空场次节目）时直接返回空结果，不发主查询
func TestSearchPrograms_NotBeforeNoMatch(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"program_id"}))

	got, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{
		NotBefore: time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), Page: 1, PageSize: 10,
	})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(got) != 0 || total != 0 {
		t.Fatalf("期望空结果与 total=0，实际 %+v, %d", got, total)
	}
	if len(sqlLog) != 1 {
		t.Fatalf("无命中时不应再执行主查询，实际 SQL 条数 %d: %v", len(sqlLog), sqlLog)
	}
	expectMet(t, mock)
}

// TestSearchPrograms_PriceRange 验证价格区间在主查询直接过滤且金额走 Decimal
func TestSearchPrograms_PriceRange(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))
	minPrice := common.RequireFromString("100.00")
	maxPrice := common.RequireFromString("500.00")

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(".*").WillReturnRows(programRows())

	_, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{PriceMin: &minPrice, PriceMax: &maxPrice, Page: 1, PageSize: 5})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("期望 total=1，实际 %d", total)
	}
	assertSQL(t, "FROM `program`", "min_price >=", "min_price <=", "`program`.`deleted` = ?", "LIMIT ?")
	if strings.Contains(lastSQL, "max_price <=") {
		t.Fatalf("priceMax 不应按最高票价过滤: %s", lastSQL)
	}
	if strings.Contains(lastSQL, "EXISTS") {
		t.Fatalf("不应再出现 EXISTS 子查询: %s", lastSQL)
	}
	expectMet(t, mock)
}

// TestSearchPrograms_SortDefault 验证默认排序（显式 default）仍按售卖开始时间倒序，且排序与分页共存
func TestSearchPrograms_SortDefault(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(".*").WillReturnRows(programRows())

	_, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{
		Sort: enum.ProgramSortDefault, SortDir: enum.SortDirectionDesc, Page: 2, PageSize: 20,
	})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("期望 total=1，实际 %d", total)
	}
	// 默认排序不接受方向参数，固定为 sale_start_time DESC, id DESC，且排序片段必须出现在 LIMIT 之前
	assertSQL(t, "ORDER BY sale_start_time DESC, id DESC", "LIMIT ?")
	if strings.Index(lastSQL, "ORDER BY") > strings.Index(lastSQL, "LIMIT") {
		t.Fatalf("排序应位于分页之前: %s", lastSQL)
	}
	expectMet(t, mock)
}

// TestSearchPrograms_SortTimeAsc 验证按最早场次时间升序：子查询排除已删除场次且以 id DESC 兜底
func TestSearchPrograms_SortTimeAsc(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(".*").WillReturnRows(programRows())

	_, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{
		Sort: enum.ProgramSortTime, SortDir: enum.SortDirectionAsc, Page: 1, PageSize: 20,
	})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("期望 total=1，实际 %d", total)
	}
	// 排序值为未删除场次的最早时间，方向取入参 asc，并用 id DESC 兜底保证翻页稳定
	assertSQL(t, "MIN(program_show.show_time)", "program_show.deleted = 0",
		"ORDER BY (SELECT MIN(program_show.show_time) FROM program_show "+
			"WHERE program_show.program_id = program.id AND program_show.deleted = 0) ASC, id DESC", "LIMIT ?")
	expectMet(t, mock)
}

// TestSearchPrograms_SortTimeDesc 验证同一排序字段的方向关键字随 sortDir 变化为 DESC
func TestSearchPrograms_SortTimeDesc(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(".*").WillReturnRows(programRows())

	_, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{
		Sort: enum.ProgramSortTime, SortDir: enum.SortDirectionDesc, Page: 1, PageSize: 20,
	})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("期望 total=1，实际 %d", total)
	}
	assertSQL(t, "MIN(program_show.show_time)", "program_show.deleted = 0",
		"ORDER BY (SELECT MIN(program_show.show_time) FROM program_show "+
			"WHERE program_show.program_id = program.id AND program_show.deleted = 0) DESC, id DESC", "LIMIT ?")
	expectMet(t, mock)
}

// TestSearchPrograms_SortPriceDesc 验证按最低票价降序排序，并与分页共存
func TestSearchPrograms_SortPriceDesc(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1)))
	mock.ExpectQuery(".*").WillReturnRows(programRows())

	_, total, err := repo.SearchPrograms(context.Background(), &vo.ProgramQuery{
		Sort: enum.ProgramSortPrice, SortDir: enum.SortDirectionDesc, Page: 1, PageSize: 20,
	})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if total != 1 {
		t.Fatalf("期望 total=1，实际 %d", total)
	}
	assertSQL(t, "ORDER BY min_price DESC, id DESC", "LIMIT ?")
	expectMet(t, mock)
}

// TestListProgramsByIds_NoListedFilter 验证批量取回不带 listed 条件且显式过滤软删
func TestListProgramsByIds_NoListedFilter(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WithArgs(int64(3), int64(1), 0).WillReturnRows(programRows())

	got, err := repo.ListProgramsByIds(context.Background(), []int64{3, 1})
	if err != nil {
		t.Fatalf("批量取回失败: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("期望 1 条，实际 %d 条", len(got))
	}
	assertSQL(t, "FROM `program`", "`deleted` = ?", "id IN (?,?)")
	if strings.Contains(lastSQL, "listed = 1") {
		t.Fatalf("批量取回不应过滤下架状态: %s", lastSQL)
	}
	expectMet(t, mock)
}

// TestListProgramsByIds_Empty 验证空入参不发 SQL
func TestListProgramsByIds_Empty(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	got, err := repo.ListProgramsByIds(context.Background(), nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("空入参应返回空结果，实际 %+v, %v", got, err)
	}
	expectMet(t, mock)
}

// TestSelectProgramById 验证详情查询显式过滤软删并扫描 description
func TestSelectProgramById(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WithArgs(int64(1001), 0, 1).WillReturnRows(detailRows())

	got, err := repo.SelectProgramById(context.Background(), 1001)
	if err != nil {
		t.Fatalf("查询详情失败: %v", err)
	}
	if got.Description != "简介" || got.Listed != 0 {
		t.Fatalf("详情扫描不符合预期: %+v", got)
	}
	assertSQL(t, "FROM `program`", "`deleted` = ?", "id = ?", "LIMIT ?")
	expectMet(t, mock)
}

// TestSelectProgramById_NotFound 验证不存在返回 3001
func TestSelectProgramById_NotFound(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WithArgs(int64(9999), 0, 1).WillReturnRows(emptyDetailRows())

	_, err := repo.SelectProgramById(context.Background(), 9999)
	if !errors.Is(err, errorx.ErrProgramNotFound) {
		t.Fatalf("期望 ErrProgramNotFound，实际: %v", err)
	}
	expectMet(t, mock)
}

// TestListShowTimesByProgramIds 验证场次按节目分组且空入参不发 SQL
func TestListShowTimesByProgramIds(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	if got, err := repo.ListShowTimesByProgramIds(context.Background(), nil); err != nil || len(got) != 0 {
		t.Fatalf("空入参应返回空分组，实际 %+v, %v", got, err)
	}

	showTime := time.Date(2026, 7, 1, 19, 30, 0, 0, time.UTC)
	mock.ExpectQuery(".*").WithArgs(int64(1001), int64(1002), 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "program_id", "show_time"}).
			AddRow(int64(2001), int64(1001), showTime).
			AddRow(int64(2003), int64(1002), showTime))

	got, err := repo.ListShowTimesByProgramIds(context.Background(), []int64{1001, 1002})
	if err != nil {
		t.Fatalf("查询场次失败: %v", err)
	}
	if len(got[1001]) != 1 || got[1001][0].ID != 2001 || len(got[1002]) != 1 {
		t.Fatalf("场次分组不符合预期: %+v", got)
	}
	assertSQL(t, "FROM `program_show`", "`deleted` = ?", "program_id IN (?,?)")
	expectMet(t, mock)
}

// TestListCategoriesByProgramIds 验证票档金额扫描与按节目分组
func TestListCategoriesByProgramIds(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	if got, err := repo.ListCategoriesByProgramIds(context.Background(), nil); err != nil || len(got) != 0 {
		t.Fatalf("空入参应返回空分组，实际 %+v, %v", got, err)
	}

	mock.ExpectQuery(".*").WithArgs(int64(1001), 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "program_id", "show_time_id", "name", "price", "total",
		}).AddRow(int64(3001), int64(1001), int64(2001), "VIP", "380.00", int64(100)))

	got, err := repo.ListCategoriesByProgramIds(context.Background(), []int64{1001})
	if err != nil {
		t.Fatalf("查询票档失败: %v", err)
	}
	categories := got[1001]
	if len(categories) != 1 || categories[0].Price.StringFixed(2) != "380.00" || categories[0].ShowTimeId != 2001 {
		t.Fatalf("票档扫描不符合预期: %+v", categories)
	}
	assertSQL(t, "FROM `ticket_category`", "`deleted` = ?", "program_id IN (?)")
	expectMet(t, mock)
}

// TestListSeatsByProgramId 验证座位静态属性扫描与软删过滤
func TestListSeatsByProgramId(t *testing.T) {
	db, mock := newTestDB(t)
	repo := newProgramRepository(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WithArgs(int64(1001), 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "program_id", "ticket_category_id", "row_no", "col_no",
		}).AddRow(int64(3001001), int64(1001), int64(3001), int32(1), int32(1)))

	got, err := repo.ListSeatsByProgramId(context.Background(), 1001)
	if err != nil {
		t.Fatalf("查询座位失败: %v", err)
	}
	if len(got) != 1 || got[0].ID != 3001001 || got[0].TicketCategoryId != 3001 || got[0].RowNo != 1 || got[0].ColNo != 1 {
		t.Fatalf("座位扫描不符合预期: %+v", got)
	}
	assertSQL(t, "FROM `seat`", "`deleted` = ?", "program_id = ?")
	expectMet(t, mock)
}
