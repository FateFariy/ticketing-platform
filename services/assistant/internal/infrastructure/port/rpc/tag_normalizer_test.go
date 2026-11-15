package rpc

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// newNormalizeTagsResp 按取值数量构造等长的批量归一成功响应，values[i] 的候选为 candidates[i]
func newNormalizeTagsResp(candidates ...[]string) *pb.NormalizeTagsResp {
	resp := &pb.NormalizeTagsResp{Code: 0}
	for _, item := range candidates {
		resp.Items = append(resp.Items, &pb.NormalizeTagCandidates{Candidates: item})
	}
	return resp
}

// TestTagNormalizerSingleValue 断言单值批量归一按维度翻译并取回候选
func TestTagNormalizerSingleValue(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: newNormalizeTagsResp([]string{"恐怖", "恐怖片"})}
	candidates, err := NewTagNormalizer(fake).NormalizeTags(context.Background(), enum.TagKindGenre, []string{"恐怖片"})
	if err != nil {
		t.Fatalf("单值归一失败: %v", err)
	}
	if len(candidates) != 1 || !reflect.DeepEqual(candidates[0], []string{"恐怖", "恐怖片"}) {
		t.Fatalf("单值候选不符: %+v", candidates)
	}
	req := fake.normalizeTagsReq
	if req.GetDimension() != pb.TagDimension_TAG_DIMENSION_GENRE {
		t.Errorf("维度应翻译为 GENRE，实际 %v", req.GetDimension())
	}
	if len(req.GetValues()) != 1 || req.GetValues()[0] != "恐怖片" {
		t.Errorf("批量入参不符: %v", req.GetValues())
	}
}

// TestTagNormalizerBatchValues 断言批量多值一次请求并逐项返回，nil 项输出空切片
func TestTagNormalizerBatchValues(t *testing.T) {
	resp := &pb.NormalizeTagsResp{
		Items: []*pb.NormalizeTagCandidates{
			{Candidates: []string{"上海"}},
			nil,
			{Candidates: []string{}},
		},
	}
	fake := &fakeProgramClient{normalizeTagsRes: resp}
	candidates, err := NewTagNormalizer(fake).NormalizeTags(context.Background(), enum.TagKindCity, []string{"沪", "未知", ""})
	if err != nil {
		t.Fatalf("批量归一失败: %v", err)
	}
	if fake.normalizeTagsReq.GetDimension() != pb.TagDimension_TAG_DIMENSION_CITY {
		t.Errorf("城市维度应翻译为 CITY，实际 %v", fake.normalizeTagsReq.GetDimension())
	}
	if len(fake.normalizeTagsReq.GetValues()) != 3 {
		t.Errorf("批量入参应一次传递全部取值: %v", fake.normalizeTagsReq.GetValues())
	}
	want := [][]string{{"上海"}, {}, {}}
	if len(candidates) != len(want) {
		t.Fatalf("候选数组长度应与入参等长: %+v", candidates)
	}
	for i := range want {
		if !reflect.DeepEqual(candidates[i], want[i]) {
			t.Errorf("第 %d 项候选不符: got %+v, want %+v", i, candidates[i], want[i])
		}
	}
}

// TestTagNormalizerEmptyValues 断言空入参不发起请求且不报错
func TestTagNormalizerEmptyValues(t *testing.T) {
	fake := &fakeProgramClient{}
	candidates, err := NewTagNormalizer(fake).NormalizeTags(context.Background(), enum.TagKindGenre, nil)
	if err != nil {
		t.Fatalf("空入参不应报错: %v", err)
	}
	if len(candidates) != 0 {
		t.Fatalf("空入参应返回空结果: %+v", candidates)
	}
	if fake.normalizeTagsReq != nil {
		t.Fatalf("空入参不应发起请求: %+v", fake.normalizeTagsReq)
	}
}

// TestTagNormalizerBizError 断言下游业务码与消息原样透传
func TestTagNormalizerBizError(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: &pb.NormalizeTagsResp{Code: 3203, Msg: "维度不支持"}}
	_, err := NewTagNormalizer(fake).NormalizeTags(context.Background(), enum.TagKindGenre, []string{"话剧"})
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) {
		t.Fatalf("应返回业务错误，实际 %v", err)
	}
	if bizErr.Code != 3203 || bizErr.Msg != "维度不支持" {
		t.Fatalf("业务错误应原样透传: %+v", bizErr)
	}
}

// TestTagNormalizerTransportError 断言传输错误映射为不可用
func TestTagNormalizerTransportError(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsErr: errors.New("连接被拒绝")}
	_, err := NewTagNormalizer(fake).NormalizeTags(context.Background(), enum.TagKindGenre, []string{"话剧"})
	if !errors.Is(err, common.ErrUnavailable) {
		t.Fatalf("传输错误应映射为不可用，实际 %v", err)
	}
}

// TestTagNormalizerItemsMismatch 断言返回项数与入参不符时按协议异常报错
func TestTagNormalizerItemsMismatch(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: newNormalizeTagsResp([]string{"话剧"})}
	_, err := NewTagNormalizer(fake).NormalizeTags(context.Background(), enum.TagKindGenre, []string{"话剧", "悬疑"})
	if err == nil {
		t.Fatal("返回项数与入参不符应报错")
	}
	if !errors.Is(err, common.ErrUnavailable) {
		t.Fatalf("协议异常应映射为不可用，实际 %v", err)
	}
}

// TestTagNormalizerInvalidKind 断言非法维度不发起请求并返回参数错误
func TestTagNormalizerInvalidKind(t *testing.T) {
	fake := &fakeProgramClient{}
	_, err := NewTagNormalizer(fake).NormalizeTags(context.Background(), enum.TagKind("unknown"), []string{"话剧"})
	if !errors.Is(err, common.ErrInvalidParam) {
		t.Fatalf("非法维度应返回参数错误，实际 %v", err)
	}
	if fake.normalizeTagsReq != nil {
		t.Fatalf("非法维度不应发起请求: %+v", fake.normalizeTagsReq)
	}
}
