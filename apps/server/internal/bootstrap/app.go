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
	"log/slog"
	"net/http"
	"time"

	"gorm.io/gorm"

	"example.com/app/internal/config"
	"example.com/app/internal/handler"
	"example.com/app/internal/infra/cache"
	"example.com/app/internal/infra/database"
	"example.com/app/internal/infra/filestorage"
	"example.com/app/internal/infra/logger"
	"example.com/app/internal/infra/scheduler"
	"example.com/app/internal/infra/sse"
	"example.com/app/internal/model"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/server/ctxs"
	pluginbridge "example.com/app/internal/plugin/bridge"
	pluginhost "example.com/app/internal/plugin/host"
	"example.com/app/internal/repository"
	"example.com/app/internal/server"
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
	iamSvc := service.NewIamService(nil)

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

	// IAM 快照服务补上求值正本依赖（iam 分支的 permissions 聚合用 ResolvePermissionScopes）。
	iamSvc = service.NewIamService(service.NewIamSnapshotLoader(iamRepo, iamMgmtSvc))

	// 审批域（TODO C4）：流程/实例/任务读写，与 IAM 共用 txs。
	approvalRepo := repository.NewApprovalRepository(db)
	approvalSvc := service.NewApprovalService(approvalRepo, txs)
	approvalHandler := handler.NewApprovalHandler(approvalSvc)

	// ---- 定时任务（TODO D6）----
	// 目前只注册提醒规则调度器这一条：GoWork 已有 reminders/todos/customers/deals
	// 四个域的读写实现，调度任务体复用提醒写服务的匹配/去重/建待办逻辑。
	// Node 侧对应 server-core.ts 的 startReminderRuleScheduler（默认 30s）。
	sched := scheduler.New(log)
	sched.Register(service.ReminderRuleTask(reminderSvc.(service.ReminderWriteService), 30*time.Second))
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

	// ---- 插件宿主（TODO E1）----
	// 配置给了插件目录才启用；动作注册表在此装配（原 E2 欠账）：插件经 ctx.call
	// 调宿主能力，权限由各插件 manifest 的 action:call:* 声明 + Caller 守门。
	// nodejs 插件缺 Node 二进制时进 degraded，不阻断启动。
	var pluginHost *pluginhost.Host
	var pluginActions *pluginbridge.Registry
	if cfg.Plugin.Dir != "" {
		pluginActions = pluginbridge.New()
		registerPluginActions(pluginActions, customerSvc, repository.NewAppSettingRepository(db), log)
		pluginHost = pluginhost.New(pluginhost.Config{
			Dir:                    cfg.Plugin.Dir,
			Enabled:                cfg.Plugin.PluginEnabled(),
			HTTPProxyNotifyTimeout: cfg.Plugin.HTTPProxyNotifyTimeout,
			HTTPProxyIdleTimeout:   cfg.Plugin.HTTPProxyIdleTimeout,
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
// 动作名是稳定的对外契约：插件以 action:call:<name> 声明权限后经 ctx.call 调用，
// payload / 结果都是 JSON。这里登记的是「插件合理需要、宿主已具备」的最小集：
//   - crm.customer.list / .get：客户只读查询（whatsapp 绑定、documents 出口单据
//     都要以客户为锚点，宿主 customerService 已有可见性判定，直接复用）；
//   - kv.get / kv.set：app_settings KV 持久化（ai 引擎设置等；带 gowork.kv: 前缀
//     命名空间，插件不能读写任意键）。
//
// 动作体不做二次鉴权：Caller 已按插件 manifest 的 action:call 权限守门，
// 业务级可见性由 service 按 actor 判定（actor 取宿主透传的身份）。
func registerPluginActions(reg *pluginbridge.Registry, customerSvc service.CustomerService, settingRepo repository.AppSettingRepository, log *slog.Logger) {
	// crm.customer.list：{scope?: "mine"|"public"|"team"} → CustomerListResponse。
	reg.Register("crm.customer.list", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		var req struct {
			Scope string `json:"scope"`
		}
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, errs.BadRequest("payload 必须是 JSON 对象")
			}
		}
		// 动作调用没有 HTTP 请求上下文，可见性按系统身份判定：插件拿到的清单
		// 不超过团队口径（actor.TeamID 即宿主透传的 x-team-id 来源）。
		out, err := customerSvc.List(ctx, ctxs.SystemActor(), req.Scope)
		if err != nil {
			return nil, err
		}
		return json.Marshal(out)
	})

	// crm.customer.get：{id} → 单个客户（从 team 口径清单里找，找不到 404）。
	reg.Register("crm.customer.get", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
		var req struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(payload, &req); err != nil || req.ID == "" {
			return nil, errs.BadRequest("payload 必须是 {id}")
		}
		out, err := customerSvc.List(ctx, ctxs.SystemActor(), service.CustomerScopeTeam)
		if err != nil {
			return nil, err
		}
		for _, c := range out.Customers {
			if c.ID == req.ID {
				return json.Marshal(c)
			}
		}
		return nil, errs.ErrNotFound
	})

	// kv.get / kv.set：app_settings 持久化（命名空间前缀强制 gowork.kv.，插件
	// 不能读写任意键；原始 GoodJob 的 app_settings 表同形，键自组命名空间）。
	const kvPrefix = "gowork.kv."
	reg.Register("kv.get", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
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
	reg.Register("kv.set", func(ctx context.Context, payload json.RawMessage) (json.RawMessage, error) {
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

	log.Info("宿主动作注册表已装配", "actions", reg.Len())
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
