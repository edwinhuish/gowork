package dto

// ExamResponse 对齐前端 models.ts 的 Exam（server-core examWithRuntimeStats + exam 原字段）。
//
// 序列化口径（对齐 Node）：字符串列 `|| ""`，passRate/questionCount 恒为数字，
// 可空的时间列用 omitempty（Node 里是 undefined 键缺失），assignment 恒有键（无则 null）。
type ExamResponse struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Category        string `json:"category"`
	Status          string `json:"status"`
	PassRate        int    `json:"passRate"`
	QuestionCount   int    `json:"questionCount"`
	DurationMinutes int    `json:"durationMinutes"`
	PassScore       int    `json:"passScore"`
	TargetRole      string `json:"targetRole"`
	Instructions    string `json:"instructions"`
	StartAt         string `json:"startAt,omitempty"`
	EndAt           string `json:"endAt,omitempty"`
	MaxAttempts     int    `json:"maxAttempts"`
	AllowReview     bool   `json:"allowReview"`
	PublishedAt     string `json:"publishedAt,omitempty"`
	ClosedAt        string `json:"closedAt,omitempty"`

	RuntimeStatus       string                  `json:"runtimeStatus"`
	AssignedCount       int                     `json:"assignedCount"`
	CompletedCount      int                     `json:"completedCount"`
	AttemptsUsed        int                     `json:"attemptsUsed"`
	BestScore           int                     `json:"bestScore"`
	InProgressAttemptID string                  `json:"inProgressAttemptId"`
	Assignment          *ExamAssignmentResponse `json:"assignment"`

	OwnerID   string `json:"ownerId"`
	TeamID    string `json:"teamId"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// ExamAssignmentResponse 对齐前端 models.ts 的 ExamAssignment。
type ExamAssignmentResponse struct {
	ID              string `json:"id"`
	ExamID          string `json:"examId"`
	UserID          string `json:"userId"`
	AssignedByID    string `json:"assignedById"`
	TeamID          string `json:"teamId"`
	Status          string `json:"status"`
	AttemptCount    int    `json:"attemptCount"`
	BestScore       int    `json:"bestScore"`
	LatestAttemptID string `json:"latestAttemptId"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

// ExamCandidateResponse 对齐前端 models.ts 的 ExamCandidate（仅主管可见的作答候选人）。
type ExamCandidateResponse struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Avatar string `json:"avatar"`
}

// ExamAttemptResponse 对齐前端 models.ts 的 ExamAttempt（报告里的 latestAttempts）。
// answers 是 { questionId: number | number[] }，原样透传。
type ExamAttemptResponse struct {
	ID             string         `json:"id"`
	ExamID         string         `json:"examId"`
	UserID         string         `json:"userId"`
	Score          int            `json:"score"`
	Passed         bool           `json:"passed"`
	Answers        map[string]any `json:"answers"`
	CorrectCount   int            `json:"correctCount"`
	TotalQuestions int            `json:"totalQuestions"`
	Status         string         `json:"status,omitempty"`
	StartedAt      string         `json:"startedAt,omitempty"`
	ExpiresAt      string         `json:"expiresAt,omitempty"`
	UpdatedAt      string         `json:"updatedAt,omitempty"`
	SubmittedAt    string         `json:"submittedAt"`

	ExamTitle string `json:"examTitle"`
	Category  string `json:"category"`
	UserName  string `json:"userName"`
}

// ExamCategoryRow 是报告里的分类统计行。
type ExamCategoryRow struct {
	ExamID       string `json:"examId"`
	Title        string `json:"title"`
	Category     string `json:"category"`
	Participants int    `json:"participants"`
	PassRate     int    `json:"passRate"`
	AvgScore     int    `json:"avgScore"`
}

// ExamDifficultyRow 是报告里的难度分布行。
type ExamDifficultyRow struct {
	Difficulty string `json:"difficulty"`
	Label      string `json:"label"`
	Count      int    `json:"count"`
	Ratio      int    `json:"ratio"`
}

// ExamReportResponse 对齐前端 models.ts 的 ExamReport。
type ExamReportResponse struct {
	TotalAttempts  int                   `json:"totalAttempts"`
	PassedAttempts int                   `json:"passedAttempts"`
	RetakeAttempts int                   `json:"retakeAttempts"`
	AverageScore   int                   `json:"averageScore"`
	QuestionCount  int                   `json:"questionCount"`
	CategoryRows   []ExamCategoryRow     `json:"categoryRows"`
	DifficultyRows []ExamDifficultyRow   `json:"difficultyRows"`
	LatestAttempts []ExamAttemptResponse `json:"latestAttempts"`
}

// ExamsResponse 是 GET /api/exams 的响应体。
type ExamsResponse struct {
	Exams      []ExamResponse          `json:"exams"`
	Report     ExamReportResponse      `json:"report"`
	CanManage  bool                    `json:"canManage"`
	Candidates []ExamCandidateResponse `json:"candidates"`
}
