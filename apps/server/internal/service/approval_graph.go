package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"

	"example.com/app/internal/dto"
)

// 本文件移植 Node 参考实现 iam/approval-graph.ts：流程图的规范化、校验、
// 条件求值与「下一个审批节点」推进。与 Node 的偏差：position 只保留 x/y，
// 输入的未知字段一律丢弃（Go 的 DTO 是强类型）。

// approvalGraphNode / approvalGraphEdge 是内存里的图结构（校验与推进都在内存做）。
type approvalGraphNode struct {
	ID               string          `json:"id"`
	Type             string          `json:"type"`
	Name             string          `json:"name"`
	X                float64         `json:"x"`
	Y                float64         `json:"y"`
	ApproverStrategy string          `json:"approverStrategy"`
	ApproverConfig   json.RawMessage `json:"approverConfig"`
	ApprovalMode     string          `json:"approvalMode"`
	Config           json.RawMessage `json:"config"`
	SortOrder        int             `json:"sortOrder"`
}

type approvalGraphEdge struct {
	ID        string                  `json:"id"`
	Source    string                  `json:"source"`
	Target    string                  `json:"target"`
	Label     string                  `json:"label"`
	Priority  int                     `json:"priority"`
	Condition *approvalGraphCondition `json:"condition,omitempty"`
}

type approvalGraphCondition struct {
	Field    string          `json:"field"`
	Operator string          `json:"operator"`
	Value    json.RawMessage `json:"value,omitempty"`
}

type approvalGraph struct {
	Nodes []approvalGraphNode `json:"nodes"`
	Edges []approvalGraphEdge `json:"edges"`
}

var approvalNodeTypes = map[string]bool{
	"start": true, "approval": true, "condition": true,
	"cc": true, "automation": true, "end": true,
}

var approvalOperators = map[string]bool{
	"equals": true, "not_equals": true, "greater_than": true, "greater_or_equal": true,
	"less_than": true, "less_or_equal": true, "contains": true, "in": true, "exists": true,
}

func approvalGraphID(prefix string) string {
	return prefix + "_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:24]
}

func approvalDefaultNodeName(typ string, index int) string {
	switch typ {
	case "start":
		return "发起申请"
	case "condition":
		return "条件判断"
	case "cc":
		return "抄送通知"
	case "automation":
		return "自动动作"
	case "end":
		return "流程结束"
	default:
		return fmt.Sprintf("第 %d 级审批", index+1)
	}
}

