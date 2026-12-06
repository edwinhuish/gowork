package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
)

// 同行写端点（契约 6g.3，Node routes/workspace.ts:1274-1568）。
// 同行是业务数据：查不到或 canSeeOwner 不通过都按 404「同行不存在或无权访问」。
const (
	peerNotFoundMsg        = "同行不存在或无权访问"
	peerShareForbiddenMsg  = "只能推送自己名下的同行，或由主管推送团队成员名下的同行"
	peerAlreadySharedMsg   = "该同行已在共享池中"
	peerNotInSharedPoolMsg = "共享池里没有这条同行，可能已被原主人撤回"
	peerDuplicateCode      = "PEER_DUPLICATE"
	peerShareBulkEmptyMsg  = "请选择要推送的同行，或使用整池推送"
	peerImportDupReason    = "与已有同行重复（公司名+国家相同）"
)

// peerDuplicate 409 错误：Node 的错误体带 errorCode 与 existingId，
// 本服务统一为 {message, code}（code=PEER_DUPLICATE）。
func peerDuplicateErr(format string, args ...any) error {
	return errs.ErrConflict.WithMsg(fmt.Sprintf(format, args...)).WithCode(peerDuplicateCode)
}

// Create 新建同行：company 必填；团队口径「公司名+国家」查重 409 PEER_DUPLICATE；
// relations 枚举校验后去重落库；source 缺省「手动新增」。
func (s *peerService) Create(ctx context.Context, actor *ctxs.Principal, req dto.PeerCreateRequest) (*dto.PeerWriteResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}

	if err := validatePeerRelations(req.Relations); err != nil {
		return nil, err
	}

	all, err := s.peers.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, err
	}
	if dup := findPeerDuplicate(all, teamID, req.Company, derefString(req.Country), ""); dup != nil {
		return nil, peerDuplicateErr("同行已存在：「%s」（%s）已在同行列表中，不能重复添加",
			dup.Company, peerDupCountry(dup))
	}

	now := time.Now().UTC()
	p := &model.Peer{
		ID:        newPeerID(now),
		Company:   req.Company,
		Country:   req.Country,
		Industry:  req.Industry,
		Relations: ptrS(joinRelations(req.Relations)),
		Contact:   req.Contact,
		Phone:     req.Phone,
		Email:     req.Email,
		Wechat:    req.Wechat,
		Website:   req.Website,
		Remark:    req.Remark,
		Source:    ptrStrNonEmpty(firstNonEmpty(derefString(req.Source), "手动新增")),
		OwnerID:   actor.UserID,
		TeamID:    teamID,
		CreatedAt: &now,
		UpdatedAt: &now,
	}
	if err := s.peers.Create(ctx, p); err != nil {
		return nil, err
	}
	return &dto.PeerWriteResponse{Peer: peerToResponse(p)}, nil
}

// Import 批量导入：逐行查重（团队口径 + 批内 seen 集合）；skipDuplicates=true 跳过
// 重复行，false 时整体中止回 409 并携带已创建数；source 缺省「批量导入」。
func (s *peerService) Import(ctx context.Context, actor *ctxs.Principal, req dto.PeerImportRequest) (*dto.PeerImportResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}
	skipDuplicates := req.SkipDuplicates == nil || *req.SkipDuplicates

	for _, row := range req.Peers {
		if err := validatePeerRelations(row.Relations); err != nil {
			return nil, err
		}
	}

	all, err := s.peers.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, err
	}

	seenInBatch := map[string]bool{}
	resp := &dto.PeerImportResponse{Skipped: []dto.PeerImportSkippedRow{}, Peers: []dto.PeerResponse{}}
	for _, row := range req.Peers {
		key := entityDuplicateKey(row.Company, derefString(row.Country))
		dup := findPeerDuplicate(all, teamID, row.Company, derefString(row.Country), "") != nil || seenInBatch[key]
		if dup {
			if skipDuplicates {
				resp.Skipped = append(resp.Skipped, dto.PeerImportSkippedRow{
					Company: row.Company, Reason: peerImportDupReason,
				})
				continue
			}
			return nil, peerDuplicateErr("导入中止：「%s」与已有同行重复（公司名+国家相同），已创建 %d 条",
				row.Company, len(resp.Peers))
		}
		seenInBatch[key] = true

		now := time.Now().UTC()
		source := firstNonEmpty(derefString(row.Source), "批量导入")
		p := &model.Peer{
			ID:        newPeerID(now),
			Company:   row.Company,
			Country:   row.Country,
			Industry:  row.Industry,
			Relations: ptrS(joinRelations(row.Relations)),
			Contact:   row.Contact,
			Phone:     row.Phone,
			Email:     row.Email,
			Wechat:    row.Wechat,
			Website:   row.Website,
			Remark:    row.Remark,
			Source:    ptrS(source),
			OwnerID:   actor.UserID,
			TeamID:    teamID,
			CreatedAt: &now,
			UpdatedAt: &now,
		}
		if err := s.peers.Create(ctx, p); err != nil {
			return nil, err
		}
		all = append(all, *p)
		resp.Peers = append(resp.Peers, peerToResponse(p))
	}
	resp.Created = len(resp.Peers)

	// Node 回的是 canSeeOwner 过滤后的全量可见列表。
	visible, err := s.visiblePeers(ctx, actor)
	if err != nil {
		return nil, err
	}
	resp.Peers = peerResponses(visible)
	return resp, nil
}

