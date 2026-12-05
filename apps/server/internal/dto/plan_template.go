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
	UpdatedAt   string `json:"updatedAt"`
}

// PlanTemplateListResponse 是 GET /api/plan-templates 的响应体：{templates: [...]}。
type PlanTemplateListResponse struct {
	Templates []PlanTemplateResponse `json:"templates"`
}
