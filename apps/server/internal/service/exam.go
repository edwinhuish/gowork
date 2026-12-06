package service

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/authz"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// ExamService 迁移自 GoodJob GET /api/exams（knowledge-exams.ts + server-core.ts 的
// examWithRuntimeStats / examReport 一整套派生逻辑）。
//
// 做法对齐 Node「整份 store 读进内存再过滤」：一次性取回团队相关表，在内存里复刻
// canAccessExam / examRuntimeStatus / examReport 的每一条分支，保证与旧接口逐字段一致，
// 而不是在 SQL 里另写一套聚合。排序也沿用 Node 的 ORDER BY（见 repository.exam）。
type ExamService struct {
	repo repository.ExamRepository
}

// NewExamService 构造考试服务。
func NewExamService(repo repository.ExamRepository) *ExamService {
	return &ExamService{repo: repo}
}

// List 返回 GET /api/exams 的响应：{ exams, report, canManage, candidates }。
func (s *ExamService) List(ctx context.Context, actor *ctxs.Principal) (dto.ExamsResponse, error) {
	ds, err := s.loadDataset(ctx, actor)
	if err != nil {
		return dto.ExamsResponse{}, err
	}

	canManage := s.canManageTraining(actor)

	exams := make([]dto.ExamResponse, 0, len(ds.exams))
	for _, exam := range ds.exams {
		if !s.canAccessExam(actor, exam, ds) {
			continue
		}
		exams = append(exams, s.examWithRuntimeStats(actor, exam, ds))
	}

	report := s.examReport(actor, ds, canManage)

	candidates := make([]dto.ExamCandidateResponse, 0)
	if canManage {
		teamID := principalTeam(actor)
		actorID := principalID(actor)
		for _, u := range ds.users {
			if u.Status != model.UserStatusActive || u.TeamID != teamID || u.ID == actorID {
				continue
			}
			candidates = append(candidates, dto.ExamCandidateResponse{
				ID:     u.ID,
				Name:   u.Name,
				Role:   u.Role,
				Avatar: derefString(u.Avatar),
			})
		}
	}

	return dto.ExamsResponse{Exams: exams, Report: report, CanManage: canManage, Candidates: candidates}, nil
}

// DashboardStats 返回仪表盘需要的考试侧统计，口径与 GET /api/exams 完全一致。
//
//   - totalAttempts / passedAttempts 取自 examReport（已按 canAccessExam 与作答归属过滤），
//     供仪表盘算 examPassRate；
//   - unfinished 对齐 Node reports.ts：training.manage 数「未发布」考试，
//     否则数「已发布且本人没有通过的作答」。
//
// 单独暴露这个方法而不是让仪表盘自己再查一遍库，是为了让两页的通过率永远同源。
func (s *ExamService) DashboardStats(ctx context.Context, actor *ctxs.Principal) (dto.DashboardExamStats, error) {
	ds, err := s.loadDataset(ctx, actor)
	if err != nil {
		return dto.DashboardExamStats{}, err
	}
	canManage := s.canManageTraining(actor)

	scopedExams := make([]model.Exam, 0, len(ds.exams))
	for _, exam := range ds.exams {
		if s.canAccessExam(actor, exam, ds) {
			scopedExams = append(scopedExams, exam)
		}
	}

	report := s.examReport(actor, ds, canManage)

	unfinished := 0
	if canManage {
		for _, exam := range scopedExams {
			if derefString(exam.Status) != "published" {
				unfinished++
			}
		}
	} else {
		actorID := principalID(actor)
		for _, exam := range scopedExams {
			if derefString(exam.Status) != "published" {
				continue
			}
			passed := false
			for _, attempt := range ds.attempts {
				if attempt.ExamID == exam.ID && attempt.UserID == actorID && attempt.Passed != nil && *attempt.Passed {
					passed = true
					break
				}
			}
			if !passed {
				unfinished++
			}
		}
	}

	return dto.DashboardExamStats{
		TotalAttempts:  report.TotalAttempts,
		PassedAttempts: report.PassedAttempts,
		Unfinished:     unfinished,
	}, nil
}

