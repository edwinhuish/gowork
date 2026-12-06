package dto

// PlanTemplateResponse 是计划模板列表里的一行，对齐前端 models.ts 的 PlanTemplate。
//
// 序列化对齐 Node loadPlanTemplates：每个键恒存在、无 omitempty。
// 兜底：section 空→"knowledge"、phase 空→"计划任务"、category 空→"客户开发"、priority 空→"normal"，
// 其余字符串列为 ""；updatedAt 无值为 ""。sortOrder 恒为数字。
type PlanTemplateResponse struct {
	ID          string `json:"id"`
	Section     string `json:"section"`
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Output      string `json:"output"`
	Badge       string `json:"badge"`
	BadgeTone   string `json:"badgeTone"`
	Phase       string `json:"phase"`
	Category    string `json:"category"`
	Priority    string `json:"priority"`
	Target      string `json:"target"`
	Description string `json:"description"`
	SortOrder   int    `json:"sortOrder"`
	OwnerID     string `json:"ownerId"`
	TeamID      string `json:"teamId"`
	UpdatedAt   string `json:"updatedAt"`
}

// PlanTemplateListResponse 是 GET /api/plan-templates 的响应体：{templates: [...]}。
type PlanTemplateListResponse struct {
	Templates []PlanTemplateResponse `json:"templates"`
}

// ---- 写端点入参与响应（契约 6e.1，Node routes/workspace.ts:181-194、609-755 模板段）----

// planTemplateSectionEnum 是 section 的合法值集合（Node z.enum，缺省 knowledge）。
var planTemplateSectionEnum = map[string]bool{"knowledge": true, "persona": true, "execution": true}

// ValidatePlanTemplateSection 校验模板分区。
func ValidatePlanTemplateSection(s string) bool { return planTemplateSectionEnum[s] }

// ValidatePlanTemplatePriority 校验模板优先级。
func ValidatePlanTemplatePriority(p string) bool { return planTaskPriorityEnum[p] }

// PlanTemplateCreateRequest 是 POST /api/plan-templates 的入参，对齐 Node 的
// planTemplateSchema：section ∈ knowledge/persona/execution（缺省 knowledge）；
// title 必填；summary/output/badge/badgeTone/target/description 缺省 ""；
// phase 缺省「计划任务」、category 缺省「客户开发」（min 1，空串会 400）；
// priority ∈ high/medium/normal 缺省 normal；sortOrder 缺省 0。
type PlanTemplateCreateRequest struct {
	Section     *string `json:"section,omitempty" binding:"omitempty,min=1"`
	Title       string  `json:"title" binding:"required,min=1"`
	Summary     *string `json:"summary,omitempty"`
	Output      *string `json:"output,omitempty"`
	Badge       *string `json:"badge,omitempty"`
	BadgeTone   *string `json:"badgeTone,omitempty"`
	Phase       *string `json:"phase,omitempty" binding:"omitempty,min=1"`
	Category    *string `json:"category,omitempty" binding:"omitempty,min=1"`
	Priority    *string `json:"priority,omitempty" binding:"omitempty,min=1"`
	Target      *string `json:"target,omitempty"`
	Description *string `json:"description,omitempty"`
	SortOrder   *int    `json:"sortOrder,omitempty"`
}

// PlanTemplateUpdateRequest 是 PATCH /api/plan-templates/{id} 的入参，全字段可选
// （Node planTemplateSchema.partial()；phase/category 传空串会 400）。
type PlanTemplateUpdateRequest struct {
	Section     *string `json:"section,omitempty" binding:"omitempty,min=1"`
	Title       *string `json:"title,omitempty" binding:"omitempty,min=1"`
	Summary     *string `json:"summary,omitempty"`
	Output      *string `json:"output,omitempty"`
	Badge       *string `json:"badge,omitempty"`
	BadgeTone   *string `json:"badgeTone,omitempty"`
	Phase       *string `json:"phase,omitempty" binding:"omitempty,min=1"`
	Category    *string `json:"category,omitempty" binding:"omitempty,min=1"`
	Priority    *string `json:"priority,omitempty" binding:"omitempty,min=1"`
	Target      *string `json:"target,omitempty"`
	Description *string `json:"description,omitempty"`
	SortOrder   *int    `json:"sortOrder,omitempty"`
}

// PlanTemplateCreateResponse 是 POST /api/plan-templates 的响应体。
type PlanTemplateCreateResponse struct {
	Template PlanTemplateResponse `json:"template"`
}

// PlanTemplateUpdateResponse 是 PATCH /api/plan-templates/{id} 的响应体。
type PlanTemplateUpdateResponse struct {
	Template PlanTemplateResponse `json:"template"`
}

// PlanTemplateDeleteResponse 是 DELETE /api/plan-templates/{id} 的响应体。
type PlanTemplateDeleteResponse struct {
	OK bool   `json:"ok"`
	ID string `json:"id"`
}
