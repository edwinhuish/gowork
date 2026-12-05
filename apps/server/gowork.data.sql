-- GoodWork 开发演示数据（来自 GoodJob 既有库 goodjob_crm_dev 的真实数据导出）。
--
-- 库名：goodwork。本文件只含 INSERT，不含建表语句；必须先导入 gowork.schema.sql。
-- 用途：本地开发联调与演示，不含生产密钥；账号口令为 GoodJob 开发环境的公开口令。
--
-- 注意：外键检查在导入期间关闭（见下方 FOREIGN_KEY_CHECKS），导入结束后恢复。

SET NAMES utf8mb4;


/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET @OLD_CHARACTER_SET_RESULTS=@@CHARACTER_SET_RESULTS */;
/*!40101 SET @OLD_COLLATION_CONNECTION=@@COLLATION_CONNECTION */;
/*!50503 SET NAMES utf8mb4 */;
/*!40103 SET @OLD_TIME_ZONE=@@TIME_ZONE */;
/*!40103 SET TIME_ZONE='+00:00' */;
/*!40014 SET @OLD_UNIQUE_CHECKS=@@UNIQUE_CHECKS, UNIQUE_CHECKS=0 */;
/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;
/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE, SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;
/*!40111 SET @OLD_SQL_NOTES=@@SQL_NOTES, SQL_NOTES=0 */;