// dataset 是一次请求内取回的团队可见数据集合（对齐 Node getStore 的各集合）。
type dataset struct {
	exams       []model.Exam
	questions   []model.ExamQuestion
	links       []model.ExamQuestionLink
	attempts    []model.ExamAttempt
	assignments []model.ExamAssignment
	snapshots   []model.ExamSnapshot
	users       []model.User
}

func (s *ExamService) loadDataset(ctx context.Context, actor *ctxs.Principal) (*dataset, error) {
	teamID := principalTeam(actor)
	exams, err := s.repo.ListVisibleExams(ctx, teamID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(exams))
	for _, e := range exams {
		ids = append(ids, e.ID)
	}
	questions, err := s.repo.ListQuestions(ctx)
	if err != nil {
		return nil, err
	}
	links, err := s.repo.ListLinks(ctx)
	if err != nil {
		return nil, err
	}
	attempts, err := s.repo.ListAttemptsByExam(ctx, ids)
	if err != nil {
		return nil, err
	}
	assignments, err := s.repo.ListAssignmentsByExam(ctx, ids)
	if err != nil {
		return nil, err
	}
	snapshots, err := s.repo.ListSnapshotsByExam(ctx, ids)
	if err != nil {
		return nil, err
	}
	users, err := s.repo.ListTeamUsers(ctx, teamID)
	if err != nil {
		return nil, err
	}
	return &dataset{
		exams:       exams,
		questions:   questions,
		links:       links,
		attempts:    attempts,
		assignments: assignments,
		snapshots:   snapshots,
		users:       users,
	}, nil
}

// ── 身份与权限（对齐 auth.ts / server-core.ts） ─────────────────────────────

func principalID(actor *ctxs.Principal) string {
	if actor == nil {
		return ""
	}
	return actor.UserID
}

func principalTeam(actor *ctxs.Principal) string {
	if actor == nil {
		return ""
	}
	return actor.TeamID()
}

// hasIamPermission 对齐 auth.ts：有自定义 IAM 权限时只看该码；否则走 legacy 角色范围。
func hasIamPermission(actor *ctxs.Principal, code string) bool {
	if actor == nil || actor.User == nil {
		return false
	}
	if actor.User.IamPermissions != nil {
		return len(actor.User.IamPermissions[code]) > 0
	}
	if actor.Role == "super_admin" {
		return false
	}
	return legacyPermissionScope(actor.Role, code) != ""
}

// canManageTraining 对齐 server-core.ts：training.manage。
func (s *ExamService) canManageTraining(actor *ctxs.Principal) bool {
	return hasIamPermission(actor, "training.manage")
}

// canAccessExam 对齐 server-core.ts canAccessExam。
func (s *ExamService) canAccessExam(actor *ctxs.Principal, exam model.Exam, ds *dataset) bool {
	teamID := principalTeam(actor)
	examTeam := derefString(exam.TeamID)
	if examTeam != "" && examTeam != "all" && examTeam != teamID {
		return false
	}
	if s.canManageTraining(actor) {
		return true
	}
	if derefString(exam.Status) != "published" {
		return false
	}
	hasAssignment := false
	for _, a := range ds.assignments {
		if a.ExamID != exam.ID {
			continue
		}
		hasAssignment = true
		if a.UserID == principalID(actor) && a.TeamID == teamID {
			return true
		}
	}
	if hasAssignment {
		return false
	}
	if actor != nil && actor.User != nil && actor.User.IamPermissions != nil {
		return hasIamPermission(actor, "training.read")
	}
	// Node 的 loadExams 把空 target_role 落成 "sales"，判定前先补同样的默认值。
	target := derefString(exam.TargetRole)
	if target == "" {
		target = "sales"
	}
	return target == "all" || (actor != nil && target == actor.Role)
}

// canUseExamQuestion 对齐 server-core.ts：题目无团队 / all / 本团队。
func canUseExamQuestion(teamID string, q model.ExamQuestion) bool {
	qt := derefString(q.TeamID)
	return qt == "" || qt == "all" || qt == teamID
}

// ── 题目集合（对齐 examQuestionsFor / bankQuestions / examQuestionsAtPublish） ─

