// Package bootstrap 负责依赖装配：把配置、基础设施、仓储、服务、handler 串起来。
//
// 组装逻辑集中在这一处，好处是依赖关系一眼可见，也避免各处 New 满天飞。
// 将来依赖复杂度上升，可以平滑替换成 wire 生成。
package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/config"
	"example.com/app/internal/dto"
	"example.com/app/internal/handler"
	"example.com/app/internal/infra/cache"
	"example.com/app/internal/infra/database"
	"example.com/app/internal/infra/filestorage"
	"example.com/app/internal/infra/logger"
	"example.com/app/internal/infra/scheduler"
	"example.com/app/internal/infra/sse"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	pluginbridge "example.com/app/internal/plugin/bridge"
	"example.com/app/internal/plugin/capabilities"
	pluginhost "example.com/app/internal/plugin/host"
	"example.com/app/internal/repository"
	"example.com/app/internal/server"
	"example.com/app/internal/server/ctxs"
	"example.com/app/internal/service"
)

// App 持有进程级资源，供 main 启动与优雅退出使用。
type App struct {
	Config *config.Config
	// Server 是 HTTP 层的成品（路由 + 中间件 + 文档），对外只给 Handler()。
	Server *server.Server
	DB     *gorm.DB
	Cache  cache.Cache
	// Tx 把一次跨仓储的写入收进同一个事务。仓储从 ctx 取连接，所以只要在最外层
	// 套一次 Transaction，里面所有仓储调用自动加入，不会漏掉某一条写。
	//
	// 示例服务都是单表写入，不需要它；它作为装配产物交出去，供接业务时使用。
	Tx repository.TxManager
	// Sched 是进程内定时任务调度器（infra/scheduler）。Start 在 main 里调用；
	// Stop 已并入 Close，按注册的倒序等待在跑的执行结束。
	Sched *scheduler.Scheduler
	// PluginHost 是插件宿主（internal/plugin/host）；配置未启用时为 nil。
	PluginHost *pluginhost.Host
	// Events 是进程内 SSE 事件总线（infra/sse）：测试与后续功能直接向它
	// Publish，流式端点消费同一个实例。
	Events *sse.Hub
	Log    *slog.Logger
}

// models 是全部需要同步结构的模型。
//
// 集中声明一次：结构同步、将来的备份与迁移都读同一份清单，
// 分开写必然漏表——而漏表的表现是「第一次写入这张表时 no such table」。
//
// 只列「结构由本服务建」的表：连接既有库（auto_migrate=false）时这份清单不生效，
// 表结构由既有系统维护。
var models = []any{
	&model.User{},
	&model.Customer{},
	&model.CustomerActivity{},
	&model.Deal{},
	&model.WhatsAppBinding{},
	&model.CustomerIntelligenceSuggestion{},
	&model.Supplier{},
	&model.Lead{},
	&model.DealEvent{},
	&model.Todo{},
	&model.Memo{},
	&model.PlanTask{},
	&model.PlanTemplate{},
	&model.Peer{},
	&model.Competitor{},
	&model.CaseStudy{},
	&model.Problem{},
	&model.Product{},
	&model.TeamSystemSettings{},
	&model.AppSetting{},
	&model.Shipment{},
	&model.CommissionProduct{},
	&model.CommissionRule{},
	&model.MonthlySalesRecord{},
	&model.SalesRecordAudit{},
	&model.CommissionCalculation{},
	&model.CommissionItem{},
	// 以下五张表在迁移前由 Node 侧维护；本服务的操作是只读，但新库（含测试）需要能建表。
	&model.TradeDocument{},
	&model.DocumentDefaultProfile{},
	&model.CompanyProfile{},
	&model.DocumentLetterhead{},
	&model.DocumentStamp{},
	&model.DocumentSignature{},
	// 考试域六张表同样来自既有库，只读；新库需要能建表。
	&model.Exam{},
	&model.ExamQuestion{},
	&model.ExamQuestionLink{},
	&model.ExamAttempt{},
	&model.ExamAssignment{},
	&model.ExamSnapshot{},
	// 仪表盘、导入导出与 AI 配置读取的表同样来自既有库，只读；新库需要能建表。
	&model.KnowledgeAsset{},
	&model.WecomMessage{},
	&model.ImportExportJob{},
	&model.AiModelConfig{},
	&model.OcrJob{},
	// 知识库素材的关联订单读取 orders / order_files；订单写端点（契约 6i.1）另需
	// order_items 与 order_events 两张表。
	&model.Order{},
	&model.OrderItem{},
	&model.OrderEvent{},
	&model.OrderFile{},
	// 网站商机读取 website_opportunities；同样来自既有库，只读。
	&model.WebsiteOpportunity{},
	// 提醒规则：仪表盘要读已启用的提醒数，同样来自既有库；新库需要能建表。
	&model.Reminder{},
	// 线索写端点（契约 6a 节）：跟进留痕与来源事件两张表。
	&model.LeadActivity{},
	&model.LeadSourceEvent{},
	// 线索发信（契约 6x 节，批次 F4）：发信台账与外联触点两张表。
	&model.OutboundEmailLog{},
	&model.ProspectTouchpoint{},
	// 成员与组织域（TODO C1）：租户、成员身份、组织树、角色与授权审计。
	&model.Tenant{},
	&model.TenantMembership{},
	&model.OrganizationUnit{},
	&model.OrganizationMembership{},
	&model.Role{},
	&model.MemberRoleAssignment{},
	&model.Permission{},
	&model.RolePermissionBinding{},
	&model.AuthorizationRevision{},
	// 临时授权与审计（TODO C3）：member_permission_grants。
	&model.MemberPermissionGrant{},
	&model.AuthorizationAuditEvent{},
	&model.PlatformOperator{},
	&model.ApprovalTask{},
	// 审批域（TODO C4）：流程定义/版本/节点、实例、任务、动作留痕与出站事件。
	&model.ApprovalWorkflowDefinition{},
	&model.ApprovalWorkflowVersion{},
	&model.ApprovalNode{},
	&model.ApprovalInstance{},
	&model.ApprovalAction{},
	&model.ApprovalOutboxEvent{},
	// 文件中心（TODO D3）：files 与 upload_sessions 两张表。
	&model.StoredFile{},
	&model.UploadSession{},
	// 邮件中心（TODO D5）：账号配置、同步落库的邮件与每文件夹同步游标。
	&model.MailAccount{},
	&model.MailMessage{},
	&model.MailSyncState{},
	// 平台管理面（TODO F1）：平台角色/权限/运维角色分配、审计、支持申请与会话、
	// 租户生命周期留痕。platform_operators 在 TODO C3 已注册。
	&model.PlatformRole{},
	&model.PlatformRolePermission{},
	&model.PlatformOperatorRoleAssignment{},
	&model.PlatformAuditEvent{},
	&model.SupportAccessRequest{},
	&model.SupportSession{},
	&model.TenantLifecycleEvent{},
}

