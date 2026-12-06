package service

import (
	"context"
	"fmt"
	"strings"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 同行池的 scope 取值，与 Node 的 z.enum(["mine", "shared"]) 一致。
const (
	PeerScopeMine   = "mine"
	PeerScopeShared = "shared"
)

// peerScopeInvalidMsg 是非法 scope 的提示文案。
const peerScopeInvalidMsg = "同行范围参数无效"

// PeerService 是同行的业务入口。
type PeerService interface {
	// List 返回当前身份在指定 scope 下可见的同行，以及三个池计数。
	List(ctx context.Context, actor *ctxs.Principal, scope string) (*dto.PeerListResponse, error)

	// Create 新建同行（契约 6g.3）。
	Create(ctx context.Context, actor *ctxs.Principal, req dto.PeerCreateRequest) (*dto.PeerWriteResponse, error)

	// Import 批量导入。
	Import(ctx context.Context, actor *ctxs.Principal, req dto.PeerImportRequest) (*dto.PeerImportResponse, error)

	// Share 单条推送共享池。
	Share(ctx context.Context, actor *ctxs.Principal, id string, req dto.PeerShareRequest) (*dto.PeerShareResponse, error)

	// ShareBulk 批量 / 整池推送。
	ShareBulk(ctx context.Context, actor *ctxs.Principal, req dto.PeerShareBulkRequest) (*dto.PeerShareBulkResponse, error)

	// Adopt 从共享池收录一份到自己名下。
	Adopt(ctx context.Context, actor *ctxs.Principal, id string) (*dto.PeerAdoptResponse, error)

	// Update 编辑同行（仅归属人）。
	Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.PeerUpdateRequest) (*dto.PeerWriteResponse, error)

	// Delete 删除同行（仅归属人，物理删除）。
	Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.PeerDeleteResponse, error)
}

type peerService struct {
	peers repository.PeerRepository
}

// NewPeerService 构造同行服务。
func NewPeerService(peers repository.PeerRepository) PeerService {
	return &peerService{peers: peers}
}

// List 移植 Node 的 GET /api/peers（packages/backend/src/routes/workspace.ts:1763）。
//
// 口径（见同文件 465-499 行的辅助函数）：
//   - mine：团队全集上按 canSeeOwner 过滤；
//   - shared：全公司共享池，**不按团队过滤**；平台身份为空；
//   - 三个计数由同一批过滤结果推出，避免列表与计数漂移。
func (s *peerService) List(ctx context.Context, actor *ctxs.Principal, scope string) (*dto.PeerListResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	switch scope {
	case PeerScopeMine, PeerScopeShared:
	default:
		return nil, errs.BadRequest(peerScopeInvalidMsg)
	}

	resp := &dto.PeerListResponse{Peers: []dto.PeerResponse{}, Scope: scope}
	if authz.IsPlatformIdentity(actor) {
		return resp, nil
	}

	visible, err := s.visiblePeers(ctx, actor)
	if err != nil {
		return nil, err
	}
	shared, err := s.sharedPeers(ctx)
	if err != nil {
		return nil, err
	}

	resp.MineCount = len(visible)
	resp.SharedCount = len(shared)
	sharedByMe := 0
	for i := range visible {
		peer := &visible[i]
		if peer.IsShared() && derefString(peer.SharedBy) == actor.UserID {
			sharedByMe++
		}
	}
	resp.SharedByMeCount = sharedByMe

	list := visible
	if scope == PeerScopeShared {
		list = shared
	}
	resp.Peers = peerResponses(list)
	return resp, nil
}

// visiblePeers 取团队全集后按 canSeeOwner 过滤。
func (s *peerService) visiblePeers(ctx context.Context, actor *ctxs.Principal) ([]model.Peer, error) {
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, nil
	}
	all, err := s.peers.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, fmt.Errorf("读取同行列表: %w", err)
	}
	out := make([]model.Peer, 0, len(all))
	for i := range all {
		peer := &all[i]
		if authz.CanSeeOwner(actor, peer.OwnerID, peer.TeamID) {
			out = append(out, *peer)
		}
	}
	return out, nil
}

// sharedPeers 取全公司共享池；平台身份在调用方已提前返回。
func (s *peerService) sharedPeers(ctx context.Context) ([]model.Peer, error) {
	all, err := s.peers.ListShared(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取共享同行池: %w", err)
	}
	return all, nil
}

func peerResponses(list []model.Peer) []dto.PeerResponse {
	out := make([]dto.PeerResponse, 0, len(list))
	for i := range list {
		out = append(out, peerToResponse(&list[i]))
	}
	return out
}

// peerToResponse 复刻 Node loadPeers 的兜底。
func peerToResponse(p *model.Peer) dto.PeerResponse {
	poolStatus := "private"
	if p.IsShared() {
		poolStatus = "shared"
	}
	return dto.PeerResponse{
		ID:        p.ID,
		Company:   p.Company,
		Country:   p.Country,
		Industry:  p.Industry,
		Relations: splitRelations(derefString(p.Relations)),

		Contact: p.Contact,
		Phone:   p.Phone,
		Email:   p.Email,
		Wechat:  p.Wechat,
		Website: p.Website,
		Remark:  p.Remark,
		Source:  p.Source,

		OwnerID: p.OwnerID,
		TeamID:  p.TeamID,

		CreatedAt: formatOptionalTime(p.CreatedAt),
		UpdatedAt: formatOptionalTime(p.UpdatedAt),

		PoolStatus:        poolStatus,
		SharedBy:          derefString(p.SharedBy),
		SharedAt:          formatOptionalTimeOrEmpty(p.SharedAt),
		ShareReason:       derefString(p.ShareReason),
		SharedFromTeamID:  derefString(p.SharedFromTeamID),
		AdoptedFromPeerID: derefString(p.AdoptedFromPeerID),
	}
}

// splitRelations 把逗号分隔字符串拆成数组。
//
// 对齐 Node 的 `String(raw).split(",").filter(Boolean)`：只丢空串，保留纯空白项；
// 空串得到空数组而不是 nil（JSON 里必须是 []，不能是 null）。
func splitRelations(raw string) []string {
	out := []string{}
	for _, part := range strings.Split(raw, ",") {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
