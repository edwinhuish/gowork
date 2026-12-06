package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// KnowledgeAssetService 负责知识库素材列表的只读查询。
//
// 对齐 Node routes/knowledge-exams.ts 的 GET /api/knowledge/assets：
// 取素材全集 → canSeeKnowledgeAsset 过滤 → 每个素材附上当前身份可见的关联订单。
type KnowledgeAssetService interface {
	// List 返回当前身份可见的素材。
	List(ctx context.Context, actor *ctxs.Principal) (dto.KnowledgeAssetList, error)
}

type knowledgeAssetService struct {
	assets repository.KnowledgeAssetRepository
	orders repository.OrderRepository
	users  repository.UserRepository
}

// NewKnowledgeAssetService 构造知识库素材服务。
func NewKnowledgeAssetService(
	assets repository.KnowledgeAssetRepository,
	orders repository.OrderRepository,
	users repository.UserRepository,
) KnowledgeAssetService {
	return &knowledgeAssetService{assets: assets, orders: orders, users: users}
}

// List 对齐 Node 的实现：平台身份看不到任何素材，其余身份逐条判定。
func (s *knowledgeAssetService) List(ctx context.Context, actor *ctxs.Principal) (dto.KnowledgeAssetList, error) {
	if actor == nil || actor.UserID == "" {
		return dto.KnowledgeAssetList{}, errs.ErrUnauthorized
	}
	if authz.IsPlatformIdentity(actor) {
		return dto.KnowledgeAssetList{Assets: []dto.KnowledgeAsset{}}, nil
	}

	all, err := s.assets.ListAll(ctx)
	if err != nil {
		return dto.KnowledgeAssetList{}, fmt.Errorf("读取知识库素材: %w", err)
	}
	teams, err := knowledgeAssetTeamIDs(ctx, all, s.users)
	if err != nil {
		return dto.KnowledgeAssetList{}, fmt.Errorf("解析知识库素材团队: %w", err)
	}

	visible := make([]model.KnowledgeAsset, 0, len(all))
	for i := range all {
		if canSeeKnowledgeAsset(actor, &all[i], teams[all[i].ID]) {
			visible = append(visible, all[i])
		}
	}
	if len(visible) == 0 {
		return dto.KnowledgeAssetList{Assets: []dto.KnowledgeAsset{}}, nil
	}

	// 关联订单：先取订单全集，再按订单可见性过滤；素材只保留能看到的那些订单。
	orders, err := s.orders.ListAll(ctx)
	if err != nil {
		return dto.KnowledgeAssetList{}, fmt.Errorf("读取知识库关联订单: %w", err)
	}
	orderByID := make(map[string]model.Order, len(orders))
	for i := range orders {
		orderByID[orders[i].ID] = orders[i]
	}

	assetIDs := make([]string, 0, len(visible))
	for i := range visible {
		assetIDs = append(assetIDs, visible[i].ID)
	}
	files, err := s.orders.ListFilesByAssetIDs(ctx, assetIDs)
	if err != nil {
		return dto.KnowledgeAssetList{}, fmt.Errorf("读取知识库关联订单附件: %w", err)
	}
	filesByAsset := make(map[string][]model.OrderFile, len(assetIDs))
	for _, file := range files {
		filesByAsset[file.AssetID] = append(filesByAsset[file.AssetID], file)
	}

	out := make([]dto.KnowledgeAsset, 0, len(visible))
	for i := range visible {
		linked := make([]dto.KnowledgeAssetLinkedOrder, 0)
		for _, file := range filesByAsset[visible[i].ID] {
			order, ok := orderByID[file.OrderID]
			if !ok {
				continue
			}
			if !authz.CanSeeOwner(actor, order.OwnerID, order.TeamID) {
				continue
			}
			linked = append(linked, dto.KnowledgeAssetLinkedOrder{
				ID:             order.ID,
				OrderNo:        order.OrderNo,
				CompanyOrderNo: order.CompanyOrderNo,
				Status:         order.Status,
				Kind:           file.Kind,
			})
		}
		item := knowledgeAssetFromModel(&visible[i])
		item.LinkedOrders = linked
		item.LinkedOrderCount = len(linked)
		out = append(out, item)
	}
	return dto.KnowledgeAssetList{Assets: out}, nil
}

