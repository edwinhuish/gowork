// Package capabilities 是插件能力命名空间的目录正本（单一事实来源）。
//
// 宿主动作按能力归类挂载为 app.<ns>.<method>(...) / ctx.<ns>.<method>(...)。
// 目录登记每个能力的权限要求（Perm）与全部方法（动作名、位置参数名、TS 签名、
// 说明），三方共用这一份：
//   - bootstrap：按目录装配动作实现（每个动作必须命中 switch，覆盖关系由
//     装配期结构性保证）；
//   - bridge：调用期按 PermOf 查权限要求——映射显式登记，不从动作名推导；
//   - host：按插件 manifest 的 permissions 过滤出授权清单（GrantedJSON）注入
//     运行期，SDK 据此挂载能力方法；CatalogJSON 供 dump 命令与 sdk.d.ts 生成核对。
//
// 权限串语义：默认形态是插件在 manifest 声明 action:call:<Perm>（或其路径超集
// 前缀），宿主按目录登记的能力级 Perm 判权。参数化权限（Capability.Param）是
// 例外：声明粒度落到参数值——如 secret 能力要求 manifest 逐 key 声明
// secret:<key>，此时 Perm 只是登记占位，判权不走 action:call。
package capabilities

import (
	"encoding/json"
	"strings"

	"example.com/app/internal/plugin/sandbox"
)

// Method 声明一个能力方法。
type Method struct {
	Action string   // 宿主动作名（bridge 注册表 key，如 "storage.read"）
	Name   string   // 能力方法名（app.<ns>.<name> 的 <name>）
	Params []string // 位置参数名（按序映射进 payload 对象；空 = 无参）
	Sig    string   // TS 方法签名文本（生成 d.ts 用，须与 Params 一致）
	Doc    string   // 一句话说明（生成 d.ts 注释用）
}

// Capability 声明一个能力命名空间。
type Capability struct {
	NS      string   // 命名空间名（挂 app/ctx/lctx 顶层）
	Perm    string   // 权限要求键（插件须声明 action:call:<Perm> 或其路径超集前缀）
	Param   string   // 参数化权限的参数名（如 "key"：权限串是 <Perm>:<参数值>）；空 = 无参数化
	Doc     string   // 一句话说明（生成 d.ts 注释用）
	Types   string   // 附带的 TS 类型文本（生成 d.ts 时原样输出；空 = 无）
	Methods []Method // 本命名空间的能力方法
}