// questionTeamVisible 对齐 Node 的「传了 user 才按团队过滤」：
// examQuestionsFor / bankQuestions / examQuestionsAtPublish 的 user 参数是可选的，
// 不传时（本服务的平台 / 无身份分支）不过滤团队，而不是把 teamId 当空串去比。
func questionTeamVisible(filterTeam bool, teamID string, q model.ExamQuestion) bool {
	return !filterTeam || canUseExamQuestion(teamID, q)
}

func (ds *dataset) questionsFor(examID, teamID string, filterTeam bool) []model.ExamQuestion {
	byID := make(map[string]model.ExamQuestion, len(ds.questions))
	for _, q := range ds.questions {
		byID[q.ID] = q
	}
	var questions []model.ExamQuestion
	for _, l := range ds.links { // links 已按 exam_id, sort_order 排序
		if l.ExamID != examID {
			continue
		}
		if q, ok := byID[l.QuestionID]; ok {
			questions = append(questions, q)
		}
	}
	if len(questions) == 0 {
		for _, q := range ds.questions {
			if derefString(q.ExamID) == examID {
				questions = append(questions, q)
			}
		}
	}
	filtered := make([]model.ExamQuestion, 0, len(questions))
	for _, q := range questions {
		if questionTeamVisible(filterTeam, teamID, q) {
			filtered = append(filtered, q)
		}
	}
	return filtered
}

func (ds *dataset) bankQuestions(teamID string, filterTeam bool) []model.ExamQuestion {
	examSet := make(map[string]struct{}, len(ds.exams))
	for _, e := range ds.exams {
		examSet[e.ID] = struct{}{}
	}
	var out []model.ExamQuestion
	for _, q := range ds.questions {
		examID := derefString(q.ExamID)
		if examID == "bank" || examID == "" {
			out = append(out, q)
			continue
		}
		if _, ok := examSet[examID]; !ok {
			out = append(out, q)
		}
	}
	filtered := make([]model.ExamQuestion, 0, len(out))
	for _, q := range out {
		if questionTeamVisible(filterTeam, teamID, q) {
			filtered = append(filtered, q)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return optTime(filtered[i].UpdatedAt) > optTime(filtered[j].UpdatedAt)
	})
	return filtered
}

func (ds *dataset) questionsAtPublish(examID, teamID string, filterTeam bool) []model.ExamQuestion {
	for _, snap := range ds.snapshots {
		if snap.ExamID != examID {
			continue
		}
		var parsed []model.ExamQuestion
		if err := json.Unmarshal([]byte(snap.QuestionsJSON), &parsed); err != nil {
			continue
		}
		if len(parsed) == 0 {
			continue
		}
		filtered := make([]model.ExamQuestion, 0, len(parsed))
		for _, q := range parsed {
			if questionTeamVisible(filterTeam, teamID, q) {
				filtered = append(filtered, q)
			}
		}
		return filtered
	}
	return ds.questionsFor(examID, teamID, filterTeam)
}

// ── 运行时状态与统计（对齐 examRuntimeStatus / examWithRuntimeStats） ──────────

func examRuntimeStatus(exam model.Exam, now time.Time) string {
	status := derefString(exam.Status)
	if status == "closed" {
		return "closed"
	}
	if status != "published" {
		return "draft"
	}
	if exam.StartAt != nil && exam.StartAt.After(now) {
		return "upcoming"
	}
	if exam.EndAt != nil && !exam.EndAt.After(now) {
		return "expired"
	}
	return "open"
}

func isSubmitted(attempt model.ExamAttempt) bool {
	status := derefString(attempt.AttemptStatus)
	if status == "" {
		status = "submitted"
	}
	return status != "in_progress"
}

func (ds *dataset) userByID(id string) (model.User, bool) {
	for _, u := range ds.users {
		if u.ID == id {
			return u, true
		}
	}
	return model.User{}, false
}

func (ds *dataset) examByID(id string) (model.Exam, bool) {
	for _, e := range ds.exams {
		if e.ID == id {
			return e, true
		}
	}
	return model.Exam{}, false
}