// New 完成全部装配。任何一步失败都直接返回，避免带病启动。
//
// version 由 main 传入（构建期注入），只用于 OpenAPI 文档里的版本号。
func New(cfg *config.Config, version string) (*App, error) {
	log := logger.New(cfg.Log.Level, cfg.Log.Format)
	slog.SetDefault(log)

	db, err := database.Open(cfg.Database, log)
	if err != nil {
		return nil, err
	}

	if cfg.Database.AutoMigrate {
		if err := database.AutoMigrate(db, models...); err != nil {
			_ = database.Close(db)
			return nil, err
		}
		log.Info("数据库结构已同步")
	}
	c, err := cache.New(cfg.Cache, log)
	if err != nil {
		_ = database.Close(db)
		return nil, fmt.Errorf("初始化缓存: %w", err)
	}

	// ---- 数据访问层 ----
	userRepo := repository.NewUserRepository(db)
	// 跨仓储的写入走它：ctx 里带事务，仓储按 ctx 自动加入。
	// 示例服务是单表写入，用不到；接业务时把 txs 传给需要多处落库的服务。
	txs := repository.NewTxManager(db)
	// 连接既有库时启动期真读一次：只 ping 通不代表表名、主键类型、列名都对得上。
	// 这一步失败就退出，避免带着一个「连上了但查不出东西」的连接对外服务。
	// auto_migrate=false 说明表结构不是本服务建的（既有库），值得做这次真实读验证。
	if !cfg.Database.AutoMigrate {
		// 用一个必然查不到的主键去读一次：只 ping 通不代表表名、主键类型、列名都对得上。
		// 查得到或查不到都算连通，其余错误（表不存在、列不匹配）就让进程带错误退出。
		if _, err := userRepo.FindByID(context.Background(), ""); err != nil &&
			!errors.Is(err, errs.ErrNotFound) {
			_ = database.Close(db)
			_ = c.Close()
			return nil, fmt.Errorf("读取既有库 users: %w", err)
		}
		log.Info("既有库 users 已连通")
	}

	// ---- 业务层 ----
	authSvc := service.NewAuthService(userRepo, c, service.AuthConfig{
		Secret:       cfg.JWT.Secret,
		Expire:       cfg.JWT.ExpireDuration(),
		MaxLoginFail: 5,
	}, service.WithAuthLogger(log))

	userSvc := service.NewUserService(userRepo)

	// IAM 快照（TODO C5 三态一致性）：platform_operators 有行 → platform；
	// tenant_memberships 有 active 行 → iam（权限聚合走 iamMgmtSvc.ResolvePermissionScopes
	// 求值正本）；都没有 → legacy_compatibility（按 users.role 展开）。表缺失 / 查询报错
	// 逐级降级，最终 fallback legacy，不报错。iamMgmtSvc 在下方构造，此处先用占位再补。
	iamRepo := repository.NewIamRepository(db)

	// 客户列表与写端点：客户仓储 + 账号仓储拼出可见性与派生字段（ownerName / operatorName 要查 users），
	// 写端点用 txs 包事务。
	customerRepo := repository.NewCustomerRepository(db)
	customerSvc := service.NewCustomerService(customerRepo, userRepo, txs)

	// 供应商：团队共享资产，读写只按 teamId 过滤（契约 5c 节）；写端点用 txs 包事务。
	supplierRepo := repository.NewSupplierRepository(db)
	supplierSvc := service.NewSupplierService(supplierRepo, txs)

	// 商机列表与写端点：{deals, events}，事件补 operatorName（复用 userRepo 批量取姓名）。
	// 写端点复用客户可写校验（注入 customerRepo），用 txs 包事务。
	// dealRepo 先于 leadSvc 构造：线索转化要往客户名下建商机、写商机事件。
	dealRepo := repository.NewDealRepository(db)
	dealSvc := service.NewDealService(dealRepo, userRepo, customerRepo, txs)

	// 线索：列表复用客户可见性规则（canSeeOwner）；写端点用 txs 包事务（契约 6a 节）。
	// 批次 2 起还要 customers / deals / users 三个仓储：指派要查接收人与姓名，
	// 转化要按 id 查客户、建商机与事件。
	// 批次 F4 起再注入发信四件套（契约 6x 节）：mailRepo 读邮件账号、outbound
	// 维护发信台账与触点、opps 定位搜客血缘候选、mailSvc 派发 SMTP（D5 邮件中心），
	// 所以 mailSvc 的构造必须上移到 leadSvc 之前。
	leadRepo := repository.NewLeadRepository(db)
	mailRepo := repository.NewMailRepository(db)
	mailSvc := service.NewMailService(mailRepo, cfg.Mail, log)
	outboundRepo := repository.NewOutboundEmailRepository(db)
	// 网站商机：沿用 Node 原库 website_opportunities，只读；按 canSeeOwner 过滤，
	// 派生 searchReport 与发信资格灯（见契约 6r 的降级清单）。
	// 仓储先于 leadSvc 构造：线索发信要在这里定位搜客血缘候选（契约 6x 节）。
	websiteOpportunityRepo := repository.NewWebsiteOpportunityRepository(db)
	websiteOpportunitySvc := service.NewWebsiteOpportunityService(websiteOpportunityRepo)
	leadSvc := service.NewLeadService(leadRepo, customerRepo, dealRepo, userRepo, txs,
		mailRepo, outboundRepo, websiteOpportunityRepo, mailSvc)

	// 待办：个人数据，只返回本人；写端点用 txs 包事务（契约 6c.1）。
	todoRepo := repository.NewTodoRepository(db)
	todoSvc := service.NewTodoService(todoRepo, txs)

	// 备忘列表：个人数据，只返回本人；含回收站。
	memoRepo := repository.NewMemoRepository(db)
	// 备忘写端点做 customerId/dealId 引用校验，注入 customers/deals（契约 6i.1）。
	memoSvc := service.NewMemoService(memoRepo, txs, customerRepo, dealRepo)

	// 计划任务：同样个人数据，只返回本人；写端点做引用校验（线索/客户/商机）+ txs 包事务（契约 6e.1）。
	planTaskRepo := repository.NewPlanTaskRepository(db)
	planTaskSvc := service.NewPlanTaskService(planTaskRepo, txs, leadRepo, customerRepo, dealRepo)

	// 文件中心（TODO D3）：磁盘存储 + files/upload_sessions 两个仓储。
	fileStore, err := filestorage.New(cfg.File.StorageDir)
	if err != nil {
		_ = database.Close(db)
		_ = c.Close()
		return nil, fmt.Errorf("初始化文件存储 %s: %w", cfg.File.StorageDir, err)
	}
	fileRepo := repository.NewFileRepository(db)
	uploadSessionRepo := repository.NewUploadSessionRepository(db)
	fileSvc := service.NewFileService(fileStore, fileRepo, uploadSessionRepo)

	// 计划模板：同样个人数据，只返回本人。
	planTemplateRepo := repository.NewPlanTemplateRepository(db)
	planTemplateSvc := service.NewPlanTemplateService(planTemplateRepo)

	// 同行池 / 竞争对手 / 案例：三个只读列表，可见性走 canSeeOwner。
	peerRepo := repository.NewPeerRepository(db)
	peerSvc := service.NewPeerService(peerRepo)
	competitorRepo := repository.NewCompetitorRepository(db)
	competitorSvc := service.NewCompetitorService(competitorRepo)
	caseStudyRepo := repository.NewCaseStudyRepository(db)
	caseStudySvc := service.NewCaseStudyService(caseStudyRepo)
	problemRepo := repository.NewProblemRepository(db)
	problemSvc := service.NewProblemService(problemRepo)
	// 考试：只读，按团队取相关表后在 service 里复刻 Node 的过滤与报告派生。
	examRepo := repository.NewExamRepository(db)
	examSvc := service.NewExamService(examRepo)

	// 仪表盘：把各域仓储复用给 dashboard 做聚合；导入导出按操作人可见性过滤任务。
	knowledgeAssetRepo := repository.NewKnowledgeAssetRepository(db)
	wecomMessageRepo := repository.NewWecomMessageRepository(db)
	// 企微消息列表端点与仪表盘共用同一个仓储：前者按 canSeeOwner 过滤后返回 id/summary/status。
	wecomMessageSvc := service.NewWecomMessageService(wecomMessageRepo)
	memoReminderRepo := repository.NewReminderRepository(db)
	// 提醒写端点（契约 6h.1）：匹配逻辑需要 customers/deals/todos 三个域的数据 + txs 包事务。
	// SSE 总线（TODO D4）在服务构造之前创建：调度路径在这里发事件，
	// HTTP 层拿同一个 hub 挂流式端点——进程内广播，一条总线就够。
	eventsHub := sse.NewHub()
	reminderSvc := service.NewReminderWriteService(
		service.NewReminderService(memoReminderRepo), customerRepo, dealRepo, todoRepo, txs, eventsHub)
	dashboardSvc := service.NewDashboardService(customerRepo, leadRepo, dealRepo, todoRepo,
		memoReminderRepo, knowledgeAssetRepo, wecomMessageRepo, examSvc)
	// 报表（契约 8f）：聚合 SQL 用了 mysql 方言函数，仅 mysql 档开放，其余档 501。
	reportRepo := repository.NewReportRepository(db)
	reportSvc := service.NewReportService(reportRepo, userRepo, customerRepo, leadRepo, dealRepo,
		todoRepo, cfg.Database.Driver == config.DriverMySQL)
	importExportJobRepo := repository.NewImportExportJobRepository(db)
	importExportSvc := service.NewImportExportService(importExportJobRepo, userRepo)
	productRepo := repository.NewProductRepository(db)
	productSvc := service.NewProductService(productRepo)
	shipmentRepo := repository.NewShipmentRepository(db)
	shipmentSvc := service.NewShipmentService(shipmentRepo)
	commissionRepo := repository.NewCommissionRepository(db)
	commissionSvc := service.NewCommissionService(commissionRepo)

	// 单证：列表走 canSeeOwner，默认抬头与素材按本团队。表沿用 Node 原库，只读不建。
	tradeDocumentRepo := repository.NewTradeDocumentRepository(db)
	tradeDocumentSvc := service.NewTradeDocumentService(tradeDocumentRepo)
	documentAssetRepo := repository.NewDocumentAssetRepository(db)
	documentAssetSvc := service.NewDocumentAssetService(documentAssetRepo)

	// AI 配置：沿用 Node 原库 ai_model_configs，只读；只取本人配置，apiKey 打码后输出。
	aiConfigRepo := repository.NewAiModelConfigRepository(db)
	aiConfigSvc := service.NewAiConfigService(aiConfigRepo)

	// OCR 当前任务：沿用 Node 原库 ocr_jobs，只读；缺失即 null，不新建不落库。
	ocrJobRepo := repository.NewOcrJobRepository(db)
	ocrJobSvc := service.NewOcrJobService(ocrJobRepo)

	// 知识库素材列表：素材 + 关联订单，只读；可见性走 canSeeKnowledgeAsset。
	orderRepo := repository.NewOrderRepository(db)
	knowledgeAssetSvc := service.NewKnowledgeAssetService(knowledgeAssetRepo, orderRepo, userRepo)

	// 订单写端点（契约 6i.1）：状态机、明细、文件关联、recalc / backfill，
	// 需要 customer/deal/shipment/trade-document/knowledge/user 六个域的取数 + txs 包事务。
	orderSvc := service.NewOrderWriteService(orderRepo, customerRepo, dealRepo,
		shipmentRepo, tradeDocumentRepo, knowledgeAssetRepo, userRepo, txs)

	// 成员与组织（TODO C1）：成员/组织读写 + 授权版本 bump 与审计；密码摘要复用 authSvc。
	iamMgmtRepo := repository.NewIamMgmtRepository(db)
	// 权限目录播种（TODO C2）：AutoMigrate 库上补种子；既有库已有目录则跳过。
	if cfg.Database.AutoMigrate {
		if err := service.SeedIamPermissions(db); err != nil {
			_ = database.Close(db)
			_ = c.Close()
			return nil, fmt.Errorf("播种权限目录: %w", err)
		}
	}
	iamMgmtSvc := service.NewIamMgmtService(iamMgmtRepo, txs, authSvc)
	iamMgmtHandler := handler.NewIamMgmtHandler(iamMgmtSvc)

	// 平台管理面（TODO F1）：/api/platform/v1/* 端点，复用 txs 与 authSvc（密码摘要）。
	platformRepo := repository.NewPlatformRepository(db)
	platformSvc := service.NewPlatformService(platformRepo, txs, authSvc)
	platformHandler := handler.NewPlatformHandler(platformSvc)

	// IAM 快照服务（iam 分支的 permissions 聚合用 iamMgmtSvc.ResolvePermissionScopes，
	// 求值正本在 iamMgmtSvc——构造顺序上 iamMgmtSvc 在下方，故这里直接带 loader 一次成型）。
	iamSvc := service.NewIamService(service.NewIamSnapshotLoader(iamRepo, iamMgmtSvc))

	// 审批域（TODO C4）：流程/实例/任务读写，与 IAM 共用 txs。
	approvalRepo := repository.NewApprovalRepository(db)
	approvalSvc := service.NewApprovalService(approvalRepo, txs)
	approvalHandler := handler.NewApprovalHandler(approvalSvc)

	// ---- 定时任务（TODO D6）----
	// 目前只注册提醒规则调度器这一条：GoWork 已有 reminders/todos/customers/deals
	// 四个域的读写实现，调度任务体复用提醒写服务的匹配/去重/建待办逻辑。
	// Node 侧对应 server-core.ts 的 startReminderRuleScheduler（默认 30s）。
	sched := scheduler.New(log)
	sched.Register(service.ReminderRuleTask(reminderSvc, 30*time.Second))
	// 文件中心：过期上传会话与分片的定时清理（TODO D3）。
	pruneName, pruneInterval, pruneRun := service.NewUploadSessionPruneTask(fileSvc)
	sched.Register(scheduler.Task{Name: pruneName, Interval: pruneInterval, Run: pruneRun})
	// 邮件中心：账号邮件定时同步（TODO D5）。配置关掉（mail.sync_enabled=false）
	// 或间隔给 0 时不注册，手动触发端点不受影响。
	if cfg.Mail.SyncEnabled && cfg.Mail.SyncInterval > 0 {
		syncName, syncInterval, syncRun := service.NewMailSyncTask(mailSvc, time.Duration(cfg.Mail.SyncInterval)*time.Second)
		sched.Register(scheduler.Task{
			Name: syncName, Interval: syncInterval,
			Run: func(ctx context.Context) error { syncRun(ctx); return nil },
		})
	}

	// ---- 插件宿主 ----
	// 配置给了插件目录才启用；动作注册表在此装配（原 E2 欠账）：插件经能力方法
	// （app.<ns>.<method>，内部通道 __plugin.call）调宿主能力，权限由各插件
	// manifest 的 action:call:* 声明 + Caller 守门。
	// 单个插件装载失败进 degraded，由宿主定时重试，不阻断启动。
	var pluginHost *pluginhost.Host
	var pluginActions *pluginbridge.Registry
	if cfg.Plugin.Dir != "" {
		pluginActions = pluginbridge.New()
		registerPluginActions(pluginActions, customerSvc, leadSvc, repository.NewAppSettingRepository(db), cfg.Plugin, log)
		pluginHost = pluginhost.New(pluginhost.Config{
			Dir:              cfg.Plugin.Dir,
			Enabled:          cfg.Plugin.PluginEnabled(),
			MemLimit:         cfg.Plugin.MemLimitBytes(),
			IdleTimeout:      cfg.Plugin.PluginIdleTimeout(),
			AllowedHTTPHosts: cfg.Plugin.AllowedHTTPHostList(),
		}, pluginActions, log)
		pluginHost.Start()
	}

	// ---- HTTP 层 ----
	// 缓存同时交给 HTTP 层做限流计数与幂等重放缓存：登录接口按 IP 分桶、
	// 带幂等键的写请求按用户隔离，计数与会话共享同一套存储，
	// 切 redis 之后多实例也共用一份。
	httpServer := server.New(cfg, log, authSvc, c, c, server.Handlers{
		Auth:               handler.NewAuthHandler(authSvc, userSvc, cfg),
		Iam:                handler.NewIamHandler(iamSvc),
		Customer:           handler.NewCustomerHandler(customerSvc),
		Supplier:           handler.NewSupplierHandler(supplierSvc),
		Lead:               handler.NewLeadHandler(leadSvc),
		Deal:               handler.NewDealHandler(dealSvc),
		Todo:               handler.NewTodoHandler(todoSvc),
		Memo:               handler.NewMemoHandler(memoSvc),
		PlanTask:           handler.NewPlanTaskHandler(planTaskSvc),
		PlanTemplate:       handler.NewPlanTemplateHandler(planTemplateSvc),
		Peer:               handler.NewPeerHandler(peerSvc),
		Competitor:         handler.NewCompetitorHandler(competitorSvc),
		CaseStudy:          handler.NewCaseStudyHandler(caseStudySvc),
		Problem:            handler.NewProblemHandler(problemSvc),
		Product:            handler.NewProductHandler(productSvc),
		Shipment:           handler.NewShipmentHandler(shipmentSvc),
		Commission:         handler.NewCommissionHandler(commissionSvc),
		Reminder:           handler.NewReminderHandler(reminderSvc),
		ProspectAssignee:   handler.NewProspectAssigneeHandler(service.NewProspectAssigneeService(userRepo)),
		TradeDocument:      handler.NewTradeDocumentHandler(tradeDocumentSvc, documentAssetSvc),
		Exam:               handler.NewExamHandler(examSvc),
		Dashboard:          handler.NewDashboardHandler(dashboardSvc, importExportSvc),
		Report:             handler.NewReportHandler(reportSvc),
		WecomMessage:       handler.NewWecomMessageHandler(wecomMessageSvc),
		AiConfig:           handler.NewAiConfigHandler(aiConfigSvc),
		OcrJob:             handler.NewOcrJobHandler(ocrJobSvc),
		KnowledgeAsset:     handler.NewKnowledgeAssetHandler(knowledgeAssetSvc),
		WebsiteOpportunity: handler.NewWebsiteOpportunityHandler(websiteOpportunitySvc),
		Order:              handler.NewOrderHandler(orderSvc),
		IamMgmt:            iamMgmtHandler,
		Platform:           platformHandler,
		Approval:           approvalHandler,
		Mail:               handler.NewMailHandler(mailSvc),
		Plugins:            pluginHostHandler(pluginHost),
		SSE:                server.NewSSEHandler(eventsHub),
		CustomsExport: server.NewCustomsExportHandler(
			service.NewCustomsExportService(dealRepo, customerRepo, importExportJobRepo),
		),
		Files: server.NewFileHandler(fileSvc),
	}, version)

	app := &App{
		Config: cfg, Server: httpServer, DB: db, Cache: c, Tx: txs, Sched: sched,
		PluginHost: pluginHost, Events: eventsHub, Log: log,
	}

	return app, nil
}