// Catalog 是能力目录：宿主现存的全部动作。新增宿主动作时在这里登记
// （NS / Perm / Methods），bootstrap 的 switch 同步挂实现——漏挂即装配 panic。
var Catalog = []Capability{
	{
		NS:   "storage",
		Perm: "storage",
		Doc:  "宿主 app_settings 的命名空间 KV 持久化（键强制 gowork.kv. 前缀，值 ≤64KB）。",
		Methods: []Method{
			{
				Action: "storage.read", Name: "read", Params: []string{"key"},
				Sig: "read(key: string): Promise<{ value: string }>",
				Doc: "读取一个命名空间键；键不存在按 NotFound 报错（插件 catch 后按未初始化处理）。",
			},
			{
				Action: "storage.write", Name: "write", Params: []string{"key", "value"},
				Sig: "write(key: string, value: string): Promise<{ ok: boolean }>",
				Doc: "写入一个命名空间键（值 ≤64KB）。",
			},
		},
	},
	{
		NS:   "crm",
		Perm: "crm.customer",
		Doc:  "宿主 CRM 读写：客户团队口径查询、客户跟进记录写入与改写、以请求身份创建线索（线索归属请求者本人与所在团队）。",
		// Types 是 d.ts 生成脚本原样输出的 TS 类型文本：字段从 internal/dto/customer.go
		// 的 CustomerResponse / CustomerActivityResponse /
		// CustomerIntelligenceSuggestionResponse 的 json tag 抄——指针且带 omitempty
		// 的字段按可选（?:），其余指针按可空（| null）。
		Types: `
export interface CrmCustomerActivity {
  id: string;
  customerId: string;
  type: string;
  content: string;
  operatorId: string;
  operatorName: string;
  nextReminder: string;
  createdAt: string;
  updatedAt?: string;
  editedBy?: string;
}

export interface CrmCustomerIntelligenceSuggestion {
  id: string;
  teamId: string;
  ownerId: string;
  customerId: string;
  status: string;
  createdAt: string;
}

export interface CrmCustomerActivityInput {
  type: 'call' | 'email' | 'whatsapp' | 'wechat' | 'meeting' | 'note';
  content: string;
  nextReminder?: string;
}

export interface CrmCustomerActivityUpdateInput {
  content: string;
}

export interface CrmLeadInput {
  company: string;
  contact?: string;
  country?: string;
  email?: string;
  phone?: string;
  wechat?: string;
  source?: string;
  sourceType?: string;
  sourceChannel?: string;
  sourceCampaign?: string;
  externalId?: string;
  sourceUrl?: string;
  intent?: string;
  stage?: string;
  estimatedAmount?: number;
  nextFollowAt?: string;
  remark?: string;
  inquiryContent?: string;
}

export interface CrmLead {
  id: string;
  company: string;
  contact: string;
  country: string;
  email: string;
  phone: string;
  wechat: string;
  source: string;
  sourceType: string;
  sourceChannel: string;
  sourceCampaign: string;
  externalId: string;
  sourceUrl: string;
  intent: string;
  stage: string;
  status: string;
  ownerId: string;
  teamId: string;
  estimatedAmount: number;
  nextFollowAt: string;
  lastActivityAt: string;
  remark: string;
  inquiryContent: string;
  convertedCustomerId: string;
  convertedDealId: string;
  createdAt: string;
}

export interface CrmLeadCreateResult {
  lead: CrmLead;
  sourceEvent: {
    id: string;
    leadId: string;
    sourceType: string;
    channel: string;
    campaign: string;
    externalId: string;
    sourceUrl: string;
    occurredAt: string;
    receivedAt: string;
    ownerId: string;
    teamId: string;
  };
  duplicate: boolean;
}

export interface CrmCustomer {
  id: string;
  company: string;
  country: string;
  contact: string;
  whatsapp: string;
  whatsappPhone: string;
  wechat: string;
  otherNotes: string;
  ownerId: string;
  ownerName: string;
  teamId: string;
  stage: string;
  amount: number;
  health: number;
  source: string;
  grade: string;
  lifecycleStatus: string;
  hasWonDeal: boolean;
  wonAt: string | null;
  wonByDealId: string;
  nextReminder: string;
  wecomBound: boolean;
  billingName: string;
  companyFullName: string;
  billingAddress: string;
  documentContact: string;
  contactRemark: string;
  phone: string;
  email: string;
  website: string;
  defaultPortDischarge: string;
  defaultIncoterm: string;
  defaultPaymentTerm: string;
  pipelineStage: string;
  pipelineAmount: number;
  activeDealCount: number;
  activities: CrmCustomerActivity[];
  lastActivityAt: string;
  pendingIntelligence: CrmCustomerIntelligenceSuggestion[];
  pendingIntelligenceCount: number;
  wonDealCount: number;
  wonDealAmount: number;
  lastWonAt: string;
  poolStatus: string;
  previousOwnerId: string;
  previousOwnerName: string;
  releasedBy: string;
  releasedByName: string;
  releasedAt: string | null;
  releaseReason: string;
  claimedAt: string | null;
  ownershipVersion: number;
}
`,
		Methods: []Method{
			{
				Action: "crm.customer.list", Name: "list", Params: []string{"scope"},
				Sig:   "list(scope?: 'mine' | 'public' | 'team'): Promise<{ customers: CrmCustomer[]; mineCount: number; publicCount: number }>",
				Doc: "按范围列客户（scope: mine | public | team，缺省 mine；不超过团队口径）。返回包装对象：customers 清单 + mine/public 两个口径计数（dto.CustomerListResponse）。",
			},
			{
				Action: "crm.customer.get", Name: "get", Params: []string{"id"},
				Sig: "get(id: string): Promise<CrmCustomer>",
				Doc: "按 id 取单个客户；不在团队口径内时 404。",
			},
			{
				Action: "crm.customer.read", Name: "read", Params: []string{"id"},
				Sig: "read(id: string): Promise<CrmCustomer>",
				Doc: "按 id 取单个客户（get 的别名，同一实现登记两个动作名）；不在团队口径内时 404。",
			},
			{
				Action: "crm.customer.activity.create", Name: "createActivity", Params: []string{"customerId", "input"},
				Sig: "createActivity(customerId: string, input: CrmCustomerActivityInput): Promise<{ activity: CrmCustomerActivity; customer: CrmCustomer }>",
				Doc: "给客户写一条跟进记录（type: call|email|whatsapp|wechat|meeting|note）；客户不在团队口径内 / 公池时按 404/409 报错。",
			},
			{
				Action: "crm.customer.activity.update", Name: "updateActivity", Params: []string{"customerId", "activityId", "input"},
				Sig: "updateActivity(customerId: string, activityId: string, input: CrmCustomerActivityUpdateInput): Promise<{ activity: CrmCustomerActivity; customer: CrmCustomer }>",
				Doc: "改写客户的一条跟进记录（同日重跑的改写语义：记录不存在或不属于该客户按 404 报错，content 必填）。",
			},
			{
				Action: "crm.lead.create", Name: "createLead", Params: []string{"input"},
				Sig: "createLead(input: CrmLeadInput): Promise<CrmLeadCreateResult>",
				Doc: "按请求身份创建一条线索并登记来源事件（幂等：同一 owner + 渠道 + externalId 重复提交返回已有线索，duplicate=true）；线索归属请求者本人与所在团队。",
			},
		},
	},
	{
		NS:    "secret",
		Perm:  "secret",
		Param: "key",
		Doc:   "宿主密钥表读取（参数化权限：manifest 须逐 key 声明 secret:<key>，未声明的 key 一律拒绝；key 还须在宿主密钥配置里存在）。",
		Methods: []Method{
			{
				Action: "secret.get", Name: "get", Params: []string{"key"},
				Sig: "get(key: string): Promise<{ value: string }>",
				Doc: "读取一个宿主密钥；密钥不存在按 NotFound 报错。",
			},
		},
	},
	{
		NS:   "job",
		Perm: "job.schedule",
		Doc:  "定时任务注册资格声明（占位：目录先固化权限路径与动作语义，宿主侧真实调度尚未实现，调用返回未实现错误）。",
		Methods: []Method{
			{
				Action: "job.schedule", Name: "schedule", Params: []string{"spec", "handler"},
				Sig: "schedule(spec: string, handler: string): Promise<{ ok: boolean }>",
				Doc: "声明一个定时任务（spec 是触发规则、handler 是处理函数标识）；宿主调度实现前调用一律报「未实现」。",
			},
		},
	},
	{
		NS:   "http",
		Perm: "http.request",
		Doc:  "宿主代理的出站 HTTP 请求（域名须在宿主白名单 plugin.allowed_http_hosts 内；私网段与云元数据地址一律拒绝）。",
		Types: `
export interface HttpRequestOptions {
  url: string;
  method?: string;
  headers?: Record<string, string>;
  body?: string;
}

export interface HttpResponse {
  status: number;
  headers: Record<string, string>;
  body: string;
}
`,
		Methods: []Method{
			{
				Action: "http.request", Name: "request", Params: []string{"options"},
				Sig: "request(options: HttpRequestOptions): Promise<HttpResponse>",
				Doc: "发起一次出站 HTTP 请求并返回完整响应（状态码、响应头、1MB 内的响应体）。",
			},
		},
	},
}