func (s *ExamService) examWithRuntimeStats(actor *ctxs.Principal, exam model.Exam, ds *dataset) dto.ExamResponse {
	teamID := principalTeam(actor)
	questions := ds.questionsAtPublish(exam.ID, teamID, actor != nil)

	var allAttempts []model.ExamAttempt
	var submitted []model.ExamAttempt
	for _, a := range ds.attempts {
		if a.ExamID != exam.ID {
			continue
		}
		// 对齐 examWithRuntimeStats：本人看自己的；主管看 canSeeOwner 范围内。
		if actor != nil {
			if !s.canManageTraining(actor) {
				if a.UserID != principalID(actor) {
					continue
				}
			} else if owner, ok := ds.userByID(a.UserID); !ok || !authz.CanSeeOwner(actor, owner.ID, owner.TeamID) {
				continue
			}
		}
		allAttempts = append(allAttempts, a)
		if isSubmitted(a) {
			submitted = append(submitted, a)
		}
	}

	var assignments []model.ExamAssignment
	for _, a := range ds.assignments {
		if a.ExamID == exam.ID && (actor == nil || a.TeamID == teamID) {
			assignments = append(assignments, a)
		}
	}
	var assignment *model.ExamAssignment
	if actor != nil {
		for i := range assignments {
			if assignments[i].UserID == principalID(actor) {
				assignment = &assignments[i]
				break
			}
		}
	}

	passRate := 0
	if len(submitted) > 0 {
		passCount := 0
		for _, a := range submitted {
			if a.Passed != nil && *a.Passed {
				passCount++
			}
		}
		passRate = roundPercent(passCount, len(submitted))
	} else if s.canManageTraining(actor) || actor == nil {
		passRate = int(derefFloat(exam.PassRate))
	}

	questionCount := len(questions)
	if questionCount == 0 {
		questionCount = derefInt(exam.QuestionCount)
	}

	assignCompleted := 0
	for _, a := range assignments {
		if derefInt(a.AttemptCount) > 0 {
			assignCompleted++
		}
	}

	attemptsUsed := len(submitted)
	bestScore := 0
	if assignment != nil && derefInt(assignment.AttemptCount) > 0 {
		attemptsUsed = derefInt(assignment.AttemptCount)
	}
	if assignment != nil && derefFloat(assignment.BestScore) > 0 {
		bestScore = int(derefFloat(assignment.BestScore))
	} else if len(submitted) > 0 {
		bestScore = maxScore(submitted)
	}

	inProgressID := ""
	for _, a := range allAttempts {
		if !isSubmitted(a) {
			inProgressID = a.ID
			break
		}
	}

	resp := dto.ExamResponse{
		ID:                  exam.ID,
		Title:               exam.Title,
		Category:            derefString(exam.Category),
		Status:              derefString(exam.Status),
		PassRate:            passRate,
		QuestionCount:       questionCount,
		DurationMinutes:     withDefaultInt(exam.DurationMinutes, 20),
		PassScore:           withDefaultInt(exam.PassScore, 80),
		TargetRole:          withDefaultString(exam.TargetRole, "sales"),
		Instructions:        derefString(exam.Instructions),
		StartAt:             optTime(exam.StartAt),
		EndAt:               optTime(exam.EndAt),
		MaxAttempts:         withDefaultInt(exam.MaxAttempts, 1),
		AllowReview:         exam.AllowReview != nil && *exam.AllowReview,
		PublishedAt:         optTime(exam.PublishedAt),
		ClosedAt:            optTime(exam.ClosedAt),
		RuntimeStatus:       examRuntimeStatus(exam, time.Now()),
		AssignedCount:       len(assignments),
		CompletedCount:      assignCompleted,
		AttemptsUsed:        attemptsUsed,
		BestScore:           bestScore,
		InProgressAttemptID: inProgressID,
		OwnerID:             derefString(exam.OwnerID),
		TeamID:              withDefaultString(exam.TeamID, "all"),
		UpdatedAt:           optTime(exam.UpdatedAt),
	}
	if assignment != nil {
		resp.Assignment = assignmentDTO(*assignment)
	}
	return resp
}