LOCK TABLES `acquisition_outcome_feedback` WRITE;
/*!40000 ALTER TABLE `acquisition_outcome_feedback` DISABLE KEYS */;
/*!40000 ALTER TABLE `acquisition_outcome_feedback` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_evaluation_runs` WRITE;
/*!40000 ALTER TABLE `agent_evaluation_runs` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_evaluation_runs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_job_idempotency_aliases` WRITE;
/*!40000 ALTER TABLE `agent_job_idempotency_aliases` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_job_idempotency_aliases` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_jobs` WRITE;
/*!40000 ALTER TABLE `agent_jobs` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_jobs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_knowledge_documents` WRITE;
/*!40000 ALTER TABLE `agent_knowledge_documents` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_knowledge_documents` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_memories` WRITE;
/*!40000 ALTER TABLE `agent_memories` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_memories` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_mission_checkpoints` WRITE;
/*!40000 ALTER TABLE `agent_mission_checkpoints` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_mission_checkpoints` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_model_calls` WRITE;
/*!40000 ALTER TABLE `agent_model_calls` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_model_calls` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_run_events` WRITE;
/*!40000 ALTER TABLE `agent_run_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_run_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_run_steps` WRITE;
/*!40000 ALTER TABLE `agent_run_steps` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_run_steps` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_runs` WRITE;
/*!40000 ALTER TABLE `agent_runs` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_runs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_trigger_events` WRITE;
/*!40000 ALTER TABLE `agent_trigger_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_trigger_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `agent_trigger_rules` WRITE;
/*!40000 ALTER TABLE `agent_trigger_rules` DISABLE KEYS */;
/*!40000 ALTER TABLE `agent_trigger_rules` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `ai_engine_jobs` WRITE;
/*!40000 ALTER TABLE `ai_engine_jobs` DISABLE KEYS */;
/*!40000 ALTER TABLE `ai_engine_jobs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `ai_model_configs` WRITE;
/*!40000 ALTER TABLE `ai_model_configs` DISABLE KEYS */;
/*!40000 ALTER TABLE `ai_model_configs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `app_settings` WRITE;
/*!40000 ALTER TABLE `app_settings` DISABLE KEYS */;
/*!40000 ALTER TABLE `app_settings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `approval_actions` WRITE;
/*!40000 ALTER TABLE `approval_actions` DISABLE KEYS */;
/*!40000 ALTER TABLE `approval_actions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `approval_delegations` WRITE;
/*!40000 ALTER TABLE `approval_delegations` DISABLE KEYS */;
/*!40000 ALTER TABLE `approval_delegations` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `approval_instances` WRITE;
/*!40000 ALTER TABLE `approval_instances` DISABLE KEYS */;
/*!40000 ALTER TABLE `approval_instances` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `approval_nodes` WRITE;
/*!40000 ALTER TABLE `approval_nodes` DISABLE KEYS */;
/*!40000 ALTER TABLE `approval_nodes` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `approval_outbox_events` WRITE;
/*!40000 ALTER TABLE `approval_outbox_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `approval_outbox_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `approval_tasks` WRITE;
/*!40000 ALTER TABLE `approval_tasks` DISABLE KEYS */;
/*!40000 ALTER TABLE `approval_tasks` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `approval_workflow_definitions` WRITE;
/*!40000 ALTER TABLE `approval_workflow_definitions` DISABLE KEYS */;
/*!40000 ALTER TABLE `approval_workflow_definitions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `approval_workflow_versions` WRITE;
/*!40000 ALTER TABLE `approval_workflow_versions` DISABLE KEYS */;
/*!40000 ALTER TABLE `approval_workflow_versions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `authorization_audit_events` WRITE;
/*!40000 ALTER TABLE `authorization_audit_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `authorization_audit_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `authorization_revisions` WRITE;
/*!40000 ALTER TABLE `authorization_revisions` DISABLE KEYS */;
INSERT INTO `authorization_revisions` VALUES ('europe','',1,'2026-12-02 21:58:25.401'),('europe','mem_7f28ebf5efad3ccbaa053e2be83ed8de4f85ea85',1,'2026-12-02 22:02:33.614'),('europe','mem_845b3228885cecbb2b4fda89dce45244175f1761',1,'2026-12-02 22:02:33.614'),('europe','mem_a8ffb8ec1f932ebac815586ffdfaa88c9bc516f0',1,'2026-12-02 22:02:33.614'),('europe','mem_cb3de53a478e02691809fb125ec721b57a677358',1,'2026-12-02 21:58:25.401'),('europe','mem_e4ade19a8d51f5e56c557b27f1db745a182cb532',1,'2026-12-02 22:02:33.614');
/*!40000 ALTER TABLE `authorization_revisions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `background_research_records` WRITE;
/*!40000 ALTER TABLE `background_research_records` DISABLE KEYS */;
/*!40000 ALTER TABLE `background_research_records` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `bank_transactions` WRITE;
/*!40000 ALTER TABLE `bank_transactions` DISABLE KEYS */;
/*!40000 ALTER TABLE `bank_transactions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `case_studies` WRITE;
/*!40000 ALTER TABLE `case_studies` DISABLE KEYS */;
INSERT INTO `case_studies` VALUES ('cs1','Nordic Tools 年度工具套装复购','Nordic Tools AB','瑞典','18V 无刷电钻套装','工具批发','$36,000 首单，预计 Q3 复购 2 个柜','客户原供应商交期不稳定，我们用 CE 资料包、备件清单和分批交付方案打消采购顾虑，最终拿下年度试单。','资料先行、交期分段承诺、备件包单独报价、报价后 48 小时内二次确认。','published','u_sales_shirley','europe','2026-06-27 17:00:00'),('cs2','Kanto Retail 付款条款谈判','Kanto Retail','日本','连锁零售家居套装','连锁零售','样品阶段进入账期谈判，预测金额 $48,000','客户关注长期账期和 SKU 组合风险，主管介入后拆分首单与复购条款，降低客户首次下单压力。','大客户账期分阶段、样品反馈表标准化、首单 SKU 不超过 12 个。','draft','u_sales_mia','europe','2026-06-27 16:10:00'),('cs3','Al Noor LED 报价快速修正','Al Noor Trading','阿联酋','LED 面板灯','工程贸易','汇率修正后保住报价窗口，客户进入二轮议价','客户对 MOQ 与汇率波动敏感，销售当天补发阶梯报价和替代规格，避免客户转向本地供应商。','报价内置汇率有效期、MOQ 阶梯表、替代型号提前准备。','published','u_sales_mia','europe','2026-06-26 22:45:00');
/*!40000 ALTER TABLE `case_studies` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `commission_calculations` WRITE;
/*!40000 ALTER TABLE `commission_calculations` DISABLE KEYS */;
/*!40000 ALTER TABLE `commission_calculations` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `commission_exports` WRITE;
/*!40000 ALTER TABLE `commission_exports` DISABLE KEYS */;
/*!40000 ALTER TABLE `commission_exports` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `commission_items` WRITE;
/*!40000 ALTER TABLE `commission_items` DISABLE KEYS */;
/*!40000 ALTER TABLE `commission_items` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `commission_products` WRITE;
/*!40000 ALTER TABLE `commission_products` DISABLE KEYS */;
INSERT INTO `commission_products` VALUES ('cpd_flow','工业组件 IC-300','工业组件','IC-300','USD',600.00,420.00,'active','高价值产品按阶梯计提。','u_admin','europe','2026-07-01 17:20:00'),('cpd_gauge','包装设备 PE-100','包装设备','PE-100','USD',600.00,410.00,'active','复购订单稳定产品。','u_admin','europe','2026-07-01 17:30:00'),('cpd_pressure','LED 工程灯 GL-200','照明产品','GL-200','USD',600.00,390.00,'active','标准产品，按销售额比例计提。','u_admin','europe','2026-07-01 17:00:00'),('cpd_temp','智能家居套装 SH-100','家居产品','SH-100','USD',550.00,350.00,'active','样品和批量订单通用规则。','u_admin','europe','2026-07-01 17:10:00');
/*!40000 ALTER TABLE `commission_products` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `commission_rules` WRITE;
/*!40000 ALTER TABLE `commission_rules` DISABLE KEYS */;
INSERT INTO `commission_rules` VALUES ('cr_flow','cpd_flow','tier',0.0000,0.00,'[{\"from\":0,\"to\":30000,\"rate\":0.02},{\"from\":30000,\"to\":999999999,\"rate\":0.035}]',0.0000,'2026-01','',1,'阶梯提成','u_admin','2026-07-01 17:20:00'),('cr_gauge','cpd_gauge','gross_profit',0.0000,0.00,'',0.1200,'2026-01','',1,'毛利 12%','u_admin','2026-07-01 17:30:00'),('cr_pressure','cpd_pressure','rate',0.0300,0.00,'',0.0000,'2026-01','',1,'销售额 3%','u_admin','2026-07-01 17:00:00'),('cr_temp','cpd_temp','rate',0.0250,0.00,'',0.0000,'2026-01','',1,'销售额 2.5%','u_admin','2026-07-01 17:10:00');
/*!40000 ALTER TABLE `commission_rules` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `company_profiles` WRITE;
/*!40000 ALTER TABLE `company_profiles` DISABLE KEYS */;
/*!40000 ALTER TABLE `company_profiles` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `competitors` WRITE;
/*!40000 ALTER TABLE `competitors` DISABLE KEYS */;
INSERT INTO `competitors` VALUES ('cp1','EuroLift Tools GmbH','德国','电动工具','high','https://eurolift.example.com','欧洲本地仓、交期短、CE 资料齐全，老客户续单粘性较强。','定制能力弱，MOQ 高，小批量项目报价不灵活。','18V 无刷电钻、工业级角磨机、锂电套装','主打小批量定制和更完整的配件组合，报价中拆出备件与售后响应优势。','u_manager_alex','europe','2026-06-27 17:40:00'),('cp2','Nordic Home Supply','瑞典','家居用品','medium','https://nordichome.example.com','渠道覆盖北欧中小零售商，包装设计本地化程度高。','新品开发慢，价格体系对大客户缺少阶梯策略。','收纳架、厨房小工具、园艺套装','用快速打样和多 SKU 组合报价抢新品窗口期，强调工厂直供价格弹性。','u_sales_shirley','europe','2026-06-27 16:50:00'),('cp3','MENA Lighting FZCO','阿联酋','LED 灯具','low','https://menalighting.example.com','本地项目资源强，对工程客户响应快。','产品认证覆盖不足，复杂规格仍依赖外采。','面板灯、投光灯、户外灯具','强调认证完整度和交付稳定性，在工程项目中提供规格替代建议。','u_sales_mia','europe','2026-06-27 00:20:00');
/*!40000 ALTER TABLE `competitors` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `customer_acquisition_source_events` WRITE;
/*!40000 ALTER TABLE `customer_acquisition_source_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `customer_acquisition_source_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `customer_activities` WRITE;
/*!40000 ALTER TABLE `customer_activities` DISABLE KEYS */;
/*!40000 ALTER TABLE `customer_activities` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `customer_intelligence_suggestions` WRITE;
/*!40000 ALTER TABLE `customer_intelligence_suggestions` DISABLE KEYS */;
/*!40000 ALTER TABLE `customer_intelligence_suggestions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `customer_maintenance_watches` WRITE;
/*!40000 ALTER TABLE `customer_maintenance_watches` DISABLE KEYS */;
/*!40000 ALTER TABLE `customer_maintenance_watches` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `customer_ownership_events` WRITE;
/*!40000 ALTER TABLE `customer_ownership_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `customer_ownership_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `customers` WRITE;
/*!40000 ALTER TABLE `customers` DISABLE KEYS */;
/*!40000 ALTER TABLE `customers` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `daily_report_comments` WRITE;
/*!40000 ALTER TABLE `daily_report_comments` DISABLE KEYS */;
/*!40000 ALTER TABLE `daily_report_comments` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `daily_reports` WRITE;
/*!40000 ALTER TABLE `daily_reports` DISABLE KEYS */;
/*!40000 ALTER TABLE `daily_reports` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `deal_events` WRITE;
/*!40000 ALTER TABLE `deal_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `deal_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `deal_recommendations` WRITE;
/*!40000 ALTER TABLE `deal_recommendations` DISABLE KEYS */;
/*!40000 ALTER TABLE `deal_recommendations` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `deals` WRITE;
/*!40000 ALTER TABLE `deals` DISABLE KEYS */;
/*!40000 ALTER TABLE `deals` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `document_default_profiles` WRITE;
/*!40000 ALTER TABLE `document_default_profiles` DISABLE KEYS */;
/*!40000 ALTER TABLE `document_default_profiles` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `document_letterheads` WRITE;
/*!40000 ALTER TABLE `document_letterheads` DISABLE KEYS */;
/*!40000 ALTER TABLE `document_letterheads` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `document_signatures` WRITE;
/*!40000 ALTER TABLE `document_signatures` DISABLE KEYS */;
/*!40000 ALTER TABLE `document_signatures` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `document_stamps` WRITE;
/*!40000 ALTER TABLE `document_stamps` DISABLE KEYS */;
/*!40000 ALTER TABLE `document_stamps` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `exam_assignments` WRITE;
/*!40000 ALTER TABLE `exam_assignments` DISABLE KEYS */;
/*!40000 ALTER TABLE `exam_assignments` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `exam_attempts` WRITE;
/*!40000 ALTER TABLE `exam_attempts` DISABLE KEYS */;
INSERT INTO `exam_attempts` VALUES ('ea_seed_1','e1','u_sales_shirley',75.00,0,'{\"q1\": 1, \"q2\": 1, \"q3\": 2, \"q4\": 1}',3,4,'2026-06-26 23:20:00','submitted',NULL,NULL,'2026-06-26 23:20:00'),('ea_seed_2','e1','u_sales_mia',100.00,1,'{\"q1\": 1, \"q2\": 1, \"q3\": 0, \"q4\": 1}',4,4,'2026-06-27 00:10:00','submitted',NULL,NULL,'2026-06-27 00:10:00'),('ea_seed_3','e3','u_manager_alex',67.00,0,'{\"q8\": 2, \"q9\": 2, \"q10\": 1}',2,3,'2026-06-25 19:15:00','submitted',NULL,NULL,'2026-06-25 19:15:00');
/*!40000 ALTER TABLE `exam_attempts` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `exam_question_links` WRITE;
/*!40000 ALTER TABLE `exam_question_links` DISABLE KEYS */;
INSERT INTO `exam_question_links` VALUES ('e1','q1',1),('e1','q2',2),('e1','q3',3),('e1','q4',4),('e2','q5',1),('e2','q6',2),('e2','q7',3),('e3','q10',3),('e3','q8',1),('e3','q9',2);
/*!40000 ALTER TABLE `exam_question_links` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `exam_questions` WRITE;
/*!40000 ALTER TABLE `exam_questions` DISABLE KEYS */;
INSERT INTO `exam_questions` VALUES ('q1','bank','产品知识','客户要求 CE 证书时，销售应优先提供哪类资料？','[\"工厂营业执照\", \"对应产品型号的 CE 证书与测试报告\", \"产品宣传图\", \"海运提单\"]',1,'[1]','single','[\"认证\", \"CE\", \"资料\"]','认证类资料必须匹配客户询问的具体产品型号，避免发错证书造成信任损失。','easy','','all','2026-06-27 17:00:00'),('q10','bank','报价规则','客户要求大幅降价时，优先采用什么策略？','[\"直接同意\", \"拆分配置、数量阶梯和付款条件后再谈\", \"不回复\", \"只强调我们很便宜\"]',1,'[1]','single','[\"谈判\", \"价格\"]','价格谈判需要把配置、数量和付款条件拆开谈，避免单纯压缩利润。','hard','','all','2026-06-27 17:20:00'),('q2','bank','产品知识','样品寄出后系统默认几天触发反馈提醒？','[\"1 天\", \"签收后 3 天\", \"30 天\", \"不提醒\"]',1,'[1]','single','[\"样品\", \"跟进\"]','样品签收后 3 天是比较合适的反馈窗口，既不显得催促，也能防止项目变冷。','easy','','all','2026-06-27 17:00:00'),('q3','bank','产品知识','客户比较多个型号时，销售应先确认什么？','[\"客户预算、用途场景和关键参数\", \"客户生日\", \"物流公司名称\", \"采购是否会立刻付款\"]',0,'[0]','single','[\"需求确认\", \"型号\"]','型号推荐前先确认应用场景与核心参数，才能减少无效报价。','medium','','all','2026-06-27 17:00:00'),('q4','bank','产品知识','定制产品报价前最需要确认哪组信息？','[\"颜色偏好\", \"用途、规格、数量和交期\", \"客户公司人数\", \"包装箱颜色\"]',1,'[1]','single','[\"定制产品\", \"需求确认\"]','定制产品报价依赖用途、规格、数量和交期，缺少这些信息容易造成方案与价格偏差。','hard','','all','2026-06-27 17:00:00'),('q5','bank','认证资料','客户索要 RoHS 资料时，最稳妥的回复方式是什么？','[\"只回复已通过\", \"提供对应型号 RoHS 报告并说明适用范围\", \"发一张产品图\", \"让客户自己查询\"]',1,'[1]','single','[\"RoHS\", \"认证\"]','认证资料要有文件、型号和适用范围，减少客户二次确认成本。','easy','','all','2026-06-27 17:10:00'),('q6','bank','认证资料','资料版本更新后，应同步维护到哪里？','[\"只放个人电脑\", \"资料库、报价模板和客户常用话术\", \"不用同步\", \"只通知主管\"]',1,'[1]','single','[\"资料维护\", \"版本\"]','资料版本会影响报价和对外口径，需要同步到团队共用资产。','medium','','all','2026-06-27 17:10:00'),('q7','bank','认证资料','客户问证书是否覆盖定制型号时，正确做法是？','[\"直接说覆盖\", \"核对型号差异并让技术确认适用性\", \"忽略问题\", \"只发价格\"]',1,'[1]','single','[\"定制\", \"技术确认\"]','定制型号可能涉及结构或材料变化，需要技术确认后再承诺。','hard','','all','2026-06-27 17:10:00'),('q8','bank','报价规则','报价单中 MOQ 变化需要同步更新哪些内容？','[\"单价、包装数、交期\", \"客户国家\", \"单价、装箱、交期、付款条款影响\", \"仅备注即可\"]',2,'[2]','single','[\"MOQ\", \"报价\"]','MOQ 会影响单价、装箱、交期和付款条款，不能只改备注。','medium','','all','2026-06-27 17:20:00'),('q9','bank','报价规则','汇率波动明显时，报价应增加哪类说明？','[\"有效期和汇率口径\", \"客户国家人口\", \"公司成立时间\", \"无须说明\"]',0,'[0]','single','[\"汇率\", \"报价有效期\"]','报价有效期和汇率口径能保护利润，并让客户预期更清晰。','medium','','all','2026-06-27 17:20:00');
/*!40000 ALTER TABLE `exam_questions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `exam_snapshots` WRITE;
/*!40000 ALTER TABLE `exam_snapshots` DISABLE KEYS */;
INSERT INTO `exam_snapshots` VALUES ('e1','[{\"id\": \"q1\", \"examId\": \"bank\", \"category\": \"产品知识\", \"stem\": \"客户要求 CE 证书时，销售应优先提供哪类资料？\", \"options\": [\"工厂营业执照\", \"对应产品型号的 CE 证书与测试报告\", \"产品宣传图\", \"海运提单\"], \"answerIndex\": 1, \"tags\": [\"认证\", \"CE\", \"资料\"], \"explanation\": \"认证类资料必须匹配客户询问的具体产品型号，避免发错证书造成信任损失。\", \"difficulty\": \"easy\", \"updatedAt\": \"2026-06-27T09:00:00.000Z\"}, {\"id\": \"q2\", \"examId\": \"bank\", \"category\": \"产品知识\", \"stem\": \"样品寄出后系统默认几天触发反馈提醒？\", \"options\": [\"1 天\", \"签收后 3 天\", \"30 天\", \"不提醒\"], \"answerIndex\": 1, \"tags\": [\"样品\", \"跟进\"], \"explanation\": \"样品签收后 3 天是比较合适的反馈窗口，既不显得催促，也能防止项目变冷。\", \"difficulty\": \"easy\", \"updatedAt\": \"2026-06-27T09:00:00.000Z\"}, {\"id\": \"q3\", \"examId\": \"bank\", \"category\": \"产品知识\", \"stem\": \"客户比较多个型号时，销售应先确认什么？\", \"options\": [\"客户预算、用途场景和关键参数\", \"客户生日\", \"物流公司名称\", \"采购是否会立刻付款\"], \"answerIndex\": 0, \"tags\": [\"需求确认\", \"型号\"], \"explanation\": \"型号推荐前先确认应用场景与核心参数，才能减少无效报价。\", \"difficulty\": \"medium\", \"updatedAt\": \"2026-06-27T09:00:00.000Z\"}, {\"id\": \"q4\", \"examId\": \"bank\", \"category\": \"产品知识\", \"stem\": \"定制产品报价前最需要确认哪组信息？\", \"options\": [\"颜色偏好\", \"用途、规格、数量和交期\", \"客户公司人数\", \"包装箱颜色\"], \"answerIndex\": 1, \"tags\": [\"定制产品\", \"需求确认\"], \"explanation\": \"定制产品报价依赖用途、规格、数量和交期，缺少这些信息容易造成方案与价格偏差。\", \"difficulty\": \"hard\", \"updatedAt\": \"2026-06-27T09:00:00.000Z\"}]','{\"durationMinutes\": 25, \"passScore\": 80, \"maxAttempts\": 1, \"allowReview\": false}','2026-06-27 09:00:00');
/*!40000 ALTER TABLE `exam_snapshots` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `exams` WRITE;
/*!40000 ALTER TABLE `exams` DISABLE KEYS */;
INSERT INTO `exams` VALUES ('e1','LED 灯具基础','产品知识','published',72.00,4,25,80,'sales','','all','2026-06-27 17:00:00',NULL,NULL,NULL,1,0,'2026-06-27 09:00:00',NULL),('e2','认证资料专项','认证资料','draft',64.00,3,20,85,'sales','','all','2026-06-27 17:10:00',NULL,NULL,NULL,1,0,NULL,NULL),('e3','报价规则进阶','报价规则','scheduled',83.00,3,20,80,'manager','','all','2026-06-27 17:20:00',NULL,NULL,NULL,1,0,NULL,NULL);
/*!40000 ALTER TABLE `exams` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `exchange_endpoints` WRITE;
/*!40000 ALTER TABLE `exchange_endpoints` DISABLE KEYS */;
/*!40000 ALTER TABLE `exchange_endpoints` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `exchange_messages` WRITE;
/*!40000 ALTER TABLE `exchange_messages` DISABLE KEYS */;
/*!40000 ALTER TABLE `exchange_messages` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `file_access_logs` WRITE;
/*!40000 ALTER TABLE `file_access_logs` DISABLE KEYS */;
/*!40000 ALTER TABLE `file_access_logs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `file_derivatives` WRITE;
/*!40000 ALTER TABLE `file_derivatives` DISABLE KEYS */;
/*!40000 ALTER TABLE `file_derivatives` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `file_references` WRITE;
/*!40000 ALTER TABLE `file_references` DISABLE KEYS */;
/*!40000 ALTER TABLE `file_references` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `files` WRITE;
/*!40000 ALTER TABLE `files` DISABLE KEYS */;
/*!40000 ALTER TABLE `files` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `finance_invoices` WRITE;
/*!40000 ALTER TABLE `finance_invoices` DISABLE KEYS */;
/*!40000 ALTER TABLE `finance_invoices` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `goodjob_schema_migrations` WRITE;
/*!40000 ALTER TABLE `goodjob_schema_migrations` DISABLE KEYS */;
INSERT INTO `goodjob_schema_migrations` VALUES (1,'1.4.36-peer-shared-pool','manual',1,233,8,3561,'2026-12-02 21:57:52.238');
/*!40000 ALTER TABLE `goodjob_schema_migrations` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `import_export_jobs` WRITE;
/*!40000 ALTER TABLE `import_export_jobs` DISABLE KEYS */;
/*!40000 ALTER TABLE `import_export_jobs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_approvals` WRITE;
/*!40000 ALTER TABLE `integration_approvals` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_approvals` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_artifacts` WRITE;
/*!40000 ALTER TABLE `integration_artifacts` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_artifacts` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_auth_transactions` WRITE;
/*!40000 ALTER TABLE `integration_auth_transactions` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_auth_transactions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_business_links` WRITE;
/*!40000 ALTER TABLE `integration_business_links` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_business_links` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_call_events` WRITE;
/*!40000 ALTER TABLE `integration_call_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_call_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_circuit_states` WRITE;
/*!40000 ALTER TABLE `integration_circuit_states` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_circuit_states` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_connections` WRITE;
/*!40000 ALTER TABLE `integration_connections` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_connections` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_connector_reviews` WRITE;
/*!40000 ALTER TABLE `integration_connector_reviews` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_connector_reviews` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_connectors` WRITE;
/*!40000 ALTER TABLE `integration_connectors` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_connectors` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_credentials` WRITE;
/*!40000 ALTER TABLE `integration_credentials` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_credentials` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_events` WRITE;
/*!40000 ALTER TABLE `integration_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_local_runner_pairings` WRITE;
/*!40000 ALTER TABLE `integration_local_runner_pairings` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_local_runner_pairings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_local_runner_task_events` WRITE;
/*!40000 ALTER TABLE `integration_local_runner_task_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_local_runner_task_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_local_runner_tasks` WRITE;
/*!40000 ALTER TABLE `integration_local_runner_tasks` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_local_runner_tasks` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_local_runners` WRITE;
/*!40000 ALTER TABLE `integration_local_runners` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_local_runners` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_policies` WRITE;
/*!40000 ALTER TABLE `integration_policies` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_policies` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_tool_calls` WRITE;
/*!40000 ALTER TABLE `integration_tool_calls` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_tool_calls` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_tool_grants` WRITE;
/*!40000 ALTER TABLE `integration_tool_grants` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_tool_grants` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_tool_snapshots` WRITE;
/*!40000 ALTER TABLE `integration_tool_snapshots` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_tool_snapshots` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_usage_daily` WRITE;
/*!40000 ALTER TABLE `integration_usage_daily` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_usage_daily` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `integration_webhook_subscriptions` WRITE;
/*!40000 ALTER TABLE `integration_webhook_subscriptions` DISABLE KEYS */;
/*!40000 ALTER TABLE `integration_webhook_subscriptions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `internal_messages` WRITE;
/*!40000 ALTER TABLE `internal_messages` DISABLE KEYS */;
/*!40000 ALTER TABLE `internal_messages` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `kb_golden_queries` WRITE;
/*!40000 ALTER TABLE `kb_golden_queries` DISABLE KEYS */;
/*!40000 ALTER TABLE `kb_golden_queries` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `kb_knowledge_bases` WRITE;
/*!40000 ALTER TABLE `kb_knowledge_bases` DISABLE KEYS */;
/*!40000 ALTER TABLE `kb_knowledge_bases` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `kb_training_candidates` WRITE;
/*!40000 ALTER TABLE `kb_training_candidates` DISABLE KEYS */;
/*!40000 ALTER TABLE `kb_training_candidates` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `kb_training_runs` WRITE;
/*!40000 ALTER TABLE `kb_training_runs` DISABLE KEYS */;
/*!40000 ALTER TABLE `kb_training_runs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `kb_user_knowledge_bases` WRITE;
/*!40000 ALTER TABLE `kb_user_knowledge_bases` DISABLE KEYS */;
/*!40000 ALTER TABLE `kb_user_knowledge_bases` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `knowledge_assets` WRITE;
/*!40000 ALTER TABLE `knowledge_assets` DISABLE KEYS */;
/*!40000 ALTER TABLE `knowledge_assets` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `knowledge_vocabulary` WRITE;
/*!40000 ALTER TABLE `knowledge_vocabulary` DISABLE KEYS */;
/*!40000 ALTER TABLE `knowledge_vocabulary` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `lead_activities` WRITE;
/*!40000 ALTER TABLE `lead_activities` DISABLE KEYS */;
/*!40000 ALTER TABLE `lead_activities` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `lead_source_configs` WRITE;
/*!40000 ALTER TABLE `lead_source_configs` DISABLE KEYS */;
/*!40000 ALTER TABLE `lead_source_configs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `lead_source_events` WRITE;
/*!40000 ALTER TABLE `lead_source_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `lead_source_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `leads` WRITE;
/*!40000 ALTER TABLE `leads` DISABLE KEYS */;
/*!40000 ALTER TABLE `leads` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `logs` WRITE;
/*!40000 ALTER TABLE `logs` DISABLE KEYS */;
/*!40000 ALTER TABLE `logs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `mail_center_messages` WRITE;
/*!40000 ALTER TABLE `mail_center_messages` DISABLE KEYS */;
/*!40000 ALTER TABLE `mail_center_messages` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `market_opportunity_batches` WRITE;
/*!40000 ALTER TABLE `market_opportunity_batches` DISABLE KEYS */;
/*!40000 ALTER TABLE `market_opportunity_batches` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `market_opportunity_calculation_events` WRITE;
/*!40000 ALTER TABLE `market_opportunity_calculation_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `market_opportunity_calculation_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `market_opportunity_snapshots` WRITE;
/*!40000 ALTER TABLE `market_opportunity_snapshots` DISABLE KEYS */;
/*!40000 ALTER TABLE `market_opportunity_snapshots` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `market_trade_observations` WRITE;
/*!40000 ALTER TABLE `market_trade_observations` DISABLE KEYS */;
/*!40000 ALTER TABLE `market_trade_observations` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `member_permission_grants` WRITE;
/*!40000 ALTER TABLE `member_permission_grants` DISABLE KEYS */;
/*!40000 ALTER TABLE `member_permission_grants` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `member_role_assignments` WRITE;
/*!40000 ALTER TABLE `member_role_assignments` DISABLE KEYS */;
INSERT INTO `member_role_assignments` VALUES ('mra_0b8bc2eb745c260ac9fd893ef8c1866973ef7367','europe','mem_a8ffb8ec1f932ebac815586ffdfaa88c9bc516f0','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','org_b11f203e8e6ce90d0ab5a01a37ac2486',NULL,NULL,'active','legacy migration',NULL,NULL,NULL,'2026-12-02 22:02:33.614'),('mra_3a2bf7e120b534df6a4db5e99cc58ba5a288eeed','europe','mem_7f28ebf5efad3ccbaa053e2be83ed8de4f85ea85','role_77c216a48e13c1c3d16cb60416138361b605650e','org_b11f203e8e6ce90d0ab5a01a37ac2486',NULL,NULL,'active','legacy migration',NULL,NULL,NULL,'2026-12-02 22:02:33.614'),('mra_4d5f23b884e91e484ec27fdce2e7672fe8c39978','europe','mem_845b3228885cecbb2b4fda89dce45244175f1761','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','org_b11f203e8e6ce90d0ab5a01a37ac2486',NULL,NULL,'active','legacy migration',NULL,NULL,NULL,'2026-12-02 22:02:33.614'),('mra_7108554bf5c8aa1e9ab1644e23bff038a697d1e3','europe','mem_e4ade19a8d51f5e56c557b27f1db745a182cb532','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','org_b11f203e8e6ce90d0ab5a01a37ac2486',NULL,NULL,'active','legacy migration',NULL,NULL,NULL,'2026-12-02 22:02:33.614'),('mra_cd3ff5c870c91c1aabe9df7b86e73e27d568ca04','europe','mem_cb3de53a478e02691809fb125ec721b57a677358','role_77c216a48e13c1c3d16cb60416138361b605650e','org_b11f203e8e6ce90d0ab5a01a37ac2486',NULL,NULL,'active','legacy migration',NULL,NULL,NULL,'2026-12-02 21:58:25.400');
/*!40000 ALTER TABLE `member_role_assignments` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `memos` WRITE;
/*!40000 ALTER TABLE `memos` DISABLE KEYS */;
INSERT INTO `memos` VALUES ('m1','欧洲客户常问认证资料','客户问 CE/ROHS 时，优先发对应型号证书、测试报告摘要、产品参数页。不要只发整包资料，容易增加客户筛选成本。','销售话术','CE,认证,欧洲','c1','d1','u_sales_shirley','europe',1,0,NULL,'2026-06-27 17:10:00'),('m2','展会线索信息补充','新线索需要补齐 WhatsApp、微信和主营产品。下一次沟通重点确认进口品类、年采购量和是否接受样品费。','客户备忘','展会线索,补充资料,待跟进','','','u_manager_alex','europe',0,0,NULL,'2026-06-27 16:40:00'),('m3','报价复盘要点','成交前复盘三个点：价格是否含汇率缓冲、交期是否写清工作日、付款条款是否与客户等级匹配。','复盘','报价,复盘,SOP','','','u_sales_mia','europe',0,0,NULL,'2026-06-27 01:30:00');
/*!40000 ALTER TABLE `memos` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `monthly_sales_records` WRITE;
/*!40000 ALTER TABLE `monthly_sales_records` DISABLE KEYS */;
/*!40000 ALTER TABLE `monthly_sales_records` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `ocr_jobs` WRITE;
/*!40000 ALTER TABLE `ocr_jobs` DISABLE KEYS */;
/*!40000 ALTER TABLE `ocr_jobs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `order_events` WRITE;
/*!40000 ALTER TABLE `order_events` DISABLE KEYS */;
INSERT INTO `order_events` VALUES ('oe_1','o_2607_0001','created','','','由商机「Evergreen GmbH 复购订单」自动生成订单。','u_sales_shirley','deal','d5','2026-07-10 14:00:00.000'),('oe_2','o_2607_0001','status','pending','confirmed','收到客户 30% 定金，订单转已确认。','u_sales_shirley','','','2026-07-11 10:00:00.000'),('oe_3','o_2607_0001','status','confirmed','in_production','工厂已排产，预计 7 月 30 日完成首批。','u_sales_shirley','','','2026-07-18 11:20:00.000'),('oe_4','o_2606_0007','created','','','手工创建订单并关联商机「Nordic Tools 年度采购」。','u_sales_shirley','deal','d1','2026-06-23 15:10:00.000'),('oe_5','o_2606_0007','status','ready_to_ship','shipped','已装柜出运，提单号 COSCO-7845123。','u_sales_shirley','','','2026-07-06 10:30:00.000'),('oe_6','o_2605_0012','status','delivered','completed','客户已签收并完成尾款支付，订单关闭。','u_sales_mia','','','2026-06-20 17:00:00.000'),('oe_7','o_2607_0003','created','','','手工创建样品订单，等待客户付款。','u_sales_shirley','','','2026-07-19 16:15:00.000');
/*!40000 ALTER TABLE `order_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `order_files` WRITE;
/*!40000 ALTER TABLE `order_files` DISABLE KEYS */;
INSERT INTO `order_files` VALUES ('ofd_1','o_2606_0007','asset_demo_pi_1','pi','PI-2026-0623-001 已发送客户。','u_sales_shirley','2026-06-23 16:00:00',''),('ofd_2','o_2606_0007','asset_demo_pl_1','pl','装箱单（含 20 台 GL-200）。','u_sales_shirley','2026-07-05 17:00:00',''),('ofd_3','o_2606_0007','asset_demo_cert_1','certificate','CE 认证与 RoHS 报告。','u_sales_shirley','2026-07-05 17:05:00',''),('ofd_4','o_2607_0001','asset_demo_contract_1','contract','复购框架合同（2026 年度）。','u_sales_shirley','2026-07-10 15:00:00',''),('ofd_5','o_2607_0001','asset_demo_payment_1','payment','定金水单 17,100 USD。','u_sales_shirley','2026-07-11 09:50:00','');
/*!40000 ALTER TABLE `order_files` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `order_items` WRITE;
/*!40000 ALTER TABLE `order_items` DISABLE KEYS */;
INSERT INTO `order_items` VALUES ('oi_1','o_2607_0001',1,'包装设备 PE-100','PE-100 / 220V 半自动',95.000,'SET',600.0000,57000.00,0.000,'分批生产，首批 40 台。'),('oi_2','o_2606_0007',1,'LED 工程灯 GL-200','GJ-GL200 / 200W 深灰',20.000,'PCS',185.0000,3700.00,20.000,''),('oi_3','o_2605_0012',1,'工业组件 IC-300','IC-300 / 标准接线',16.000,'SET',600.0000,9600.00,16.000,''),('oi_4','o_2607_0003',1,'智能家居套装 SH-100','SH-100 / EU 标准套装',5.000,'SET',550.0000,2750.00,0.000,'样品测试单。');
/*!40000 ALTER TABLE `order_items` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `orders` WRITE;
/*!40000 ALTER TABLE `orders` DISABLE KEYS */;
INSERT INTO `orders` VALUES ('o_2605_0012','GJ-SO-2605-0012','KR-2405-88','d3',1,'c3','Kanto Retail','completed','USD',9600.00,'CIF','T/T before shipment','Shanghai, China','Yokohama, Japan','KR-2405-88',1,'2026-05-28','2026-05-12 09:00:00','2026-05-29 12:00:00','2026-06-18 13:00:00','2026-06-20 17:00:00',NULL,'','ERP-2026-05-0012','synced','manual','u_sales_mia','europe','已完成回款，客户反馈良好。','u_sales_mia','2026-05-11 11:00:00','2026-06-20 17:00:00'),('o_2606_0007','GJ-SO-2606-0007','','d1',1,'c1','Nordic Tools AB','shipped','USD',3700.00,'FOB','T/T in advance','Shanghai, China','Stockholm, Sweden','NT-PO-77120',1,'2026-07-05','2026-06-24 16:00:00','2026-07-06 10:30:00',NULL,NULL,NULL,'','ERP-2026-06-0007','synced','manual','u_sales_shirley','europe','首单样品试单，客户已收到提单。','u_sales_shirley','2026-06-23 15:10:00','2026-07-06 10:30:00'),('o_2607_0001','GJ-SO-2607-0001','EG-2026-PO-0117','d5',1,'c5','Evergreen GmbH','in_production','USD',57000.00,'FOB','30% T/T deposit, 70% before shipment','Shanghai, China','Hamburg, Germany','EG-2026-PO-0117',1,'2026-08-05','2026-07-11 10:00:00',NULL,NULL,NULL,NULL,'','','none','deal_auto','u_sales_shirley','europe','复购订单，客户要求 8 月上旬发运。','u_sales_shirley','2026-07-10 14:00:00','2026-07-18 11:20:00'),('o_2607_0003','GJ-SO-2607-0003','','d2',1,'c2','Atlas Home Inc','pending','USD',2750.00,'EXW','T/T 30% deposit, 70% before shipment','Shanghai, China','Los Angeles, USA','',1,'2026-08-20',NULL,NULL,NULL,NULL,NULL,'','','none','manual','u_sales_shirley','europe','样品单待客户确认付款。','u_sales_shirley','2026-07-19 16:15:00','2026-07-19 16:15:00');
/*!40000 ALTER TABLE `orders` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_accepted_identifiers` WRITE;
/*!40000 ALTER TABLE `organization_accepted_identifiers` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_accepted_identifiers` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_alias_facts` WRITE;
/*!40000 ALTER TABLE `organization_alias_facts` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_alias_facts` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_canonical_mappings` WRITE;
/*!40000 ALTER TABLE `organization_canonical_mappings` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_canonical_mappings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_authority_profiles` WRITE;
/*!40000 ALTER TABLE `organization_identity_authority_profiles` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_authority_profiles` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_claims` WRITE;
/*!40000 ALTER TABLE `organization_identity_claims` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_claims` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_conflict_keys` WRITE;
/*!40000 ALTER TABLE `organization_identity_conflict_keys` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_conflict_keys` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_conflict_organizations` WRITE;
/*!40000 ALTER TABLE `organization_identity_conflict_organizations` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_conflict_organizations` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_conflict_reviews` WRITE;
/*!40000 ALTER TABLE `organization_identity_conflict_reviews` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_conflict_reviews` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_conflicts` WRITE;
/*!40000 ALTER TABLE `organization_identity_conflicts` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_conflicts` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_contract_metadata` WRITE;
/*!40000 ALTER TABLE `organization_identity_contract_metadata` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_contract_metadata` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_events` WRITE;
/*!40000 ALTER TABLE `organization_identity_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_resolution_bindings` WRITE;
/*!40000 ALTER TABLE `organization_identity_resolution_bindings` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_resolution_bindings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_resolution_identifiers` WRITE;
/*!40000 ALTER TABLE `organization_identity_resolution_identifiers` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_resolution_identifiers` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_resolutions` WRITE;
/*!40000 ALTER TABLE `organization_identity_resolutions` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_resolutions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_identity_team_guards` WRITE;
/*!40000 ALTER TABLE `organization_identity_team_guards` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_identity_team_guards` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_memberships` WRITE;
/*!40000 ALTER TABLE `organization_memberships` DISABLE KEYS */;
INSERT INTO `organization_memberships` VALUES ('om_6360b5ddbfa77f4e477ec9ebc8ac33fe82447094','europe','mem_845b3228885cecbb2b4fda89dce45244175f1761','org_b11f203e8e6ce90d0ab5a01a37ac2486','primary',0,'2026-12-02 21:58:26.000',NULL,NULL,'2026-12-02 22:02:33.578'),('om_78301ccfe106dc3ad712227d5c4849d23fe702e9','europe','mem_cb3de53a478e02691809fb125ec721b57a677358','org_b11f203e8e6ce90d0ab5a01a37ac2486','primary',0,'2026-12-02 21:57:52.000',NULL,NULL,'2026-12-02 21:58:25.254'),('om_9834600754e912370df4ed9e866e8b28407f76b9','europe','mem_7f28ebf5efad3ccbaa053e2be83ed8de4f85ea85','org_b11f203e8e6ce90d0ab5a01a37ac2486','primary',0,'2026-12-02 21:58:26.000',NULL,NULL,'2026-12-02 22:02:33.578'),('om_cac55eb90e8fc83056f3757c055ff8b4ed07e35c','europe','mem_e4ade19a8d51f5e56c557b27f1db745a182cb532','org_b11f203e8e6ce90d0ab5a01a37ac2486','primary',0,'2026-12-02 21:58:26.000',NULL,NULL,'2026-12-02 22:02:33.578'),('om_d00629332610e036c2b0bb915a1757b59e210450','europe','mem_a8ffb8ec1f932ebac815586ffdfaa88c9bc516f0','org_b11f203e8e6ce90d0ab5a01a37ac2486','primary',0,'2026-12-02 21:58:26.000',NULL,NULL,'2026-12-02 22:02:33.578');
/*!40000 ALTER TABLE `organization_memberships` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_relation_facts` WRITE;
/*!40000 ALTER TABLE `organization_relation_facts` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_relation_facts` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_source_bindings` WRITE;
/*!40000 ALTER TABLE `organization_source_bindings` DISABLE KEYS */;
/*!40000 ALTER TABLE `organization_source_bindings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organization_units` WRITE;
/*!40000 ALTER TABLE `organization_units` DISABLE KEYS */;
INSERT INTO `organization_units` VALUES ('org_b11f203e8e6ce90d0ab5a01a37ac2486','europe',NULL,'europe','company-root','company','/org_b11f203e8e6ce90d0ab5a01a37ac2486/',0,0,'active',1,'2026-12-02 21:58:25.252','2026-12-02 21:58:25.252');
/*!40000 ALTER TABLE `organization_units` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `organizations` WRITE;
/*!40000 ALTER TABLE `organizations` DISABLE KEYS */;
/*!40000 ALTER TABLE `organizations` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `outbound_email_logs` WRITE;
/*!40000 ALTER TABLE `outbound_email_logs` DISABLE KEYS */;
/*!40000 ALTER TABLE `outbound_email_logs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `outreach_sequences` WRITE;
/*!40000 ALTER TABLE `outreach_sequences` DISABLE KEYS */;
/*!40000 ALTER TABLE `outreach_sequences` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `packaging_plans` WRITE;
/*!40000 ALTER TABLE `packaging_plans` DISABLE KEYS */;
/*!40000 ALTER TABLE `packaging_plans` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `peers` WRITE;
/*!40000 ALTER TABLE `peers` DISABLE KEYS */;
/*!40000 ALTER TABLE `peers` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `permissions` WRITE;
/*!40000 ALTER TABLE `permissions` DISABLE KEYS */;
INSERT INTO `permissions` VALUES ('agent.manage','tenant','Agent','agent','manage','管理 Agent 与知识','','high','[\"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.082'),('agent.use','tenant','Agent','agent','use','使用业务 Agent','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.082'),('approval.read','tenant','审批','approval','read','查看审批中心','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.099'),('approval.task.act','tenant','审批','approval.task','act','处理审批任务','','sensitive','[\"self\"]','active','iam-foundation-v1','2026-12-02 23:24:07.100'),('approval.workflow.manage','tenant','审批','approval.workflow','manage','管理审批流程','','critical','[\"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.101'),('audit.read','tenant','权限','audit','read','查看权限审计','','high','[\"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.109'),('commission.manage','tenant','提成','commission','manage','维护提成对账','','critical','[\"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.078'),('commission.read','tenant','提成','commission','read','查看提成对账','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.077'),('communication.read','tenant','通信','communication','read','查看客户通信','','sensitive','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.080'),('communication.send','tenant','通信','communication','send','发送客户通信','','high','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.081'),('customer.assign','tenant','客户','customer','assign','分配客户','','sensitive','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.048'),('customer.create','tenant','客户','customer','create','创建客户','','normal','[\"self\", \"org_unit\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.045'),('customer.delete','tenant','客户','customer','delete','删除客户','','high','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.047'),('customer.export','tenant','客户','customer','export','导出客户','','critical','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.050'),('customer.pool.claim','tenant','客户','customer.pool','claim','领取公池客户','','normal','[\"public_pool\"]','active','iam-foundation-v1','2026-12-02 23:24:07.051'),('customer.pool.release','tenant','客户','customer.pool','release','释放客户到公池','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.052'),('customer.read','tenant','客户','customer','read','查看客户','','normal','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\", \"public_pool\"]','active','iam-foundation-v1','2026-12-02 23:24:07.045'),('customer.update','tenant','客户','customer','update','维护客户','','normal','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.046'),('daily_report.comment','tenant','协作','daily_report','comment','评论日报','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.073'),('daily_report.create','tenant','协作','daily_report','create','提交日报','','normal','[\"self\"]','active','iam-foundation-v1','2026-12-02 23:24:07.072'),('daily_report.read','tenant','协作','daily_report','read','查看日报','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.071'),('database.maintain','tenant','系统','database','maintain','执行数据库维护','','critical','[\"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.111'),('deal.create','tenant','商机','deal','create','创建商机','','normal','[\"self\", \"org_unit\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.063'),('deal.delete','tenant','商机','deal','delete','删除商机','','high','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.065'),('deal.quote.create','tenant','商机','deal.quote','create','创建报价与 PI','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.068'),('deal.read','tenant','商机','deal','read','查看商机','','normal','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.062'),('deal.stage.advance','tenant','商机','deal.stage','advance','推进商机阶段','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.066'),('deal.stage.override','tenant','商机','deal.stage','override','跨阶段推进商机','','sensitive','[\"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.067'),('deal.update','tenant','商机','deal','update','维护商机','','normal','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.064'),('document.approve','tenant','单据','document','approve','审核外贸单据','','critical','[\"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.077'),('document.manage','tenant','单据','document','manage','维护外贸单据','','high','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.076'),('document.read','tenant','单据','document','read','查看外贸单据','','sensitive','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.076'),('finance.manage','tenant','财务','finance','manage','维护票据与流水','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.093'),('finance.read','tenant','财务','finance','read','查看票据与流水','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.092'),('integration.approval.act','tenant','集成','integration.approval','act','审批外部工具操作','','critical','[\"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.086'),('integration.connect','tenant','集成','integration','connect','创建与维护外部工具连接','','high','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.084'),('integration.execute','tenant','集成','integration','execute','调用已审核外部工具','','high','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.085'),('integration.manage','tenant','集成','integration','manage','管理外部工具连接','','critical','[\"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.087'),('integration.read','tenant','集成','integration','read','查看外部工具连接','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.083'),('lead.assign','tenant','线索','lead','assign','分配线索','','sensitive','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.042'),('lead.create','tenant','线索','lead','create','创建线索','','normal','[\"self\", \"org_unit\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.039'),('lead.delete','tenant','线索','lead','delete','删除线索','','high','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.041'),('lead.export','tenant','线索','lead','export','导出线索','','high','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.044'),('lead.read','tenant','线索','lead','read','查看线索','','normal','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.038'),('lead.update','tenant','线索','lead','update','维护线索','','normal','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.040'),('member.manage','tenant','组织','member','manage','管理公司成员','','critical','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.103'),('member.read','tenant','组织','member','read','查看公司成员','','sensitive','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.102'),('message.read','tenant','协作','message','read','查看站内消息','','normal','[\"self\"]','active','iam-foundation-v1','2026-12-02 23:24:07.075'),('message.send','tenant','协作','message','send','发送站内消息','','normal','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.075'),('order.manage','tenant','订单','order','manage','维护订单','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.097'),('order.read','tenant','订单','order','read','查看订单','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.096'),('order.status.override','tenant','订单','order.status','override','订单状态回退/强推','','high','[\"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.098'),('org.manage','tenant','组织','org','manage','管理组织架构','','critical','[\"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.105'),('org.read','tenant','组织','org','read','查看组织架构','','normal','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.104'),('packaging.create','tenant','包装方案','packaging','create','创建包装方案','','normal','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.055'),('packaging.delete','tenant','包装方案','packaging','delete','删除包装方案','','high','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.057'),('packaging.read','tenant','包装方案','packaging','read','查看包装方案','','normal','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.054'),('packaging.update','tenant','包装方案','packaging','update','维护包装方案','','normal','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.056'),('peer.pool.share','tenant','同行','peer.pool','share','推送成员同行到共享池','','sensitive','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.053'),('permission.assign','tenant','权限','permission','assign','授予成员权限','','critical','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.108'),('product.manage','tenant','产品','product','manage','维护产品资料','','sensitive','[\"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.091'),('product.read','tenant','产品','product','read','查看产品资料','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.090'),('prospect.execute','tenant','获客','prospect','execute','执行获客任务','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.079'),('prospect.read','tenant','获客','prospect','read','查看获客任务与候选','','normal','[\"self\", \"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.078'),('reminder.manage','tenant','协作','reminder','manage','维护提醒规则','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.074'),('reminder.read','tenant','协作','reminder','read','查看提醒规则','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.073'),('report.export','tenant','经营','report','export','导出经营报表','','critical','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.070'),('report.read','tenant','经营','report','read','查看经营报表','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.069'),('role.manage','tenant','权限','role','manage','管理角色','','critical','[\"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.107'),('role.read','tenant','权限','role','read','查看角色','','sensitive','[\"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.106'),('shipment.manage','tenant','发货','shipment','manage','维护发货信息','','sensitive','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.095'),('shipment.read','tenant','发货','shipment','read','查看发货信息','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.094'),('supplier.create','tenant','供应商','supplier','create','创建供应商','','normal','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.059'),('supplier.delete','tenant','供应商','supplier','delete','删除供应商','','high','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.061'),('supplier.read','tenant','供应商','supplier','read','查看供应商','','normal','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.058'),('supplier.update','tenant','供应商','supplier','update','维护供应商','','normal','[\"org_unit\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.060'),('system.settings.manage','tenant','系统','system.settings','manage','维护公司设置','','critical','[\"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.110'),('training.manage','tenant','培训','training','manage','管理资料与训练','','sensitive','[\"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.089'),('training.read','tenant','培训','training','read','查看资料与训练','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.088'),('workspace.dashboard.manage','tenant','工作台','workspace.dashboard','manage','维护工作台业务内容','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.037'),('workspace.dashboard.read','tenant','工作台','workspace.dashboard','read','查看经营工作台','','normal','[\"self\", \"org_subtree\", \"tenant\"]','active','iam-foundation-v1','2026-12-02 23:24:07.036');
/*!40000 ALTER TABLE `permissions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `plan_tasks` WRITE;
/*!40000 ALTER TABLE `plan_tasks` DISABLE KEYS */;
INSERT INTO `plan_tasks` VALUES ('pt_seed_1','整理产品分类与卖点卡','前置准备','产品知识','high','planned','','形成核心产品线的分类卡与销售卖点','把用途、规格、材质、认证、包装、交期和常见问题做成销售可复制版本。','','','','',NULL,'',NULL,'',NULL,'','u_sales_shirley','europe','2026-06-27 17:00:00','2026-06-27 17:00:00'),('pt_seed_2','建立目标客户搜索关键词库 10 组','获客准备','客户开发','high','planned','','覆盖经销商、系统集成商、OEM、EPC、MRO 五类客户','按国家、客户角色和产品线组合 Google、LinkedIn、B2B 平台关键词，并沉淀到资料区。','','','','',NULL,'',NULL,'',NULL,'','u_sales_shirley','europe','2026-06-27 17:10:00','2026-06-27 17:10:00'),('pt_seed_3','新增 30 家目标客户到客户池','首周执行','客户开发','medium','planned','','客户字段完整率不低于 80%','录入公司名、国家、官网、联系人线索、产品匹配点和下一步触达动作。','','','','',NULL,'',NULL,'',NULL,'','u_sales_shirley','europe','2026-06-27 17:20:00','2026-06-27 17:20:00'),('pt_seed_4','完成客户角色-痛点-话术表','触达准备','话术资料','medium','planned','','每类客户至少 1 套首触达话术和 1 套跟进话术','把经销商、OEM、EPC、MRO、终端工程师的关注点拆成邮件标题、开场、参数确认和案例补充。','','','','',NULL,'',NULL,'',NULL,'','u_sales_shirley','europe','2026-06-27 17:30:00','2026-06-27 17:30:00');
/*!40000 ALTER TABLE `plan_tasks` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `plan_templates` WRITE;
/*!40000 ALTER TABLE `plan_templates` DISABLE KEYS */;
/*!40000 ALTER TABLE `plan_templates` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `platform_audit_events` WRITE;
/*!40000 ALTER TABLE `platform_audit_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `platform_audit_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `platform_mfa_challenges` WRITE;
/*!40000 ALTER TABLE `platform_mfa_challenges` DISABLE KEYS */;
/*!40000 ALTER TABLE `platform_mfa_challenges` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `platform_mfa_recovery_codes` WRITE;
/*!40000 ALTER TABLE `platform_mfa_recovery_codes` DISABLE KEYS */;
/*!40000 ALTER TABLE `platform_mfa_recovery_codes` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `platform_operator_mfa` WRITE;
/*!40000 ALTER TABLE `platform_operator_mfa` DISABLE KEYS */;
/*!40000 ALTER TABLE `platform_operator_mfa` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `platform_operator_role_assignments` WRITE;
/*!40000 ALTER TABLE `platform_operator_role_assignments` DISABLE KEYS */;
INSERT INTO `platform_operator_role_assignments` VALUES ('pop_9cb545d9d46474df2ffc01a57feed6a89631e0c4','platform_owner','active','2026-12-02 22:02:33.616');
/*!40000 ALTER TABLE `platform_operator_role_assignments` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `platform_operators` WRITE;
/*!40000 ALTER TABLE `platform_operators` DISABLE KEYS */;
INSERT INTO `platform_operators` VALUES ('pop_9cb545d9d46474df2ffc01a57feed6a89631e0c4','u_super_admin','active',1,1,'2026-12-02 22:02:33.615','2026-12-02 23:24:07.150');
/*!40000 ALTER TABLE `platform_operators` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `platform_role_permissions` WRITE;
/*!40000 ALTER TABLE `platform_role_permissions` DISABLE KEYS */;
INSERT INTO `platform_role_permissions` VALUES ('platform_owner','platform.audit.export','2026-12-02 21:57:50.248'),('platform_owner','platform.audit.read','2026-12-02 21:57:50.248'),('platform_owner','platform.dashboard.read','2026-12-02 21:57:50.241'),('platform_owner','platform.health.read','2026-12-02 21:57:50.246'),('platform_owner','platform.integration.connector.review','2026-12-02 21:57:50.248'),('platform_owner','platform.job.execute','2026-12-02 21:57:50.247'),('platform_owner','platform.job.read','2026-12-02 21:57:50.247'),('platform_owner','platform.operator.manage','2026-12-02 21:57:50.244'),('platform_owner','platform.operator.read','2026-12-02 21:57:50.244'),('platform_owner','platform.release.manage','2026-12-02 21:57:50.247'),('platform_owner','platform.role.manage','2026-12-02 21:57:50.245'),('platform_owner','platform.support.request.approve','2026-12-02 21:57:50.245'),('platform_owner','platform.support.request.create','2026-12-02 21:57:50.245'),('platform_owner','platform.support.session.start','2026-12-02 21:57:50.246'),('platform_owner','platform.support.session.terminate','2026-12-02 21:57:50.246'),('platform_owner','platform.tenant.admin.bootstrap','2026-12-02 21:57:50.242'),('platform_owner','platform.tenant.create','2026-12-02 21:57:50.242'),('platform_owner','platform.tenant.metadata.read','2026-12-02 21:57:50.242'),('platform_owner','platform.tenant.plan.manage','2026-12-02 21:57:50.244'),('platform_owner','platform.tenant.restore','2026-12-02 21:57:50.243'),('platform_owner','platform.tenant.suspend','2026-12-02 21:57:50.243');
/*!40000 ALTER TABLE `platform_role_permissions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `platform_roles` WRITE;
/*!40000 ALTER TABLE `platform_roles` DISABLE KEYS */;
INSERT INTO `platform_roles` VALUES ('platform_owner','platform_owner','平台所有者','active',1,'2026-12-02 21:57:50.239','2026-12-02 23:24:07.149');
/*!40000 ALTER TABLE `platform_roles` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `problems` WRITE;
/*!40000 ALTER TABLE `problems` DISABLE KEYS */;
INSERT INTO `problems` VALUES ('p1','Nordic Tools 报价后 5 天未回复','报价跟进','high','solving','u_sales_shirley','europe','Nordic Tools AB','CE 证书和交期说明不完整，客户采购内部审批被卡住。','补发对应型号 CE 证书、测试报告摘要和新版交期承诺，并在邮件中拆分技术资料与商务确认。','今天 16:00 前发送资料包，明天上午企微二次确认。','今天 16:00',NULL,'2026-06-27 16:20:00'),('p2','欧洲报价模板版本混用','资料维护','medium','open','u_sales_mia','europe','团队共用','旧模板仍在销售个人文件夹中流转，MOQ 与汇率说明口径不一致。','资料库只保留 V3 模板，企微群推送替换通知，并让考试系统加入报价模板题。','Mia 今日完成模板替换，Alex 明日晨会抽查。','明天 10:00',NULL,'2026-06-27 15:45:00'),('p3','OCR 展会线索国家字段识别偏差','工具/OCR','low','resolved','u_manager_alex','europe','展会线索池','名片城市和国家字段靠近，英文缩写被误映射。','增加国家白名单校验和人工确认提示，低置信度字段默认不勾选。','已更新字段映射，下周复盘识别准确率。','已完成','2026-06-27 11:20:00','2026-06-26 18:30:00');
/*!40000 ALTER TABLE `problems` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `procurement_signals` WRITE;
/*!40000 ALTER TABLE `procurement_signals` DISABLE KEYS */;
/*!40000 ALTER TABLE `procurement_signals` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `product_certificates` WRITE;
/*!40000 ALTER TABLE `product_certificates` DISABLE KEYS */;
INSERT INTO `product_certificates` VALUES ('pc_cal_tc90','p_temp_tc90','计量校准证书','CALIBRATION','CAL-2026-TC90-0009','中国计量院','2026-01-09','2027-01-08','','每年校准一次。','u_sales_mia','europe','2026-12-02 21:58:26.123','2026-12-02 21:58:26.123'),('pc_ce_gl200','p_led_gl200','CE 认证证书','CE','CE-2023-GL200-0088','TÜV Rheinland','2023-02-10','2028-02-09','','覆盖 GL 系列工程灯具，长期有效资质。','u_sales_shirley','europe','2026-12-02 21:58:26.117','2026-12-02 21:58:26.117'),('pc_ce_pe100','p_pack_pe100','机械安全 CE 证书','CE','CE-2021-PE100-0661','TÜV Rheinland','2021-09-15','2026-09-14','','即将到期：需在发运前完成换证。','u_sales_shirley','europe','2026-12-02 21:58:26.123','2026-12-02 21:58:26.123'),('pc_ce_sh100','p_smart_sh100','CE EMC 证书','CE','CE-2022-SH100-0451','Intertek','2022-11-05','2025-11-04','','已过期证书：需重新送检后方可对欧盟出货。','u_sales_shirley','europe','2026-12-02 21:58:26.120','2026-12-02 21:58:26.120'),('pc_fcc_sh100','p_smart_sh100','FCC 认证','FCC','FCC-2024-SH100-0302','Bureau Veritas','2024-03-02','2027-03-01','','面向美国市场必备。','u_sales_shirley','europe','2026-12-02 21:58:26.121','2026-12-02 21:58:26.121'),('pc_iso_ic300','p_industrial_ic300','ISO 9001 体系证书','ISO9001','ISO9001-2023-IC300','TÜV SÜD','2023-06-20','2026-12-20','','临期证书：12 月下旬到期。','u_sales_mia','europe','2026-12-02 21:58:26.122','2026-12-02 21:58:26.122'),('pc_rohs_gl200','p_led_gl200','RoHS 检测报告','RoHS','RoHS-2024-0113','SGS','2024-01-13','2026-12-31','','临期证书：年底到期，需提前安排复检。','u_sales_shirley','europe','2026-12-02 21:58:26.119','2026-12-02 21:58:26.119');
/*!40000 ALTER TABLE `product_certificates` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `products` WRITE;
/*!40000 ALTER TABLE `products` DISABLE KEYS */;
INSERT INTO `products` VALUES ('p_industrial_ic300','工业组件','Industrial Component','IC-300','工业组件','SET',600.0000,'USD','8537109090','标准工业控制组件，适配产线控制柜，支持定制接线。','Standard industrial control component for production cabinets.','[\"工业\", \"控制组件\"]','','IC-300-STD','钣金 + PCB','工业灰','300 × 220 × 150 mm',8.400,9.600,38.00,30.00,24.00,1,0,'u_sales_mia','europe','2026-07-02 17:30:00'),('p_led_gl200','LED 工程灯','LED Project Light','GJ-GL200','照明产品','PCS',185.0000,'USD','9405410000','200W 高流明工程投光灯，适用于仓储、港口与工业照明场景。','200W high-lumen industrial floodlight for warehouse and port lighting.','[\"工程照明\", \"LED\", \"主推\"]','','GJ-GL200-200W','压铸铝 + 钢化玻璃','深灰','400 × 320 × 120 mm',6.800,7.600,45.00,36.00,18.00,1,0,'u_sales_shirley','europe','2026-07-01 16:00:00'),('p_led_sl100','LED 样品灯','LED Sample Light','GJ-SL100','照明产品','PCS',46.0000,'USD','9405410000','客户样品与展会用小型 LED 灯具，出货快、单价低。','Compact LED sample light for client demonstrations.','[\"样品\", \"LED\"]','','GJ-SL100-50W','铝合金','银色','220 × 180 × 90 mm',1.200,1.500,26.00,22.00,12.00,4,0,'u_sales_shirley','europe','2026-07-01 16:10:00'),('p_pack_pe100','包装设备','Packaging Machine','PE-100','包装设备','SET',600.0000,'USD','8422309090','半自动缠绕包装设备，适合出口装箱与托盘打包。','Semi-automatic wrapping machine for export pallet packing.','[\"包装设备\", \"复购\"]','','PE-100-220V','碳钢喷涂机架','蓝色','1250 × 900 × 1500 mm',210.000,240.000,135.00,100.00,160.00,1,0,'u_sales_shirley','europe','2026-07-03 14:00:00'),('p_smart_sh100','智能家居套装','Smart Home Kit','SH-100','家居产品','SET',550.0000,'USD','8531100000','含智能网关、人体传感器与智能开关的家居套装，支持 App 联动。','Smart home starter kit with gateway, motion sensor and smart switch.','[\"智能家居\", \"套装\"]','','SH-100-EU','ABS + 电子元件','白色','网关 90 × 90 × 30 mm',1.900,2.400,32.00,26.00,14.00,6,0,'u_sales_shirley','europe','2026-07-02 17:00:00'),('p_temp_tc90','温度控制器','Temperature Controller','TC-90','温控产品','PCS',600.0000,'USD','9032100000','工业级数字温度控制器，支持 -40~120℃ 宽温测量。','Industrial digital temperature controller with wide range.','[\"温控\", \"仪表\"]','','TC-90-DIN','阻燃工程塑料','黑色','96 × 96 × 80 mm',0.450,0.600,14.00,14.00,11.00,10,0,'u_sales_mia','europe','2026-07-03 10:00:00');
/*!40000 ALTER TABLE `products` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_campaign_events` WRITE;
/*!40000 ALTER TABLE `prospect_campaign_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_campaign_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_campaign_versions` WRITE;
/*!40000 ALTER TABLE `prospect_campaign_versions` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_campaign_versions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_campaigns` WRITE;
/*!40000 ALTER TABLE `prospect_campaigns` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_campaigns` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_candidate_processing` WRITE;
/*!40000 ALTER TABLE `prospect_candidate_processing` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_candidate_processing` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_coverage_contract_metadata` WRITE;
/*!40000 ALTER TABLE `prospect_coverage_contract_metadata` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_coverage_contract_metadata` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_coverage_events` WRITE;
/*!40000 ALTER TABLE `prospect_coverage_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_coverage_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_coverage_team_guards` WRITE;
/*!40000 ALTER TABLE `prospect_coverage_team_guards` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_coverage_team_guards` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_execution_attempts` WRITE;
/*!40000 ALTER TABLE `prospect_execution_attempts` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_execution_attempts` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_execution_checkpoints` WRITE;
/*!40000 ALTER TABLE `prospect_execution_checkpoints` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_execution_checkpoints` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_execution_events` WRITE;
/*!40000 ALTER TABLE `prospect_execution_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_execution_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_execution_leases` WRITE;
/*!40000 ALTER TABLE `prospect_execution_leases` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_execution_leases` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_execution_pages` WRITE;
/*!40000 ALTER TABLE `prospect_execution_pages` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_execution_pages` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_execution_throttles` WRITE;
/*!40000 ALTER TABLE `prospect_execution_throttles` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_execution_throttles` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_outreach_batches` WRITE;
/*!40000 ALTER TABLE `prospect_outreach_batches` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_outreach_batches` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_outreach_plans` WRITE;
/*!40000 ALTER TABLE `prospect_outreach_plans` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_outreach_plans` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_provider_request_accounting_evidence` WRITE;
/*!40000 ALTER TABLE `prospect_provider_request_accounting_evidence` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_provider_request_accounting_evidence` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_provider_request_attempt_bindings` WRITE;
/*!40000 ALTER TABLE `prospect_provider_request_attempt_bindings` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_provider_request_attempt_bindings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_provider_request_dispatches` WRITE;
/*!40000 ALTER TABLE `prospect_provider_request_dispatches` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_provider_request_dispatches` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_provider_request_events` WRITE;
/*!40000 ALTER TABLE `prospect_provider_request_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_provider_request_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_provider_request_ledgers` WRITE;
/*!40000 ALTER TABLE `prospect_provider_request_ledgers` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_provider_request_ledgers` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_qualification_contract_metadata` WRITE;
/*!40000 ALTER TABLE `prospect_qualification_contract_metadata` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_qualification_contract_metadata` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_qualification_facts` WRITE;
/*!40000 ALTER TABLE `prospect_qualification_facts` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_qualification_facts` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_qualification_team_guards` WRITE;
/*!40000 ALTER TABLE `prospect_qualification_team_guards` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_qualification_team_guards` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_run_events` WRITE;
/*!40000 ALTER TABLE `prospect_run_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_run_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_run_feed_events` WRITE;
/*!40000 ALTER TABLE `prospect_run_feed_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_run_feed_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_run_queue_child_bindings` WRITE;
/*!40000 ALTER TABLE `prospect_run_queue_child_bindings` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_run_queue_child_bindings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_run_queue_parent_bindings` WRITE;
/*!40000 ALTER TABLE `prospect_run_queue_parent_bindings` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_run_queue_parent_bindings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_run_shards` WRITE;
/*!40000 ALTER TABLE `prospect_run_shards` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_run_shards` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_schedules` WRITE;
/*!40000 ALTER TABLE `prospect_schedules` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_schedules` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_search_runs` WRITE;
/*!40000 ALTER TABLE `prospect_search_runs` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_search_runs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_source_raw_batches` WRITE;
/*!40000 ALTER TABLE `prospect_source_raw_batches` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_source_raw_batches` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_source_raw_hits` WRITE;
/*!40000 ALTER TABLE `prospect_source_raw_hits` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_source_raw_hits` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_source_raw_records` WRITE;
/*!40000 ALTER TABLE `prospect_source_raw_records` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_source_raw_records` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_strategies` WRITE;
/*!40000 ALTER TABLE `prospect_strategies` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_strategies` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_strategy_events` WRITE;
/*!40000 ALTER TABLE `prospect_strategy_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_strategy_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_strategy_source_positions` WRITE;
/*!40000 ALTER TABLE `prospect_strategy_source_positions` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_strategy_source_positions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_strategy_suggestions` WRITE;
/*!40000 ALTER TABLE `prospect_strategy_suggestions` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_strategy_suggestions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_super_search_missions` WRITE;
/*!40000 ALTER TABLE `prospect_super_search_missions` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_super_search_missions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `prospect_touchpoints` WRITE;
/*!40000 ALTER TABLE `prospect_touchpoints` DISABLE KEYS */;
/*!40000 ALTER TABLE `prospect_touchpoints` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `provider_catalog` WRITE;
/*!40000 ALTER TABLE `provider_catalog` DISABLE KEYS */;
INSERT INTO `provider_catalog` VALUES ('provider_ai_search','ai_search','AI 搜索','ai','assisted_discovery','api','','','[\"ai\", \"company\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"ai\", \"keyHint\": \"使用「AI 模型配置」中已启用、勾选自动获客且通过 Web Search 测试的 OpenAI 模型。\", \"costNote\": \"强制通过 Web Search 生成候选并取得官网引用；无引用的网址不会作为官网保存。\", \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_anysearch','anysearch','AnySearch','web','discovery','api','https://api.anysearch.com','https://www.anysearch.com/docs','[\"web\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"byok_free\", \"keyHint\": \"可不填，系统会使用匿名低频额度；填写 AnySearch API Key 后使用你的账号额度。\", \"costNote\": \"Web 搜索来源；支持匿名低频调用，也可自带 Key 提升稳定性。\", \"optionalKey\": true, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_apollo','apollo','Apollo.io','company','company_reference','api','https://api.apollo.io','https://docs.apollo.io/','[\"company\", \"email\", \"enrich\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"paid\", \"keyHint\": \"在 Apollo 后台 Settings → Integrations → API 获取 Key。\", \"costNote\": \"付费，高质量 B2B 公司/联系人；注意额度与合规。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_brave','brave','Brave Search','web','discovery','api','https://api.search.brave.com/res/v1','https://api-dashboard.search.brave.com','[\"web\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"byok_free\", \"keyHint\": \"在 Brave Search API 控制台获取 Subscription Token（免费 2000 次/月）。\", \"costNote\": \"免费额度 2000 次/月，1 次/秒。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_brazil_pncp','brazil_pncp','巴西 PNCP 采购','company','business_signal','api','https://pncp.gov.br','https://pncp.gov.br/api/consulta/swagger-ui/index.html','[\"company\", \"procurement\", \"business_signal\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"巴西国家公共采购门户官方接口，无需 API Key。\", \"costNote\": \"完全免费，扫描仍在接收报价的巴西公共采购并按产品关键词过滤。\", \"optionalKey\": false, \"requiresKey\": false}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_canadabuys_open_data','canadabuys_open_data','CanadaBuys 开放采购数据','company','business_signal','bulk_file','https://canadabuys.canada.ca','https://canadabuys.canada.ca/en/open-data','[\"company\", \"procurement\", \"import\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"该来源不支持当前系统直接自动调用，请从官方入口核实后将企业或结果链接交给系统解析。\", \"costNote\": \"加拿大政府开放采购数据，当前使用官方下载文件人工筛选，再将核实后的企业或结果链接交给系统解析。\", \"optionalKey\": false, \"requiresKey\": false}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_china_customs_statistics','china_customs_statistics','中国海关统计','company','company_reference','website_controlled','https://stats.customs.gov.cn','http://stats.customs.gov.cn/','[\"market_trade\", \"manual_research\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"该来源不支持当前系统直接自动调用，请从官方入口核实后将企业或结果链接交给系统解析。\", \"costNote\": \"中国海关官方统计查询，当前作为市场验证入口，不自动采集企业级明细。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_companies_house','companies_house','Companies House (UK)','company','identity','api','https://api.company-information.service.gov.uk','https://developer.company-information.service.gov.uk/','[\"company\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"byok_free\", \"keyHint\": \"在英国 Companies House 开发者平台免费申请 API Key。\", \"costNote\": \"免费，仅覆盖英国注册公司。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_eprel','eprel','欧盟 EPREL 产品库','company','company_reference','website_controlled','https://eprel.ec.europa.eu','https://eprel.ec.europa.eu/screen/product','[\"company\", \"product\", \"manual_research\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"该来源不支持当前系统直接自动调用，请从官方入口核实后将企业或结果链接交给系统解析。\", \"costNote\": \"欧盟能效产品注册库，适合按产品类别人工核验制造商和型号。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_eu_ecolabel','eu_ecolabel','欧盟 Ecolabel 产品目录','company','company_reference','website_controlled','https://environment.ec.europa.eu','https://environment.ec.europa.eu/topics/circular-economy/eu-ecolabel-home/business/ecat_en','[\"company\", \"product\", \"certification\", \"manual_research\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"该来源不支持当前系统直接自动调用，请从官方入口核实后将企业或结果链接交给系统解析。\", \"costNote\": \"欧盟生态标签官方目录，适合人工查找获认证的企业和产品。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_eu_ted','eu_ted','欧盟 TED 采购公告','company','business_signal','api','https://api.ted.europa.eu','https://docs.ted.europa.eu/api/latest/index.html','[\"company\", \"procurement\", \"business_signal\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"欧盟官方公开接口，无需 API Key。\", \"costNote\": \"完全免费，按产品关键词查找欧盟最新公开采购公告和采购机构。\", \"optionalKey\": false, \"requiresKey\": false}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_eurostat_comext','eurostat_comext','Eurostat Comext','market_trade','market_opportunity','api','https://ec.europa.eu','https://ec.europa.eu/eurostat/web/user-guides/data-browser/api-data-access/api-getting-started/comext-database','[\"trade\"]','[\"reporterCountry\", \"partnerCountry\", \"reporterCode\", \"partnerCode\", \"tradeFlow\", \"classification\", \"requestedClassification\", \"commodityCode\", \"commodityDescription\", \"period\", \"tradeValueUsd\", \"netWeightKg\", \"quantity\", \"quantityUnit\", \"isAggregate\", \"suppressed\", \"statusFlags\", \"sourceRevision\", \"providerRecordId\"]','{\"tier\": \"free\", \"keyHint\": \"Eurostat 官方免费统计接口，无需 API Key。\", \"costNote\": \"欧盟月度货物贸易统计；欧元原值保留为证据，不伪装成美元。\", \"cacheScope\": \"public_api\", \"optionalKey\": false, \"requiresKey\": false}','{\"cacheTtlSeconds\": 86400}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_fmcsa_qcmobile','fmcsa_qcmobile','美国 FMCSA 承运商','company','identity','api','https://mobile.fmcsa.dot.gov','https://mobile.fmcsa.dot.gov/QCDevsite/docs/qcApi','[\"company\", \"identity\", \"contact\", \"logistics\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"byok_free\", \"keyHint\": \"向美国 FMCSA 申请免费的 QCMobile WebKey。\", \"costNote\": \"WebKey 免费，发现和核验美国货运、物流及承运企业的 USDOT 状态与联系方式。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_fr_company_search','fr_company_search','法国企业名录','company','identity','api','https://recherche-entreprises.api.gouv.fr','https://recherche-entreprises.api.gouv.fr/docs/','[\"company\", \"identity\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"法国政府官方企业检索接口，无需 API Key。\", \"costNote\": \"完全免费，核验法国企业名称、SIREN、SIRET、地址和经营状态。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_gleif','gleif','GLEIF 法人库','company','identity','api','https://api.gleif.org/api/v1','https://www.gleif.org/en/lei-data/gleif-api','[\"company\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"免费公开接口，无需 API Key。\", \"costNote\": \"完全免费，覆盖全球有 LEI 的法人实体。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_google_places','google_places','Google Places','company','discovery','api','https://places.googleapis.com/v1','https://developers.google.com/maps/documentation/places/web-service/text-search','[\"maps\", \"company\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"paid\", \"keyHint\": \"在 Google Cloud 启用 Places API (New)、绑定结算账号并创建受限 API Key。\", \"costNote\": \"Google 官方地图企业搜索，按请求字段与调用量计费。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\", \"provider\": \"Google Maps Platform\", \"rawResponseStored\": false, \"productionTermsReviewRequired\": true}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_hunter','hunter','Hunter.io','email','contact','api','https://api.hunter.io/v2','https://hunter.io/api-documentation','[\"email\", \"enrich\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"paid\", \"keyHint\": \"在 hunter.io 后台获取 API Key（含少量免费额度）。\", \"costNote\": \"找域名邮箱最直接，免费额度有限，超出付费。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_importyeti','importyeti','ImportYeti 进口商检索','company','company_reference','manual_assisted','https://www.importyeti.com','https://www.importyeti.com/','[\"company\", \"trade_relationship\", \"manual_research\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"该来源不支持当前系统直接自动调用，请从官方入口核实后将企业或结果链接交给系统解析。\", \"costNote\": \"可免费人工检索美国海运提单关系；遵守站点规则，核实后再导入 CRM。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_koneps','koneps','韩国 KONEPS 采购平台','company','business_signal','website_controlled','https://www.g2b.go.kr','https://www.g2b.go.kr/','[\"company\", \"procurement\", \"manual_research\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"该来源不支持当前系统直接自动调用，请从官方入口核实后将企业或结果链接交给系统解析。\", \"costNote\": \"韩国国家电子采购平台，使用官方门户人工检索，再将核实后的企业或结果链接交给系统解析。\", \"optionalKey\": false, \"requiresKey\": false}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_mexico_denue','mexico_denue','墨西哥 DENUE 企业名录','company','identity','api','https://www.inegi.org.mx','https://www.inegi.org.mx/servicios/api_denue.html','[\"company\", \"identity\", \"contact\", \"website\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"byok_free\", \"keyHint\": \"在墨西哥 INEGI 免费申请 DENUE Token。\", \"costNote\": \"Token 免费，查询墨西哥经营单位、行业、地址、电话、邮箱及官网。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_nppes','nppes','美国 NPPES 医疗机构','company','identity','api','https://npiregistry.cms.hhs.gov','https://npiregistry.cms.hhs.gov/api-page','[\"company\", \"identity\", \"contact\", \"healthcare\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"美国 CMS 官方 NPI Registry 接口，无需 API Key。\", \"costNote\": \"完全免费，用于发现和核验美国医院、诊所、实验室及其他医疗组织。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_opencorporates','opencorporates','OpenCorporates','company','company_reference','api','https://api.opencorporates.com/v0.4','https://api.opencorporates.com/documentation/API-Reference','[\"company\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"paid\", \"keyHint\": \"在 opencorporates.com 申请 API Token 后填入。\", \"costNote\": \"开放/商业混合，需申请 token，注意商用条款。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_openfda_510k','openfda_510k','美国 FDA 510(k)','company','identity','api','https://api.fda.gov','https://open.fda.gov/apis/device/510k/','[\"company\", \"identity\", \"medical_device\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"openFDA 官方公开接口，无需 API Key；可选 Key 不是运行必需。\", \"costNote\": \"完全免费，通过医疗器械 510(k) 记录发现申请企业、产品和公开联系人。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_pdl','pdl','People Data Labs','company','company_reference','api','https://api.peopledatalabs.com/v5','https://docs.peopledatalabs.com/','[\"company\", \"email\", \"enrich\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"paid\", \"keyHint\": \"在 PDL 控制台获取 API Key。\", \"costNote\": \"付费，公司/人员字段丰富，按匹配计费。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_ror','ror','ROR 全球机构库','company','company_reference','api','https://api.ror.org','https://ror.readme.io/docs/rest-api','[\"company\", \"identity\", \"website\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"ROR 官方开放机构接口，无需 API Key。\", \"costNote\": \"完全免费，适合核验科研、医疗、教育及部分企业机构的名称、国家和官网。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_sam_opportunities','sam_opportunities','美国 SAM.gov 商机','company','business_signal','api','https://api.sam.gov','https://open.gsa.gov/api/get-opportunities-public-api/','[\"company\", \"procurement\", \"contact\", \"business_signal\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"byok_free\", \"keyHint\": \"在 SAM.gov 个人资料中申请免费的 Public API Key。\", \"costNote\": \"API Key 免费，查询美国联邦招标、预告、寻源和采购联系人。\", \"optionalKey\": false, \"requiresKey\": true}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_sbir_awards','sbir_awards','美国 SBIR/STTR 获奖企业','company','company_reference','manual_assisted','https://www.sbir.gov','https://www.sbir.gov/awards','[\"company\", \"innovation\", \"manual_research\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"该来源不支持当前系统直接自动调用，请从官方入口核实后将企业或结果链接交给系统解析。\", \"costNote\": \"官方检索入口目前不作为稳定自动 API；可人工发现有研发项目和政府资助记录的企业。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_sec_edgar','sec_edgar','SEC EDGAR','company','identity','api','https://www.sec.gov','https://www.sec.gov/search-filings/edgar-application-programming-interfaces','[\"company\", \"identity\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"这里不是填写 API Key。请按 SEC Fair Access 要求填写“系统名 联系邮箱”，例如 GoodJobCRM admin@example.com。\", \"costNote\": \"免费官方接口；用于核验美国上市及 SEC 申报企业，不提供联系人。\", \"optionalKey\": false, \"requiresKey\": true}','{\"minIntervalMs\": 120, \"cacheTtlSeconds\": 86400, \"requestsPerMinute\": 500, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_serpapi','serpapi','SerpApi (Google)','web','discovery','api','https://serpapi.com','https://serpapi.com','[\"web\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"paid\", \"keyHint\": \"在 serpapi.com 获取 API Key（免费 100 次/月）。\", \"costNote\": \"免费 100 次/月，超出按套餐计费。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_serper','serper','Serper (Google)','web','discovery','api','https://google.serper.dev','https://serper.dev','[\"web\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"byok_free\", \"keyHint\": \"在 serper.dev 注册后获取 API Key（含 2500 次免费额度）。\", \"costNote\": \"免费额度 2500 次，超出按次计费。\", \"optionalKey\": false, \"requiresKey\": true}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_singapore_gebiz','singapore_gebiz','新加坡 GeBIZ 中标数据','company','business_signal','api','https://data.gov.sg','https://data.gov.sg/collections/1920/view','[\"company\", \"procurement\", \"business_signal\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"新加坡政府开放数据接口，无需 API Key。\", \"costNote\": \"完全免费，通过 GeBIZ 已授标记录发现采购机构、供应商、产品描述和中标金额。\", \"optionalKey\": false, \"requiresKey\": false}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_uk_contracts_finder','uk_contracts_finder','英国 Contracts Finder','company','business_signal','api','https://www.contractsfinder.service.gov.uk','https://www.contractsfinder.service.gov.uk/apidocumentation/home','[\"company\", \"procurement\", \"business_signal\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"英国政府官方公开接口，无需 API Key。\", \"costNote\": \"完全免费，查询英国仍开放的政府采购需求和采购机构。\", \"optionalKey\": false, \"requiresKey\": false}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_uk_find_a_tender','uk_find_a_tender','英国 Find a Tender','company','business_signal','api','https://www.find-tender.service.gov.uk','https://www.find-tender.service.gov.uk/Developer','[\"company\", \"procurement\", \"contact\", \"business_signal\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"英国政府 OCDS 公开接口，无需 API Key。\", \"costNote\": \"完全免费，覆盖英国高价值采购公告、采购方、供应商及部分公开联系方式。\", \"optionalKey\": false, \"requiresKey\": false}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_un_comtrade','un_comtrade','UN Comtrade','market_trade','market_opportunity','api','https://comtradeapi.un.org','https://comtradeapi.un.org/','[\"trade\"]','[\"reporterCountry\", \"partnerCountry\", \"reporterCode\", \"partnerCode\", \"tradeFlow\", \"classification\", \"requestedClassification\", \"commodityCode\", \"commodityDescription\", \"period\", \"tradeValueUsd\", \"netWeightKg\", \"quantity\", \"quantityUnit\", \"isAggregate\", \"suppressed\", \"statusFlags\", \"sourceRevision\", \"providerRecordId\"]','{\"tier\": \"free\", \"keyHint\": \"无 Key 可使用官方 Preview；配置 UN Comtrade Key 后使用正式查询接口。\", \"costNote\": \"官方公开贸易统计接口；配额与单次返回上限以当前官方政策为准。\", \"cacheScope\": \"public_api\", \"optionalKey\": false, \"requiresKey\": false}','{\"cacheTtlSeconds\": 86400}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_us_census_trade','us_census_trade','美国 Census International Trade','market_trade','market_opportunity','api','https://api.census.gov','https://www.census.gov/data/developers/data-sets/international-trade.html','[\"trade\"]','[\"reporterCountry\", \"partnerCountry\", \"reporterCode\", \"partnerCode\", \"tradeFlow\", \"classification\", \"requestedClassification\", \"commodityCode\", \"commodityDescription\", \"period\", \"tradeValueUsd\", \"netWeightKg\", \"quantity\", \"quantityUnit\", \"isAggregate\", \"suppressed\", \"statusFlags\", \"sourceRevision\", \"providerRecordId\"]','{\"tier\": \"free\", \"keyHint\": \"需要个人 Census API Key；密钥仅保存在当前账号的加密 Provider Connection 中。\", \"costNote\": \"美国 Census 官方月度国际贸易统计 API。\", \"cacheScope\": \"public_api\", \"optionalKey\": false, \"requiresKey\": true}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 86400, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_usaspending_awards','usaspending_awards','USAspending 联邦采购','company','business_signal','api','https://api.usaspending.gov','https://github.com/fedspendingtransparency/usaspending-api/blob/master/usaspending_api/api_contracts/contracts/v2/search/spending_by_award.md','[\"company\", \"procurement\", \"business_signal\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"美国财政部 USAspending 官方接口，无需 API Key。\", \"costNote\": \"完全免费，按产品关键词发现已获得美国联邦合同的供应商和采购描述。\", \"optionalKey\": false, \"requiresKey\": false}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_wikidata','wikidata','Wikidata 公开实体','company','company_reference','api','https://www.wikidata.org/w/api.php','https://www.wikidata.org/w/api.php','[\"company\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"免费公开接口，无需 API Key。\", \"costNote\": \"完全免费，数据质量参差，作为兜底补充。\", \"optionalKey\": false, \"requiresKey\": false}','{}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00'),('provider_world_bank_procurement','world_bank_procurement','世界银行采购公告','company','business_signal','api','https://search.worldbank.org','https://search.worldbank.org/api/v2/procnotices','[\"company\", \"procurement\", \"contact\", \"business_signal\"]','[\"company\", \"website\", \"officialWebsite\", \"country\", \"business\", \"contact\", \"contactInfo\", \"description\", \"confidence\", \"providerRecordId\", \"sourceUrl\", \"recordType\", \"evidenceSummary\", \"matchedFields\"]','{\"tier\": \"free\", \"keyHint\": \"世界银行公开搜索接口，无需 API Key。\", \"costNote\": \"完全免费，覆盖全球项目采购需求，部分公告含采购联系人和公开邮箱。\", \"optionalKey\": false, \"requiresKey\": false}','{\"minIntervalMs\": 1000, \"cacheTtlSeconds\": 3600, \"requestsPerMinute\": 30, \"maxConcurrentPerConnection\": 1}','{\"mode\": \"provider_terms\"}','active','1.0','2026-07-13 08:00:00','2026-07-13 08:00:00','2026-07-13 08:00:00');
/*!40000 ALTER TABLE `provider_catalog` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `provider_connections` WRITE;
/*!40000 ALTER TABLE `provider_connections` DISABLE KEYS */;
/*!40000 ALTER TABLE `provider_connections` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `provider_request_logs` WRITE;
/*!40000 ALTER TABLE `provider_request_logs` DISABLE KEYS */;
/*!40000 ALTER TABLE `provider_request_logs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `provider_response_cache` WRITE;
/*!40000 ALTER TABLE `provider_response_cache` DISABLE KEYS */;
/*!40000 ALTER TABLE `provider_response_cache` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `quote_history` WRITE;
/*!40000 ALTER TABLE `quote_history` DISABLE KEYS */;
/*!40000 ALTER TABLE `quote_history` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `reminders` WRITE;
/*!40000 ALTER TABLE `reminders` DISABLE KEYS */;
/*!40000 ALTER TABLE `reminders` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `resource_embeddings` WRITE;
/*!40000 ALTER TABLE `resource_embeddings` DISABLE KEYS */;
/*!40000 ALTER TABLE `resource_embeddings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `resource_retrieval_events` WRITE;
/*!40000 ALTER TABLE `resource_retrieval_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `resource_retrieval_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `role_permission_bindings` WRITE;
/*!40000 ALTER TABLE `role_permission_bindings` DISABLE KEYS */;
INSERT INTO `role_permission_bindings` VALUES ('rpb_01a69117c697e9e70995ac5d41540f03eb5b5210','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','lead.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.338'),('rpb_01eb90a1bd6ca949b227aca61d010f799b377727','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','prospect.execute','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.373'),('rpb_03a53b666aca6720952468895bd9104cc4e5036f','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','packaging.delete','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.354'),('rpb_03e9fd1af0ad7bf07039aaeeac3c9b10fc78202a','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','integration.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.328'),('rpb_045b79a8052aeb4ca104ba5647abe3f9d4ebfc80','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','permission.assign','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.398'),('rpb_07c1e0715a06909e7465badef2d691630710d692','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','packaging.read','org_unit',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.264'),('rpb_095759332a4f8b7a332bdbc7de60e1d816bdb197','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','order.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.388'),('rpb_09c4864b3582ada4e0e820595a1600228a3f0cb3','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','customer.pool.claim','public_pool',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.263'),('rpb_0a0cb56ab0a1d260b68513b02b0308f0fb6aca4a','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','workspace.dashboard.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.255'),('rpb_0a39da39e154b5c4710181f27957614856ee5905','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','lead.assign','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.342'),('rpb_0c3f2a511e79ee379f5d136afa44c8e4faafb2d6','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','commission.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.371'),('rpb_0d09d7d4d93b9f87a7ef38928198d84b2df855c7','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','database.maintain','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.400'),('rpb_0d9931ac3de5e639bc6090b9be61738b06830568','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','order.status.override','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.389'),('rpb_0e002436be8e5f242b16d7a73800041e3c1efab9','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','message.send','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.279'),('rpb_0f63d0cd971e65d2281232f8e72bd7dda0c93f03','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','message.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.367'),('rpb_0fd2a1f535ac956ecbae53c5bcd355dae395882e','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','document.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.369'),('rpb_10db5bc8681ce2b3bfa1cc4e8baf2d1abafe7997','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','document.approve','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.322'),('rpb_11fb53aeef661d014389180c31f18ce82a0ad6c2','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','integration.execute','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.378'),('rpb_1298671755490af7c89d975a650baf03ec151b4b','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','document.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.280'),('rpb_12d54ef947347eda4386db4c618732382a71b5fe','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','agent.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.375'),('rpb_130af14a7d9576f6a61985ba590e3027d3e263f3','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','prospect.execute','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.325'),('rpb_1319bed9e0e8ada3afe1d53dd23ee5b98412e897','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','approval.task.act','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.337'),('rpb_13c5cbd27796d7531ef62e24ea78886fac160b57','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','workspace.dashboard.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.293'),('rpb_13cd4a174d73f2960115b48ea733c6d04bf9f726','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','shipment.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.387'),('rpb_153f831db58be99a0d53bb1f2779e8dda02d17b3','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','customer.update','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.298'),('rpb_16003710e8a76250df9f89b44a741839bb75d57a','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','prospect.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.283'),('rpb_1603c363a91a5305e0c01e692ada98b01e93edae','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','message.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.317'),('rpb_16217b7d3a6692feababc7211799e3ee408ddd9c','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','approval.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.336'),('rpb_1905c7a90592abc6831a53bc7221e74fe6d76c23','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','supplier.update','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.306'),('rpb_1a3470554aca96d76ac90b6ed8e3529bff355a7c','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','prospect.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.324'),('rpb_1c2cfc1940f1bd46f9f143f6f9500fd74ef46003','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','deal.delete','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.308'),('rpb_1c66e08a262d85b3a5f510adae72532b8c349519','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','supplier.create','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.306'),('rpb_1dd1d4cb56d23c7aec5cff23312c6632a8fd1417','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','report.export','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.365'),('rpb_1f0c703b7dc9bacf6654380ac795cb7104e8d5b3','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','lead.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.294'),('rpb_1f15d74e97fe15972cb5179f9fb79bd8ae948122','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','integration.connect','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.377'),('rpb_1ff6cfe965447c479fcf0cc872b82d0c8a2e77c9','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','commission.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.323'),('rpb_23842568bbd649117fd66529aab1537a85e517bc','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','packaging.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.304'),('rpb_24fb1547d486f307191f56d693dc8a706ef98825','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','approval.workflow.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.392'),('rpb_26791fc4bc067b3b118efe44af8fd53bdef2f014','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','customer.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.297'),('rpb_2895fdaaff5b73428fce8ca71f577eec92d365e3','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','order.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.388'),('rpb_290267e24acb54a4f0bcef974d536857ff7ebddf','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','prospect.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.372'),('rpb_2913234f26735ab47d60f20f95bd9f252e023e1e','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','packaging.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.351'),('rpb_29939dff6918abb3e9a1e0d4de661e73c09acb4d','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','member.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.393'),('rpb_2cd1981271d97ba831a37dce85bcc515a5282e2e','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','shipment.manage','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.289'),('rpb_314815789de9e680dceff332e910073b9cf8520d','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','deal.create','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.270'),('rpb_34da4079b31c36d8a0c8873fd6909cca81569e8b','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','shipment.manage','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.335'),('rpb_35995054a9b568dbd73a2521ff5df9d81fce5906','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','customer.pool.release','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.350'),('rpb_36487223aa7a4428afad7c42bece574d7a0cbc21','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','customer.export','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.348'),('rpb_3756bd8341c3fdea8f54cfb964560cf217f90a87','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','integration.connect','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.328'),('rpb_387d392e0c853bd530d8072b3bfaac75f6457ec6','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','customer.create','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.345'),('rpb_38bc75e4b695eaa4e1a2853db5bc52b5c2dc5198','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','communication.send','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.374'),('rpb_38d7161d2e35dc8c985ad0debd1d0b15647ca854','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','peer.pool.share','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.303'),('rpb_397e4db877b97c21f83a4b6db92b82c0f1260291','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','supplier.update','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.357'),('rpb_3a5194c3e1136dfb5378b3f9e4e977584b0cb42b','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','agent.use','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.285'),('rpb_3b084279a33992129556fb092d3d9d4d49252fe6','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','product.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.384'),('rpb_3d4672942a6c059a779f7a2f829cea02c0a56d4c','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','lead.export','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.297'),('rpb_3e02c6e37aedc78b3716c9d0dcdb87b0e89b3490','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','customer.update','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.345'),('rpb_401b6c40596fb27218f5eb96ab9f1bdd473f972a','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','customer.pool.claim','public_pool',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.302'),('rpb_402a4d633f168f7367184ae0877ca44c75f47e77','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','customer.delete','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.299'),('rpb_44ccecf9b793b276358b22a47941442486f3aae4','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','supplier.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.355'),('rpb_44e13972bdf2bc0f882abab9ef7fcc9d7d3e1a8f','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','integration.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.380'),('rpb_464dec4de3d4786beaa0de605286eda6ad2978e3','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','member.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.394'),('rpb_4786e42dd63cfea6923835bbce72db7d286c218a','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','message.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.279'),('rpb_48e1d161218376d1834565b09bf00dbc0258c85c','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','report.export','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.311'),('rpb_496ea130d4ec82ba91c2fd74d9030c3fcf33bbed','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','finance.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.385'),('rpb_4a38d30df0aeae7b142265ac15a1274300608801','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','product.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.333'),('rpb_4a4c804dc68d2a63fe6e33b8cfc9cf1d3f7299d7','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','lead.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.256'),('rpb_4a7ecd83a02303f71baf7a993817beb8aba36433','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','product.manage','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.333'),('rpb_4b5b5f7598c427cb5c37a017dfa7045438d957ab','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','finance.manage','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.334'),('rpb_4b8352983c7d0ad70281ff6dcc8ef472911c4573','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','daily_report.comment','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.314'),('rpb_4bfcdd3af2e1aed0b79059f46dd65003a424e437','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','customer.export','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.262'),('rpb_4bff632411b2ee5453d746d6348fd1d259eb3d52','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','supplier.delete','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.358'),('rpb_4c2a218ee387eb3d10440654f601feea60dc43ac','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','deal.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.306'),('rpb_4ccff7435d590d3fb4942b167ea4cd0177272250','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','customer.assign','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.300'),('rpb_4db9983bda9146bebf257da78a9c1a3f8a00c5f7','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','integration.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.376'),('rpb_50267d56ba75f4f315ef56c7374d07e0c14fa856','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','deal.stage.advance','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.363'),('rpb_511779c7b4663619f1fc889905071bf2a078a94f','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','finance.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.385'),('rpb_519a83f8007bdf5390e895fdd9e2d27849eebf9e','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','supplier.delete','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.306'),('rpb_520c91300dc40a83b59ac3d586a4a1bfbdd00816','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','document.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.320'),('rpb_52873fa061e344b048c49abf59c3e19bcad78724','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','deal.update','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.308'),('rpb_52f24fbff07b88458ed66c1c23e1e47e5b3fecac','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','supplier.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.305'),('rpb_59517e665b63730a2ac3c342c33bea5667b12230','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','deal.quote.create','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.273'),('rpb_5959502477e2f3555214416715d8276cf85f42e8','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','commission.manage','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.323'),('rpb_5bffdc837c8438b1cbaead5a30a85ff94d27da6e','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','lead.delete','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.259'),('rpb_5caab00771f98bf5c8efdd065b55e6ce7c90e460','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','commission.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.283'),('rpb_5ccd1c8db9962cbdd33832fbb22a4338773330ad','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','supplier.create','org_unit',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.267'),('rpb_5e3f30721ae4e46d8cd1f1e9be6980713bbf2cfc','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','training.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.332'),('rpb_5f76b1e222219d588924c776fb4abc7f2ac2e119','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','deal.stage.override','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.363'),('rpb_60a24f6a366a95a27a93d3580bb7d8619db2e293','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','document.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.368'),('rpb_60f8ff9282bc67aa4301c11c22a1d4e135aea71b','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','customer.create','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.298'),('rpb_6216ddd7cbede70dc27dacb80cd9b4556eb640e2','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','daily_report.comment','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.276'),('rpb_6268faa419579aed10fa88dd6f843f55eca0c9cf','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','agent.use','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.375'),('rpb_6327b3c4342849817939d6752939bd883c4d8aa9','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','deal.stage.advance','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.309'),('rpb_63dcbe4f580623392030663a5f2b3b1a2e062b0a','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','shipment.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.386'),('rpb_6742d8cf83d7b9e689adcc2084c8535d52b896ca','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','customer.assign','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.347'),('rpb_6a48f5ceb9ed697f74ceb698041d47e977f433b9','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','peer.pool.share','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.351'),('rpb_6b402c83c6b770947730d2cfe47ac15bdb07cba6','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','customer.delete','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.346'),('rpb_6bece61ff10a9146de9fa22363a27cff9d23335a','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','customer.pool.release','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.302'),('rpb_6eea8737a46fc3c8c3e87b7bac40c8ca454e9391','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','deal.delete','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.271'),('rpb_6f0071498590112d798ded8c88f13a22402fb66f','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','report.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.365'),('rpb_6f913c092322f4a5ad4a166c19b6185e830d1bde','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','lead.create','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.340'),('rpb_70ba1fe319630de19a0d0fbecf0a1a1874b5d973','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','packaging.update','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.304'),('rpb_71d531cbb5fd9f8fc841c3c394fa0e957024715e','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','role.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.397'),('rpb_71e49c93a16cedafaf4e1211944e8523f94eb7df','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','supplier.read','org_unit',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.266'),('rpb_731ffe8527358796d1f485d85413ecad95af62e7','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','daily_report.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.312'),('rpb_7579497864f2655f3180dbefab822531cfe098e3','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','org.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.395'),('rpb_77c08ec44ee02124a5ab3a739b6e6416f7b1a7b8','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','lead.delete','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.342'),('rpb_79daa4ccc191954edfa329b4304dbccc4672cd43','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','product.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.288'),('rpb_79fcd36593c07c1241ecfa4ff13b142ab32d2eff','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','deal.update','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.362'),('rpb_7a3d7c52e05d1b983d559069360456484299d15d','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','reminder.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.367'),('rpb_7b2c1e463bc8e582588e371359db2055706324d5','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','workspace.dashboard.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.338'),('rpb_7ea19237cea8ca86c830719a6f5d795a6f9a0af2','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','system.settings.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.399'),('rpb_804af53d0c624c1b96e31e8b4979583ec02abee1','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','order.manage','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.291'),('rpb_80ebdfcc3398b006f9a54a5888587056a820faa2','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','reminder.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.367'),('rpb_8172897c05952a244f3d33a243386dd55dcb80b8','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','deal.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.268'),('rpb_834451019039179ba7cefbf43ec56f1ef63ee75c','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','daily_report.create','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.275'),('rpb_8381e1bbd60ca7ea6180a839438987aa53e7e4e9','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','workspace.dashboard.manage','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.293'),('rpb_845a5e450adc25fc8d53c1740e9656e6533e09ad','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','training.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.382'),('rpb_84e0e7fe803b79f49ac3b8f9785006486d2e32b2','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','deal.stage.advance','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.272'),('rpb_8894bce9497e48ec6809a7d1514e62121876720c','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','customer.pool.claim','public_pool',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.349'),('rpb_8c332450877b340decb61a06d9ce8e7ff10bf795','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','order.manage','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.335'),('rpb_8d4ddd18a0341cb596fd968bb8daa3df35ed1f55','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','document.manage','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.321'),('rpb_914ee945a6acc08843f67b3f2e6cecbf21c3072b','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','integration.connect','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.286'),('rpb_95cd173880ff0791fb42c0edf6917e877b52d902','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','document.manage','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.281'),('rpb_95d581f5c0596cb2383df637a0728622ad0e538d','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','reminder.manage','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.278'),('rpb_967dc63ee43dc3e9ca2877457810c2d34cbe2491','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','lead.update','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.341'),('rpb_96eab3bff55945d5698c5c1e5280e08b0ac70fd3','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','supplier.create','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.356'),('rpb_973fc2814cbf4e27a9f598268bebb5af8a17c7b4','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','packaging.create','org_unit',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.265'),('rpb_98cc460b0d2b7848352e90326c1a5aa900774c25','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','report.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.310'),('rpb_99a05076ea4380e06fe0ae02485e2d69b67f1475','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','finance.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.334'),('rpb_9a8a8ccfb1bfd848ee9e87f14ad4d0cecee84a66','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','audit.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.399'),('rpb_9b84de4fd1aa9e2b4eb2551aa96a96b946528262','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','customer.pool.release','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.264'),('rpb_9c05af2dda000fd8ede9cdd0090c9e5865915e26','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','workspace.dashboard.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.337'),('rpb_9f6f73fd98beb134f59de82d123bad7512d5b1a8','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','lead.create','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.257'),('rpb_9f9461a0ff1d18702db93c47caa513fd15388a1b','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','deal.stage.override','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.309'),('rpb_9fce4eb5756a57610835bdcb0b6b378b161e3ec9','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','approval.workflow.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.337'),('rpb_a01a7663727f4ea710355c4d5e79b2f516ff1db1','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','integration.approval.act','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.330'),('rpb_a1056b074c15ff05e8308486cbc694dad700b6b0','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','lead.assign','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.297'),('rpb_a159b7a8d7874a494d0d39d3a2bc5318d9d386cb','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','customer.update','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.261'),('rpb_a3c0684056c1bd5f963efeb0c26281e044607556','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','daily_report.create','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.313'),('rpb_a4115600a50b481f88fcb42abceed699a9b14e4c','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','approval.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.292'),('rpb_a441b9c5257ed37d04b3c74881bbc6de1335f18b','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','lead.update','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.258'),('rpb_a455914e38585875e415e686e4b5e034dd228a12','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','daily_report.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.275'),('rpb_a4b424b5007d9c987cbb4bdbabacf63f8b4659ca','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','deal.create','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.307'),('rpb_a6369447795ff97f62fc313fb901d50ef26c6620','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','deal.delete','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.362'),('rpb_a81d4d2c3f959b3ba5fde4c3d947a48d77af4d0d','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','integration.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.331'),('rpb_a94fa4ff658bbbb2f5fd7d94680dc5d0e68bfb95','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','customer.export','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.301'),('rpb_ab3e3290497e69481c456d64565051e8742b7a56','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','report.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.274'),('rpb_ab8896446f4164e261fcafc970cfb4c6c36de80f','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','packaging.update','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.353'),('rpb_b1d9d425e701dff5307b61a77dd399e0b2cd3ad2','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','packaging.create','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.352'),('rpb_b2c40d8178a00932e88bb92e92c8d16a5d84ae18','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','integration.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.286'),('rpb_b4f44ed2fe19b60e88ff66cce8512a5223897dcd','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','lead.export','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.343'),('rpb_b5b0f92811ab191b3aa1c31c6f467965dcfa948f','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','shipment.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.334'),('rpb_b6a4ae7aaf82edb67dcadefbb9cf8b08dbb8e89d','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','finance.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.288'),('rpb_b6d36e7441a60f998f03185128ef6fa0b84b64db','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','deal.quote.create','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.310'),('rpb_ba4f72b60ce3a734341388d6c7a0a20b6feb16a0','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','workspace.dashboard.manage','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.256'),('rpb_bbdb9dd4eea87c23d5c2bd323ccb77a6e8c49203','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','integration.approval.act','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.379'),('rpb_bbe3d40db6c1fe60377c87c8968c9b2820ae245b','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','commission.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.371'),('rpb_be6ec2150393ce0c7387f2dcd8acd0dd3a6148ee','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','agent.use','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.327'),('rpb_bf4ae232b2359ee7a19696fbc40b3a255e33e513','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','reminder.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.315'),('rpb_bfbbf50c966f59732376c6ff108383b32bf20175','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','customer.create','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.261'),('rpb_bfcc852cb41512bb63ba95a0769cf8324e087d69','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','role.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.397'),('rpb_bff69c07be1c614ddc57e98b330c61fd3df529d6','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','approval.task.act','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.392'),('rpb_c18c03c1dbbdd51f3581d92bc140aa7f20a34f1f','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','document.approve','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.370'),('rpb_c2a2d70a871a6953c3b6c114eb2908ac8bc58644','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','order.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.335'),('rpb_c3b3cfc99f4195ebeffbce5f87cb69ccbf745781','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','supplier.update','org_unit',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.267'),('rpb_c43ca88e2613915985d3031bc4816c4b21398da8','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','daily_report.create','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.366'),('rpb_c533cca5af3e82897bbcf4a3b6503e3b362b6d7f','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','deal.update','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.270'),('rpb_c61cc29ba8dfa9d21788d6b1b3f50e17d279f7c1','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','lead.create','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.295'),('rpb_cae50d60a54831dccad99a92989d7cc23b5fe10e','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','communication.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.285'),('rpb_ccddbecf7642ddb0e6afd9901264d98fad7ae82b','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','daily_report.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.366'),('rpb_cdb39ebc23829cd7208b5db75469d59c81ac340e','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','packaging.create','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.304'),('rpb_d08564161270d48cb2c67583ccdd04a58f56dd57','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','deal.create','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.360'),('rpb_d0ad7f17770ae547ea313966e5d7e288c497a918','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','agent.manage','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.327'),('rpb_d520f9ad08e1e495b558ab4c1f60272860c1d6df','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','daily_report.comment','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.366'),('rpb_d63ca7a58119938951cf35d270669e09b6eff263','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','customer.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.344'),('rpb_d8b7159dabb52d3886553bbb6f77a25b92a8a38c','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','customer.delete','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.262'),('rpb_dbcb81d3b42fe404e770cf631771aed49c7db4e6','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','reminder.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.277'),('rpb_dd6568afc2076c29e2081b15c3bdc53c0fc99075','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','deal.quote.create','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.364'),('rpb_ddc7a10ba126c7b9f22690c5e941ba4b5c6dc24d','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','communication.read','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.325'),('rpb_df6df2cbc3a4be6e1e8d4f1dc7ccbb020722bd23','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','customer.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.260'),('rpb_e03208b7687cd48d3e37fe08232a1af4840a016b','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','integration.execute','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.329'),('rpb_e2bd74f71be72c0e2823a3662b59f8a76f068082','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','training.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.381'),('rpb_e349c689679b657493cf675dcce57f5db2e6455e','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','packaging.delete','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.305'),('rpb_e4978bedac982310ad7020e36c563f943754f952','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','order.status.override','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.336'),('rpb_e5af3d1724c8ba6e72d72a38e4783bce047b1d97','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','shipment.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.289'),('rpb_e669c1c2525b798affdb814992b0ca63a91e49a6','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','message.send','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.368'),('rpb_e723a8af78c1ab9a0bfbc6fb74d827d9df66dc05','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','communication.send','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.285'),('rpb_e7603708d8a45e05627e306f6e177cdd0358ccf0','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','communication.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.374'),('rpb_e7ece593836cfbc5b936c7821d5c158c05692b76','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','packaging.update','org_unit',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.265'),('rpb_e85b1a387b667cdf167ff213acb860056cc7cd3e','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','integration.execute','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.287'),('rpb_e878c349bc25a9a84d6c6136deb2e3da44f35cc0','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','org.manage','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.396'),('rpb_ed31977b54da02d6bcca3ddca2c8ff1aa46b4d2d','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','training.manage','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.333'),('rpb_ed38b4c31fa3cbaebe8c7925a3c1d236f3b374e4','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','deal.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.359'),('rpb_ede99636281b6d8e1e53ac1e828d40155e42e118','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','finance.manage','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.289'),('rpb_ef192180ebe976a521fad5d321fa2662784704ee','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','product.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.383'),('rpb_f0705aca1ec173a1359c01a5f061cb80305b06b6','europe','role_77c216a48e13c1c3d16cb60416138361b605650e','approval.read','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.391'),('rpb_f117d7eb7391dfbeaa6d077b85af45f9a0430152','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','reminder.manage','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.316'),('rpb_f4fa3286f3eb72e165ad5f1922486d5fcf026921','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','training.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.287'),('rpb_f94554204c402c45814b9881f21e861657d86ffd','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','message.send','tenant',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.318'),('rpb_f96f28fe3a5b390e5261a343d64a7fcdaef9fb3a','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','lead.delete','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.296'),('rpb_f9f505a46d240434c42205345468b3a18fce798d','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','prospect.execute','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.284'),('rpb_fa1ecf3e8ad52e40a8258e6ef700e42370eb68b5','europe','role_70bdea55b8c97bf966cf45254f69fda4c0094b69','order.read','self',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.291'),('rpb_fb96ee8174fd8435b9293b2b27d93024d4ab9640','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','lead.update','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.295'),('rpb_fcbb89d3e898e765cf054a6bc560416aefa40ada','europe','role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','communication.send','org_subtree',NULL,NULL,NULL,NULL,'2026-12-02 21:58:25.326');
/*!40000 ALTER TABLE `role_permission_bindings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `roles` WRITE;
/*!40000 ALTER TABLE `roles` DISABLE KEYS */;
INSERT INTO `roles` VALUES ('role_662472d73fd8a9f5d5ea0ccf850f3c9b9cadd88c','europe','销售主管','legacy_manager','迁移期团队经营角色','migrated','active',1,1,NULL,NULL,'2026-12-02 21:58:25.254','2026-12-02 23:24:07.116'),('role_70bdea55b8c97bf966cf45254f69fda4c0094b69','europe','业务员','legacy_sales','迁移期本人业务角色','migrated','active',1,1,NULL,NULL,'2026-12-02 21:58:25.254','2026-12-02 23:24:07.116'),('role_77c216a48e13c1c3d16cb60416138361b605650e','europe','公司管理员','legacy_admin','迁移期公司管理角色','migrated','active',1,1,NULL,NULL,'2026-12-02 21:58:25.254','2026-12-02 23:24:07.116');
/*!40000 ALTER TABLE `roles` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `sales_distillations` WRITE;
/*!40000 ALTER TABLE `sales_distillations` DISABLE KEYS */;
/*!40000 ALTER TABLE `sales_distillations` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `sales_playbook_activations` WRITE;
/*!40000 ALTER TABLE `sales_playbook_activations` DISABLE KEYS */;
/*!40000 ALTER TABLE `sales_playbook_activations` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `sales_record_audits` WRITE;
/*!40000 ALTER TABLE `sales_record_audits` DISABLE KEYS */;
/*!40000 ALTER TABLE `sales_record_audits` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `sales_training_runs` WRITE;
/*!40000 ALTER TABLE `sales_training_runs` DISABLE KEYS */;
/*!40000 ALTER TABLE `sales_training_runs` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `search_execution_kernel_state` WRITE;
/*!40000 ALTER TABLE `search_execution_kernel_state` DISABLE KEYS */;
INSERT INTO `search_execution_kernel_state` VALUES ('search_execution_kernel_v1',10,'kernel_1578b1d8-3148-44ee-b8a4-347e2826290e','2026-12-03 07:24:07.484','2026-12-03 07:24:07.484');
/*!40000 ALTER TABLE `search_execution_kernel_state` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `sender_mailboxes` WRITE;
/*!40000 ALTER TABLE `sender_mailboxes` DISABLE KEYS */;
/*!40000 ALTER TABLE `sender_mailboxes` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `share_links` WRITE;
/*!40000 ALTER TABLE `share_links` DISABLE KEYS */;
/*!40000 ALTER TABLE `share_links` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `shipments` WRITE;
/*!40000 ALTER TABLE `shipments` DISABLE KEYS */;
INSERT INTO `shipments` VALUES ('sh_2605_0002','GJ-SH-2605-0002','d3','Kanto Retail 付款条款谈判','Kanto Retail','日本','Yokohama','1-1 Minatomirai, Yokohama, Japan','ONE','ONE-5512340','','delivered','carrier','2026-06-18T05:00:00.000Z','','[{\"id\": \"te_2605_1\", \"time\": \"2026-05-29T04:00:00.000Z\", \"status\": \"shipped\", \"location\": \"Shanghai, China\", \"description\": \"已装船出运\"}, {\"id\": \"te_2605_2\", \"time\": \"2026-06-16T02:00:00.000Z\", \"status\": \"in_transit\", \"location\": \"Yokohama, Japan\", \"description\": \"抵达目的港\"}, {\"id\": \"te_2605_3\", \"time\": \"2026-06-18T05:00:00.000Z\", \"status\": \"delivered\", \"location\": \"Yokohama, Japan\", \"description\": \"客户已签收\"}]','2026-05-29','2026-06-18','16 套工业组件。','[{\"id\": \"shi_2\", \"note\": \"\", \"unit\": \"SET\", \"model\": \"IC-300\", \"width\": 30, \"height\": 24, \"hsCode\": \"8537109090\", \"length\": 38, \"volume\": 0.44, \"quantity\": 16, \"netWeight\": 134.4, \"grossWeight\": 153.6, \"orderItemId\": \"oi_3\", \"productName\": \"工业组件 IC-300\"}]','u_sales_mia','europe','2026-06-18 13:00:00','o_2605_0012'),('sh_2607_0001','GJ-SH-2607-0001','d1','Nordic Tools 年度采购','Nordic Tools AB','瑞典','Stockholm','Sveavagen 45, Stockholm, Sweden','COSCO','COSCO-7845123','','in_transit','carrier','2026-07-20T01:00:00.000Z','','[{\"id\": \"te_2607_1\", \"time\": \"2026-07-06T02:30:00.000Z\", \"status\": \"shipped\", \"location\": \"Shanghai, China\", \"description\": \"已装船出运\"}, {\"id\": \"te_2607_2\", \"time\": \"2026-07-14T06:00:00.000Z\", \"status\": \"in_transit\", \"location\": \"Singapore\", \"description\": \"中转港换装\"}, {\"id\": \"te_2607_3\", \"time\": \"2026-07-20T01:00:00.000Z\", \"status\": \"in_transit\", \"location\": \"Suez Canal\", \"description\": \"苏伊士运河通行\"}]','2026-07-06','2026-08-02','含 GL-200 20 台。','[{\"id\": \"shi_1\", \"note\": \"\", \"unit\": \"PCS\", \"model\": \"GJ-GL200\", \"width\": 36, \"height\": 18, \"hsCode\": \"9405410000\", \"length\": 45, \"volume\": 0.29, \"quantity\": 20, \"netWeight\": 136, \"grossWeight\": 152, \"orderItemId\": \"oi_2\", \"productName\": \"LED 工程灯 GL-200\"}]','u_sales_shirley','europe','2026-07-20 09:00:00','o_2606_0007');
/*!40000 ALTER TABLE `shipments` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `skill_resources` WRITE;
/*!40000 ALTER TABLE `skill_resources` DISABLE KEYS */;
/*!40000 ALTER TABLE `skill_resources` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `storage_settings` WRITE;
/*!40000 ALTER TABLE `storage_settings` DISABLE KEYS */;
/*!40000 ALTER TABLE `storage_settings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `suppliers` WRITE;
/*!40000 ALTER TABLE `suppliers` DISABLE KEYS */;
/*!40000 ALTER TABLE `suppliers` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `support_access_requests` WRITE;
/*!40000 ALTER TABLE `support_access_requests` DISABLE KEYS */;
/*!40000 ALTER TABLE `support_access_requests` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `support_sessions` WRITE;
/*!40000 ALTER TABLE `support_sessions` DISABLE KEYS */;
/*!40000 ALTER TABLE `support_sessions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `team_system_settings` WRITE;
/*!40000 ALTER TABLE `team_system_settings` DISABLE KEYS */;
/*!40000 ALTER TABLE `team_system_settings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `tenant_lifecycle_events` WRITE;
/*!40000 ALTER TABLE `tenant_lifecycle_events` DISABLE KEYS */;
/*!40000 ALTER TABLE `tenant_lifecycle_events` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `tenant_memberships` WRITE;
/*!40000 ALTER TABLE `tenant_memberships` DISABLE KEYS */;
INSERT INTO `tenant_memberships` VALUES ('mem_7f28ebf5efad3ccbaa053e2be83ed8de4f85ea85','europe','u_admin','','','active','org_b11f203e8e6ce90d0ab5a01a37ac2486',1,'2026-12-02 21:58:26.000',NULL,NULL,'2026-12-02 22:02:33.576','2026-12-02 23:24:07.114'),('mem_845b3228885cecbb2b4fda89dce45244175f1761','europe','u_sales_shirley','','','active','org_b11f203e8e6ce90d0ab5a01a37ac2486',1,'2026-12-02 21:58:26.000',NULL,NULL,'2026-12-02 22:02:33.576','2026-12-02 23:24:07.114'),('mem_a8ffb8ec1f932ebac815586ffdfaa88c9bc516f0','europe','u_manager_alex','','','active','org_b11f203e8e6ce90d0ab5a01a37ac2486',1,'2026-12-02 21:58:26.000',NULL,NULL,'2026-12-02 22:02:33.576','2026-12-02 23:24:07.114'),('mem_cb3de53a478e02691809fb125ec721b57a677358','europe','u_superadmin','','','active','org_b11f203e8e6ce90d0ab5a01a37ac2486',1,'2026-12-02 21:57:52.000',NULL,NULL,'2026-12-02 21:58:25.253','2026-12-02 23:24:07.114'),('mem_e4ade19a8d51f5e56c557b27f1db745a182cb532','europe','u_sales_mia','','','active','org_b11f203e8e6ce90d0ab5a01a37ac2486',1,'2026-12-02 21:58:26.000',NULL,NULL,'2026-12-02 22:02:33.576','2026-12-02 23:24:07.114');
/*!40000 ALTER TABLE `tenant_memberships` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `tenant_prospects` WRITE;
/*!40000 ALTER TABLE `tenant_prospects` DISABLE KEYS */;
/*!40000 ALTER TABLE `tenant_prospects` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `tenants` WRITE;
/*!40000 ALTER TABLE `tenants` DISABLE KEYS */;
INSERT INTO `tenants` VALUES ('europe','europe','europe','active','beta',50,NULL,'','Asia/Shanghai','zh-CN',1,'2026-12-02 21:58:25.251','2026-12-02 23:24:07.112');
/*!40000 ALTER TABLE `tenants` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `todos` WRITE;
/*!40000 ALTER TABLE `todos` DISABLE KEYS */;
/*!40000 ALTER TABLE `todos` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `trade_document_import_analyses` WRITE;
/*!40000 ALTER TABLE `trade_document_import_analyses` DISABLE KEYS */;
/*!40000 ALTER TABLE `trade_document_import_analyses` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `trade_document_recognition_templates` WRITE;
/*!40000 ALTER TABLE `trade_document_recognition_templates` DISABLE KEYS */;
/*!40000 ALTER TABLE `trade_document_recognition_templates` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `trade_documents` WRITE;
/*!40000 ALTER TABLE `trade_documents` DISABLE KEYS */;
INSERT INTO `trade_documents` VALUES ('td_customs_demo_1','c1','d1',1,'CUSTOMS','Nordic Tools AB LED工程灯 报关资料','CUSTOMS-20260716-001','2026-07-16','Nordic Tools AB','Sveavagen 45, Stockholm, Sweden','Emma / purchasing@nordic-tools.example','GoodJob Trading Co., Ltd.','','No.123 Export Road, Pudong District, Shanghai, China 200120','','','','','','USD','FOB','30% T/T deposit, 70% before shipment','Sea freight','Shanghai Port','Stockholm Port','2026-08-15','Bank of China Shanghai Branch','All documents prepared for customs clearance','executive','ready','',NULL,'','[]','[]','u_sales_shirley','europe','[{\"id\": \"tdi_customs_1\", \"unit\": \"PCS\", \"brand\": \"GoodJob\", \"model\": \"GJ-GL200\", \"hsCode\": \"9405410000\", \"product\": \"LED Project Light\", \"quantity\": 100, \"weightKg\": 320, \"brandType\": \"自有品牌\", \"unitPrice\": 185.5, \"packageCount\": 10, \"exportBenefit\": \"不享惠\", \"originCountry\": \"China\", \"inspectionCode\": \"999\", \"productEnglish\": \"LED Project Light for Industrial Use\"}, {\"id\": \"tdi_customs_2\", \"unit\": \"PCS\", \"brand\": \"GoodJob\", \"model\": \"GJ-PL300\", \"hsCode\": \"9405429000\", \"product\": \"LED Panel Light\", \"quantity\": 200, \"weightKg\": 180, \"brandType\": \"自有品牌\", \"unitPrice\": 46.8, \"packageCount\": 8, \"exportBenefit\": \"不享惠\", \"originCountry\": \"China\", \"inspectionCode\": \"999\", \"productEnglish\": \"LED Panel Light\"}, {\"id\": \"tdi_customs_3\", \"unit\": \"MTR\", \"brand\": \"GoodJob\", \"model\": \"GJ-SL500\", \"hsCode\": \"9405409000\", \"product\": \"LED Strip Light\", \"quantity\": 500, \"weightKg\": 75, \"brandType\": \"自有品牌\", \"unitPrice\": 12.5, \"packageCount\": 5, \"exportBenefit\": \"不享惠\", \"originCountry\": \"China\", \"inspectionCode\": \"999\", \"productEnglish\": \"LED Strip Light 5050\"}]','','','',0,NULL,NULL,NULL,'','','','','','2026-07-16 16:00:00','','EN',NULL),('td_customs_demo_2','c3','d3',1,'CUSTOMS','Kanto Retail 家用电器 报关资料','CUSTOMS-20260716-002','2026-07-16','Kanto Retail Co., Ltd.','Tokyo, Japan','Sato / purchasing@kanto-retail.example','GoodJob Trading Co., Ltd.','','No.123 Export Road, Pudong District, Shanghai, China 200120','','','','','','USD','CIF','T/T before shipment','Sea freight','Shanghai Port','Yokohama Port','2026-08-20','Bank of China Shanghai Branch','Urgent shipment - customer needs before August','executive','ready','',NULL,'','[]','[]','u_sales_mia','europe','[{\"id\": \"tdi_customs_jp_1\", \"unit\": \"PCS\", \"brand\": \"GoodJob\", \"model\": \"GJ-AP800\", \"hsCode\": \"8421392990\", \"product\": \"Smart Air Purifier\", \"quantity\": 50, \"weightKg\": 400, \"brandType\": \"自有品牌\", \"unitPrice\": 128, \"packageCount\": 50, \"exportBenefit\": \"不享惠\", \"originCountry\": \"China\", \"inspectionCode\": \"L/M\", \"productEnglish\": \"Smart Air Purifier with HEPA Filter\"}, {\"id\": \"tdi_customs_jp_2\", \"unit\": \"PCS\", \"brand\": \"GoodJob\", \"model\": \"GJ-EK200\", \"hsCode\": \"8516719000\", \"product\": \"Electric Kettle\", \"quantity\": 200, \"weightKg\": 340, \"brandType\": \"自有品牌\", \"unitPrice\": 25.5, \"packageCount\": 20, \"exportBenefit\": \"不享惠\", \"originCountry\": \"China\", \"inspectionCode\": \"L/M\", \"productEnglish\": \"Stainless Steel Electric Kettle 1.7L\"}]','','','',0,NULL,NULL,NULL,'','','','','','2026-07-16 17:00:00','','EN',NULL),('td_seed_pi','c1','d1',1,'PI','Nordic Tools AB LED 工程灯 PI','PI-2026-0706-001','2026-07-06','Nordic Tools AB','Sveavagen 45, Stockholm, Sweden','Emma / purchasing@nordic-tools.example','GoodJob Trading Co., Ltd.','','Shanghai, China','','','','','','USD','FOB','30% T/T deposit, 70% before shipment','Sea freight','Shanghai, China','Stockholm, Sweden','2026-07-20','Development example only; configure beneficiary and bank details before use.','Price includes standard export packing. Lead time: 20 working days after deposit.','executive','ready','',NULL,'','[]','[]','u_sales_shirley','europe','[{\"id\": \"tdi_seed_1\", \"unit\": \"PCS\", \"model\": \"GJ-GL200\", \"hsCode\": \"940541\", \"product\": \"LED Project Light\", \"quantity\": 20, \"weightKg\": 32, \"unitPrice\": 185, \"packageCount\": 2, \"originCountry\": \"China\"}, {\"id\": \"tdi_seed_2\", \"unit\": \"PCS\", \"model\": \"GJ-SL100\", \"hsCode\": \"940541\", \"product\": \"LED Sample Light\", \"quantity\": 30, \"weightKg\": 18, \"unitPrice\": 46, \"packageCount\": 1, \"originCountry\": \"China\"}]','','','',0,NULL,NULL,NULL,'','','','','','2026-07-06 17:00:00','','EN',NULL),('td_seed_quotation','c2','d2',2,'QUOTATION','Sahara Electronics LED 筒灯 报价单','QUOTATION-20260701-001','2026-07-01','Sahara Electronics LLC','Business Bay, Dubai, UAE','Ahmed / procurement@sahara-electronics.ae','GoodJob Trading Co., Ltd.','','Shanghai, China','','','','','','USD','EXW','T/T 30% deposit, 70% before shipment','Air freight (optional)','Shanghai, China','Dubai, UAE','2026-07-31','','Prices are subject to final confirmation. Lead time: 15 working days after deposit. Samples available upon request.','indigo','ready','',NULL,'','[]','[]','u_sales_shirley','middle_east','[{\"id\": \"tdi_seed_q1\", \"unit\": \"PCS\", \"model\": \"GJ-DL07\", \"hsCode\": \"940541\", \"product\": \"LED Downlight 7W\", \"quantity\": 500, \"weightKg\": 0.18, \"unitPrice\": 3.8, \"packageCount\": 25, \"originCountry\": \"China\"}, {\"id\": \"tdi_seed_q2\", \"unit\": \"PCS\", \"model\": \"GJ-DL12\", \"hsCode\": \"940541\", \"product\": \"LED Downlight 12W\", \"quantity\": 300, \"weightKg\": 0.25, \"unitPrice\": 5.2, \"packageCount\": 15, \"originCountry\": \"China\"}, {\"id\": \"tdi_seed_q3\", \"unit\": \"PCS\", \"model\": \"GJ-TL15\", \"hsCode\": \"940541\", \"product\": \"LED Track Light 15W\", \"quantity\": 200, \"weightKg\": 0.32, \"unitPrice\": 7.5, \"packageCount\": 10, \"originCountry\": \"China\"}]','','','',0,NULL,NULL,NULL,'','','','','','2026-07-01 16:00:00','','EN',NULL);
/*!40000 ALTER TABLE `trade_documents` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `upload_sessions` WRITE;
/*!40000 ALTER TABLE `upload_sessions` DISABLE KEYS */;
/*!40000 ALTER TABLE `upload_sessions` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `users` WRITE;
/*!40000 ALTER TABLE `users` DISABLE KEYS */;
INSERT INTO `users` VALUES ('u_admin','Admin','admin@goodjob.com','scrypt$ixhx1RQK4WEOJAHX1gBxCw$naYzsfOf1Zpm1TEC98Eb9pPE6fa74NykUm5fTI-aa5pRf7TMsZvHd2z1R6cc_FS_ttI_Deg5nqd-LJNjp4-AYw','admin','europe','AD','active',1,'','Admin','GoodJob CRM Admin','',465,1,'','',NULL,'','','','2026-12-02 21:58:26','',993,1,'','',0,'','',0,NULL,'','',NULL,'','',''),('u_manager_alex','Alex','alex@goodjob.com','goodjob123','manager','europe','AL','active',1,'','Alex','Best regards,\\nAlex\\nGoodJob Sales Team','',465,1,'','',NULL,'','','','2026-12-02 21:58:26','',993,1,'','',0,'','',0,NULL,'','',NULL,'','',''),('u_sales_mia','Mia','mia@goodjob.com','goodjob123','sales','europe','MI','active',1,'','Mia','Best regards,\\nMia\\nGoodJob Sales Team','',465,1,'','',NULL,'','','','2026-12-02 21:58:26','',993,1,'','',0,'','',0,NULL,'','',NULL,'','',''),('u_sales_shirley','Shirley','shirley@goodjob.com','scrypt$yA7MVbUGI59UFnsz138qrA$6uQ_lbkvOp04ZHcgW0q8-FulmtKv0o26RfVDwbChnEFwG2NqNRVzB794YJRjeIX5CQ2WIvXyT-8MZYgflPu0Cw','sales','europe','SH','active',1,'','Shirley','Best regards,\\nShirley\\nGoodJob Sales Team','',465,1,'','',NULL,'','','','2026-12-02 21:58:26','',993,1,'','',0,'','',0,NULL,'','',NULL,'','',''),('u_super_admin','Super Admin','super@goodjob.com','goodjob123','super_admin','all','SA','active',1,'','Super Admin','GoodJob CRM','',465,1,'','',NULL,'','','','2026-12-02 21:58:26','',993,1,'','',0,'','',0,NULL,'','',NULL,'','',''),('u_superadmin','超级管理员','superadmin@goodjob.com','scrypt$2Tetnh_17CvPXQ4xRYUjMg$f3xAPaDdUPjuCmac4SFdvpSGpj5DQyi6Gj5303l9f4pX1CaCKYJjFpGB0YYnwmIYr760U777KfeOuegoUNQAAg','admin','europe','SA','active',1,'','','','',465,1,'','',NULL,'','','','2026-12-02 21:57:52','',993,1,'','',0,'','',0,NULL,'','',NULL,'','','');
/*!40000 ALTER TABLE `users` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `website_opportunities` WRITE;
/*!40000 ALTER TABLE `website_opportunities` DISABLE KEYS */;
/*!40000 ALTER TABLE `website_opportunities` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `wecom_command_endpoints` WRITE;
/*!40000 ALTER TABLE `wecom_command_endpoints` DISABLE KEYS */;
/*!40000 ALTER TABLE `wecom_command_endpoints` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `wecom_command_receipts` WRITE;
/*!40000 ALTER TABLE `wecom_command_receipts` DISABLE KEYS */;
/*!40000 ALTER TABLE `wecom_command_receipts` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `wecom_member_bindings` WRITE;
/*!40000 ALTER TABLE `wecom_member_bindings` DISABLE KEYS */;
/*!40000 ALTER TABLE `wecom_member_bindings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `wecom_messages` WRITE;
/*!40000 ALTER TABLE `wecom_messages` DISABLE KEYS */;
/*!40000 ALTER TABLE `wecom_messages` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `whatsapp_bindings` WRITE;
/*!40000 ALTER TABLE `whatsapp_bindings` DISABLE KEYS */;
/*!40000 ALTER TABLE `whatsapp_bindings` ENABLE KEYS */;
UNLOCK TABLES;

LOCK TABLES `whatsapp_messages` WRITE;
/*!40000 ALTER TABLE `whatsapp_messages` DISABLE KEYS */;
/*!40000 ALTER TABLE `whatsapp_messages` ENABLE KEYS */;
UNLOCK TABLES;
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