// Reserved 是封闭保留字表（与 sdk.ts 侧一致）：能力命名空间不许与之撞名。
//   - PluginApp / Context 现有键：name/version/basePath/router/on/req/
//     json/html/text/binary/file/redirect/empty/send/sendStatus/status/header/
//     type/set/get；
//   - call 是已删除 API 的防复活保留；kv 是已下线能力的防复活保留（存储键
//     前缀 gowork.kv. 仍在用，也防同名能力回归）；logger 是已删除 API 的
//     防复活保留（插件日志走引擎注入的 console）；
//   - net/cache/secrets（复数）是 sandbox 权限类别词汇；
//   - fs/exec/jsenv/websocket 是系统能力命名空间预留（本目录尚未登记能力，
//     先占保留字）；storage/crm/secret/job/http 是已用业务命名空间。
var Reserved = []string{
	"basePath", "binary", "call", "cache", "crm", "empty", "exec", "file", "fs",
	"get", "header", "html", "http", "job", "json", "jsenv", "kv", "logger",
	"name", "net", "on", "redirect", "req", "router", "secret", "send",
	"sendStatus", "set", "status", "storage", "text", "type", "version",
	"websocket",
}

// usedNamespaces 是 Reserved 中已被本目录占用的业务命名空间：init 的保留字
// 校验对它们豁免，其余保留字一律不许用作能力命名空间——call/kv 是防复活
// 保留，net/cache/secrets 是权限类别词汇，fs/exec/jsenv/websocket 是系统
// 命名空间预留，撞上即装配期 panic。
var usedNamespaces = map[string]bool{"storage": true, "crm": true, "secret": true, "job": true, "http": true}