func assignmentDTO(a model.ExamAssignment) *dto.ExamAssignmentResponse {
	return &dto.ExamAssignmentResponse{
		ID:              a.ID,
		ExamID:          a.ExamID,
		UserID:          a.UserID,
		AssignedByID:    a.AssignedByID,
		TeamID:          a.TeamID,
		Status:          derefString(a.AssignmentStatus),
		AttemptCount:    derefInt(a.AttemptCount),
		BestScore:       int(derefFloat(a.BestScore)),
		LatestAttemptID: derefString(a.LatestAttemptID),
		CreatedAt:       optTime(a.CreatedAt),
		UpdatedAt:       optTime(a.UpdatedAt),
	}
}

// ── 报告（对齐 server-core.ts examReport） ─────────────────────────────────

func (s *ExamService) examReport(actor *ctxs.Principal, ds *dataset, canManage bool) dto.ExamReportResponse {
	teamID := principalTeam(actor)
	actorID := principalID(actor)

	var visibleExams []model.Exam
	for _, e := range ds.exams {
		if actor == nil || s.canAccessExam(actor, e, ds) {
			visibleExams = append(visibleExams, e)
		}
	}
	visibleIDs := make(map[string]struct{}, len(visibleExams))
	for _, e := range visibleExams {
		visibleIDs[e.ID] = struct{}{}
	}

	var attempts []model.ExamAttempt
	for _, a := range ds.attempts {
		if !isSubmitted(a) {
			continue
		}
		if _, ok := visibleIDs[a.ExamID]; !ok {
			continue
		}
		if actor != nil {
			if !canManage {
				if a.UserID != actorID {
					continue
				}
			} else if owner, ok := ds.userByID(a.UserID); !ok || !authz.CanSeeOwner(actor, owner.ID, owner.TeamID) {
				continue
			}
		}
		attempts = append(attempts, a)
	}

	totalAttempts := len(attempts)
	passedAttempts := 0
	scoreSum := 0.0
	for _, a := range attempts {
		if a.Passed != nil && *a.Passed {
			passedAttempts++
		}
		scoreSum += derefFloat(a.Score)
	}
	averageScore := 0
	if totalAttempts > 0 {
		averageScore = roundScore(scoreSum, totalAttempts)
	}
	retakeAttempts := totalAttempts - passedAttempts

	var questionCount int
	if canManage || actor == nil {
		questionCount = len(ds.bankQuestions(teamID, actor != nil))
	} else {
		for _, e := range visibleExams {
			questionCount += len(ds.questionsFor(e.ID, teamID, true))
		}
	}

	labels := map[string]string{"easy": "基础题", "medium": "应用题", "hard": "高阶题"}
	difficultyRows := make([]dto.ExamDifficultyRow, 0, 3)
	for _, difficulty := range []string{"easy", "medium", "hard"} {
		var pool []model.ExamQuestion
		if canManage || actor == nil {
			pool = ds.bankQuestions(teamID, actor != nil)
		} else {
			for _, e := range visibleExams {
				pool = append(pool, ds.questionsFor(e.ID, teamID, true)...)
			}
		}
		count := 0
		for _, q := range pool {
			if derefString(q.Difficulty) == difficulty {
				count++
			}
		}
		ratio := 0
		if questionCount > 0 {
			ratio = roundPercent(count, questionCount)
		}
		difficultyRows = append(difficultyRows, dto.ExamDifficultyRow{
			Difficulty: difficulty,
			Label:      labels[difficulty],
			Count:      count,
			Ratio:      ratio,
		})
	}

	categoryRows := make([]dto.ExamCategoryRow, 0, len(visibleExams))
	for _, exam := range visibleExams {
		var examAttempts []model.ExamAttempt
		for _, a := range attempts {
			if a.ExamID == exam.ID {
				examAttempts = append(examAttempts, a)
			}
		}
		participantSet := make(map[string]struct{})
		for _, a := range examAttempts {
			participantSet[a.UserID] = struct{}{}
		}
		passRate := 0
		avgScore := 0
		if len(examAttempts) > 0 {
			pc := 0
			sum := 0.0
			for _, a := range examAttempts {
				if a.Passed != nil && *a.Passed {
					pc++
				}
				sum += derefFloat(a.Score)
			}
			passRate = roundPercent(pc, len(examAttempts))
			avgScore = roundScore(sum, len(examAttempts))
		} else if canManage || actor == nil {
			passRate = int(derefFloat(exam.PassRate))
		}
		categoryRows = append(categoryRows, dto.ExamCategoryRow{
			ExamID:       exam.ID,
			Title:        exam.Title,
			Category:     derefString(exam.Category),
			Participants: len(participantSet),
			PassRate:     passRate,
			AvgScore:     avgScore,
		})
	}

	limit := len(attempts)
	if limit > 6 {
		limit = 6
	}
	latestAttempts := make([]dto.ExamAttemptResponse, 0, limit)
	for _, a := range attempts[:limit] {
		latestAttempts = append(latestAttempts, attemptReportDTO(a, ds))
	}

	return dto.ExamReportResponse{
		TotalAttempts:  totalAttempts,
		PassedAttempts: passedAttempts,
		RetakeAttempts: retakeAttempts,
		AverageScore:   averageScore,
		QuestionCount:  questionCount,
		CategoryRows:   categoryRows,
		DifficultyRows: difficultyRows,
		LatestAttempts: latestAttempts,
	}
}