// normalizeApprovalGraph 规范化用户输入：补默认值、过滤无头连线；
// 没有 start/end 的「纯审批人列表」输入会自动包上开始与结束节点。
func normalizeApprovalGraph(req *dto.ApprovalWorkflowRequest) approvalGraph {
	nodes := make([]approvalGraphNode, 0, len(req.Nodes))
	for i := range req.Nodes {
		in := &req.Nodes[i]
		typ := in.Type
		if !approvalNodeTypes[typ] {
			typ = "approval"
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = approvalDefaultNodeName(typ, i)
		}
		strategy := strings.TrimSpace(in.ApproverStrategy)
		if strategy == "" {
			strategy = "requester_manager"
		}
		mode := in.ApprovalMode
		if mode != "single" && mode != "all" && mode != "any" {
			mode = "single"
		}
		sortOrder := i + 1
		if in.SortOrder != nil {
			sortOrder = *in.SortOrder
		}
		cfg := in.ApproverConfig
		if len(cfg) == 0 {
			cfg = json.RawMessage("{}")
		}
		nodeCfg := in.Config
		if len(nodeCfg) == 0 {
			nodeCfg = json.RawMessage("{}")
		}
		nodeID := strings.TrimSpace(in.ID)
		if nodeID == "" {
			nodeID = approvalGraphID("apnode")
		}
		nodes = append(nodes, approvalGraphNode{
			ID: nodeID, Type: typ, Name: name,
			X: in.PositionX, Y: in.PositionY,
			ApproverStrategy: strategy, ApproverConfig: cfg,
			ApprovalMode: mode, Config: nodeCfg, SortOrder: sortOrder,
		})
	}

	edges := make([]approvalGraphEdge, 0, len(req.Edges))
	for i := range req.Edges {
		in := &req.Edges[i]
		source, target := strings.TrimSpace(in.Source), strings.TrimSpace(in.Target)
		if source == "" || target == "" {
			continue
		}
		edgeID := strings.TrimSpace(in.ID)
		if edgeID == "" {
			edgeID = approvalGraphID("apedge")
		}
		priority := in.Priority
		if priority == 0 {
			priority = i + 1
		}
		edge := approvalGraphEdge{
			ID: edgeID, Source: source, Target: target,
			Label: strings.TrimSpace(in.Label), Priority: priority,
		}
		if c := in.Condition; c != nil && strings.TrimSpace(c.Field) != "" {
			op := c.Operator
			if !approvalOperators[op] {
				op = "equals"
			}
			edge.Condition = &approvalGraphCondition{
				Field: strings.TrimSpace(c.Field), Operator: op, Value: c.Value,
			}
		}
		edges = append(edges, edge)
	}

	hasExplicitGraph := false
	for i := range nodes {
		if nodes[i].Type != "approval" {
			hasExplicitGraph = true
			break
		}
	}
	if len(edges) > 0 {
		hasExplicitGraph = true
	}
	if !hasExplicitGraph && len(nodes) > 0 {
		start := approvalGraphNode{
			ID: approvalGraphID("apnode"), Type: "start", Name: "发起申请",
			X: 80, Y: 180, ApproverConfig: json.RawMessage("{}"), Config: json.RawMessage("{}"),
		}
		end := approvalGraphNode{
			ID: approvalGraphID("apnode"), Type: "end", Name: "流程结束",
			X: 300 + float64(len(nodes)+1)*220, Y: 180,
			ApproverConfig: json.RawMessage("{}"), Config: json.RawMessage("{}"),
			SortOrder: len(nodes) + 2,
		}
		for i := range nodes {
			nodes[i].X = 300 + float64(i)*220
			nodes[i].Y = 180
			nodes[i].SortOrder = i + 2
		}
		all := append([]approvalGraphNode{start}, nodes...)
		all = append(all, end)
		nodes = all
		for i := 0; i < len(nodes)-1; i++ {
			edges = append(edges, approvalGraphEdge{
				ID: approvalGraphID("apedge"), Source: nodes[i].ID, Target: nodes[i+1].ID,
				Priority: i + 1,
			})
		}
	}
	return approvalGraph{Nodes: nodes, Edges: edges}
}