// Share 单条推送：不改归属，只打共享标记。404 不可见 / 403 无权推 / 409 已共享。
func (s *peerService) Share(ctx context.Context, actor *ctxs.Principal, id string, req dto.PeerShareRequest) (*dto.PeerShareResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	p, err := s.ownPeerVisible(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if !canSharePeer(actor, p.OwnerID, p.TeamID) {
		return nil, errs.ErrForbidden.WithMsg(peerShareForbiddenMsg)
	}
	if p.IsShared() {
		return nil, errs.ErrConflict.WithMsg(peerAlreadySharedMsg)
	}

	now := time.Now().UTC()
	markPeerShared(p, actor.UserID, derefString(req.Reason), now)
	if err := s.peers.Update(ctx, p); err != nil {
		return nil, err
	}
	counts := s.poolCounts(ctx, actor)
	return &dto.PeerShareResponse{
		Peer:            peerToResponse(p),
		MineCount:       counts.mine,
		SharedCount:     counts.shared,
		SharedByMeCount: counts.sharedByMe,
	}, nil
}

// ShareBulk 批量 / 整池推送：ids 或 all=true；逐条按单条口径处理进 skipped。
func (s *peerService) ShareBulk(ctx context.Context, actor *ctxs.Principal, req dto.PeerShareBulkRequest) (*dto.PeerShareBulkResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	if !req.All && len(req.IDs) == 0 {
		return nil, errs.BadRequest(peerShareBulkEmptyMsg)
	}

	visible, err := s.visiblePeers(ctx, actor)
	if err != nil {
		return nil, err
	}
	targetIDs := req.IDs
	if req.All {
		targetIDs = make([]string, 0, len(visible))
		for i := range visible {
			targetIDs = append(targetIDs, visible[i].ID)
		}
	}

	now := time.Now().UTC()
	resp := &dto.PeerShareBulkResponse{
		PushedIDs: []string{},
		Skipped:   []dto.PeerShareSkippedRow{},
	}
	byID := make(map[string]*model.Peer, len(visible))
	for i := range visible {
		byID[visible[i].ID] = &visible[i]
	}
	for _, id := range targetIDs {
		p := byID[id]
		if p == nil || !authz.CanSeeOwner(actor, p.OwnerID, p.TeamID) {
			resp.Skipped = append(resp.Skipped, dto.PeerShareSkippedRow{ID: id, Reason: "不存在或无权访问"})
			continue
		}
		if p.IsShared() {
			resp.Skipped = append(resp.Skipped, dto.PeerShareSkippedRow{ID: id, Company: p.Company, Reason: "已在共享池中"})
			continue
		}
		if !canSharePeer(actor, p.OwnerID, p.TeamID) {
			resp.Skipped = append(resp.Skipped, dto.PeerShareSkippedRow{ID: id, Company: p.Company, Reason: "无权推送他人名下的同行"})
			continue
		}
		markPeerShared(p, actor.UserID, derefString(req.Reason), now)
		if err := s.peers.Update(ctx, p); err != nil {
			return nil, err
		}
		resp.PushedIDs = append(resp.PushedIDs, p.ID)
	}
	resp.PushedCount = len(resp.PushedIDs)

	counts := s.poolCounts(ctx, actor)
	resp.MineCount = counts.mine
	resp.SharedCount = counts.shared
	resp.SharedByMe = counts.sharedByMe
	return resp, nil
}

// Adopt 收录：从共享池复制一份到自己名下（原记录保留）。
func (s *peerService) Adopt(ctx context.Context, actor *ctxs.Principal, id string) (*dto.PeerAdoptResponse, error) {
	if err := authz.RequireBusinessIdentity(actor); err != nil {
		return nil, err
	}
	teamID := actor.TeamID()
	if teamID == "" {
		return nil, errs.ErrForbidden
	}

	source, err := s.peers.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrNotFound.WithMsg(peerNotInSharedPoolMsg)
		}
		return nil, err
	}
	if !source.IsShared() {
		return nil, errs.ErrNotFound.WithMsg(peerNotInSharedPoolMsg)
	}

	all, err := s.peers.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, err
	}
	if dup := findPeerDuplicate(all, teamID, source.Company, derefString(source.Country), ""); dup != nil {
		return nil, peerDuplicateErr("你的同行列表里已有「%s」（%s），无需重复收录",
			dup.Company, peerDupCountry(dup))
	}

	now := time.Now().UTC()
	p := &model.Peer{
		ID:                newPeerID(now),
		Company:           source.Company,
		Country:           source.Country,
		Industry:          source.Industry,
		Relations:         source.Relations,
		Contact:           source.Contact,
		Phone:             source.Phone,
		Email:             source.Email,
		Wechat:            source.Wechat,
		Website:           source.Website,
		Remark:            source.Remark,
		Source:            source.Source,
		OwnerID:           actor.UserID,
		TeamID:            teamID,
		PoolStatus:        ptrS("private"),
		SharedBy:          ptrS(""),
		ShareReason:       ptrS(""),
		SharedFromTeamID:  ptrS(""),
		AdoptedFromPeerID: ptrS(source.ID),
		CreatedAt:         &now,
		UpdatedAt:         &now,
	}
	if err := s.peers.Create(ctx, p); err != nil {
		return nil, err
	}

	visible, err := s.visiblePeers(ctx, actor)
	if err != nil {
		return nil, err
	}
	counts := s.poolCounts(ctx, actor)
	return &dto.PeerAdoptResponse{
		Peer:            peerToResponse(p),
		Peers:           peerResponses(visible),
		MineCount:       counts.mine,
		SharedCount:     counts.shared,
		SharedByMeCount: counts.sharedByMe,
	}, nil
}

