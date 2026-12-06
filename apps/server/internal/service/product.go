package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// ProductService 负责产品列表与分类。
//
// 对齐 GoodJob GET /api/tools/products（packages/backend/src/routes/tools.ts:833）：
// 产品按 canSeeOwner 过滤、updated_at 倒序；分类 = 团队配置的分类（team_system_settings）
// ∪ 可见产品的分类，规范化后按小写去重、按 zh-CN 本地化顺序排序。
type ProductService interface {
	List(ctx context.Context, actor *ctxs.Principal) (dto.ProductListResponse, error)
}

type productService struct {
	products repository.ProductRepository
}

// NewProductService 构造产品服务。
func NewProductService(products repository.ProductRepository) ProductService {
	return &productService{products: products}
}

func (s *productService) List(ctx context.Context, actor *ctxs.Principal) (dto.ProductListResponse, error) {
	empty := dto.ProductListResponse{Products: []dto.ProductResponse{}, Categories: []string{}}
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return empty, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return empty, nil
	}

	all, err := s.products.ListByTeam(ctx, teamID)
	if err != nil {
		return dto.ProductListResponse{}, fmt.Errorf("读取产品列表: %w", err)
	}

	visible := make([]dto.ProductResponse, 0, len(all))
	fromProducts := make([]string, 0, len(all))
	for i := range all {
		item := &all[i]
		if !authz.CanSeeOwner(actor, item.OwnerID, item.TeamID) {
			continue
		}
		visible = append(visible, productToResponse(item))
		fromProducts = append(fromProducts, item.Category)
	}

	// 稳定排序：Node 用 `(a.updatedAt < b.updatedAt ? 1 : -1)`，SQL 已按 updated_at DESC 取，
	// 这里与单证一致再按 updatedAt 倒序稳一次，防止数据库/驱动不保证顺序。
	sort.SliceStable(visible, func(i, j int) bool { return visible[i].UpdatedAt > visible[j].UpdatedAt })

	settings, err := s.products.FindTeamSystemSettings(ctx, teamID)
	if err != nil {
		return dto.ProductListResponse{}, fmt.Errorf("读取团队系统设置: %w", err)
	}
	var configured []string
	if settings != nil {
		configured = parseJSONStringArray(settings.ProductCategoriesJSON)
	}

	return dto.ProductListResponse{
		Products:   visible,
		Categories: mergeProductCategories(configured, fromProducts),
	}, nil
}

// productToResponse 复刻 Node loadProducts 的逐字段口径。
func productToResponse(p *model.Product) dto.ProductResponse {
	return dto.ProductResponse{
		ID:             p.ID,
		NameZh:         p.NameZh,
		NameEn:         p.NameEn,
		Model:          p.Model,
		Category:       p.Category,
		Unit:           firstNonEmpty(p.Unit, "pcs"),
		Price:          p.Price,
		Currency:       firstNonEmpty(p.Currency, "USD"),
		HsCode:         p.HsCode,
		DescriptionZh:  p.DescriptionZh,
		DescriptionEn:  p.DescriptionEn,
		Tags:           parseJSONStringArray(p.TagsJSON),
		ImageURL:       p.ImageURL,
		SKU:            p.SKU,
		Material:       p.Material,
		Color:          p.Color,
		SizeSpec:       p.SizeSpec,
		NetWeight:      p.NetWeight,
		PackWeight:     p.PackWeight,
		PackLength:     p.PackLength,
		PackWidth:      p.PackWidth,
		PackHeight:     p.PackHeight,
		UnitsPerCarton: p.UnitsPerCarton,
		HasBattery:     p.HasBattery == 1,
		OwnerID:        p.OwnerID,
		TeamID:         p.TeamID,
		UpdatedAt:      formatOptionalTimeOrEmpty(p.UpdatedAt),
	}
}

// normalizeProductCategoryName 复刻 Node：trim 后把连续空白压成一个空格。
func normalizeProductCategoryName(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

// mergeProductCategories 复刻 productCategoriesForUser：
// 配置的分类在前、可见产品分类在后；规范化后按小写去重（后者覆盖前者，语义相同），
// 最后按 zh-CN 顺序排序。
func mergeProductCategories(configured, fromProducts []string) []string {
	seen := make(map[string]string, len(configured)+len(fromProducts))
	for _, value := range append(append([]string{}, configured...), fromProducts...) {
		name := normalizeProductCategoryName(value)
		if name == "" {
			continue
		}
		seen[strings.ToLower(name)] = name
	}
	out := make([]string, 0, len(seen))
	for _, name := range seen {
		out = append(out, name)
	}
	// Go 无 zh-CN collator，用字节序近似 Node localeCompare。
	sort.Strings(out)
	return out
}
