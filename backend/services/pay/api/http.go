package api

import (
	"context"
	"io"
	"net/http"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// maxNotifyBodySize 渠道回调请求体大小上限
const maxNotifyBodySize = 1 << 20

// HTTPServer pay 服务 HTTP 接入层接口
type HTTPServer interface {
	// PayNotify 处理渠道回调：透传渠道标识、原始请求体与请求头
	PayNotify(ctx context.Context, channel string, body []byte, headers http.Header) error
}

// PayNotifyHandler POST /pay/:channel/notify —— 渠道回调入口
func PayNotifyHandler(srv HTTPServer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxNotifyBodySize))
		if err != nil {
			common.Response(w, nil, common.ErrInvalidParam.Wrap(err))
			return
		}
		common.Response(w, nil, srv.PayNotify(r.Context(), pathvar.Vars(r)["channel"], body, r.Header))
	}
}
