package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// TradeDocumentRepository 是单证读模型的数据访问接口（仅服务 GET /api/trade-documents）。
//
// 可见性、orderId 过滤、条数上限与排序都在 service 层（Node 是在内存里做这几步的），
// 仓储只负责「取团队全集」与「按团队取全部素材」这类纯取数。
type TradeDocumentRepository interface {
	// ListByTeam 按 updated_at DESC 取某团队的全部单证，对齐 Node 的 ORDER BY updated_at DESC。
	ListByTeam(ctx context.Context, teamID string) ([]model.TradeDocument, error)
}

type tradeDocumentRepository struct {
	db *gorm.DB
}

// NewTradeDocumentRepository 构造单证仓储。
func NewTradeDocumentRepository(db *gorm.DB) TradeDocumentRepository {
	return &tradeDocumentRepository{db: db}
}

func (r *tradeDocumentRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *tradeDocumentRepository) ListByTeam(ctx context.Context, teamID string) ([]model.TradeDocument, error) {
	var list []model.TradeDocument
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的单证: %w", teamID, err)
	}
	return list, nil
}

// DocumentAssetRepository 是单证素材与默认抬头的数据访问接口（GET /api/document-assets 与
// GET /api/document-defaults）。
//
// 两个端点的可见性都是「本团队」（素材额外叠加 enabled / canManage），具体规则在 service 层。
type DocumentAssetRepository interface {
	// ListLetterheadsByTeam 按 is_default DESC, updated_at DESC 取团队抬头。
	ListLetterheadsByTeam(ctx context.Context, teamID string) ([]model.DocumentLetterhead, error)
	// ListStampsByTeam 按 is_default DESC, updated_at DESC 取团队印章。
	ListStampsByTeam(ctx context.Context, teamID string) ([]model.DocumentStamp, error)
	// ListSignaturesByTeam 按 is_default DESC, updated_at DESC 取团队签名。
	ListSignaturesByTeam(ctx context.Context, teamID string) ([]model.DocumentSignature, error)

	// FindDefaultProfile 取团队的默认抬头档案；无记录时返回 nil。
	FindDefaultProfile(ctx context.Context, teamID string) (*model.DocumentDefaultProfile, error)
	// FindCompanyProfile 取团队的公司档案；无记录时返回 nil。
	FindCompanyProfile(ctx context.Context, teamID string) (*model.CompanyProfile, error)
}

type documentAssetRepository struct {
	db *gorm.DB
}

// NewDocumentAssetRepository 构造单证素材仓储。
func NewDocumentAssetRepository(db *gorm.DB) DocumentAssetRepository {
	return &documentAssetRepository{db: db}
}

func (r *documentAssetRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *documentAssetRepository) ListLetterheadsByTeam(ctx context.Context, teamID string) ([]model.DocumentLetterhead, error) {
	var list []model.DocumentLetterhead
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("is_default DESC, updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的抬头: %w", teamID, err)
	}
	return list, nil
}

func (r *documentAssetRepository) ListStampsByTeam(ctx context.Context, teamID string) ([]model.DocumentStamp, error) {
	var list []model.DocumentStamp
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("is_default DESC, updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的印章: %w", teamID, err)
	}
	return list, nil
}

func (r *documentAssetRepository) ListSignaturesByTeam(ctx context.Context, teamID string) ([]model.DocumentSignature, error) {
	var list []model.DocumentSignature
	err := r.conn(ctx).
		Where("team_id = ?", teamID).
		Order("is_default DESC, updated_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的签名: %w", teamID, err)
	}
	return list, nil
}

func (r *documentAssetRepository) FindDefaultProfile(ctx context.Context, teamID string) (*model.DocumentDefaultProfile, error) {
	var profile model.DocumentDefaultProfile
	err := r.conn(ctx).Where("team_id = ?", teamID).First(&profile).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("查询团队 %s 的默认抬头档案: %w", teamID, err)
	}
	return &profile, nil
}

func (r *documentAssetRepository) FindCompanyProfile(ctx context.Context, teamID string) (*model.CompanyProfile, error) {
	var profile model.CompanyProfile
	err := r.conn(ctx).Where("team_id = ?", teamID).First(&profile).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("查询团队 %s 的公司档案: %w", teamID, err)
	}
	return &profile, nil
}
