package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// PeerHandler 处理同行池相关端点。
type PeerHandler struct {
	peers service.PeerService
}

// NewPeerHandler 构造同行 handler。
func NewPeerHandler(peers service.PeerService) *PeerHandler {
	return &PeerHandler{peers: peers}
}

// List 处理 GET /api/peers：?scope=mine|shared，缺省 mine；非法值 400。
func (h *PeerHandler) List(c fuego.ContextNoBody) (dto.PeerListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PeerListResponse{}, errs.ErrUnauthorized
	}
	scope := c.QueryParam("scope")
	if scope == "" {
		scope = service.PeerScopeMine
	}
	resp, err := h.peers.List(c.Request().Context(), actor, scope)
	if err != nil {
		return dto.PeerListResponse{}, err
	}
	return *resp, nil
}