// knowledgeAssetTeamIDs 批量解析素材的归属团队，key 为素材 id。
//
// 对齐 Node resource-hub.ts knowledgeAssetTeamId：team_id 非空且不为 "all" 时用它，
// 否则反查归属人的 team_id；查不到（含归属人为空）记为 "all"。
func knowledgeAssetTeamIDs(
	ctx context.Context, assets []model.KnowledgeAsset, users repository.UserRepository,
) (map[string]string, error) {
	teams := make(map[string]string, len(assets))
	needLookup := make([]string, 0, len(assets))
	seen := make(map[string]bool, len(assets))

	for i := range assets {
		own := strings.TrimSpace(derefString(assets[i].TeamID))
		if own != "" && own != "all" {
			teams[assets[i].ID] = own
			continue
		}
		teams[assets[i].ID] = "all"
		if assets[i].OwnerID != "" && !seen[assets[i].OwnerID] {
			seen[assets[i].OwnerID] = true
			needLookup = append(needLookup, assets[i].OwnerID)
		}
	}
	if len(needLookup) == 0 {
		return teams, nil
	}

	list, err := users.ListByIDs(ctx, needLookup)
	if err != nil {
		return nil, err
	}
	ownerTeam := make(map[string]string, len(list))
	for _, u := range list {
		ownerTeam[u.ID] = u.TeamID
	}
	for i := range assets {
		own := strings.TrimSpace(derefString(assets[i].TeamID))
		if own != "" && own != "all" {
			continue
		}
		if team := ownerTeam[assets[i].OwnerID]; team != "" {
			teams[assets[i].ID] = team
		}
	}
	return teams, nil
}

// canSeeKnowledgeAsset 对齐 Node server-core.ts canSeeKnowledgeAsset。
//
// teamID 是已解析出的素材归属团队（见 knowledgeAssetTeamIDs）。
func canSeeKnowledgeAsset(actor *ctxs.Principal, asset *model.KnowledgeAsset, teamID string) bool {
	if actor == nil || authz.IsPlatformIdentity(actor) {
		return false
	}
	if teamID != actor.TeamID() {
		return false
	}
	if derefString(asset.Status) == "published" {
		return true
	}
	return authz.CanSeeOwner(actor, asset.OwnerID, teamID)
}

// knowledgeAssetFromModel 映射成对外形状，默认值对齐 Node loadKnowledgeAssets。
func knowledgeAssetFromModel(a *model.KnowledgeAsset) dto.KnowledgeAsset {
	teamID := strings.TrimSpace(derefString(a.TeamID))
	if teamID == "" {
		teamID = "all"
	}
	return dto.KnowledgeAsset{
		ID:             a.ID,
		Title:          a.Title,
		Category:       a.Category,
		Status:         a.Status,
		OwnerID:        a.OwnerID,
		TeamID:         teamID,
		Version:        a.Version,
		SourceType:     withDefaultString(a.SourceType, "legacy"),
		SourceURL:      derefString(a.SourceURL),
		ShareCode:      derefString(a.ShareCode),
		FileType:       withDefaultString(a.FileType, "other"),
		Description:    derefString(a.Description),
		Tags:           knowledgeAssetTags(a.TagsJSON),
		AccessCount:    withDefaultInt(a.AccessCount, 0),
		Verified:       a.Verified != nil && *a.Verified == 1,
		ArchivedReason: derefString(a.ArchivedReason),
		LastAccessedAt: formatOptionalJSONTime(a.LastAccessedAt),
		CreatedAt:      formatOptionalJSONTime(&a.CreatedAt),
		UpdatedAt:      formatOptionalJSONTime(&a.UpdatedAt),
	}
}

// knowledgeAssetTags 解析 tags_json：空、非法或非字符串数组都返回空数组。
func knowledgeAssetTags(raw *string) []string {
	out := []string{}
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return out
	}
	var tags []string
	if err := json.Unmarshal([]byte(*raw), &tags); err != nil {
		return out
	}
	if tags == nil {
		return out
	}
	return tags
}

// formatOptionalJSONTime 输出与 JS toISOString 同形的时间；零值视为无值，键缺失。
func formatOptionalJSONTime(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	s := formatJSONTime(*t)
	return &s
}
