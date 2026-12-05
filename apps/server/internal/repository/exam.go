package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// ExamRepository 是考试域的读模型数据访问接口（仅服务 GET /api/exams）。
//
// Node 端 getStore() 一次性把整份集合读进内存再过滤；这里按团队把相关表一次取回，
// 交给 service 复刻同样的过滤/统计逻辑，避免在 SQL 里重写那套派生规则。
// 各表的排序严格对齐 Node mysql-store 的 SELECT ... ORDER BY，否则 categoryRows、
// latestAttempts 的先后顺序会与旧实现不一致。
type ExamRepository interface {
	// ListVisibleExams 取本团队可见的考试（team_id = "all" 或等于本团队）。对齐 loadExams 排序。
	ListVisibleExams(ctx context.Context, teamID string) ([]model.Exam, error)
	// ListQuestions 取题目全集（题库 + 各考试自有题），过滤交给 service。对齐 loadExamQuestions 排序。
	ListQuestions(ctx context.Context) ([]model.ExamQuestion, error)
	// ListLinks 取考试-题目关联。对齐 loadExamQuestionLinks 排序。
	ListLinks(ctx context.Context) ([]model.ExamQuestionLink, error)
	// ListAttemptsByExam 取本团队相关考试的作答记录。对齐 loadExamAttempts 排序。
	ListAttemptsByExam(ctx context.Context, examIDs []string) ([]model.ExamAttempt, error)
	// ListAssignmentsByExam 取本团队相关考试的分配记录。对齐 loadExamAssignments 排序。
	ListAssignmentsByExam(ctx context.Context, examIDs []string) ([]model.ExamAssignment, error)
	// ListSnapshotsByExam 取发布快照。对齐 loadExamSnapshots 排序。
	ListSnapshotsByExam(ctx context.Context, examIDs []string) ([]model.ExamSnapshot, error)
	// ListTeamUsers 取本团队全部账号（含停用，供名字回填与 canSeeOwner 判定；候选人在 service 过滤）。
	ListTeamUsers(ctx context.Context, teamID string) ([]model.User, error)
}

type examRepository struct {
	db *gorm.DB
}

// NewExamRepository 构造考试仓储。
func NewExamRepository(db *gorm.DB) ExamRepository {
	return &examRepository{db: db}
}

func (r *examRepository) conn(ctx context.Context) *gorm.DB { return dbFor(ctx, r.db) }

func (r *examRepository) ListVisibleExams(ctx context.Context, teamID string) ([]model.Exam, error) {
	var list []model.Exam
	err := r.conn(ctx).
		Where("team_id = ? OR team_id = ?", "all", teamID).
		Order("updated_at DESC, id DESC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的考试: %w", teamID, err)
	}
	return list, nil
}

func (r *examRepository) ListQuestions(ctx context.Context) ([]model.ExamQuestion, error) {
	var list []model.ExamQuestion
	err := r.conn(ctx).Order("updated_at DESC, id DESC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询考题: %w", err)
	}
	return list, nil
}

func (r *examRepository) ListLinks(ctx context.Context) ([]model.ExamQuestionLink, error) {
	var list []model.ExamQuestionLink
	err := r.conn(ctx).Order("exam_id ASC, sort_order ASC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询考试题目关联: %w", err)
	}
	return list, nil
}

func (r *examRepository) ListAttemptsByExam(ctx context.Context, examIDs []string) ([]model.ExamAttempt, error) {
	if len(examIDs) == 0 {
		return []model.ExamAttempt{}, nil
	}
	var list []model.ExamAttempt
	err := r.conn(ctx).Where("exam_id IN ?", examIDs).Order("submitted_at DESC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询考试作答记录: %w", err)
	}
	return list, nil
}

func (r *examRepository) ListAssignmentsByExam(ctx context.Context, examIDs []string) ([]model.ExamAssignment, error) {
	if len(examIDs) == 0 {
		return []model.ExamAssignment{}, nil
	}
	var list []model.ExamAssignment
	err := r.conn(ctx).Where("exam_id IN ?", examIDs).Order("updated_at DESC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询考试分配记录: %w", err)
	}
	return list, nil
}

func (r *examRepository) ListSnapshotsByExam(ctx context.Context, examIDs []string) ([]model.ExamSnapshot, error) {
	if len(examIDs) == 0 {
		return []model.ExamSnapshot{}, nil
	}
	var list []model.ExamSnapshot
	err := r.conn(ctx).Where("exam_id IN ?", examIDs).Order("created_at DESC").Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询考试发布快照: %w", err)
	}
	return list, nil
}

func (r *examRepository) ListTeamUsers(ctx context.Context, teamID string) ([]model.User, error) {
	var list []model.User
	err := r.conn(ctx).Where("team_id = ?", teamID).Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询团队 %s 的账号: %w", teamID, err)
	}
	return list, nil
}
