package rpc

import (
	"context"
	"fmt"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// TagNormalizerImpl 包装 program 服务的标签归一接口
type TagNormalizerImpl struct {
	client pb.ProgramClient
}

var _ adapter.TagNormalizer = (*TagNormalizerImpl)(nil)

// NewTagNormalizer 构造标签归一客户端
func NewTagNormalizer(client pb.ProgramClient) *TagNormalizerImpl {
	return &TagNormalizerImpl{client: client}
}

// NewTagNormalizerFromConn 从出站连接构造标签归一客户端
func NewTagNormalizerFromConn(conn *grpc.ClientConn) *TagNormalizerImpl {
	return NewTagNormalizer(pb.NewProgramClient(conn))
}

// NormalizeTags 同维度批量归一取值，返回与入参等长的候选数组；
// 单值无候选时为对应位置的空切片，入参为空时不发起请求
func (c *TagNormalizerImpl) NormalizeTags(ctx context.Context, kind enum.TagKind, values []string) ([][]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	dimension, ok := toPbTagDimension(kind)
	if !ok {
		return nil, common.ErrInvalidParam
	}
	resp, err := c.client.NormalizeTags(ctx, &pb.NormalizeTagsReq{Dimension: dimension, Values: values})
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	items := resp.GetItems()
	if len(items) != len(values) {
		return nil, fmt.Errorf("批量归一 %s 返回 %d 项，与入参 %d 项不符: %w",
			kind, len(items), len(values), common.ErrUnavailable)
	}
	candidates := make([][]string, len(items))
	for i, item := range items {
		if item == nil {
			candidates[i] = []string{}
			continue
		}
		candidates[i] = utils.CloneNonNil(item.GetCandidates())
	}
	return candidates, nil
}

// toPbTagDimension 把标签维度翻译为 pb 枚举，非法维度返回 false
func toPbTagDimension(kind enum.TagKind) (pb.TagDimension, bool) {
	switch kind {
	case enum.TagKindGenre:
		return pb.TagDimension_TAG_DIMENSION_GENRE, true
	case enum.TagKindVenue:
		return pb.TagDimension_TAG_DIMENSION_VENUE, true
	case enum.TagKindArtist:
		return pb.TagDimension_TAG_DIMENSION_ARTIST, true
	case enum.TagKindCity:
		return pb.TagDimension_TAG_DIMENSION_CITY, true
	default:
		return pb.TagDimension_TAG_DIMENSION_UNSPECIFIED, false
	}
}