// validateApprovalGraph 对齐 Node 的校验规则，issues 文案逐字对拍。
func validateApprovalGraph(g approvalGraph) []string {
	var issues []string
	seen := map[string]bool{}
	if len(g.Nodes) < 3 {
		issues = append(issues, "流程至少需要开始、一个处理节点和结束节点")
	}
	if len(g.Nodes) > 60 {
		issues = append(issues, "单个流程最多支持 60 个节点")
	}
	if len(g.Edges) > 120 {
		issues = append(issues, "单个流程最多支持 120 条连线")
	}
	for i := range g.Nodes {
		if seen[g.Nodes[i].ID] {
			issues = append(issues, fmt.Sprintf("节点 ID 重复：%s", g.Nodes[i].ID))
		}
		seen[g.Nodes[i].ID] = true
	}
	var start, end *approvalGraphNode
	for i := range g.Nodes {
		if g.Nodes[i].Type == "start" {
			if start == nil {
				s := g.Nodes[i]
				start = &s
			}
		}
		if g.Nodes[i].Type == "end" {
			if end == nil {
				e := g.Nodes[i]
				end = &e
			}
		}
	}
	if start == nil || countType(g, "start") != 1 {
		issues = append(issues, "流程必须且只能有一个开始节点")
	}
	if end == nil || countType(g, "end") != 1 {
		issues = append(issues, "流程必须且只能有一个结束节点")
	}

	outgoing := map[string][]*approvalGraphEdge{}
	incoming := map[string][]*approvalGraphEdge{}
	edgeKeys := map[string]bool{}
	for i := range g.Edges {
		e := &g.Edges[i]
		if !seen[e.Source] || !seen[e.Target] {
			issues = append(issues, "存在连接到已删除节点的连线")
		}
		if e.Source == e.Target {
			issues = append(issues, "节点不能连接到自身")
		}
		key := e.Source + ":" + e.Target
		if edgeKeys[key] {
			issues = append(issues, "相同节点之间不能重复连线")
		}
		edgeKeys[key] = true
		outgoing[e.Source] = append(outgoing[e.Source], e)
		incoming[e.Target] = append(incoming[e.Target], e)
	}
	if start != nil && len(incoming[start.ID]) > 0 {
		issues = append(issues, "开始节点不能有入口连线")
	}
	if end != nil && len(outgoing[end.ID]) > 0 {
		issues = append(issues, "结束节点不能有出口连线")
	}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if n.Type != "start" && len(incoming[n.ID]) == 0 {
			issues = append(issues, fmt.Sprintf("“%s”没有入口连线", n.Name))
		}
		if n.Type != "end" && len(outgoing[n.ID]) == 0 {
			issues = append(issues, fmt.Sprintf("“%s”没有出口连线", n.Name))
		}
		if n.Type == "condition" {
			branches := outgoing[n.ID]
			if len(branches) < 2 {
				issues = append(issues, fmt.Sprintf("条件节点“%s”至少需要两个分支", n.Name))
			}
			hasDefault := false
			for _, b := range branches {
				if b.Condition == nil {
					hasDefault = true
					break
				}
			}
			if !hasDefault {
				issues = append(issues, fmt.Sprintf("条件节点“%s”需要一个默认分支", n.Name))
			}
		}
		if n.Type == "approval" {
			switch n.ApproverStrategy {
			case "specific_member", "role_in_tenant", "requester_manager", "permission_holder":
			default:
				issues = append(issues, fmt.Sprintf("审批节点“%s”的审批人规则无效", n.Name))
			}
		}
	}

	if start != nil {
		visiting := map[string]bool{}
		visited := map[string]bool{}
		cycle := false
		var walk func(nodeID string)
		walk = func(nodeID string) {
			if visiting[nodeID] {
				cycle = true
				return
			}
			if visited[nodeID] {
				return
			}
			visiting[nodeID] = true
			for _, e := range outgoing[nodeID] {
				walk(e.Target)
			}
			visiting[nodeID] = false
			visited[nodeID] = true
		}
		walk(start.ID)
		if cycle {
			issues = append(issues, "当前流程存在循环连线，审批流只能向前推进")
		}
		var unreachable []string
		for i := range g.Nodes {
			if !visited[g.Nodes[i].ID] {
				unreachable = append(unreachable, g.Nodes[i].Name)
			}
		}
		if len(unreachable) > 0 {
			issues = append(issues, fmt.Sprintf("存在不可到达节点：%s", strings.Join(unreachable, "、")))
		}
	}

	// 去重后保持顺序（对齐 Node 的 [...new Set(issues)]）。
	out := issues[:0]
	dup := map[string]bool{}
	for _, s := range issues {
		if !dup[s] {
			dup[s] = true
			out = append(out, s)
		}
	}
	return out
}

func countType(g approvalGraph, typ string) int {
	n := 0
	for i := range g.Nodes {
		if g.Nodes[i].Type == typ {
			n++
		}
	}
	return n
}

// graphByID 按节点 ID 建索引。
func graphByID(g approvalGraph) map[string]*approvalGraphNode {
	m := make(map[string]*approvalGraphNode, len(g.Nodes))
	for i := range g.Nodes {
		m[g.Nodes[i].ID] = &g.Nodes[i]
	}
	return m
}

// sortedOutgoing 按 priority 升序取某节点的全部出边。
func sortedOutgoing(g approvalGraph, nodeID string) []approvalGraphEdge {
	var list []approvalGraphEdge
	for i := range g.Edges {
		if g.Edges[i].Source == nodeID {
			list = append(list, g.Edges[i])
		}
	}
	sort.SliceStable(list, func(a, b int) bool { return list[a].Priority < list[b].Priority })
	return list
}

// evaluateApprovalCondition 求值条件（对齐 Node 的 evaluateApprovalCondition）。
func evaluateApprovalCondition(c *approvalGraphCondition, context map[string]any) bool {
	if c == nil {
		return true
	}
	actual := approvalPathValue(context, c.Field)
	expected := anyValue(c.Value)
	switch c.Operator {
	case "exists":
		return actual != nil && fmt.Sprintf("%v", actual) != ""
	case "not_equals":
		return approvalStringOf(actual) != approvalStringOf(expected)
	case "greater_than":
		return approvalNumOf(actual) > approvalNumOf(expected)
	case "greater_or_equal":
		return approvalNumOf(actual) >= approvalNumOf(expected)
	case "less_than":
		return approvalNumOf(actual) < approvalNumOf(expected)
	case "less_or_equal":
		return approvalNumOf(actual) <= approvalNumOf(expected)
	case "contains":
		if arr, ok := actual.([]any); ok {
			want := approvalStringOf(expected)
			for _, v := range arr {
				if approvalStringOf(v) == want {
					return true
				}
			}
			return false
		}
		return strings.Contains(approvalStringOf(actual), approvalStringOf(expected))
	case "in":
		if arr, ok := expected.([]any); ok {
			got := approvalStringOf(actual)
			for _, v := range arr {
				if approvalStringOf(v) == got {
					return true
				}
			}
			return false
		}
		got := approvalStringOf(actual)
		for _, item := range strings.Split(approvalStringOf(expected), ",") {
			if strings.TrimSpace(item) == got {
				return true
			}
		}
		return false
	default: // equals
		return approvalStringOf(actual) == approvalStringOf(expected)
	}
}

