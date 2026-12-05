package model

import "time"

// 考试域的只读模型，映射 GoodJob 迁移来的 6 张表。
//
// 列名、可空性与 apps/server/gowork.schema.sql 一一对应；表由 Node 侧维护，
// 这里只做读模型（迁移 GET /api/exams 时才需要）。*_json 列是 JSON 文本，
// service 层解析后输出对象/数组。

// Exam 映射 exams 表。pass_rate 是 DECIMAL(5,2)，Node 用 Number() 取整成整数百分数，
// 这里保持 float64 由 service 取整。时间列 start_at/end_at/... 可空，用指针。
type Exam struct {
	ID              string     `gorm:"column:id;primaryKey"`
	Title           string     `gorm:"column:title"`
	Category        *string    `gorm:"column:category"`
	Status          *string    `gorm:"column:status"`
	PassRate        *float64   `gorm:"column:pass_rate"`
	QuestionCount   *int       `gorm:"column:question_count"`
	DurationMinutes *int       `gorm:"column:duration_minutes"`
	PassScore       *int       `gorm:"column:pass_score"`
	TargetRole      *string    `gorm:"column:target_role"`
	OwnerID         *string    `gorm:"column:owner_id"`
	TeamID          *string    `gorm:"column:team_id"`
	UpdatedAt       *time.Time `gorm:"column:updated_at"`
	Instructions    *string    `gorm:"column:instructions"`
	StartAt         *time.Time `gorm:"column:start_at"`
	EndAt           *time.Time `gorm:"column:end_at"`
	MaxAttempts     *int       `gorm:"column:max_attempts"`
	AllowReview     *bool      `gorm:"column:allow_review"`
	PublishedAt     *time.Time `gorm:"column:published_at"`
	ClosedAt        *time.Time `gorm:"column:closed_at"`
}

// TableName 固定表名。
func (Exam) TableName() string { return "exams" }

// ExamQuestion 映射 exam_questions 表（题库 + 各考试自有题）。options 等是 JSON 列。
type ExamQuestion struct {
	ID                string     `gorm:"column:id;primaryKey"`
	ExamID            *string    `gorm:"column:exam_id"`
	Category          *string    `gorm:"column:category"`
	Stem              string     `gorm:"column:stem"`
	OptionsJSON       *string    `gorm:"column:options_json"`
	AnswerIndex       int        `gorm:"column:answer_index"`
	AnswerIndexesJSON *string    `gorm:"column:answer_indexes_json"`
	QuestionType      *string    `gorm:"column:question_type"`
	TagsJSON          *string    `gorm:"column:tags_json"`
	Explanation       *string    `gorm:"column:explanation"`
	Difficulty        *string    `gorm:"column:difficulty"`
	OwnerID           *string    `gorm:"column:owner_id"`
	TeamID            *string    `gorm:"column:team_id"`
	UpdatedAt         *time.Time `gorm:"column:updated_at"`
}

// TableName 固定表名。
func (ExamQuestion) TableName() string { return "exam_questions" }

// ExamQuestionLink 映射 exam_question_links（考试与题目的排序关联）。
type ExamQuestionLink struct {
	ExamID     string `gorm:"column:exam_id;primaryKey"`
	QuestionID string `gorm:"column:question_id;primaryKey"`
	SortOrder  *int   `gorm:"column:sort_order"`
}

// TableName 固定表名。
func (ExamQuestionLink) TableName() string { return "exam_question_links" }

// ExamAttempt 映射 exam_attempts。status 列在库中叫 attempt_status，对外叫 status。
type ExamAttempt struct {
	ID             string     `gorm:"column:id;primaryKey"`
	ExamID         string     `gorm:"column:exam_id"`
	UserID         string     `gorm:"column:user_id"`
	Score          *float64   `gorm:"column:score"`
	Passed         *bool      `gorm:"column:passed"`
	AnswersJSON    *string    `gorm:"column:answers_json"`
	CorrectCount   *int       `gorm:"column:correct_count"`
	TotalQuestions *int       `gorm:"column:total_questions"`
	SubmittedAt    *time.Time `gorm:"column:submitted_at"`
	AttemptStatus  *string    `gorm:"column:attempt_status"`
	StartedAt      *time.Time `gorm:"column:started_at"`
	ExpiresAt      *time.Time `gorm:"column:expires_at"`
	UpdatedAt      *time.Time `gorm:"column:updated_at"`
}

// TableName 固定表名。
func (ExamAttempt) TableName() string { return "exam_attempts" }

// ExamAssignment 映射 exam_assignments。status 列在库中叫 assignment_status。
type ExamAssignment struct {
	ID               string     `gorm:"column:id;primaryKey"`
	ExamID           string     `gorm:"column:exam_id"`
	UserID           string     `gorm:"column:user_id"`
	AssignedByID     string     `gorm:"column:assigned_by_id"`
	TeamID           string     `gorm:"column:team_id"`
	AssignmentStatus *string    `gorm:"column:assignment_status"`
	AttemptCount     *int       `gorm:"column:attempt_count"`
	BestScore        *float64   `gorm:"column:best_score"`
	LatestAttemptID  *string    `gorm:"column:latest_attempt_id"`
	CreatedAt        *time.Time `gorm:"column:created_at"`
	UpdatedAt        *time.Time `gorm:"column:updated_at"`
}

// TableName 固定表名。
func (ExamAssignment) TableName() string { return "exam_assignments" }

// ExamSnapshot 映射 exam_snapshots（发布时的题目与规则快照）。
type ExamSnapshot struct {
	ExamID        string     `gorm:"column:exam_id;primaryKey"`
	QuestionsJSON string     `gorm:"column:questions_json"`
	RulesJSON     string     `gorm:"column:rules_json"`
	CreatedAt     *time.Time `gorm:"column:created_at"`
}

// TableName 固定表名。
func (ExamSnapshot) TableName() string { return "exam_snapshots" }