// Update 编辑同行：canSeeOwner 可见（404）+ 归属人本人（403）；
// company/country 传了任一个就重查重；relations 去重；未提交字段保留原值。
func (s *peerService) Update(ctx context.Context, actor *ctxs.Principal, id string, req dto.PeerUpdateRequest) (*dto.PeerWriteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	p, err := s.ownPeerVisible(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if p.OwnerID != actor.UserID {
		return nil, errs.ErrForbidden.WithMsg("只有归属人可以修改同行资料")
	}
	if actor.TeamID() != p.TeamID {
		return nil, errs.ErrForbidden
	}
	if err := validatePeerRelations(req.Relations); err != nil {
		return nil, err
	}

	nextCompany, nextCountry := p.Company, derefString(p.Country)
	if req.Company != nil {
		nextCompany = *req.Company
	}
	if req.Country != nil {
		nextCountry = *req.Country
	}
	if req.Company != nil || req.Country != nil {
		all, err := s.peers.ListByTeam(ctx, p.TeamID)
		if err != nil {
			return nil, err
		}
		if dup := findPeerDuplicate(all, p.TeamID, nextCompany, nextCountry, p.ID); dup != nil {
			return nil, peerDuplicateErr("同行已存在：「%s」（%s）不能与现有同行重名",
				dup.Company, peerDupCountry(dup))
		}
	}

	if req.Company != nil {
		p.Company = *req.Company
	}
	if req.Country != nil {
		p.Country = req.Country
	}
	if req.Industry != nil {
		p.Industry = req.Industry
	}
	if req.Relations != nil {
		p.Relations = ptrS(joinRelations(req.Relations))
	}
	if req.Contact != nil {
		p.Contact = req.Contact
	}
	if req.Phone != nil {
		p.Phone = req.Phone
	}
	if req.Email != nil {
		p.Email = req.Email
	}
	if req.Wechat != nil {
		p.Wechat = req.Wechat
	}
	if req.Website != nil {
		p.Website = req.Website
	}
	if req.Remark != nil {
		p.Remark = req.Remark
	}
	if req.Source != nil {
		p.Source = req.Source
	}
	now := time.Now().UTC()
	p.UpdatedAt = &now

	if err := s.peers.Update(ctx, p); err != nil {
		return nil, err
	}
	return &dto.PeerWriteResponse{Peer: peerToResponse(p)}, nil
}

// Delete 删除同行：canSeeOwner 可见（404）+ 归属人本人（403）；物理删除，
// 回刷新后的可见列表。
func (s *peerService) Delete(ctx context.Context, actor *ctxs.Principal, id string) (*dto.PeerDeleteResponse, error) {
	if actor == nil {
		return nil, errs.ErrUnauthorized
	}
	p, err := s.ownPeerVisible(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if p.OwnerID != actor.UserID {
		return nil, errs.ErrForbidden.WithMsg("只有归属人可以删除同行")
	}
	if actor.TeamID() != p.TeamID {
		return nil, errs.ErrForbidden
	}
	if err := s.peers.Delete(ctx, p.ID); err != nil {
		return nil, err
	}

	visible, err := s.visiblePeers(ctx, actor)
	if err != nil {
		return nil, err
	}
	return &dto.PeerDeleteResponse{Deleted: p.ID, Peers: peerResponses(visible)}, nil
}

// ---- 内部辅助 ----

// ownPeerVisible 取一条 canSeeOwner 可见的同行；查不到或不可见都按 404。
func (s *peerService) ownPeerVisible(ctx context.Context, actor *ctxs.Principal, id string) (*model.Peer, error) {
	p, err := s.peers.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrNotFound.WithMsg(peerNotFoundMsg)
		}
		return nil, err
	}
	if !authz.CanSeeOwner(actor, p.OwnerID, p.TeamID) {
		return nil, errs.ErrNotFound.WithMsg(peerNotFoundMsg)
	}
	return p, nil
}