func init() {
	reserved := make(map[string]bool, len(Reserved))
	for _, r := range Reserved {
		reserved[r] = true
	}
	ns := make(map[string]bool, len(Catalog))
	for _, c := range Catalog {
		if ns[c.NS] {
			panic("capabilities: 能力命名空间重复登记: " + c.NS)
		}
		ns[c.NS] = true
		if reserved[c.NS] && !usedNamespaces[c.NS] {
			panic("capabilities: 能力命名空间 " + c.NS + " 与保留字冲突")
		}
	}
}

// PermOf 查动作所属能力的权限要求键；未入目录返回 ""（调用方回退按动作名判权）。
// 注意参数化能力（如 secret）的 Perm 只是登记占位，实际判权在 bridge 按
// <Perm>:<参数值> 逐项匹配，不走这里的返回值。
func PermOf(action string) string {
	for _, c := range Catalog {
		for _, m := range c.Methods {
			if m.Action == action {
				return c.Perm
			}
		}
	}
	return ""
}

// GrantMethod 是一个已授权的能力方法（授权清单的最小单元：SDK 挂载所需字段）。
type GrantMethod struct {
	Name   string   `json:"name"`
	Action string   `json:"action"`
	Params []string `json:"params"`
}

// Grant 是一个已授权的能力命名空间。
type Grant struct {
	NS string `json:"ns"`
	// Keys 是参数化能力声明到的参数值集合（如 secret 的密钥 key）；非参数化
	// 能力为 nil（JSON 里不出现）。SDK 与宿主据此圈定可用的参数范围。
	Keys    []string      `json:"keys,omitempty"`
	Methods []GrantMethod `json:"methods"`
}