// pluginHostHandler 把宿主转成 http.Handler；未启用时返回 nil（路由不挂载）。
func pluginHostHandler(h *pluginhost.Host) http.Handler {
	if h == nil {
		return nil
	}
	return h.Handler()
}

// registerPluginActions 装配宿主动作注册表（bootstrap 是唯一登记处，运行期只读）。
//
// 能力目录（internal/plugin/capabilities）是 action → 权限 → 签名的正本，这里
// 只负责挂实现：遍历目录的动作名 switch 出注册体，目录里每个动作都必须命中——
// 漏挂即装配期 panic，目录与实现的覆盖关系由此结构性保证（不再靠测试对账）。
// 插件经能力方法（app.<ns>.<method>）调用，权限串语义不变：action:call:<Perm>
// （secret 是参数化权限例外：逐 key 声明 secret:<key>，bridge 按 payload 判权）。
//
// 动作体不做二次鉴权：Caller 已按插件 manifest 的 action:call 权限守门（bridge
// 经目录映射到能力级 Perm 判权），业务级可见性由 service 按 actor 判定。
// actor 从 ctx 取（宿主 serveCodedHTTP 已把请求身份绑进动作调用通道，见
// bridge.Bridge.BindCallCtx）；生命周期钩子等无请求场景拿不到 actor，回退
// SystemActor——service 的团队口径过滤对无 TeamID 的系统身份返回空集，是
// 无请求场景的合法结果，不是缺陷。
func registerPluginActions(reg *pluginbridge.Registry, customerSvc service.CustomerService, leadSvc service.LeadService, settingRepo repository.AppSettingRepository, pcfg config.Plugin, log *slog.Logger) {
	const kvPrefix = "gowork.kv."
	// http.request 白名单（宿主级 plugin.allowed_http_hosts）：bridge 与动作实现
	// 各查一道（双保险）。空清单 = 全部拒绝。
	httpHosts := pcfg.AllowedHTTPHostList()

	// 动作调用身份：请求路径取宿主透传的登录用户（可见性按本人 + 团队口径），
	// 非请求路径（onStart 等生命周期钩子）回退系统身份。
	actorOf := func(ctx context.Context) *ctxs.Principal {
		if actor, ok := ctxs.ActorFrom(ctx); ok && actor != nil {
			return actor
		}
		return ctxs.SystemActor()
	}

	// crm.customer.get 与 read 是同一实现的两个动作名（read 是 get 的别名，
	// 目录各登记一条），共用一个闭包。
	crmGet := func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		var req struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(payload, &req); err != nil || req.ID == "" {
			return nil, errs.BadRequest("payload 必须是 {id}")
		}
		out, err := customerSvc.List(ctx, actorOf(ctx), service.CustomerScopeTeam)
		if err != nil {
			return nil, err
		}
		for _, c := range out.Customers {
			if c.ID == req.ID {
				return json.Marshal(c)
			}
		}
		return nil, errs.ErrNotFound
	}

	for _, capability := range capabilities.Catalog {
		for _, m := range capability.Methods {
			action := m.Action
			switch action {
			case "crm.customer.list":
				// {scope?: "mine"|"public"|"team"} → CustomerListResponse。
				reg.Register(action, func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
					var req struct {
						Scope string `json:"scope"`
					}
					if len(payload) > 0 {
						if err := json.Unmarshal(payload, &req); err != nil {
							return nil, errs.BadRequest("payload 必须是 JSON 对象")
						}
					}
					out, err := customerSvc.List(ctx, actorOf(ctx), req.Scope)
					if err != nil {
						return nil, err
					}
					return json.Marshal(out)
				})

			case "crm.customer.get":
				reg.Register(action, crmGet)

			case "crm.customer.read":
				reg.Register(action, crmGet)

			case "crm.customer.activity.create":
				// {customerId, input: {type, content, nextReminder?}} →
				// CustomerActivityCreateResponse。可见性与公池口径在 service 判。
				reg.Register(action, func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
					var req struct {
						CustomerID string                            `json:"customerId"`
						Input      dto.CustomerActivityCreateRequest `json:"input"`
					}
					if err := json.Unmarshal(payload, &req); err != nil || req.CustomerID == "" {
						return nil, errs.BadRequest("payload 必须是 {customerId, input}")
					}
					out, err := customerSvc.CreateActivity(ctx, actorOf(ctx), req.CustomerID, req.Input)
					if err != nil {
						return nil, err
					}
					return json.Marshal(out)
				})

			case "crm.customer.activity.update":
				// {customerId, activityId, input: {content}} → 与新增同形的响应。
				// 同日重跑的改写语义：记录不存在或不属于该客户按 404 报错。
				reg.Register(action, func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
					var req struct {
						CustomerID string                            `json:"customerId"`
						ActivityID string                            `json:"activityId"`
						Input      dto.CustomerActivityUpdateRequest `json:"input"`
					}
					if err := json.Unmarshal(payload, &req); err != nil || req.CustomerID == "" || req.ActivityID == "" {
						return nil, errs.BadRequest("payload 必须是 {customerId, activityId, input}")
					}
					out, err := customerSvc.UpdateActivity(ctx, actorOf(ctx), req.CustomerID, req.ActivityID, req.Input)
					if err != nil {
						return nil, err
					}
					return json.Marshal(out)
				})

			case "crm.lead.create":
				// {input: LeadCreateRequest 形状} → LeadCreateResponse（{lead,
				// sourceEvent, duplicate}）。service.CreateFromSource 以 actor 落
				// 归属（owner=本人、team=所在团队），幂等回放在前、无公司查重
				// （自动同步重跑回放原线索，对拍 Node createLeadFromSource）。
				reg.Register(action, func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
					var req struct {
						Input dto.LeadCreateRequest `json:"input"`
					}
					if err := json.Unmarshal(payload, &req); err != nil {
						return nil, errs.BadRequest("payload 必须是 {input}")
					}
					out, err := leadSvc.CreateFromSource(ctx, actorOf(ctx), req.Input)
					if err != nil {
						return nil, err
					}
					return json.Marshal(out)
				})

			case "storage.read":
				// app_settings 持久化（命名空间前缀强制 gowork.kv.，插件不能读写
				// 任意键；原始 GoodJob 的 app_settings 表同形，键自组命名空间）。
				reg.Register(action, func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
					var req struct {
						Key string `json:"key"`
					}
					if err := json.Unmarshal(payload, &req); err != nil || req.Key == "" {
						return nil, errs.BadRequest("payload 必须是 {key}")
					}
					val, err := settingRepo.Get(ctx, kvPrefix+req.Key)
					if err != nil {
						return nil, err // NotFound 原样上抛（插件 catch 后按未初始化处理）
					}
					return json.Marshal(map[string]string{"value": val})
				})

			case "storage.write":
				reg.Register(action, func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
					var req struct {
						Key   string `json:"key"`
						Value string `json:"value"`
					}
					if err := json.Unmarshal(payload, &req); err != nil || req.Key == "" {
						return nil, errs.BadRequest("payload 必须是 {key, value}")
					}
					if len(req.Value) > 64<<10 {
						return nil, errs.BadRequest("value 超过 64KB 上限")
					}
					if err := settingRepo.Set(ctx, kvPrefix+req.Key, req.Value); err != nil {
						return nil, err
					}
					return json.Marshal(map[string]bool{"ok": true})
				})

			case "secret.get":
				// 密钥读取：bridge 已按 manifest 的 secret:<key> 声明判权（未声明的
				// key 到不了这里）；本动作只管取数——宿主密钥表（配置 + 环境变量）
				// 里没有这个 key 时按 NotFound 报错，与读语义一致。
				reg.Register(action, func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
					var req struct {
						Key string `json:"key"`
					}
					if err := json.Unmarshal(payload, &req); err != nil || req.Key == "" {
						return nil, errs.BadRequest("payload 必须是 {key}")
					}
					val, ok := pcfg.SecretValue(req.Key)
					if !ok {
						return nil, errs.ErrNotFound
					}
					return json.Marshal(map[string]string{"value": val})
				})

			case "job.schedule":
				// 占位：目录先固化注册资格的权限路径（job.schedule）与动作语义，
				// 宿主侧真实调度是欠账（见插件文档骨架清单）——调用返回明确的
				// 未实现错误，不留含糊行为。
				reg.Register(action, func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
					return nil, errs.New(http.StatusNotImplemented, "job.schedule 尚未实现：宿主侧定时任务调度欠账")
				})

			case "http.request":
				reg.Register(action, func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
					return pluginHTTPRequest(ctx, payload, httpHosts)
				})

			default:
				panic("动作 " + action + " 在能力目录中缺少实现")
			}
		}
	}

	log.Info("宿主动作注册表已装配", "actions", reg.Len())
}

