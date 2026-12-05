package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// IamHandler 处理 GET /api/iam/capabilities：返回权限能力快照。
type IamHandler struct {
	iam service.IamService
}

// NewIamHandler 构造 IAM handler。
func NewIamHandler(iam service.IamService) *IamHandler {
	return &IamHandler{iam: iam}
}

// Capabilities 处理 GET /api/iam/capabilities。
//
// 前端启动时先拉这份快照，据 source 决定进平台运营分支还是租户分支。
// 前端对失败会 catch 并把 iamCapabilities 置 null（退回普通分支），
// 所以这里出错回 503 而不是 500——它是「暂时算不出来」，不是业务错误。
func (h *IamHandler) Capabilities(c fuego.ContextNoBody) (dto.IamCapabilitiesResult, error) {
	p, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.IamCapabilitiesResult{}, errs.ErrUnauthorized
	}

	snapshot, err := h.iam.Snapshot(c.Request().Context(), p.UserID, p.Role)
	if err != nil {
		return dto.IamCapabilitiesResult{}, errs.New(503, "权限快照暂时不可用，请稍后重试")
	}
	return dto.IamCapabilitiesResult{Snapshot: snapshot}, nil
}
