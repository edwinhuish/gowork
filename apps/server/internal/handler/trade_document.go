package handler

import (
	"github.com/go-fuego/fuego"

	"example.com/app/internal/dto"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// TradeDocumentHandler 处理单证端点。
type TradeDocumentHandler struct {
	tradeDocuments service.TradeDocumentService
	documentAssets service.DocumentAssetService
}

// NewTradeDocumentHandler 构造单证 handler。
func NewTradeDocumentHandler(
	tradeDocuments service.TradeDocumentService,
	documentAssets service.DocumentAssetService,
) *TradeDocumentHandler {
	return &TradeDocumentHandler{tradeDocuments: tradeDocuments, documentAssets: documentAssets}
}

// List 处理 GET /api/trade-documents：?orderId 可选。
func (h *TradeDocumentHandler) List(c fuego.ContextNoBody) (dto.TradeDocumentsListResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.TradeDocumentsListResponse{}, errs.ErrUnauthorized
	}
	resp, err := h.tradeDocuments.List(c.Request().Context(), actor, c.QueryParam("orderId"))
	if err != nil {
		return dto.TradeDocumentsListResponse{}, err
	}
	return *resp, nil
}

// Defaults 处理 GET /api/document-defaults。
func (h *TradeDocumentHandler) Defaults(c fuego.ContextNoBody) (dto.DocumentDefaultsResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DocumentDefaultsResponse{}, errs.ErrUnauthorized
	}
	resp, err := h.documentAssets.Defaults(c.Request().Context(), actor)
	if err != nil {
		return dto.DocumentDefaultsResponse{}, err
	}
	return *resp, nil
}

// Assets 处理 GET /api/document-assets。
func (h *TradeDocumentHandler) Assets(c fuego.ContextNoBody) (dto.DocumentAssetsResponse, error) {
	actor, ok := ctxs.ActorFrom(c.Request().Context())
	if !ok {
		return dto.DocumentAssetsResponse{}, errs.ErrUnauthorized
	}
	resp, err := h.documentAssets.Assets(c.Request().Context(), actor)
	if err != nil {
		return dto.DocumentAssetsResponse{}, err
	}
	return *resp, nil
}