// pluginHTTPMaxResponse 是 http.request 响应体上限（与 bridge 出入参 1MB 同量级）。
const pluginHTTPMaxResponse = 1 << 20

// newPluginHTTPClient 是 http.request 的出站 client 构造点：包级变量是测试 seam
// （白名单放行用例要打 httptest 的环回目标，与私网阻断冲突，替换成无阻断
// client；私网阻断用例用真 client）。生产路径每次调用现建 client：总超时 10s、
// 出站直连（不走环境代理，白名单与私网阻断按真实目标判定）、拨号器带 SSRF 闸。
var newPluginHTTPClient = defaultPluginHTTPClient

// pluginHTTPRequest 是 http.request 动作实现：解析 options → scheme/白名单校验 →
// 出站请求 → 响应收敛成 {status, headers, body}（body 截断在 1MB，超限报错）。
// 白名单在 bridge 已判过一次，这里再查一道（双保险：动作实现不信任调用方判权）；
// 私网段阻断由拨号器 Control 把守，重定向后的每次拨号都会重新过闸。
func pluginHTTPRequest(ctx context.Context, payload json.RawMessage, httpHosts []string) (json.RawMessage, error) {
	var req struct {
		Options struct {
			URL     string            `json:"url"`
			Method  string            `json:"method"`
			Headers map[string]string `json:"headers"`
			Body    string            `json:"body"`
		} `json:"options"`
	}
	if err := json.Unmarshal(payload, &req); err != nil || req.Options.URL == "" {
		return nil, errs.BadRequest("payload 必须是 {options: {url, ...}}")
	}
	u, err := url.Parse(req.Options.URL)
	if err != nil || u.Hostname() == "" {
		return nil, errs.BadRequest("url 无法解析或缺少主机名")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errs.BadRequest("http.request 只支持 http/https")
	}
	if !pluginHTTPHostAllowed(u.Hostname(), httpHosts) {
		return nil, errs.New(http.StatusForbidden, "目标域名不在 http.request 白名单内")
	}

	method := req.Options.Method
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if req.Options.Body != "" {
		body = strings.NewReader(req.Options.Body)
	}
	out, err := http.NewRequestWithContext(ctx, method, req.Options.URL, body)
	if err != nil {
		return nil, errs.BadRequest("请求构造失败")
	}
	for k, v := range req.Options.Headers {
		out.Header.Set(k, v)
	}
	resp, err := newPluginHTTPClient().Do(out)
	if err != nil {
		return nil, errs.New(http.StatusBadGateway, "出站请求失败: "+err.Error())
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, pluginHTTPMaxResponse+1))
	if err != nil {
		return nil, errs.New(http.StatusBadGateway, "读取响应失败: "+err.Error())
	}
	if len(raw) > pluginHTTPMaxResponse {
		return nil, errs.BadRequest("响应体超过 1MB 上限")
	}
	hdrs := make(map[string]string, len(resp.Header))
	for k, vs := range resp.Header {
		hdrs[k] = strings.Join(vs, ", ")
	}
	return json.Marshal(map[string]any{
		"status":  resp.StatusCode,
		"headers": hdrs,
		"body":    string(raw),
	})
}

