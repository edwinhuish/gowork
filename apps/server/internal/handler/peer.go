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

// Create 处理 POST /api/peers。
func (h *PeerHandler) Create(c fuego.ContextWithBody[dto.PeerCreateRequest]) (dto.PeerWriteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PeerWriteResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PeerWriteResponse{}, err
	}
	resp, err := h.peers.Create(c.Request().Context(), actor, body)
	if err != nil {
		return dto.PeerWriteResponse{}, err
	}
	return *resp, nil
}

// Import 处理 POST /api/peers/import。
func (h *PeerHandler) Import(c fuego.ContextWithBody[dto.PeerImportRequest]) (dto.PeerImportResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PeerImportResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PeerImportResponse{}, err
	}
	resp, err := h.peers.Import(c.Request().Context(), actor, body)
	if err != nil {
		return dto.PeerImportResponse{}, err
	}
	return *resp, nil
}

// Share 处理 POST /api/peers/{id}/share。
func (h *PeerHandler) Share(c fuego.ContextWithBody[dto.PeerShareRequest]) (dto.PeerShareResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PeerShareResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PeerShareResponse{}, err
	}
	resp, err := h.peers.Share(c.Request().Context(), actor, c.Request().PathValue("id"), body)
	if err != nil {
		return dto.PeerShareResponse{}, err
	}
	return *resp, nil
}

// ShareBulk 处理 POST /api/peers/share-bulk。
func (h *PeerHandler) ShareBulk(c fuego.ContextWithBody[dto.PeerShareBulkRequest]) (dto.PeerShareBulkResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PeerShareBulkResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PeerShareBulkResponse{}, err
	}
	resp, err := h.peers.ShareBulk(c.Request().Context(), actor, body)
	if err != nil {
		return dto.PeerShareBulkResponse{}, err
	}
	return *resp, nil
}

// Adopt 处理 POST /api/peers/{id}/adopt。
func (h *PeerHandler) Adopt(c fuego.ContextNoBody) (dto.PeerAdoptResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PeerAdoptResponse{}, errs.ErrUnauthorized
	}
	resp, err := h.peers.Adopt(c.Request().Context(), actor, c.Request().PathValue("id"))
	if err != nil {
		return dto.PeerAdoptResponse{}, err
	}
	return *resp, nil
}

// Update 处理 PATCH /api/peers/{id}。
func (h *PeerHandler) Update(c fuego.ContextWithBody[dto.PeerUpdateRequest]) (dto.PeerWriteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PeerWriteResponse{}, errs.ErrUnauthorized
	}
	body, err := c.Body()
	if err != nil {
		return dto.PeerWriteResponse{}, err
	}
	resp, err := h.peers.Update(c.Request().Context(), actor, c.Request().PathValue("id"), body)
	if err != nil {
		return dto.PeerWriteResponse{}, err
	}
	return *resp, nil
}

// Delete 处理 DELETE /api/peers/{id}。
func (h *PeerHandler) Delete(c fuego.ContextNoBody) (dto.PeerDeleteResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.PeerDeleteResponse{}, errs.ErrUnauthorized
	}
	resp, err := h.peers.Delete(c.Request().Context(), actor, c.Request().PathValue("id"))
	if err != nil {
		return dto.PeerDeleteResponse{}, err
	}
	return *resp, nil
}