// canSharePeer：自己名下的同行人人可推；推别人的要有 peer.pool.share（主管及以上）。
func canSharePeer(actor *ctxs.Principal, ownerID, teamID string) bool {
	if !authz.CanSeeOwner(actor, ownerID, teamID) {
		return false
	}
	return ownerID == actor.UserID || hasIamPermission(actor, "peer.pool.share")
}

// markPeerShared 打共享标记（不改归属）。
func markPeerShared(p *model.Peer, sharedBy, reason string, now time.Time) {
	p.PoolStatus = ptrS("shared")
	p.SharedBy = ptrS(sharedBy)
	p.SharedAt = &now
	p.ShareReason = ptrS(reason)
	p.SharedFromTeamID = ptrS(p.TeamID)
	p.UpdatedAt = &now
}

type peerPoolCounts struct {
	mine, shared, sharedByMe int
}

// poolCounts 对齐 Node peerPoolCounts：mine=canSeeOwner 可见数，shared=共享池全量，
// sharedByMe=可见中 sharedBy==me 的条数。
func (s *peerService) poolCounts(ctx context.Context, actor *ctxs.Principal) peerPoolCounts {
	visible, _ := s.visiblePeers(ctx, actor)
	shared, _ := s.sharedPeers(ctx)
	sharedByMe := 0
	for i := range visible {
		if visible[i].IsShared() && derefString(visible[i].SharedBy) == actor.UserID {
			sharedByMe++
		}
	}
	return peerPoolCounts{mine: len(visible), shared: len(shared), sharedByMe: sharedByMe}
}

// validatePeerRelations 校验关系枚举（Node z.enum(["互补","竞争","互相推荐"])）。
func validatePeerRelations(relations []string) error {
	for _, r := range relations {
		if !dto.ValidatePeerRelation(r) {
			return errs.BadRequest(fmt.Sprintf("同行关系无效：%s", r))
		}
	}
	return nil
}

// joinRelations 关系数组去重后用逗号串接（库列形状）。
func joinRelations(relations []string) string {
	seen := map[string]bool{}
	out := make([]string, 0, len(relations))
	for _, r := range relations {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return strings.Join(out, ",")
}

// findPeerDuplicate 团队口径「公司名+国家」查重（entityDuplicateKey），
// excludeID 用于编辑排除自身；返回第一条命中。
func findPeerDuplicate(list []model.Peer, teamID, company, country, excludeID string) *model.Peer {
	key := entityDuplicateKey(company, country)
	for i := range list {
		p := &list[i]
		if p.TeamID != teamID || p.ID == excludeID {
			continue
		}
		if entityDuplicateKey(p.Company, derefString(p.Country)) == key {
			return p
		}
	}
	return nil
}

// peerDupCountry 查重文案里的国家兜底（Node `duplicate.country || "国家未知"`）。
func peerDupCountry(p *model.Peer) string {
	if c := derefString(p.Country); c != "" {
		return c
	}
	return "国家未知"
}

// newPeerID 生成同行 ID（Node `peer_<ts>_<rand6>` 形状）。
func newPeerID(now time.Time) string {
	return fmt.Sprintf("peer_%d_%s", now.UnixMilli(), randomSuffix6())
}