// Granted 按插件的 manifest permissions 过滤能力目录，按目录顺序返回。
//
// 默认能力看权限串 action:call:<Perm>（或其路径超集前缀）是否被声明覆盖；
// 参数化能力（Param 非空）看 <Perm>:<参数值> 是否被逐个声明——声明集为空时
// 不授权（没有「全量密钥」这种粗粒度声明）。参数化授权把声明到的参数值带回
// Grant.Keys。
func Granted(perms []string) []Grant {
	var out []Grant
	for _, c := range Catalog {
		g := Grant{NS: c.NS, Methods: make([]GrantMethod, 0, len(c.Methods))}
		if c.Param != "" {
			g.Keys = declaredKeys(perms, c.Perm)
			if len(g.Keys) == 0 {
				continue
			}
		} else if !sandbox.AllowsCall(perms, c.Perm) {
			continue
		}
		for _, m := range c.Methods {
			params := m.Params
			if params == nil {
				params = []string{}
			}
			g.Methods = append(g.Methods, GrantMethod{Name: m.Name, Action: m.Action, Params: params})
		}
		out = append(out, g)
	}
	return out
}

// declaredKeys 收集权限串 <perm>:<key> 形态的声明值（精确逐项，无通配）。
func declaredKeys(perms []string, perm string) []string {
	prefix := perm + ":"
	var keys []string
	for _, p := range perms {
		if strings.HasPrefix(p, prefix) {
			if k := strings.TrimPrefix(p, prefix); k != "" {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// GrantedJSON 返回授权清单的紧凑 JSON（空清单返回 "[]" 而不是 "null"）；运行期
// 注入 default 引擎的 __capabilities 全局（SDK 解析后挂载能力命名空间），形状：
//
//	[{"ns":"storage","methods":[{"name":"read","action":"storage.read","params":["key"]}]},
//	 {"ns":"secret","keys":["twilio_auth_token"],"methods":[...]}]
func GrantedJSON(perms []string) string {
	grants := Granted(perms)
	if grants == nil {
		grants = []Grant{}
	}
	b, err := json.Marshal(grants)
	if err != nil {
		return "[]" // 目录内容均为静态文本，序列化失败只可能是内部缺陷
	}
	return string(b)
}

// catalogMethod / catalogCapability 是 CatalogJSON 的输出形状（与授权清单解耦：
// 目录版带 sig / doc / types / param，授权版只带挂载所需字段）。
type catalogMethod struct {
	Action string   `json:"action"`
	Name   string   `json:"name"`
	Params []string `json:"params"`
	Sig    string   `json:"sig"`
	Doc    string   `json:"doc"`
}

type catalogCapability struct {
	NS      string          `json:"ns"`
	Perm    string          `json:"perm"`
	Param   string          `json:"param,omitempty"`
	Doc     string          `json:"doc"`
	Types   string          `json:"types,omitempty"`
	Methods []catalogMethod `json:"methods"`
}

// CatalogJSON 返回完整目录 JSON（含 reserved 与 sig），供 dump 命令输出与
// sdk.d.ts 生成核对，形状：
//
//	{"reserved":[...],"capabilities":[{"ns":"storage","perm":"storage","doc":"...",
//	  "methods":[{"action":"storage.read","name":"read","params":["key"],"sig":"...",
//	  "doc":"..."}]},{"ns":"secret","perm":"secret","param":"key",...}]}
func CatalogJSON() string {
	out := struct {
		Reserved     []string            `json:"reserved"`
		Capabilities []catalogCapability `json:"capabilities"`
	}{Reserved: Reserved, Capabilities: []catalogCapability{}}
	for _, c := range Catalog {
		cc := catalogCapability{NS: c.NS, Perm: c.Perm, Param: c.Param, Doc: c.Doc, Types: c.Types, Methods: []catalogMethod{}}
		for _, m := range c.Methods {
			params := m.Params
			if params == nil {
				params = []string{}
			}
			cc.Methods = append(cc.Methods, catalogMethod{
				Action: m.Action, Name: m.Name, Params: params, Sig: m.Sig, Doc: m.Doc,
			})
		}
		out.Capabilities = append(out.Capabilities, cc)
	}
	b, err := json.Marshal(out)
	if err != nil {
		panic("capabilities: 目录序列化失败: " + err.Error())
	}
	return string(b)
}
