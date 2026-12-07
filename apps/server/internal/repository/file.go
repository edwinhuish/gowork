package repository

import (
	"encoding/json"
	"errors"
	"sort"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/model"
)

// FileRepository files 表（文件中心，TODO D3）。
type FileRepository struct{ db *gorm.DB }

func NewFileRepository(db *gorm.DB) *FileRepository { return &FileRepository{db: db} }

// Create 落一条 file 记录。
func (r *FileRepository) Create(f *model.StoredFile) error {
	return r.db.Create(f).Error
}

// FindByID 按 id 查未删文件。
func (r *FileRepository) FindByID(id string) (*model.StoredFile, error) {
	var f model.StoredFile
	err := r.db.Where("id = ? AND status = ?", id, model.FileStatusActive).First(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &f, err
}

// FindByClientToken 按 client_token 查未删文件（重复上传判定）。
func (r *FileRepository) FindByClientToken(token string) (*model.StoredFile, error) {
	var f model.StoredFile
	err := r.db.Where("client_token = ? AND status = ?", token, model.FileStatusActive).First(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &f, err
}

// ---- upload_sessions ----

// UploadSessionRepository upload_sessions 表。
type UploadSessionRepository struct{ db *gorm.DB }

func NewUploadSessionRepository(db *gorm.DB) *UploadSessionRepository {
	return &UploadSessionRepository{db: db}
}

// Create 落一条 open 会话。
func (r *UploadSessionRepository) Create(s *model.UploadSession) error {
	return r.db.Create(s).Error
}

// FindByID 按 id 查会话（含 completed / aborted，调用方自行判断状态）。
func (r *UploadSessionRepository) FindByID(id string) (*model.UploadSession, error) {
	var s model.UploadSession
	err := r.db.Where("id = ?", id).First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

// FindByClientToken 查同一 client_token 的未完成会话（续传入口）。
func (r *UploadSessionRepository) FindByClientToken(token string) (*model.UploadSession, error) {
	var s model.UploadSession
	err := r.db.Where("client_token = ? AND status = ?", token, model.UploadStatusOpen).First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

// CountOpenByOwner 统计某人的 open 会话数（并发上限闸）。
func (r *UploadSessionRepository) CountOpenByOwner(ownerID string) (int64, error) {
	var n int64
	err := r.db.Model(&model.UploadSession{}).
		Where("owner_id = ? AND status = ?", ownerID, model.UploadStatusOpen).
		Count(&n).Error
	return n, err
}

// SaveReceived 把已到分片序号写回会话行（received_json），并刷新有效期。
func (r *UploadSessionRepository) SaveReceived(s *model.UploadSession, received []int, expiresAt time.Time) error {
	sort.Ints(received)
	received = dedup(received)
	raw, err := json.Marshal(received)
	if err != nil {
		return err
	}
	s.ReceivedJSON = string(raw)
	s.ExpiresAt = expiresAt
	return r.db.Save(s).Error
}

// Complete 会话置 completed 并记录产出文件。
func (r *UploadSessionRepository) Complete(s *model.UploadSession, fileID, sha256Hex string) error {
	s.Status = model.UploadStatusCompleted
	s.FileID = fileID
	s.SHA256 = sha256Hex
	return r.db.Save(s).Error
}

// Abort 会话置 aborted。
func (r *UploadSessionRepository) Abort(s *model.UploadSession) error {
	s.Status = model.UploadStatusAborted
	return r.db.Save(s).Error
}

// ExpireOpenBefore 把早于 cutoff 仍 open 的会话置 expired（返回受影响会话）。
func (r *UploadSessionRepository) ExpireOpenBefore(cutoff time.Time) ([]*model.UploadSession, error) {
	var stale []*model.UploadSession
	err := r.db.Where("status = ? AND expires_at < ?", model.UploadStatusOpen, cutoff).
		Find(&stale).Error
	if err != nil {
		return nil, err
	}
	for _, s := range stale {
		s.Status = "expired"
		if err := r.db.Save(s).Error; err != nil {
			return nil, err
		}
	}
	return stale, nil
}

func dedup(in []int) []int {
	out := in[:0]
	for i, v := range in {
		if i == 0 || v != in[i-1] {
			out = append(out, v)
		}
	}
	return out
}