func attemptReportDTO(a model.ExamAttempt, ds *dataset) dto.ExamAttemptResponse {
	examTitle := "未知考试"
	category := "未分类"
	if e, ok := ds.examByID(a.ExamID); ok {
		if e.Title != "" {
			examTitle = e.Title
		}
		if c := derefString(e.Category); c != "" {
			category = c
		}
	}
	userName := "未知用户"
	if u, ok := ds.userByID(a.UserID); ok && u.Name != "" {
		userName = u.Name
	}
	var answers map[string]any
	if a.AnswersJSON != nil && *a.AnswersJSON != "" {
		_ = json.Unmarshal([]byte(*a.AnswersJSON), &answers)
	}
	if answers == nil {
		answers = map[string]any{}
	}
	return dto.ExamAttemptResponse{
		ID:             a.ID,
		ExamID:         a.ExamID,
		UserID:         a.UserID,
		Score:          int(derefFloat(a.Score)),
		Passed:         a.Passed != nil && *a.Passed,
		Answers:        answers,
		CorrectCount:   derefInt(a.CorrectCount),
		TotalQuestions: derefInt(a.TotalQuestions),
		Status:         derefString(a.AttemptStatus),
		StartedAt:      optTime(a.StartedAt),
		ExpiresAt:      optTime(a.ExpiresAt),
		UpdatedAt:      optTime(a.UpdatedAt),
		SubmittedAt:    optTime(a.SubmittedAt),
		ExamTitle:      examTitle,
		Category:       category,
		UserName:       userName,
	}
}

// ── 小工具 ────────────────────────────────────────────────────────────────

// optTime 把可空时间输出成与 Node 一致的 ISO 串；nil 返回空串（dto 的 omitempty 会省略）。
func optTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return formatJSONTime(*t)
}

func roundPercent(part, total int) int {
	if total == 0 {
		return 0
	}
	return int(float64(part)/float64(total)*100 + 0.5)
}

// roundScore 对齐 Node 的 Math.round(sum / total)：平均分是原始分数，不是百分比。
func roundScore(sum float64, total int) int {
	if total == 0 {
		return 0
	}
	return int(sum/float64(total) + 0.5)
}

func maxScore(attempts []model.ExamAttempt) int {
	best := 0
	for _, a := range attempts {
		if s := int(derefFloat(a.Score)); s > best {
			best = s
		}
	}
	return best
}

func derefFloat(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

func derefInt(i *int) int {
	if i == nil {
		return 0
	}
	return *i
}

// withDefaultInt 复刻 Node 的 `Number(row.x || d)`：NULL 与 0 都落回默认值。
func withDefaultInt(i *int, def int) int {
	if i == nil || *i == 0 {
		return def
	}
	return *i
}

// withDefaultString 复刻 Node 的 `row.x || d`：NULL 与空串都落回默认值。
func withDefaultString(s *string, def string) string {
	if s == nil || *s == "" {
		return def
	}
	return *s
}