// pluginHTTPHostAllowed 判定出站域名是否在白名单内（段边界、子域放行，与
// bridge 判权同语义）；白名单为空 = 全部拒绝。
func pluginHTTPHostAllowed(host string, hosts []string) bool {
	if host == "" || len(hosts) == 0 {
		return false
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, h := range hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "" {
			continue
		}
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// RegisterPluginActionsForTest 是 registerPluginActions 的测试导出别名：
// 注册表装配是纯内存操作（不触 DB / 网络），动作级测试直接打它。
func RegisterPluginActionsForTest(reg *pluginbridge.Registry, customerSvc service.CustomerService,
	leadSvc service.LeadService, settingRepo repository.AppSettingRepository, pcfg config.Plugin) {
	registerPluginActions(reg, customerSvc, leadSvc, settingRepo, pcfg, slog.Default())
}

// SetPluginHTTPClientForTest / ResetPluginHTTPClientForTest 是 newPluginHTTPClient
// 的测试替换点：白名单放行用例要打 httptest 的环回目标，与拨号器私网闸冲突，
// 测试换成无 SSRF 阻断的 client（真 client 的阻断行为单独用例覆盖）。
func SetPluginHTTPClientForTest(f func() *http.Client) { newPluginHTTPClient = f }

func ResetPluginHTTPClientForTest() {
	newPluginHTTPClient = defaultPluginHTTPClient
}

// defaultPluginHTTPClient 是 newPluginHTTPClient 的出厂实现（与包级变量初始化同构，
// ResetForTest 恢复用）。
func defaultPluginHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	d := &net.Dialer{Timeout: 10 * time.Second, Control: pluginHTTPControl}
	tr.DialContext = d.DialContext
	return &http.Client{Timeout: 10 * time.Second, Transport: tr}
}

// pluginHTTPControl 是 http.request 拨号连接校验（net.Dialer.Control）：对已解析
// 的目标 IP 做防 SSRF 私网段阻断（含云元数据地址 169.254.169.254）。它在每次
// 实际拨号时执行，重定向换目标也逃不过；域名白名单（按主机名判）骗不过 IP 直连。
func pluginHTTPControl(_, addr string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("http.request: 目标地址无法解析: %w", err)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("http.request: 目标地址不是合法 IP: %s", host)
	}
	if isPrivateIP(ip) {
		return fmt.Errorf("http.request: 目标 IP %s 在私网段内，已拒绝", host)
	}
	return nil
}

