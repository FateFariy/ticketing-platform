package tools

import (
	"context"
	"errors"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const getProgramDetailToolName = "get_program_detail" // 工具名，与模型发起调用时的函数名一致

// ProgramDetailInput get_program_detail 的模型可见入参
type ProgramDetailInput struct {
	ProgramId int64 `json:"programId" jsonschema_description:"节目 ID，必须大于 0"`
}

// ProgramDetailShowTime 模型可见视图中的场次条目
type ProgramDetailShowTime struct {
	ShowTimeId int64  `json:"showTimeId,string"` // 场次 ID
	ShowTime   string `json:"showTime"`          // 演出时间，UTC+8 字符串
}

// ProgramDetailCategory 模型可见视图中的票档条目
type ProgramDetailCategory struct {
	CategoryId int64           `json:"categoryId,string"` // 票档 ID
	Name       string          `json:"name"`              // 票档名
	Price      *common.Decimal `json:"price"`             // 单价（元）
	Remain     int32           `json:"remain"`            // 实时余量
	ShowTimeId int64           `json:"showTimeId,string"` // 所属场次 ID
}

// ProgramDetailModelView 模型可见视图：简介全文与场次、票档集合；集合为空时序列化为空数组
type ProgramDetailModelView struct {
	ProgramId     int64                    `json:"programId,string"` // 节目 ID
	Title         string                   `json:"title"`            // 节目名
	Description   string                   `json:"description"`      // 简介全文，不截断
	City          string                   `json:"city"`             // 城市
	Venue         string                   `json:"venue"`            // 场馆
	Artists       []string                 `json:"artists"`          // 艺人，无时为空数组
	Genres        []string                 `json:"genres"`           // 类型，无时为空数组
	SaleStartTime string                   `json:"saleStartTime"`    // 开售时间，UTC+8 字符串
	LimitPerUser  int32                    `json:"limitPerUser"`     // 节目级限购
	ShowTimes     []*ProgramDetailShowTime `json:"showTimes"`        // 场次集合，无时为空数组
	Categories    []*ProgramDetailCategory `json:"categories"`       // 票档集合，无时为空数组
}

// GetProgramDetailTool 节目详情查询：按 ID 取简介全文与场次、票档实时余量，只回灌模型不产生卡片
type GetProgramDetailTool struct {
	client adapter.ProgramQueryClient
}

var _ Tool[ProgramDetailInput, ProgramDetailModelView] = (*GetProgramDetailTool)(nil)

// NewGetProgramDetailTool 构造详情工具；查询端口缺失属于装配期错误
func NewGetProgramDetailTool(client adapter.ProgramQueryClient) *GetProgramDetailTool {
	return &GetProgramDetailTool{client: client}
}

// Name 返回工具名
func (t *GetProgramDetailTool) Name() string { return getProgramDetailToolName }

// Description 返回工具用途说明
func (t *GetProgramDetailTool) Description() string {
	return `按节目 ID 查询演出详情：返回节目简介全文、城市、场馆、艺人、类型、开售时间、限购，以及全部场次与票档的名称、价格、
实时余量与所属场次；用于介绍节目内容或回答场次、票价、余量等售前问题，programId 必须取自检索结果`
}

// Invoke 校验节目 ID 后查询详情：非法 ID 不发起下游调用，下游错误原样上抛
func (t *GetProgramDetailTool) Invoke(ctx context.Context, in *ProgramDetailInput) (*ToolOutput, error) {
	if in.ProgramId <= 0 {
		return nil, errors.New("节目 ID 必须大于 0")
	}
	hit, err := t.client.GetProgramDetail(ctx, in.ProgramId)
	if err != nil {
		return nil, err
	}
	result := &vo.ProgramDetailResult{ToolPayload: vo.ToolPayload{Tool: getProgramDetailToolName}}
	return NewToolOutputWithModel(buildDetailView(hit), result)
}

// buildDetailView 把详情命中投影为模型可见视图：简介原样保留，集合恒为非 nil 切片
func buildDetailView(hit *vo.ProgramHit) *ProgramDetailModelView {
	return &ProgramDetailModelView{
		ProgramId:     hit.ProgramId,
		Title:         hit.Name,
		Description:   hit.Description,
		City:          hit.City,
		Venue:         hit.Venue,
		Artists:       utils.NonNil(hit.Artists),
		Genres:        utils.NonNil(hit.Genres),
		SaleStartTime: utils.FormatDateTime(hit.SaleStartTime),
		LimitPerUser:  hit.LimitPerUser,
		ShowTimes:     utils.Map(hit.ShowTimes, toDetailShowTime),
		Categories:    utils.Map(hit.Categories, toDetailCategory),
	}
}

// toDetailShowTime 场次条目转为模型视图，时间统一转 UTC+8 字符串
func toDetailShowTime(item *vo.ShowTimeBrief) *ProgramDetailShowTime {
	return &ProgramDetailShowTime{
		ShowTimeId: item.ShowTimeId,
		ShowTime:   utils.FormatDateTime(item.ShowTime),
	}
}

// toDetailCategory 票档条目转为模型视图，价格与余量保持原始快照
func toDetailCategory(item *vo.CategoryItem) *ProgramDetailCategory {
	return &ProgramDetailCategory{
		CategoryId: item.CategoryId,
		Name:       item.Name,
		Price:      item.Price,
		Remain:     item.Remain,
		ShowTimeId: item.ShowTimeId,
	}
}