// approvalPathValue 按 a.b.c 取嵌套字段。
func approvalPathValue(source map[string]any, path string) any {
	cur := any(source)
	for _, key := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[key]
	}
	return cur
}

func approvalStringOf(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if b, err := json.Marshal(v); err == nil {
		return string(b)
	}
	return fmt.Sprintf("%v", v)
}

func approvalNumOf(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case float64:
		return x
	case json.Number:
		f, _ := x.Float64()
		return f
	case string:
		var f float64
		fmt.Sscanf(strings.TrimSpace(x), "%g", &f)
		return f
	case bool:
		if x {
			return 1
		}
		return 0
	default:
		var f float64
		b, err := json.Marshal(v)
		if err == nil && json.Unmarshal(b, &f) == nil {
			return f
		}
		return 0
	}
}

// anyValue 把 JSON 原始值解成 any（数字 → float64，字符串 → string，其余原样）。
func anyValue(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

// nextApprovalNode 从 fromNodeId 出发找第一个 approval 节点（条件分支按上下文求值）。
func nextApprovalNode(g approvalGraph, fromNodeID string, context map[string]any) *approvalGraphNode {
	byID := graphByID(g)
	currentID := fromNodeID
	seenNode := map[string]bool{}
	for currentID != "" && !seenNode[currentID] {
		seenNode[currentID] = true
		current, ok := byID[currentID]
		if !ok {
			return nil
		}
		if current.Type == "approval" {
			return current
		}
		if current.Type == "end" {
			return nil
		}
		branches := sortedOutgoing(g, current.ID)
		var edge *approvalGraphEdge
		if current.Type == "condition" {
			for i := range branches {
				if branches[i].Condition != nil && evaluateApprovalCondition(branches[i].Condition, context) {
					edge = &branches[i]
					break
				}
			}
			if edge == nil {
				for i := range branches {
					if branches[i].Condition == nil {
						edge = &branches[i]
						break
					}
				}
			}
		} else if len(branches) > 0 {
			edge = &branches[0]
		}
		if edge == nil {
			return nil
		}
		currentID = edge.Target
	}
	return nil
}

// nextApprovalNodeAfter 找完成后（completedNodeId）要推进到的下一个审批节点。
func nextApprovalNodeAfter(g approvalGraph, completedNodeID string, context map[string]any) *approvalGraphNode {
	branches := sortedOutgoing(g, completedNodeID)
	var edge *approvalGraphEdge
	for i := range branches {
		if branches[i].Condition != nil && evaluateApprovalCondition(branches[i].Condition, context) {
			edge = &branches[i]
			break
		}
	}
	if edge == nil {
		for i := range branches {
			if branches[i].Condition == nil {
				edge = &branches[i]
				break
			}
		}
	}
	if edge == nil {
		return nil
	}
	return nextApprovalNode(g, edge.Target, context)
}

// graphStartNode 取开始节点；没有则返回 nil。
func graphStartNode(g approvalGraph) *approvalGraphNode {
	for i := range g.Nodes {
		if g.Nodes[i].Type == "start" {
			return &g.Nodes[i]
		}
	}
	return nil
}

// workflowMatches 判断流程的触发配置是否命中上下文（对齐 Node 的 workflowMatches）。
func workflowMatches(triggerConfig map[string]any, context map[string]any) bool {
	if v, ok := triggerConfig["enabled"].(bool); ok && !v {
		return false
	}
	raw, _ := triggerConfig["conditions"].([]any)
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		field, _ := m["field"].(string)
		op, _ := m["operator"].(string)
		if !approvalOperators[op] {
			op = "equals"
		}
		value, _ := json.Marshal(m["value"])
		if !evaluateApprovalCondition(&approvalGraphCondition{Field: field, Operator: op, Value: value}, context) {
			return false
		}
	}
	return true
}