// privateCIDRs 是防 SSRF 阻断段：任务书点名的私网段与云元数据所在段，外加
// IPv6 的本机 / ULA / 链路本地（出站只该去公网）。
var privateCIDRs = []net.IPNet{
	mustCIDR("10.0.0.0/8"),
	mustCIDR("172.16.0.0/12"),
	mustCIDR("192.168.0.0/16"),
	mustCIDR("127.0.0.0/8"),
	mustCIDR("0.0.0.0/8"),
	mustCIDR("169.254.0.0/16"),
	mustCIDR("::1/128"),
	mustCIDR("fc00::/7"),
	mustCIDR("fe80::/10"),
}

// mustCIDR 解析 CIDR 段；清单是静态文本，写错直接 panic（装配期暴露）。
func mustCIDR(s string) net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic("bootstrap: 私网段清单错误: " + s)
	}
	return *n
}

// isPrivateIP 报告 ip 是否落在私网段内。云元数据地址 169.254.169.254 在
// 169.254.0.0/16 内，单独点名只为语义明确。
func isPrivateIP(ip net.IP) bool {
	if ip.Equal(net.ParseIP("169.254.169.254")) {
		return true
	}
	for _, n := range privateCIDRs {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// IsPrivateIPForTest 是 isPrivateIP 的测试导出别名。
func IsPrivateIPForTest(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	return ip != nil && isPrivateIP(ip)
}

// Close 释放进程级资源，按依赖倒序关闭。调度器先停：任务体可能还在读库，
// 关库前必须等它们退出。
func (a *App) Close() {
	if a.PluginHost != nil {
		a.PluginHost.Close()
	}
	if a.Sched != nil {
		a.Sched.Stop()
	}
	if a.Cache != nil {
		if err := a.Cache.Close(); err != nil {
			a.Log.Warn("关闭缓存出错", "err", err)
		}
	}
	if a.DB != nil {
		if err := database.Close(a.DB); err != nil {
			a.Log.Warn("关闭数据库出错", "err", err)
		}
	}
}
