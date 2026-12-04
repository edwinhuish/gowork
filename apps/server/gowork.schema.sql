-- GoodWork 初始化结构（来自 GoodJob 既有库 goodjob_crm_dev 的真实结构导出）。
--
-- 库名：gowork（由连接串 / 容器决定；本文件不含 CREATE DATABASE / USE，可导入任意同名库）。
-- 导出方式：mysqldump --no-data --single-transaction，保留 233 张表、120 个外键与全部索引。
-- 导入顺序：先本文件，再 gowork.data.sql。
--
-- 这是一份快照，不随 GoodJob 演进自动更新；GoodJob 若新增运行时补列（ensureColumn），
-- 需要重新导出。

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
DROP TABLE IF EXISTS `acquisition_outcome_feedback`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `acquisition_outcome_feedback` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `prospect_candidate_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `tenant_prospect_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `campaign_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `campaign_version` int DEFAULT '0',
  `strategy_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `run_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `provider_codes_json` json DEFAULT NULL,
  `icp_assessment_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `icp_policy_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `outcome` varchar(12) COLLATE utf8mb4_unicode_ci NOT NULL,
  `amount` decimal(14,2) DEFAULT '0.00',
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT 'USD',
  `reason_category` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `reason_text` text COLLATE utf8mb4_unicode_ci,
  `closed_at` datetime NOT NULL,
  `attribution_confidence` int NOT NULL,
  `attribution_reason_codes_json` json DEFAULT NULL,
  `payload_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_acquisition_outcome_deal` (`team_id`,`owner_id`,`deal_id`),
  KEY `idx_acquisition_outcome_scope` (`team_id`,`owner_id`,`campaign_id`,`strategy_id`,`closed_at`),
  KEY `idx_acquisition_outcome_provider` (`team_id`,`owner_id`,`outcome`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_evaluation_runs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_evaluation_runs` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `suite_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `passed_count` int NOT NULL,
  `total_count` int NOT NULL,
  `results_json` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_agent_evaluation_owner` (`owner_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_job_idempotency_aliases`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_job_idempotency_aliases` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_type` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `idempotency_key` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_agent_job_alias_idempotency` (`team_id`,`job_type`,`idempotency_key`),
  KEY `idx_agent_job_alias_job` (`job_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_jobs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_jobs` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_type` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `aggregate_type` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `aggregate_id` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `parent_job_id` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'queued',
  `priority` int NOT NULL DEFAULT '50',
  `idempotency_key` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `policy_version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'v1',
  `input_json_encrypted` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `output_json_encrypted` mediumtext COLLATE utf8mb4_unicode_ci,
  `attempt_count` int NOT NULL DEFAULT '0',
  `max_attempts` int NOT NULL DEFAULT '3',
  `next_attempt_at` datetime(3) DEFAULT NULL,
  `error_code` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `error_message` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `trace_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `started_at` datetime(3) DEFAULT NULL,
  `finished_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_agent_job_idempotency` (`team_id`,`job_type`,`idempotency_key`),
  UNIQUE KEY `uk_agent_job_execution_ref` (`team_id`,`owner_id`,`id`),
  UNIQUE KEY `uk_agent_job_queue_bridge_ref` (`team_id`,`owner_id`,`id`,`job_type`,`parent_job_id`),
  KEY `idx_agent_job_owner_time` (`owner_id`,`created_at`),
  KEY `idx_agent_job_team_status` (`team_id`,`status`,`next_attempt_at`),
  KEY `idx_agent_job_parent` (`parent_job_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_knowledge_documents`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_knowledge_documents` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `knowledge_kind` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `knowledge_scope` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `module_name` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `summary_text` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `content_text` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `keywords_json` json NOT NULL,
  `roles_json` json NOT NULL,
  `permission_codes_json` json NOT NULL,
  `tool_refs_json` json NOT NULL,
  `success_criteria_json` json NOT NULL,
  `failure_cases_json` json NOT NULL,
  `source_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_id` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `knowledge_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `trust_level` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version_label` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `revision_no` int NOT NULL,
  `checksum_sha256` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `published_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `published_at` datetime(3) DEFAULT NULL,
  `usage_count` int NOT NULL DEFAULT '0',
  `last_used_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_agent_knowledge_team` (`team_id`,`knowledge_status`,`module_name`),
  KEY `idx_agent_knowledge_owner` (`owner_id`,`updated_at`),
  KEY `idx_agent_knowledge_source` (`source_type`,`source_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_memories`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_memories` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `memory_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `memory_scope` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `subject_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `title` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `content_text` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_id` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `memory_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `confidence_score` int NOT NULL DEFAULT '70',
  `expires_at` datetime(3) DEFAULT NULL,
  `last_used_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_agent_memory_owner` (`owner_id`,`memory_status`,`updated_at`),
  KEY `idx_agent_memory_team` (`team_id`,`memory_status`,`updated_at`),
  KEY `idx_agent_memory_subject` (`subject_id`,`memory_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_mission_checkpoints`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_mission_checkpoints` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `iteration_no` int NOT NULL,
  `run_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reason` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `state_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `snapshot_json` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_agent_checkpoint_state` (`run_id`,`state_hash`),
  KEY `idx_agent_checkpoint_run` (`run_id`,`created_at`),
  KEY `idx_agent_checkpoint_owner` (`owner_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_model_calls`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_model_calls` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `purpose` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `config_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `model_name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `route_index` int NOT NULL,
  `succeeded` tinyint(1) NOT NULL,
  `input_tokens` int NOT NULL,
  `output_tokens` int NOT NULL,
  `estimated_cost_usd` decimal(14,6) NOT NULL,
  `latency_ms` int NOT NULL,
  `error_text` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_agent_model_owner` (`owner_id`,`created_at`),
  KEY `idx_agent_model_run` (`run_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_run_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_run_events` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `message` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_agent_event_run` (`run_id`,`created_at`),
  KEY `idx_agent_event_owner` (`owner_id`,`created_at`),
  KEY `idx_agent_event_team` (`team_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_run_steps`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_run_steps` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `step_key` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `depends_on_json` json DEFAULT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tool` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `risk` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `input_json` json NOT NULL,
  `result_json` json DEFAULT NULL,
  `error_message` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `signature` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `input_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `result_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `approval_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_agent_step_run` (`run_id`,`created_at`),
  KEY `idx_agent_step_owner` (`owner_id`,`updated_at`),
  KEY `idx_agent_step_status` (`team_id`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_runs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_runs` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `conversation_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `goal` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `goal_spec_json` longtext COLLATE utf8mb4_unicode_ci,
  `summary` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `iteration_no` int NOT NULL DEFAULT '1',
  `max_iterations` int NOT NULL DEFAULT '12',
  `progress_percent` int NOT NULL DEFAULT '0',
  `current_action` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `stop_reason` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `expires_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_agent_run_owner_time` (`owner_id`,`created_at`),
  KEY `idx_agent_run_team_time` (`team_id`,`created_at`),
  KEY `idx_agent_run_expiry` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_trigger_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_trigger_events` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `rule_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `fact_key` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_message` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `mission_run_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `event_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_agent_trigger_fact` (`rule_id`,`fact_key`),
  KEY `idx_agent_trigger_event_owner` (`owner_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `agent_trigger_rules`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `agent_trigger_rules` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `rule_name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `trigger_mode` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `rule_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `interval_minutes` int NOT NULL,
  `threshold_days` int NOT NULL,
  `health_below` int NOT NULL,
  `max_per_scan` int NOT NULL,
  `last_scan_at` datetime(3) DEFAULT NULL,
  `last_triggered_at` datetime(3) DEFAULT NULL,
  `next_scan_at` datetime(3) NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_agent_trigger_owner` (`owner_id`,`rule_status`,`next_scan_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `ai_engine_jobs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ai_engine_jobs` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `kind` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `entity_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `entity_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `source` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `adapter` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `runner_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `cli_task_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'running',
  `engine` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `request_json` mediumtext COLLATE utf8mb4_unicode_ci,
  `result_json` mediumtext COLLATE utf8mb4_unicode_ci,
  `error_message` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `finished_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_ai_engine_job_scope` (`team_id`,`owner_id`,`created_at`),
  KEY `idx_ai_engine_job_task` (`cli_task_id`),
  KEY `idx_ai_engine_job_pending` (`status`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `ai_model_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ai_model_configs` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'openai',
  `protocol` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'openai-compatible',
  `name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `base_url` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `model` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `api_key` text COLLATE utf8mb4_unicode_ci,
  `enabled` tinyint(1) DEFAULT '0',
  `temperature` decimal(4,2) DEFAULT '0.10',
  `use_lead_finder` tinyint(1) DEFAULT '1',
  `use_website_parse` tinyint(1) DEFAULT '1',
  `use_scoring` tinyint(1) DEFAULT '1',
  `use_email_draft` tinyint(1) DEFAULT '1',
  `use_exam` tinyint(1) DEFAULT '0',
  `last_test_at` datetime DEFAULT NULL,
  `last_test_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'untested',
  `last_test_message` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `web_search_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'untested',
  `web_search_test_at` datetime DEFAULT NULL,
  `web_search_test_message` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `web_search_citation_count` int DEFAULT '0',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_ai_model_owner` (`owner_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `app_settings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `app_settings` (
  `setting_key` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `setting_value` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`setting_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `approval_actions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `approval_actions` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `instance_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `task_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `action_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_membership_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `target_membership_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `comment_text` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `idempotency_key` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `metadata_json` json NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_approval_action_idempotency` (`tenant_id`,`instance_id`,`action_type`,`idempotency_key`),
  KEY `idx_approval_action_instance` (`tenant_id`,`instance_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `approval_delegations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `approval_delegations` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `delegator_membership_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `delegate_membership_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `business_type` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '*',
  `starts_at` datetime(3) NOT NULL,
  `ends_at` datetime(3) NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_approval_delegation_active` (`tenant_id`,`delegator_membership_id`,`status`,`starts_at`,`ends_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `approval_instances`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `approval_instances` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `workflow_definition_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `workflow_version_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `business_type` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,
  `business_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `applicant_membership_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `applicant_org_unit_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `title` varchar(220) COLLATE utf8mb4_unicode_ci NOT NULL,
  `summary` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `form_data_json` json NOT NULL,
  `business_snapshot_json` json NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `current_node_ids_json` json NOT NULL,
  `idempotency_key` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version_no` bigint NOT NULL DEFAULT '1',
  `submitted_at` datetime(3) NOT NULL,
  `completed_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_approval_instance_idempotency` (`tenant_id`,`applicant_membership_id`,`idempotency_key`),
  KEY `idx_approval_instance_status` (`tenant_id`,`status`,`updated_at`),
  KEY `fk_approval_instance_workflow` (`workflow_definition_id`),
  CONSTRAINT `fk_approval_instance_workflow` FOREIGN KEY (`workflow_definition_id`) REFERENCES `approval_workflow_definitions` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `approval_nodes`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `approval_nodes` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `workflow_version_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `node_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'approval',
  `name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `approver_strategy` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `approver_config_json` json NOT NULL,
  `approval_mode` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'single',
  `timeout_config_json` json NOT NULL,
  `sort_order` int NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_approval_nodes_version` (`tenant_id`,`workflow_version_id`,`sort_order`),
  KEY `fk_approval_node_version` (`workflow_version_id`),
  CONSTRAINT `fk_approval_node_version` FOREIGN KEY (`workflow_version_id`) REFERENCES `approval_workflow_versions` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `approval_outbox_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `approval_outbox_events` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `instance_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `aggregate_type` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,
  `aggregate_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `payload_json` json NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `attempt_count` int NOT NULL DEFAULT '0',
  `available_at` datetime(3) NOT NULL,
  `processed_at` datetime(3) DEFAULT NULL,
  `last_error` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_approval_outbox_event` (`instance_id`,`event_type`),
  KEY `idx_approval_outbox_pending` (`status`,`available_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `approval_tasks`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `approval_tasks` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `instance_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `node_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `assignee_membership_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `delegated_from` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `due_at` datetime(3) DEFAULT NULL,
  `acted_at` datetime(3) DEFAULT NULL,
  `version_no` bigint NOT NULL DEFAULT '1',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_approval_task_assignee` (`tenant_id`,`assignee_membership_id`,`status`,`created_at`),
  KEY `fk_approval_task_instance` (`instance_id`),
  CONSTRAINT `fk_approval_task_instance` FOREIGN KEY (`instance_id`) REFERENCES `approval_instances` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `approval_workflow_definitions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `approval_workflow_definitions` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `business_type` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `current_version_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `draft_version_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `allow_parallel` tinyint(1) NOT NULL DEFAULT '0',
  `priority` int NOT NULL DEFAULT '100',
  `is_default` tinyint(1) NOT NULL DEFAULT '0',
  `created_by` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_by` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_approval_workflow_code` (`tenant_id`,`code`),
  KEY `idx_approval_workflow_status` (`tenant_id`,`status`),
  CONSTRAINT `fk_approval_workflow_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `approval_workflow_versions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `approval_workflow_versions` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `definition_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version_no` int NOT NULL,
  `trigger_config_json` json NOT NULL,
  `form_schema_json` json NOT NULL,
  `snapshot_json` json NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `published_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `published_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_approval_workflow_version` (`tenant_id`,`definition_id`,`version_no`),
  KEY `fk_approval_version_definition` (`definition_id`),
  CONSTRAINT `fk_approval_version_definition` FOREIGN KEY (`definition_id`) REFERENCES `approval_workflow_definitions` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `authorization_audit_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `authorization_audit_events` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_identity_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_membership_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `target_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `target_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `action_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `before_summary_json` json DEFAULT NULL,
  `after_summary_json` json DEFAULT NULL,
  `impact_summary` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `ticket_no` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `request_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `session_id_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `ip_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `result_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_authorization_audit_tenant` (`tenant_id`,`created_at`,`id`),
  KEY `idx_authorization_audit_target` (`tenant_id`,`target_type`,`target_id`),
  CONSTRAINT `fk_authorization_audit_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `chk_authorization_audit_status` CHECK ((`result_status` in (_utf8mb4'success',_utf8mb4'rejected',_utf8mb4'failed',_utf8mb4'rolled_back')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `authorization_revisions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `authorization_revisions` (
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `membership_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `revision` bigint NOT NULL DEFAULT '1',
  `changed_at` datetime(3) NOT NULL,
  PRIMARY KEY (`tenant_id`,`membership_id`),
  CONSTRAINT `fk_authorization_revision_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `background_research_records`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `background_research_records` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `entity_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `entity_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `company` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `country` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `score` int NOT NULL DEFAULT '0',
  `verdict` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `summary` text COLLATE utf8mb4_unicode_ci,
  `engine` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `crm_only` tinyint(1) NOT NULL DEFAULT '0',
  `payload_json` json DEFAULT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_bg_research_entity` (`team_id`,`entity_type`,`entity_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `bank_transactions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `bank_transactions` (
  `id` varchar(64) NOT NULL,
  `team_id` varchar(64) NOT NULL DEFAULT '',
  `owner_id` varchar(64) NOT NULL DEFAULT '',
  `account_name` varchar(200) NOT NULL DEFAULT '',
  `transaction_date` varchar(20) NOT NULL DEFAULT '',
  `direction` varchar(8) NOT NULL DEFAULT 'in',
  `amount_cents` bigint NOT NULL DEFAULT '0',
  `counterparty` varchar(200) NOT NULL DEFAULT '',
  `summary` varchar(500) NOT NULL DEFAULT '',
  `balance_cents` bigint DEFAULT NULL,
  `invoice_id` varchar(64) NOT NULL DEFAULT '',
  `match_status` varchar(16) NOT NULL DEFAULT 'unmatched',
  `note` varchar(1000) NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_bank_tx_owner` (`owner_id`,`transaction_date`),
  KEY `idx_bank_tx_team` (`team_id`,`transaction_date`),
  KEY `idx_bank_tx_invoice` (`invoice_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `case_studies`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `case_studies` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `country` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `product` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `industry` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `result_text` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `story` text COLLATE utf8mb4_unicode_ci,
  `reusable_points` text COLLATE utf8mb4_unicode_ci,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_case_studies_owner` (`owner_id`),
  KEY `idx_case_studies_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commission_calculations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commission_calculations` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `month_value` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sales_amount` decimal(14,2) DEFAULT '0.00',
  `auto_commission` decimal(14,2) DEFAULT '0.00',
  `manual_adjustment` decimal(14,2) DEFAULT '0.00',
  `final_commission` decimal(14,2) DEFAULT '0.00',
  `status` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'pending',
  `version_no` int DEFAULT '1',
  `is_current` tinyint(1) DEFAULT '1',
  `calculated_at` datetime DEFAULT NULL,
  `reviewed_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `reviewed_at` datetime DEFAULT NULL,
  `locked_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `locked_at` datetime DEFAULT NULL,
  `unlock_reason` text COLLATE utf8mb4_unicode_ci,
  PRIMARY KEY (`id`),
  KEY `idx_commission_calculations_scope` (`month_value`,`owner_id`),
  KEY `idx_commission_calculations_team` (`month_value`,`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commission_exports`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commission_exports` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `month_value` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'self',
  `scope_owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `file_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'xlsx',
  `rows_count` int DEFAULT '0',
  `exported_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_commission_exports_month` (`month_value`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commission_items`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commission_items` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `calculation_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `record_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `product_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `item_type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'auto',
  `source_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'auto',
  `rule_snapshot_json` text COLLATE utf8mb4_unicode_ci,
  `sales_amount` decimal(14,2) DEFAULT '0.00',
  `auto_amount` decimal(14,2) DEFAULT '0.00',
  `manual_amount` decimal(14,2) DEFAULT '0.00',
  `final_amount` decimal(14,2) DEFAULT '0.00',
  `remark` text COLLATE utf8mb4_unicode_ci,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_commission_items_calc` (`calculation_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commission_products`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commission_products` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `category` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `model` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT 'USD',
  `default_price` decimal(14,2) DEFAULT '0.00',
  `cost_price` decimal(14,2) DEFAULT '0.00',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'active',
  `remark` text COLLATE utf8mb4_unicode_ci,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_commission_products_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `commission_rules`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `commission_rules` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `product_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `rule_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `rate` decimal(8,4) DEFAULT '0.0000',
  `fixed_amount` decimal(14,2) DEFAULT '0.00',
  `tier_json` text COLLATE utf8mb4_unicode_ci,
  `gross_profit_rate` decimal(8,4) DEFAULT '0.0000',
  `effective_from` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `effective_to` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `enabled` tinyint(1) DEFAULT '1',
  `remark` text COLLATE utf8mb4_unicode_ci,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_commission_rules_product` (`product_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `company_profiles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `company_profiles` (
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `company_name` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `website` varchar(300) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `product_summary` text COLLATE utf8mb4_unicode_ci,
  `address` text COLLATE utf8mb4_unicode_ci,
  `phone` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `email` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `updated_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `competitors`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `competitors` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `company` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `country` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `segment` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `threat_level` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `website` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `strengths` text COLLATE utf8mb4_unicode_ci,
  `weaknesses` text COLLATE utf8mb4_unicode_ci,
  `competing_products` text COLLATE utf8mb4_unicode_ci,
  `our_strategy` text COLLATE utf8mb4_unicode_ci,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_competitors_owner` (`owner_id`),
  KEY `idx_competitors_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `customer_acquisition_source_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `customer_acquisition_source_events` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `lead_source_event_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prospect_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_channel` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_campaign` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_url` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `conversion_mode` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `processing_key_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_case_processing` (`team_id`,`owner_id`,`processing_key_hash`),
  UNIQUE KEY `uk_case_prospect` (`team_id`,`prospect_id`),
  UNIQUE KEY `uk_case_organization` (`team_id`,`organization_id`),
  UNIQUE KEY `uk_case_lead` (`team_id`,`owner_id`,`lead_id`),
  KEY `idx_case_customer` (`customer_id`),
  CONSTRAINT `chk_case_mode` CHECK ((`conversion_mode` in (_utf8mb4'create_new',_utf8mb4'link_existing')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `customer_activities`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `customer_activities` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'note',
  `content` text COLLATE utf8mb4_unicode_ci,
  `operator_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `next_reminder` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` datetime(3) DEFAULT NULL,
  `edited_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  PRIMARY KEY (`id`),
  KEY `idx_customer_activities_customer` (`customer_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `customer_intelligence_suggestions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `customer_intelligence_suggestions` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prospect_candidate_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_prospect_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_event_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_label` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_url` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `suggested_fields_json` json DEFAULT NULL,
  `website` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `business` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `contact_info` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `evidence_summary` text COLLATE utf8mb4_unicode_ci,
  `evidence_refs_json` json DEFAULT NULL,
  `payload_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `suggestion_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `accepted_fields_json` json DEFAULT NULL,
  `reviewed_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `reviewed_at` datetime DEFAULT NULL,
  `review_note` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_customer_intelligence_payload` (`team_id`,`owner_id`,`customer_id`,`payload_hash`),
  KEY `idx_customer_intelligence_customer` (`team_id`,`owner_id`,`customer_id`,`suggestion_status`),
  KEY `idx_customer_intelligence_candidate` (`prospect_candidate_id`),
  KEY `idx_customer_intelligence_organization` (`organization_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `customer_maintenance_watches`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `customer_maintenance_watches` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `mission_run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `approval_step_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `watch_name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `watch_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `rules_json` json NOT NULL,
  `next_run_at` datetime(3) NOT NULL,
  `last_run_at` datetime(3) DEFAULT NULL,
  `last_matched_count` int NOT NULL DEFAULT '0',
  `last_created_count` int NOT NULL DEFAULT '0',
  `last_skipped_count` int NOT NULL DEFAULT '0',
  `total_created_count` int NOT NULL DEFAULT '0',
  `last_findings_json` json NOT NULL,
  `last_error` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `approved_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `approved_at` datetime(3) NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_customer_maintenance_approval` (`owner_id`,`approval_step_id`),
  KEY `idx_customer_maintenance_due` (`watch_status`,`next_run_at`),
  KEY `idx_customer_maintenance_owner` (`owner_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `customer_ownership_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `customer_ownership_events` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `to_owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `event_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `operator_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_customer_ownership_customer` (`customer_id`,`created_at`),
  KEY `idx_customer_ownership_team` (`team_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `customers`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `customers` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `company` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `country` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `contact` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `whatsapp` varchar(32) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `wechat` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `other_notes` varchar(2000) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS (`team_id`) STORED,
  `stage` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `amount` decimal(14,2) DEFAULT '0.00',
  `health` int DEFAULT '0',
  `customer_source` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `customer_grade` varchar(1) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'C',
  `lifecycle_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'open',
  `won_at` datetime(3) DEFAULT NULL,
  `won_by_deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `next_reminder` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `wecom_bound` tinyint(1) DEFAULT '0',
  `billing_name` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `company_full_name` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `billing_address` text COLLATE utf8mb4_unicode_ci,
  `document_contact` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `phone` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `email` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `website` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `default_port_discharge` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `default_incoterm` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `default_payment_term` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `contact_remark` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `pool_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'owned',
  `previous_owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `released_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `released_at` datetime(3) DEFAULT NULL,
  `release_reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `claimed_at` datetime(3) DEFAULT NULL,
  `ownership_version` int NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  KEY `idx_customers_tenant` (`tenant_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `daily_report_comments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `daily_report_comments` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `report_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `parent_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `content` text COLLATE utf8mb4_unicode_ci,
  `author_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime DEFAULT NULL,
  `updated_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_daily_report_comments_report` (`report_id`,`created_at`),
  KEY `idx_daily_report_comments_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `daily_reports`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `daily_reports` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `report_date` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL,
  `completed_work` text COLLATE utf8mb4_unicode_ci,
  `customer_progress` text COLLATE utf8mb4_unicode_ci,
  `results_text` text COLLATE utf8mb4_unicode_ci,
  `risks_text` text COLLATE utf8mb4_unicode_ci,
  `next_plan` text COLLATE utf8mb4_unicode_ci,
  `support_needed` text COLLATE utf8mb4_unicode_ci,
  `report_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'submitted',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `submitted_at` datetime DEFAULT NULL,
  `created_at` datetime DEFAULT NULL,
  `updated_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_daily_reports_owner_date` (`owner_id`,`report_date`),
  KEY `idx_daily_reports_team_date` (`team_id`,`report_date`),
  KEY `idx_daily_reports_owner` (`owner_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `deal_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `deal_events` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `content` text COLLATE utf8mb4_unicode_ci,
  `operator_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_stage` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `to_stage` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `next_action` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `next_action_at` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `related_document_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_deal_events_deal` (`deal_id`),
  KEY `idx_deal_events_operator` (`operator_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `deal_recommendations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `deal_recommendations` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `signal_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prospect_candidate_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_prospect_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `suggested_title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `suggested_product` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `suggested_quantity` int DEFAULT '0',
  `suggested_unit_price` decimal(14,2) DEFAULT '0.00',
  `suggested_amount` decimal(14,2) DEFAULT '0.00',
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT 'USD',
  `initial_stage` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '询盘',
  `next_action` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `next_action_at` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `expected_close_at` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `reason_codes_json` json DEFAULT NULL,
  `missing_fields_json` json DEFAULT NULL,
  `evidence_refs_json` json DEFAULT NULL,
  `recommendation_score` int DEFAULT '0',
  `duplicate_deal_ids_json` json DEFAULT NULL,
  `recommendation_status` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reviewed_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `reviewed_at` datetime DEFAULT NULL,
  `review_reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `linked_deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `expires_at` datetime NOT NULL,
  `created_at` datetime NOT NULL,
  `updated_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_deal_recommendation_signal` (`team_id`,`owner_id`,`signal_id`),
  KEY `idx_deal_recommendations_candidate` (`team_id`,`owner_id`,`prospect_candidate_id`,`recommendation_status`),
  KEY `idx_deal_recommendations_lead` (`lead_id`),
  KEY `idx_deal_recommendations_customer` (`customer_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `deals`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `deals` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `stage` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `product` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `quantity` int DEFAULT '0',
  `unit_price` decimal(14,2) DEFAULT '0.00',
  `items_json` json DEFAULT NULL,
  `amount` decimal(14,2) DEFAULT '0.00',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS (`team_id`) STORED,
  `next_action` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `archived_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT 'USD',
  `amount_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'estimate',
  `next_action_at` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `expected_close_at` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `stage_changed_at` datetime DEFAULT NULL,
  `closed_at` datetime DEFAULT NULL,
  `won_reason` text COLLATE utf8mb4_unicode_ci,
  `lost_reason` text COLLATE utf8mb4_unicode_ci,
  `lost_reason_category` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `revisit_at` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `order_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `packaging_plan_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  PRIMARY KEY (`id`),
  KEY `idx_deals_tenant` (`tenant_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `document_default_profiles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `document_default_profiles` (
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `seller` varchar(240) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `brand_mark_text` varchar(32) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_address` text COLLATE utf8mb4_unicode_ci,
  `seller_contact` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_phone` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_email` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_website` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_tax_no` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `bank_info` text COLLATE utf8mb4_unicode_ci,
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT 'USD',
  `incoterm` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT 'DAP',
  `payment_term` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT 'T/T 100% in advance',
  `shipping_method` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT 'Sea freight',
  `port_loading` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `validity_days` int NOT NULL DEFAULT '0',
  `notes` text COLLATE utf8mb4_unicode_ci,
  `language` varchar(8) COLLATE utf8mb4_unicode_ci DEFAULT 'EN',
  `template_style` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT 'rose',
  `letterhead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `stamp_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `signature_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `include_product_images` tinyint(1) NOT NULL DEFAULT '0',
  `updated_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `document_letterheads`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `document_letterheads` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `asset_name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `company_name` varchar(240) COLLATE utf8mb4_unicode_ci NOT NULL,
  `address` text COLLATE utf8mb4_unicode_ci,
  `phone` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `email` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `website` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `bank_info` text COLLATE utf8mb4_unicode_ci,
  `seller_contact` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `tax_no` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `logo_url` varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `logo_placement_json` json DEFAULT NULL,
  `logo_placements_json` json DEFAULT NULL,
  `match_countries_json` json DEFAULT NULL,
  `match_currencies_json` json DEFAULT NULL,
  `match_document_types_json` json DEFAULT NULL,
  `match_priority` int NOT NULL DEFAULT '0',
  `stamp_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `signature_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `is_default` tinyint(1) NOT NULL DEFAULT '0',
  `enabled` tinyint(1) NOT NULL DEFAULT '1',
  `updated_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_document_letterheads_team` (`team_id`,`enabled`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `document_signatures`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `document_signatures` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `asset_name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `signer_name` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `signer_title` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `image_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_default` tinyint(1) NOT NULL DEFAULT '0',
  `enabled` tinyint(1) NOT NULL DEFAULT '1',
  `updated_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_document_signatures_team` (`team_id`,`enabled`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `document_stamps`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `document_stamps` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `asset_name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `image_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL,
  `placement_json` json DEFAULT NULL,
  `is_default` tinyint(1) NOT NULL DEFAULT '0',
  `enabled` tinyint(1) NOT NULL DEFAULT '1',
  `updated_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_document_stamps_team` (`team_id`,`enabled`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `exam_assignments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `exam_assignments` (
  `id` varchar(96) COLLATE utf8mb4_unicode_ci NOT NULL,
  `exam_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `user_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `assigned_by_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `assignment_status` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'pending',
  `attempt_count` int DEFAULT '0',
  `best_score` decimal(5,2) DEFAULT '0.00',
  `latest_attempt_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_exam_assignment` (`exam_id`,`user_id`),
  KEY `idx_exam_assignments_user` (`user_id`),
  KEY `idx_exam_assignments_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `exam_attempts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `exam_attempts` (
  `id` varchar(96) COLLATE utf8mb4_unicode_ci NOT NULL,
  `exam_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `user_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `score` decimal(5,2) DEFAULT NULL,
  `passed` tinyint(1) DEFAULT NULL,
  `answers_json` json DEFAULT NULL,
  `correct_count` int DEFAULT '0',
  `total_questions` int DEFAULT '0',
  `submitted_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `attempt_status` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'submitted',
  `started_at` timestamp NULL DEFAULT NULL,
  `expires_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_exam_attempts_user` (`user_id`),
  KEY `idx_exam_attempts_exam` (`exam_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `exam_question_links`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `exam_question_links` (
  `exam_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `question_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sort_order` int DEFAULT '0',
  PRIMARY KEY (`exam_id`,`question_id`),
  KEY `idx_exam_question_links_exam` (`exam_id`),
  KEY `idx_exam_question_links_question` (`question_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `exam_questions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `exam_questions` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `exam_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT 'bank',
  `category` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `stem` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `options_json` json NOT NULL,
  `answer_index` int NOT NULL,
  `answer_indexes_json` json DEFAULT NULL,
  `question_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'single',
  `tags_json` json DEFAULT NULL,
  `explanation` text COLLATE utf8mb4_unicode_ci,
  `difficulty` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT 'all',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_exam_questions_exam` (`exam_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `exam_snapshots`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `exam_snapshots` (
  `exam_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `questions_json` json NOT NULL,
  `rules_json` json NOT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`exam_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `exams`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `exams` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `category` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `pass_rate` decimal(5,2) DEFAULT NULL,
  `question_count` int DEFAULT '0',
  `duration_minutes` int DEFAULT '20',
  `pass_score` int DEFAULT '80',
  `target_role` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT 'sales',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT 'all',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `instructions` text COLLATE utf8mb4_unicode_ci,
  `start_at` timestamp NULL DEFAULT NULL,
  `end_at` timestamp NULL DEFAULT NULL,
  `max_attempts` int DEFAULT '1',
  `allow_review` tinyint(1) DEFAULT '0',
  `published_at` timestamp NULL DEFAULT NULL,
  `closed_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `exchange_endpoints`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `exchange_endpoints` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `direction` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'outbound',
  `base_url` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `auth_type` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'none',
  `auth_name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `auth_secret` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `inbound_key` char(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `extra_headers_json` json DEFAULT NULL,
  `description` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `on_receive` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'log',
  `enabled` tinyint(1) NOT NULL DEFAULT '1',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_exchange_inbound_key` (`inbound_key`),
  KEY `idx_exchange_endpoint_team` (`team_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `exchange_messages`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `exchange_messages` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `endpoint_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `endpoint_name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `direction` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'outbound',
  `topic` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `method` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'POST',
  `url` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `request_headers_json` json DEFAULT NULL,
  `request_body` mediumtext COLLATE utf8mb4_unicode_ci,
  `status` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'ok',
  `http_status` int DEFAULT NULL,
  `response_headers_json` json DEFAULT NULL,
  `response_body` mediumtext COLLATE utf8mb4_unicode_ci,
  `duration_ms` int DEFAULT NULL,
  `error_message` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `source_ip` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_exchange_msg_team_time` (`team_id`,`created_at`),
  KEY `idx_exchange_msg_endpoint` (`endpoint_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `file_access_logs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `file_access_logs` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `file_id` varchar(64) NOT NULL,
  `user_id` varchar(64) NOT NULL DEFAULT '',
  `action` varchar(24) NOT NULL,
  `ip` varchar(64) NOT NULL DEFAULT '',
  `user_agent` varchar(200) NOT NULL DEFAULT '',
  `request_id` varchar(64) NOT NULL DEFAULT '',
  `at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_file_access_file` (`file_id`,`at`),
  KEY `idx_file_access_user` (`user_id`,`at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `file_derivatives`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `file_derivatives` (
  `id` varchar(64) NOT NULL,
  `file_id` varchar(64) NOT NULL,
  `kind` varchar(16) NOT NULL,
  `storage_key` varchar(320) NOT NULL DEFAULT '',
  `status` varchar(16) NOT NULL DEFAULT 'processing',
  `error` varchar(300) NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_file_derivative` (`file_id`,`kind`),
  KEY `idx_file_derivatives_file` (`file_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `file_references`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `file_references` (
  `id` varchar(64) NOT NULL,
  `file_id` varchar(64) NOT NULL,
  `entity_type` varchar(16) NOT NULL,
  `entity_id` varchar(64) NOT NULL,
  `kind` varchar(30) NOT NULL DEFAULT 'other',
  `pinned_file_id` varchar(64) DEFAULT NULL,
  `created_by` varchar(64) NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_file_reference` (`file_id`,`entity_type`,`entity_id`,`kind`),
  KEY `idx_file_references_entity` (`entity_type`,`entity_id`),
  KEY `idx_file_references_file` (`file_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `files`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `files` (
  `id` varchar(64) NOT NULL,
  `storage_key` varchar(320) NOT NULL,
  `tenant_id` varchar(64) NOT NULL DEFAULT 'default',
  `sha256` char(64) NOT NULL DEFAULT '',
  `size` bigint NOT NULL DEFAULT '0',
  `mime` varchar(120) NOT NULL DEFAULT 'application/octet-stream',
  `original_name` varchar(255) NOT NULL DEFAULT '',
  `driver_generation` int NOT NULL DEFAULT '1',
  `client_token` varchar(64) DEFAULT NULL,
  `owner_id` varchar(64) NOT NULL DEFAULT '',
  `team_id` varchar(64) NOT NULL DEFAULT '',
  `quota_owner_id` varchar(64) NOT NULL DEFAULT '',
  `visibility` varchar(16) NOT NULL DEFAULT 'inherit',
  `tags_json` json DEFAULT NULL,
  `remark_json` json DEFAULT NULL,
  `version_group_id` varchar(64) NOT NULL DEFAULT '',
  `is_current` tinyint NOT NULL DEFAULT '1',
  `review_status` varchar(16) NOT NULL DEFAULT 'none',
  `legal_hold` tinyint NOT NULL DEFAULT '0',
  `retain_until` date DEFAULT NULL,
  `derive_status` varchar(16) NOT NULL DEFAULT 'none',
  `derive_error` varchar(300) NOT NULL DEFAULT '',
  `status` varchar(16) NOT NULL DEFAULT 'active',
  `recycled_at` datetime(3) DEFAULT NULL,
  `recycled_by` varchar(64) NOT NULL DEFAULT '',
  `recycle_reason` varchar(40) NOT NULL DEFAULT '',
  `row_version` int NOT NULL DEFAULT '0',
  `created_by` varchar(64) NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_files_client_token` (`client_token`),
  KEY `idx_files_owner` (`owner_id`),
  KEY `idx_files_team` (`team_id`),
  KEY `idx_files_sha` (`sha256`),
  KEY `idx_files_status` (`status`),
  KEY `idx_files_vgroup` (`version_group_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `finance_invoices`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `finance_invoices` (
  `id` varchar(64) NOT NULL,
  `team_id` varchar(64) NOT NULL DEFAULT '',
  `owner_id` varchar(64) NOT NULL DEFAULT '',
  `invoice_no` varchar(40) NOT NULL DEFAULT '',
  `invoice_code` varchar(40) NOT NULL DEFAULT '',
  `invoice_type` varchar(40) NOT NULL DEFAULT '',
  `seller_name` varchar(200) NOT NULL DEFAULT '',
  `seller_tax_no` varchar(40) NOT NULL DEFAULT '',
  `buyer_name` varchar(200) NOT NULL DEFAULT '',
  `buyer_tax_no` varchar(40) NOT NULL DEFAULT '',
  `amount_cents` bigint NOT NULL DEFAULT '0',
  `tax_cents` bigint NOT NULL DEFAULT '0',
  `total_cents` bigint NOT NULL DEFAULT '0',
  `tax_rate` decimal(6,4) DEFAULT NULL,
  `currency` varchar(8) NOT NULL DEFAULT 'CNY',
  `issue_date` varchar(20) NOT NULL DEFAULT '',
  `file_id` varchar(64) NOT NULL DEFAULT '',
  `file_name` varchar(255) NOT NULL DEFAULT '',
  `source_type` varchar(16) NOT NULL DEFAULT 'manual',
  `parse_status` varchar(16) NOT NULL DEFAULT 'manual',
  `raw_text` mediumtext NOT NULL,
  `note` varchar(1000) NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_finance_invoices_owner` (`owner_id`,`issue_date`),
  KEY `idx_finance_invoices_team` (`team_id`,`issue_date`),
  KEY `idx_finance_invoices_file` (`file_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `goodjob_schema_migrations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `goodjob_schema_migrations` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `schema_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `release_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tables_before` int NOT NULL,
  `tables_after` int NOT NULL,
  `columns_before` int NOT NULL,
  `columns_after` int NOT NULL,
  `applied_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_goodjob_schema_release` (`schema_version`,`release_id`)
) ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `import_export_jobs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `import_export_jobs` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `rows_count` int DEFAULT '0',
  `status` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `operator_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_approvals`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_approvals` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tool_snapshot_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `call_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `approval_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `risk_level` tinyint unsigned NOT NULL,
  `frozen_input_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `single_use_nonce_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `requested_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `decided_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `decision_note` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `expires_at` datetime(3) NOT NULL,
  `decided_at` datetime(3) DEFAULT NULL,
  `consumed_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_approval_nonce` (`single_use_nonce_hash`),
  KEY `idx_integration_approval_team_status` (`team_id`,`approval_status`,`created_at`),
  KEY `idx_integration_approval_expiry` (`expires_at`,`approval_status`),
  KEY `idx_integration_approval_call` (`call_id`,`approval_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_artifacts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_artifacts` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `artifact_type` varchar(48) COLLATE utf8mb4_unicode_ci NOT NULL,
  `content_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `encrypted_value` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `key_version` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `content_type` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'application/octet-stream',
  `expires_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_integration_artifact_team_created` (`team_id`,`created_at`),
  KEY `idx_integration_artifact_expiry` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_auth_transactions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_auth_transactions` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `transaction_status` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `state_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `nonce_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `encrypted_pkce_verifier` longtext COLLATE utf8mb4_unicode_ci,
  `redirect_uri` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `issuer` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `resource_uri` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `expires_at` datetime(3) NOT NULL,
  `consumed_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_auth_state` (`state_hash`),
  UNIQUE KEY `uk_integration_auth_nonce` (`nonce_hash`),
  KEY `idx_integration_auth_expiry` (`expires_at`,`transaction_status`),
  KEY `idx_integration_auth_connection` (`connection_id`,`transaction_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_business_links`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_business_links` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `call_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `object_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `object_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `operation` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `external_object_id` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `external_thread_id` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `writeback_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `next_action_at` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `metadata_json` json DEFAULT NULL,
  `last_error` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_business_call` (`call_id`),
  KEY `idx_integration_business_object` (`team_id`,`owner_id`,`object_type`,`object_id`),
  KEY `idx_integration_business_thread` (`team_id`,`owner_id`,`external_thread_id`),
  KEY `idx_integration_business_writeback` (`writeback_status`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_call_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_call_events` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `call_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_status` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `to_status` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `request_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `input_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `output_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `summary_json` json DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_integration_call_event_call` (`call_id`,`id`),
  KEY `idx_integration_call_event_team` (`team_id`,`created_at`),
  KEY `idx_integration_call_event_actor` (`actor_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_circuit_states`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_circuit_states` (
  `subject_type` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL,
  `subject_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `circuit_state` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'closed',
  `consecutive_failures` int unsigned NOT NULL DEFAULT '0',
  `consecutive_successes` int unsigned NOT NULL DEFAULT '0',
  `opened_at` datetime(3) DEFAULT NULL,
  `open_until` datetime(3) DEFAULT NULL,
  `last_checked_at` datetime(3) DEFAULT NULL,
  `last_latency_ms` int unsigned NOT NULL DEFAULT '0',
  `last_error_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `last_error_message` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`subject_type`,`subject_id`),
  KEY `idx_integration_circuit_connection` (`connection_id`,`circuit_state`),
  KEY `idx_integration_circuit_team_state` (`team_id`,`circuit_state`,`open_until`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_connections`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_connections` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connector_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_scope` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_status` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `display_name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `webhook_public_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `revision_no` int unsigned NOT NULL DEFAULT '1',
  `last_health_at` datetime(3) DEFAULT NULL,
  `last_health_latency_ms` int unsigned NOT NULL DEFAULT '0',
  `last_error_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `last_error_message` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `server_info_json` json DEFAULT NULL,
  `warning_message` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `disconnected_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_connection_webhook_public` (`webhook_public_id`),
  KEY `idx_integration_connection_team_updated` (`team_id`,`updated_at`),
  KEY `idx_integration_connection_owner_updated` (`owner_id`,`updated_at`),
  KEY `idx_integration_connection_status` (`connector_id`,`connection_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_connector_reviews`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_connector_reviews` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connector_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `review_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `manifest_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `submitted_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reviewed_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `review_note` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_connector_review` (`connector_id`),
  KEY `idx_integration_connector_review_status` (`review_status`,`updated_at`),
  KEY `idx_integration_connector_review_team` (`team_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_connectors`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_connectors` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connector_type` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `trust_level` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connector_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `manifest_json` json NOT NULL,
  `manifest_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_connector_version` (`code`,`version`,`team_id`),
  KEY `idx_integration_connector_team_updated` (`team_id`,`updated_at`),
  KEY `idx_integration_connector_status` (`connector_status`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_credentials`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_credentials` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `credential_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `encrypted_value` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `key_version` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `token_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `expires_at` datetime(3) DEFAULT NULL,
  `refreshed_at` datetime(3) DEFAULT NULL,
  `revoked_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_credential_type` (`connection_id`,`credential_type`),
  KEY `idx_integration_credential_expiry` (`expires_at`,`revoked_at`),
  KEY `idx_integration_credential_team` (`team_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_events` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `external_event_id` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_status` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `payload_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `artifact_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `result_artifact_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `attempt_count` int unsigned NOT NULL DEFAULT '0',
  `result_json` json DEFAULT NULL,
  `writeback_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'not_applicable',
  `linked_object_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `last_error_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `last_error_message` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `next_attempt_at` datetime(3) DEFAULT NULL,
  `processing_lease_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `processing_lease_expires_at` datetime(3) DEFAULT NULL,
  `received_at` datetime(3) NOT NULL,
  `processed_at` datetime(3) DEFAULT NULL,
  `business_written_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_external_event` (`connection_id`,`external_event_id`),
  KEY `idx_integration_event_team_status` (`team_id`,`event_status`,`received_at`),
  KEY `idx_integration_event_retry` (`next_attempt_at`,`event_status`),
  KEY `idx_integration_event_lease` (`event_status`,`processing_lease_expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_local_runner_pairings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_local_runner_pairings` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `device_name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `expires_at` datetime(3) NOT NULL,
  `consumed_at` datetime(3) DEFAULT NULL,
  `runner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_local_runner_pairing_code` (`code_hash`),
  KEY `idx_local_runner_pairing_expiry` (`expires_at`,`consumed_at`),
  KEY `idx_local_runner_pairing_team` (`team_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_local_runner_task_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_local_runner_task_events` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `task_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `runner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `message` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `payload_json` json NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_local_runner_event_task` (`task_id`,`id`),
  KEY `idx_local_runner_event_team` (`team_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_local_runner_tasks`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_local_runner_tasks` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `runner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `adapter` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prompt_text` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `workspace_path` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL,
  `execution_mode` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `timeout_seconds` int unsigned NOT NULL,
  `task_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `attempt_count` int unsigned NOT NULL DEFAULT '0',
  `lease_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `lease_expires_at` datetime(3) DEFAULT NULL,
  `cancel_requested_at` datetime(3) DEFAULT NULL,
  `result_text` longtext COLLATE utf8mb4_unicode_ci,
  `error_message` varchar(4000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `output_truncated` tinyint(1) NOT NULL DEFAULT '0',
  `codex_thread_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `queued_at` datetime(3) NOT NULL,
  `started_at` datetime(3) DEFAULT NULL,
  `finished_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_local_runner_task_runner_queue` (`runner_id`,`task_status`,`queued_at`),
  KEY `idx_local_runner_task_team_created` (`team_id`,`created_at`),
  KEY `idx_local_runner_task_owner_created` (`owner_id`,`created_at`),
  KEY `idx_local_runner_task_lease` (`task_status`,`lease_expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_local_runners`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_local_runners` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `display_name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `runner_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `token_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `token_fingerprint` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL,
  `hostname` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `platform_name` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `runner_version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `codex_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `workbuddy_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `capabilities_json` json NOT NULL,
  `workspaces_json` json NOT NULL,
  `last_seen_at` datetime(3) DEFAULT NULL,
  `last_error` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `revoked_at` datetime(3) DEFAULT NULL,
  `muse_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_local_runner_token` (`token_hash`),
  KEY `idx_local_runner_team_updated` (`team_id`,`updated_at`),
  KEY `idx_local_runner_owner_updated` (`owner_id`,`updated_at`),
  KEY `idx_local_runner_status_seen` (`runner_status`,`last_seen_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_policies`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_policies` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `tool_snapshot_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `policy_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `policy_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `policy_json` json NOT NULL,
  `revision_no` int unsigned NOT NULL DEFAULT '1',
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_integration_policy_team_updated` (`team_id`,`updated_at`),
  KEY `idx_integration_policy_target` (`connection_id`,`tool_snapshot_id`,`policy_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_tool_calls`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_tool_calls` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_auth_version` int unsigned NOT NULL DEFAULT '1',
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tool_snapshot_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `approval_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `call_status` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `risk_level` tinyint unsigned NOT NULL,
  `input_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `input_artifact_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `input_summary_json` json DEFAULT NULL,
  `output_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `result_artifact_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `output_summary_json` json DEFAULT NULL,
  `idempotency_key_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `external_receipt` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `evidence_json` json DEFAULT NULL,
  `error_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `error_message` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `attempt_count` int unsigned NOT NULL DEFAULT '0',
  `created_at` datetime(3) NOT NULL,
  `queued_at` datetime(3) DEFAULT NULL,
  `started_at` datetime(3) DEFAULT NULL,
  `finished_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_call_request` (`request_id`),
  UNIQUE KEY `uk_integration_call_idempotency` (`idempotency_key_hash`,`connection_id`,`tool_snapshot_id`),
  KEY `idx_integration_call_team_status` (`team_id`,`call_status`,`created_at`),
  KEY `idx_integration_call_actor` (`actor_id`,`created_at`),
  KEY `idx_integration_call_connection` (`connection_id`,`call_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_tool_grants`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_tool_grants` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tool_snapshot_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `subject_type` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `subject_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `permission_code` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `grant_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,
  `constraints_json` json DEFAULT NULL,
  `granted_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `expires_at` datetime(3) DEFAULT NULL,
  `revoked_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_tool_grant` (`tool_snapshot_id`,`subject_type`,`subject_id`,`permission_code`),
  KEY `idx_integration_grant_subject` (`team_id`,`subject_type`,`subject_id`,`grant_status`),
  KEY `idx_integration_grant_tool` (`tool_snapshot_id`,`grant_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_tool_snapshots`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_tool_snapshots` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `remote_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `stable_alias` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `display_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` varchar(2000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `input_schema_json` json NOT NULL,
  `output_schema_json` json DEFAULT NULL,
  `schema_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `risk_level` tinyint unsigned NOT NULL DEFAULT '0',
  `tool_status` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `revision_no` int unsigned NOT NULL DEFAULT '1',
  `discovered_at` datetime(3) NOT NULL,
  `reviewed_at` datetime(3) DEFAULT NULL,
  `reviewed_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `permission_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `review_json` json DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_tool_schema` (`connection_id`,`remote_name`,`schema_hash`),
  KEY `idx_integration_tool_connection_status` (`connection_id`,`tool_status`),
  KEY `idx_integration_tool_team_updated` (`team_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_usage_daily`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_usage_daily` (
  `usage_date` date NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tool_snapshot_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `call_count` bigint unsigned NOT NULL DEFAULT '0',
  `success_count` bigint unsigned NOT NULL DEFAULT '0',
  `failure_count` bigint unsigned NOT NULL DEFAULT '0',
  `input_bytes` bigint unsigned NOT NULL DEFAULT '0',
  `output_bytes` bigint unsigned NOT NULL DEFAULT '0',
  `estimated_cost` decimal(18,6) NOT NULL DEFAULT '0.000000',
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`usage_date`,`team_id`,`connection_id`,`tool_snapshot_id`),
  KEY `idx_integration_usage_team_date` (`team_id`,`usage_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `integration_webhook_subscriptions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `integration_webhook_subscriptions` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `remote_subscription_id` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `resource` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `change_types` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `client_state_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `subscription_status` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `expires_at` datetime(3) DEFAULT NULL,
  `last_error_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `last_error_message` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_integration_webhook_resource` (`connection_id`,`resource`),
  KEY `idx_integration_webhook_expiry` (`subscription_status`,`expires_at`),
  KEY `idx_integration_webhook_team` (`team_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `internal_messages`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `internal_messages` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `thread_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sender_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `recipient_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `message_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'manual',
  `subject` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `content` text COLLATE utf8mb4_unicode_ci,
  `related_type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `related_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `idempotency_key` varchar(256) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `read_at` datetime DEFAULT NULL,
  `created_at` datetime DEFAULT NULL,
  `updated_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_internal_messages_idempotency` (`recipient_id`,`idempotency_key`),
  KEY `idx_internal_messages_recipient` (`recipient_id`,`created_at`),
  KEY `idx_internal_messages_thread` (`thread_id`,`created_at`),
  KEY `idx_internal_messages_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `kb_golden_queries`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `kb_golden_queries` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `question` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `expect_kinds` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `expect_source_ref_json` json DEFAULT NULL,
  `enabled` tinyint(1) NOT NULL DEFAULT '1',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_kb_golden_team` (`team_id`,`enabled`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `kb_knowledge_bases`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `kb_knowledge_bases` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `visibility` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'owner',
  `run_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_kb_kb_team_vis` (`team_id`,`visibility`,`updated_at`),
  KEY `idx_kb_kb_owner` (`owner_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `kb_training_candidates`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `kb_training_candidates` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `kind` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL,
  `question` text COLLATE utf8mb4_unicode_ci,
  `answer` text COLLATE utf8mb4_unicode_ci,
  `tags_json` json DEFAULT NULL,
  `languages_json` json DEFAULT NULL,
  `confidence` decimal(4,3) NOT NULL DEFAULT '0.000',
  `source_type` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'file',
  `source_ref_json` json DEFAULT NULL,
  `rationale` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `gap_flag` tinyint(1) NOT NULL DEFAULT '0',
  `fingerprint` char(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `published_entry_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `reviewed_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `reviewed_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_kb_cand_team_fingerprint` (`team_id`,`fingerprint`),
  KEY `idx_kb_cand_team_status` (`team_id`,`status`,`created_at`),
  KEY `idx_kb_cand_run` (`run_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `kb_training_runs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `kb_training_runs` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sources_json` json DEFAULT NULL,
  `status` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'running',
  `engine` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'none',
  `model` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `stats_json` json DEFAULT NULL,
  `error_message` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `finished_at` datetime(3) DEFAULT NULL,
  `kb_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `progress_json` json DEFAULT NULL,
  `cancel_requested` tinyint(1) NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  KEY `idx_kb_run_team_time` (`team_id`,`created_at`),
  KEY `idx_kb_run_kb` (`kb_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `kb_user_knowledge_bases`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `kb_user_knowledge_bases` (
  `user_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `kb_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`user_id`,`kb_id`),
  KEY `idx_kb_ukb_kb` (`kb_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `knowledge_assets`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `knowledge_assets` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `category` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT 'all',
  `version` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `source_type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'legacy',
  `source_url` varchar(2048) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `share_code` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `file_type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'other',
  `description` text COLLATE utf8mb4_unicode_ci,
  `tags_json` json DEFAULT NULL,
  `access_count` int DEFAULT '0',
  `last_accessed_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `verified` tinyint NOT NULL DEFAULT '0',
  `archived_reason` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `knowledge_vocabulary`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `knowledge_vocabulary` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `value` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `normalized` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `enabled` tinyint NOT NULL DEFAULT '1',
  `usage_count` int NOT NULL DEFAULT '0',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_knowledge_vocabulary_team` (`team_id`,`type`,`normalized`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `lead_activities`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `lead_activities` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'note',
  `content` text COLLATE utf8mb4_unicode_ci,
  `operator_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `next_follow_at` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_lead_activities_lead` (`lead_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `lead_source_configs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `lead_source_configs` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'personal',
  `api_key` text COLLATE utf8mb4_unicode_ci,
  `base_url` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `enabled` tinyint(1) DEFAULT '0',
  `last_test_at` datetime DEFAULT NULL,
  `last_test_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'untested',
  `last_test_message` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `usage_json` text COLLATE utf8mb4_unicode_ci,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_lead_source_owner` (`owner_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `lead_source_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `lead_source_events` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `channel` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `external_id` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_url` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `occurred_at` datetime NOT NULL,
  `received_at` datetime NOT NULL,
  `raw_payload` json DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_lead_source_external` (`owner_id`,`channel`,`external_id`),
  KEY `idx_lead_source_events_lead` (`lead_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `leads`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `leads` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `company` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `contact` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `country` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `email` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `phone` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `wechat` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `intent` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '中',
  `stage` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '新线索',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'new',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS (`team_id`) STORED,
  `estimated_amount` decimal(14,2) DEFAULT '0.00',
  `next_follow_at` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_activity_at` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `remark` text COLLATE utf8mb4_unicode_ci,
  `inquiry_content` text COLLATE utf8mb4_unicode_ci,
  `converted_customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `converted_deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'outbound',
  `source_channel` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT 'manual',
  `source_campaign` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `external_id` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_url` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deleted_at` datetime DEFAULT NULL,
  `deleted_reason` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deleted_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `purge_at` datetime DEFAULT NULL,
  `status_before_delete` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `assigned_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `assigned_at` datetime DEFAULT NULL,
  `assignment_from` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `assignment_note` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `last_email_reply_at` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  PRIMARY KEY (`id`),
  KEY `idx_leads_owner` (`owner_id`),
  KEY `idx_leads_team` (`team_id`),
  KEY `idx_leads_stage` (`stage`),
  KEY `idx_leads_tenant` (`tenant_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `logs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `logs` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `level` varchar(12) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'info',
  `category` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'system',
  `action` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `message` varchar(800) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `actor_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `actor_name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `meta` json DEFAULT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_logs_owner` (`owner_id`),
  KEY `idx_logs_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `mail_center_messages`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `mail_center_messages` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `mailbox_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `mailbox_email` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `folder` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'INBOX',
  `folder_kind` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'inbox',
  `uid` int NOT NULL DEFAULT '0',
  `uid_validity` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `direction` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'inbound',
  `message_id` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `in_reply_to` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `thread_key` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `subject` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `from_address` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `from_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `to_addresses` text COLLATE utf8mb4_unicode_ci,
  `cc_addresses` text COLLATE utf8mb4_unicode_ci,
  `sent_at` datetime(3) DEFAULT NULL,
  `snippet` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `body_text` mediumtext COLLATE utf8mb4_unicode_ci,
  `has_attachments` tinyint(1) NOT NULL DEFAULT '0',
  `size_bytes` int NOT NULL DEFAULT '0',
  `entity_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `entity_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `match_source` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `read_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_mail_center_uid` (`mailbox_id`,`folder`,`uid`),
  KEY `idx_mail_center_owner` (`owner_id`,`sent_at`),
  KEY `idx_mail_center_folder` (`owner_id`,`team_id`,`folder_kind`,`sent_at`),
  KEY `idx_mail_center_entity` (`entity_type`,`entity_id`,`sent_at`),
  KEY `idx_mail_center_sender` (`from_address`),
  KEY `idx_mail_center_thread` (`thread_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `market_opportunity_batches`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `market_opportunity_batches` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `dataset_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `policy_version` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `empty_reason` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `candidate_count` int NOT NULL DEFAULT '0',
  `ready_count` int NOT NULL DEFAULT '0',
  `comparison_periods_json` json NOT NULL,
  `first_trigger_job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `observation_cutoff_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_market_opportunity_batch` (`team_id`,`owner_id`,`campaign_id`,`provider_id`,`dataset_fingerprint`,`policy_version`),
  KEY `idx_market_opportunity_batch_scope` (`team_id`,`owner_id`,`campaign_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `market_opportunity_calculation_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `market_opportunity_calculation_events` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `trigger_job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `batch_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `dataset_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `policy_version` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `outcome` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reused_batch` tinyint(1) NOT NULL DEFAULT '0',
  `sequence_no` bigint NOT NULL,
  `calculated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_market_opportunity_event_job` (`trigger_job_id`),
  UNIQUE KEY `uk_market_opportunity_event_sequence` (`sequence_no`),
  KEY `idx_market_opportunity_event_scope` (`team_id`,`owner_id`,`campaign_id`,`calculated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `market_opportunity_snapshots`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `market_opportunity_snapshots` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `batch_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reporter_country` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reporter_code` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `classification` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `commodity_code` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `commodity_description` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `comparison_period` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `snapshot_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `insufficiency_reasons_json` json NOT NULL,
  `metrics_json` json NOT NULL,
  `market_score` decimal(10,4) DEFAULT NULL,
  `growth_score` decimal(10,4) DEFAULT NULL,
  `china_supply_score` decimal(10,4) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_market_opportunity_snapshot` (`batch_id`,`reporter_code`,`classification`,`commodity_code`),
  KEY `idx_market_opportunity_snapshot_scope` (`team_id`,`owner_id`,`campaign_id`,`batch_id`),
  KEY `idx_market_opportunity_snapshot_filter` (`batch_id`,`snapshot_status`,`classification`,`commodity_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `market_trade_observations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `market_trade_observations` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reporter_country` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `partner_country` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reporter_code` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `partner_code` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `trade_flow` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL,
  `classification` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `commodity_code` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `commodity_description` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `period_value` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL,
  `trade_value_usd` decimal(24,4) DEFAULT NULL,
  `net_weight_kg` decimal(24,6) DEFAULT NULL,
  `quantity_value` decimal(24,6) DEFAULT NULL,
  `quantity_unit` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `is_aggregate` tinyint(1) NOT NULL DEFAULT '0',
  `suppressed` tinyint(1) NOT NULL DEFAULT '0',
  `status_flags_json` json NOT NULL,
  `raw_record_id` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `payload_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `adapter_version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_revision` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `observed_at` datetime NOT NULL,
  `created_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_market_trade_observation` (`team_id`,`owner_id`,`campaign_id`,`provider_id`,`reporter_country`,`partner_country`,`trade_flow`,`classification`,`commodity_code`,`period_value`),
  KEY `idx_market_trade_team_campaign` (`team_id`,`campaign_id`,`observed_at`),
  KEY `idx_market_trade_owner_campaign` (`owner_id`,`campaign_id`,`observed_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `member_permission_grants`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `member_permission_grants` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `membership_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `permission_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_mode` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_config_json` json DEFAULT NULL,
  `valid_until` datetime(3) NOT NULL,
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ticket_no` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `granted_by` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `revoked_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `revoked_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_member_permission_active` (`tenant_id`,`membership_id`,`status`,`valid_until`),
  KEY `fk_member_permission_code` (`permission_code`),
  CONSTRAINT `fk_member_permission_code` FOREIGN KEY (`permission_code`) REFERENCES `permissions` (`code`),
  CONSTRAINT `fk_member_permission_member` FOREIGN KEY (`tenant_id`, `membership_id`) REFERENCES `tenant_memberships` (`tenant_id`, `id`),
  CONSTRAINT `chk_member_permission_status` CHECK ((`status` in (_utf8mb4'active',_utf8mb4'revoked',_utf8mb4'expired')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `member_role_assignments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `member_role_assignments` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `membership_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `role_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_anchor_org_unit_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `valid_from` datetime(3) DEFAULT NULL,
  `valid_until` datetime(3) DEFAULT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `granted_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `revoked_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `revoked_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_member_role_active` (`tenant_id`,`membership_id`,`role_id`),
  KEY `idx_member_role_status` (`tenant_id`,`membership_id`,`status`),
  KEY `fk_member_role_role` (`tenant_id`,`role_id`),
  CONSTRAINT `fk_member_role_member` FOREIGN KEY (`tenant_id`, `membership_id`) REFERENCES `tenant_memberships` (`tenant_id`, `id`),
  CONSTRAINT `fk_member_role_role` FOREIGN KEY (`tenant_id`, `role_id`) REFERENCES `roles` (`tenant_id`, `id`),
  CONSTRAINT `chk_member_role_status` CHECK ((`status` in (_utf8mb4'active',_utf8mb4'revoked',_utf8mb4'expired')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `memos`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `memos` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `content` text COLLATE utf8mb4_unicode_ci,
  `category` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `tags` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `pinned` tinyint(1) DEFAULT '0',
  `archived` tinyint(1) DEFAULT '0',
  `deleted_at` datetime DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_memos_owner` (`owner_id`),
  KEY `idx_memos_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `monthly_sales_records`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `monthly_sales_records` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `month_value` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `customer_name` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `product_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `product_name` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `quantity` decimal(14,2) DEFAULT '0.00',
  `unit_price` decimal(14,2) DEFAULT '0.00',
  `sales_amount` decimal(14,2) DEFAULT '0.00',
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT 'USD',
  `exchange_rate` decimal(14,4) DEFAULT '1.0000',
  `exchange_rate_date` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `exchange_rate_source` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'pending',
  `settlement_currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT 'CNY',
  `settlement_amount` decimal(14,2) DEFAULT '0.00',
  `basis_type` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'deal_amount',
  `basis_date` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deal_archived_at` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'manual',
  `status` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'draft',
  `edited` tinyint(1) DEFAULT '0',
  `edit_note` text COLLATE utf8mb4_unicode_ci,
  `last_edited_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_edited_at` datetime DEFAULT NULL,
  `created_at` datetime DEFAULT NULL,
  `updated_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_monthly_sales_scope` (`month_value`,`owner_id`),
  KEY `idx_monthly_sales_team` (`month_value`,`team_id`),
  KEY `idx_monthly_sales_deal` (`deal_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `ocr_jobs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ocr_jobs` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `confidence` decimal(5,2) DEFAULT NULL,
  `fields_json` json DEFAULT NULL,
  `batch_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `source_file_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `error_message` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `order_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `order_events` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `order_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'note',
  `from_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `to_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `content` varchar(2000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `operator_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `ref_type` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `ref_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_order_events_order` (`order_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `order_files`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `order_files` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `order_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `asset_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `file_kind` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'other',
  `note` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime NOT NULL,
  `superseded_by_file_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_order_files` (`order_id`,`asset_id`),
  KEY `idx_order_files_order` (`order_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `order_items`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `order_items` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `order_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `line_no` int NOT NULL DEFAULT '10',
  `product` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `spec` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `qty` decimal(14,3) NOT NULL DEFAULT '0.000',
  `unit` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `unit_price` decimal(14,4) NOT NULL DEFAULT '0.0000',
  `amount` decimal(14,2) NOT NULL DEFAULT '0.00',
  `shipped_qty` decimal(14,3) NOT NULL DEFAULT '0.000',
  `remark` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_order_items_line` (`order_id`,`line_no`),
  KEY `idx_order_items_order` (`order_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `orders`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `orders` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `order_no` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `company_order_no` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `split_seq` int NOT NULL DEFAULT '1',
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `customer_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `order_status` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'USD',
  `amount` decimal(14,2) NOT NULL DEFAULT '0.00',
  `incoterm` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `payment_term` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `port_loading` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `port_discharge` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `buyer_po_no` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `production_required` tinyint NOT NULL DEFAULT '0',
  `expected_ship_at` date DEFAULT NULL,
  `confirmed_at` datetime DEFAULT NULL,
  `shipped_at` datetime DEFAULT NULL,
  `delivered_at` datetime DEFAULT NULL,
  `completed_at` datetime DEFAULT NULL,
  `cancelled_at` datetime DEFAULT NULL,
  `cancel_reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `erp_order_no` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `erp_sync_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'none',
  `order_source` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'manual',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `remark` text COLLATE utf8mb4_unicode_ci,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime NOT NULL,
  `updated_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_orders_no` (`order_no`),
  UNIQUE KEY `uk_orders_deal_split` (`deal_id`,`split_seq`),
  KEY `idx_orders_team_status` (`team_id`,`order_status`),
  KEY `idx_orders_customer` (`customer_id`),
  KEY `idx_orders_owner` (`owner_id`,`order_status`),
  KEY `idx_orders_expected` (`expected_ship_at`),
  KEY `idx_orders_company_no` (`team_id`,`company_order_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_accepted_identifiers`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_accepted_identifiers` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `kind` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scheme` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `jurisdiction` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `normalized_value_encrypted` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `normalized_value_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_claim_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_raw_record_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `authority_profile_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `authority_profile_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `identifier_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_oi_identifier_team_id` (`team_id`,`id`),
  UNIQUE KEY `uk_oi_identifier_lookup` (`team_id`,`kind`,`scheme`,`jurisdiction`,`normalized_value_hash`),
  KEY `fk_oi_identifier_organization` (`team_id`,`organization_id`),
  KEY `fk_oi_identifier_claim` (`team_id`,`source_owner_id`,`source_claim_id`),
  KEY `fk_oi_identifier_raw` (`team_id`,`source_owner_id`,`source_raw_record_id`),
  CONSTRAINT `fk_oi_identifier_claim` FOREIGN KEY (`team_id`, `source_owner_id`, `source_claim_id`) REFERENCES `organization_identity_claims` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_oi_identifier_organization` FOREIGN KEY (`team_id`, `organization_id`) REFERENCES `organizations` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_oi_identifier_raw` FOREIGN KEY (`team_id`, `source_owner_id`, `source_raw_record_id`) REFERENCES `prospect_source_raw_records` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_identifier_status` CHECK ((`status` = _utf8mb4'active'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_alias_facts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_alias_facts` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `alias_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `alias_name` varchar(300) COLLATE utf8mb4_unicode_ci NOT NULL,
  `normalized_alias` varchar(300) COLLATE utf8mb4_unicode_ci NOT NULL,
  `locale` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `jurisdiction` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `source_label` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_reference` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `evidence_summary` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL,
  `verification_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `observed_at` datetime(3) NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `fact_key_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `fact_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_organization_alias_fact_key` (`team_id`,`fact_key_hash`),
  KEY `idx_organization_alias_profile` (`team_id`,`organization_id`,`observed_at`),
  KEY `idx_organization_alias_lookup` (`team_id`,`normalized_alias`),
  KEY `fk_organization_alias_organization` (`organization_id`),
  CONSTRAINT `fk_organization_alias_organization` FOREIGN KEY (`organization_id`) REFERENCES `organizations` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_organization_alias_type` CHECK ((`alias_type` in (_utf8mb4'legal_name',_utf8mb4'trading_name',_utf8mb4'brand',_utf8mb4'previous_name',_utf8mb4'localized_name'))),
  CONSTRAINT `chk_organization_alias_verification` CHECK ((`verification_status` in (_utf8mb4'reported',_utf8mb4'verified')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_canonical_mappings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_canonical_mappings` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `conflict_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `canonical_organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `mapping_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_organization_canonical_source` (`team_id`,`source_organization_id`),
  KEY `idx_organization_canonical_target` (`team_id`,`canonical_organization_id`),
  KEY `idx_organization_canonical_conflict` (`conflict_id`),
  KEY `fk_organization_canonical_source` (`source_organization_id`),
  KEY `fk_organization_canonical_target` (`canonical_organization_id`),
  CONSTRAINT `fk_organization_canonical_conflict` FOREIGN KEY (`conflict_id`) REFERENCES `organization_identity_conflicts` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_organization_canonical_source` FOREIGN KEY (`source_organization_id`) REFERENCES `organizations` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_organization_canonical_target` FOREIGN KEY (`canonical_organization_id`) REFERENCES `organizations` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_organization_canonical_distinct` CHECK ((`source_organization_id` <> `canonical_organization_id`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_authority_profiles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_authority_profiles` (
  `profile_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `profile_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `canonical_json` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `profile_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `profile_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`profile_code`,`profile_version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_claims`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_claims` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resolution_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `raw_record_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ordinal` int NOT NULL,
  `kind` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `original_value_encrypted` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `normalized_value_encrypted` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `scheme` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `jurisdiction` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `subject_ref_encrypted` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `classification` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,
  `normalizer_version` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `validator_version` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `authority_profile_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `observed_at` datetime(3) NOT NULL,
  `claim_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `claim_fact_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_oi_claim_team_owner_id` (`team_id`,`owner_id`,`id`),
  UNIQUE KEY `uk_oi_claim_resolution_ordinal` (`team_id`,`owner_id`,`resolution_id`,`ordinal`),
  KEY `fk_oi_claim_raw` (`team_id`,`owner_id`,`raw_record_id`),
  CONSTRAINT `fk_oi_claim_raw` FOREIGN KEY (`team_id`, `owner_id`, `raw_record_id`) REFERENCES `prospect_source_raw_records` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_oi_claim_resolution` FOREIGN KEY (`team_id`, `owner_id`, `resolution_id`) REFERENCES `organization_identity_resolutions` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_claim_ordinal` CHECK ((`ordinal` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_conflict_keys`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_conflict_keys` (
  `conflict_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ordinal` int NOT NULL,
  `key_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `identifier_key_encrypted` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `identifier_key_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`team_id`,`owner_id`,`conflict_id`,`ordinal`),
  CONSTRAINT `fk_oi_conflict_key_conflict` FOREIGN KEY (`team_id`, `owner_id`, `conflict_id`) REFERENCES `organization_identity_conflicts` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_conflict_key_ordinal` CHECK ((`ordinal` >= 1)),
  CONSTRAINT `chk_oi_conflict_key_type` CHECK ((`key_type` in (_utf8mb4'identifier_exact',_utf8mb4'identifier_slot',_utf8mb4'raw_binding')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_conflict_organizations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_conflict_organizations` (
  `conflict_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ordinal` int NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `relation_role` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`team_id`,`owner_id`,`conflict_id`,`ordinal`),
  KEY `fk_oi_conflict_organization_organization` (`team_id`,`organization_id`),
  CONSTRAINT `fk_oi_conflict_organization_conflict` FOREIGN KEY (`team_id`, `owner_id`, `conflict_id`) REFERENCES `organization_identity_conflicts` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_oi_conflict_organization_organization` FOREIGN KEY (`team_id`, `organization_id`) REFERENCES `organizations` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_conflict_organization_ordinal` CHECK ((`ordinal` >= 1)),
  CONSTRAINT `chk_oi_conflict_organization_role` CHECK ((`relation_role` in (_utf8mb4'identifier_match',_utf8mb4'existing_binding')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_conflict_reviews`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_conflict_reviews` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `conflict_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `action` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `canonical_organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `note` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reviewed_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `review_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_oi_conflict_review_conflict` (`conflict_id`),
  KEY `idx_oi_conflict_review_team_created` (`team_id`,`created_at`),
  CONSTRAINT `fk_oi_conflict_review_conflict` FOREIGN KEY (`conflict_id`) REFERENCES `organization_identity_conflicts` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_conflict_review_action` CHECK ((`action` in (_utf8mb4'keep_separate',_utf8mb4'merge'))),
  CONSTRAINT `chk_oi_conflict_review_canonical` CHECK ((((`action` = _utf8mb4'keep_separate') and (`canonical_organization_id` = _utf8mb4'')) or ((`action` = _utf8mb4'merge') and (`canonical_organization_id` <> _utf8mb4''))))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_conflicts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_conflicts` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resolution_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `raw_record_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `conflict_type` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `relation_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `conflict_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_oi_conflict_team_owner_id` (`team_id`,`owner_id`,`id`),
  UNIQUE KEY `uk_oi_conflict_resolution` (`team_id`,`owner_id`,`resolution_id`),
  KEY `fk_oi_conflict_raw` (`team_id`,`owner_id`,`raw_record_id`),
  CONSTRAINT `fk_oi_conflict_raw` FOREIGN KEY (`team_id`, `owner_id`, `raw_record_id`) REFERENCES `prospect_source_raw_records` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_oi_conflict_resolution` FOREIGN KEY (`team_id`, `owner_id`, `resolution_id`) REFERENCES `organization_identity_resolutions` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_conflict_status` CHECK ((`status` = _utf8mb4'open'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_contract_metadata`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_contract_metadata` (
  `id` tinyint NOT NULL,
  `resolver_contract_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `persistence_schema_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `canonical_version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `hash_algorithm` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `encryption_algorithm` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `envelope_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `hkdf_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `deterministic_id_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `key_fingerprints_json` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `raw_key_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `metadata_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  CONSTRAINT `chk_oi_metadata_singleton` CHECK ((`id` = 1)),
  CONSTRAINT `chk_oi_metadata_status` CHECK ((`status` = _utf8mb4'active'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_events` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resolution_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sequence_no` int NOT NULL,
  `event_type` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `detail_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `previous_event_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_oi_event_team_owner_id` (`team_id`,`owner_id`,`id`),
  UNIQUE KEY `uk_oi_event_resolution_sequence` (`team_id`,`owner_id`,`resolution_id`,`sequence_no`),
  CONSTRAINT `fk_oi_event_resolution` FOREIGN KEY (`team_id`, `owner_id`, `resolution_id`) REFERENCES `organization_identity_resolutions` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_event_sequence` CHECK ((`sequence_no` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_resolution_bindings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_resolution_bindings` (
  `resolution_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ordinal` int NOT NULL,
  `binding_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `relation_role` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`team_id`,`owner_id`,`resolution_id`,`ordinal`),
  UNIQUE KEY `uk_oi_resolution_binding_role` (`team_id`,`owner_id`,`resolution_id`,`binding_id`,`relation_role`),
  KEY `fk_oi_resolution_binding_binding` (`team_id`,`owner_id`,`binding_id`),
  CONSTRAINT `fk_oi_resolution_binding_binding` FOREIGN KEY (`team_id`, `owner_id`, `binding_id`) REFERENCES `organization_source_bindings` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_oi_resolution_binding_resolution` FOREIGN KEY (`team_id`, `owner_id`, `resolution_id`) REFERENCES `organization_identity_resolutions` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_resolution_binding_ordinal` CHECK ((`ordinal` >= 1)),
  CONSTRAINT `chk_oi_resolution_binding_role` CHECK ((`relation_role` in (_utf8mb4'reused_existing',_utf8mb4'created_new')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_resolution_identifiers`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_resolution_identifiers` (
  `resolution_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ordinal` int NOT NULL,
  `identifier_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `relation_role` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`team_id`,`owner_id`,`resolution_id`,`ordinal`),
  UNIQUE KEY `uk_oi_resolution_identifier_role` (`team_id`,`owner_id`,`resolution_id`,`identifier_id`,`relation_role`),
  KEY `fk_oi_resolution_identifier_identifier` (`team_id`,`identifier_id`),
  CONSTRAINT `fk_oi_resolution_identifier_identifier` FOREIGN KEY (`team_id`, `identifier_id`) REFERENCES `organization_accepted_identifiers` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_oi_resolution_identifier_resolution` FOREIGN KEY (`team_id`, `owner_id`, `resolution_id`) REFERENCES `organization_identity_resolutions` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_resolution_identifier_ordinal` CHECK ((`ordinal` >= 1)),
  CONSTRAINT `chk_oi_resolution_identifier_role` CHECK ((`relation_role` in (_utf8mb4'matched_existing',_utf8mb4'accepted_existing',_utf8mb4'accepted_new')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_resolutions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_resolutions` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `raw_record_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `raw_artifact_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `processing_key_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `claim_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resolver_contract_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `parser_version` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `normalizer_version` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `authority_profile_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `authority_profile_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `authority_profile_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `result` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `decision_reason_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `binding_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `conflict_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `relation_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_count` int NOT NULL,
  `event_tail_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resolution_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_oi_resolution_team_owner_id` (`team_id`,`owner_id`,`id`),
  UNIQUE KEY `uk_oi_resolution_processing` (`team_id`,`owner_id`,`processing_key_hash`),
  KEY `fk_oi_resolution_raw` (`team_id`,`owner_id`,`raw_record_id`),
  CONSTRAINT `fk_oi_resolution_raw` FOREIGN KEY (`team_id`, `owner_id`, `raw_record_id`) REFERENCES `prospect_source_raw_records` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_resolution_events` CHECK ((`event_count` >= 1)),
  CONSTRAINT `chk_oi_resolution_result` CHECK ((`result` in (_utf8mb4'new_entity',_utf8mb4'exact_match',_utf8mb4'insufficient_identity',_utf8mb4'conflict')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_identity_team_guards`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_identity_team_guards` (
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `guard_version` bigint NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`team_id`),
  CONSTRAINT `chk_oi_team_guard_version` CHECK ((`guard_version` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_memberships`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_memberships` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `membership_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `org_unit_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `relation_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_leader` tinyint(1) NOT NULL DEFAULT '0',
  `valid_from` datetime(3) DEFAULT NULL,
  `valid_until` datetime(3) DEFAULT NULL,
  `created_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_org_membership_relation` (`tenant_id`,`membership_id`,`org_unit_id`,`relation_type`),
  KEY `idx_org_membership_unit` (`tenant_id`,`org_unit_id`),
  CONSTRAINT `fk_org_membership_member` FOREIGN KEY (`tenant_id`, `membership_id`) REFERENCES `tenant_memberships` (`tenant_id`, `id`),
  CONSTRAINT `fk_org_membership_unit` FOREIGN KEY (`tenant_id`, `org_unit_id`) REFERENCES `organization_units` (`tenant_id`, `id`),
  CONSTRAINT `chk_org_membership_relation` CHECK ((`relation_type` in (_utf8mb4'primary',_utf8mb4'secondary')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_relation_facts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_relation_facts` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `target_organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `relation_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_label` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_reference` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `evidence_summary` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL,
  `verification_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `observed_at` datetime(3) NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `fact_key_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `fact_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_organization_relation_fact_key` (`team_id`,`fact_key_hash`),
  KEY `idx_organization_relation_source` (`team_id`,`source_organization_id`,`relation_type`),
  KEY `idx_organization_relation_target` (`team_id`,`target_organization_id`,`relation_type`),
  KEY `fk_organization_relation_source` (`source_organization_id`),
  KEY `fk_organization_relation_target` (`target_organization_id`),
  CONSTRAINT `fk_organization_relation_source` FOREIGN KEY (`source_organization_id`) REFERENCES `organizations` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_organization_relation_target` FOREIGN KEY (`target_organization_id`) REFERENCES `organizations` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_organization_relation_distinct` CHECK ((`source_organization_id` <> `target_organization_id`)),
  CONSTRAINT `chk_organization_relation_type` CHECK ((`relation_type` in (_utf8mb4'direct_parent',_utf8mb4'ultimate_parent',_utf8mb4'branch_of',_utf8mb4'brand_of',_utf8mb4'affiliate'))),
  CONSTRAINT `chk_organization_relation_verification` CHECK ((`verification_status` in (_utf8mb4'reported',_utf8mb4'verified')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_source_bindings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_source_bindings` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resolution_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `raw_record_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `binding_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_oi_binding_team_owner_id` (`team_id`,`owner_id`,`id`),
  UNIQUE KEY `uk_oi_binding_active_raw` (`team_id`,`owner_id`,`raw_record_id`,`status`),
  KEY `fk_oi_binding_organization` (`team_id`,`organization_id`),
  KEY `fk_oi_binding_resolution` (`team_id`,`owner_id`,`resolution_id`),
  CONSTRAINT `fk_oi_binding_organization` FOREIGN KEY (`team_id`, `organization_id`) REFERENCES `organizations` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_oi_binding_raw` FOREIGN KEY (`team_id`, `owner_id`, `raw_record_id`) REFERENCES `prospect_source_raw_records` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_oi_binding_resolution` FOREIGN KEY (`team_id`, `owner_id`, `resolution_id`) REFERENCES `organization_identity_resolutions` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_oi_binding_status` CHECK ((`status` = _utf8mb4'active'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organization_units`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organization_units` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `parent_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `unit_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `path` varchar(900) COLLATE utf8mb4_unicode_ci NOT NULL,
  `depth` int NOT NULL DEFAULT '0',
  `sort_order` int NOT NULL DEFAULT '0',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `version_no` bigint NOT NULL DEFAULT '1',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_organization_unit_code` (`tenant_id`,`code`),
  UNIQUE KEY `uk_organization_unit_scope` (`tenant_id`,`id`),
  KEY `idx_organization_unit_path` (`tenant_id`,`path`(255)),
  CONSTRAINT `fk_organization_unit_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `chk_organization_unit_depth` CHECK ((`depth` between 0 and 8)),
  CONSTRAINT `chk_organization_unit_status` CHECK ((`status` in (_utf8mb4'active',_utf8mb4'disabled')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `organizations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `organizations` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `legal_name_encrypted` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `normalized_name_encrypted` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_oi_organization_team_id` (`team_id`,`id`),
  CONSTRAINT `chk_oi_organization_scope` CHECK (((`scope_type` = _utf8mb4'team') and (`scope_id` = `team_id`))),
  CONSTRAINT `chk_oi_organization_status` CHECK ((`status` = _utf8mb4'active'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `outbound_email_logs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `outbound_email_logs` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `message_id` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `recipient` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `subject` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `sequence_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `execution_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `sent_at` datetime(3) NOT NULL,
  `open_count` int DEFAULT '0',
  `click_count` int DEFAULT '0',
  `first_opened_at` datetime(3) DEFAULT NULL,
  `last_opened_at` datetime(3) DEFAULT NULL,
  `last_clicked_at` datetime(3) DEFAULT NULL,
  `last_clicked_url` varchar(1000) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `replied_at` datetime(3) DEFAULT NULL,
  `bounced_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `request_id` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `payload_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `dispatch_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'sent',
  `dispatch_error` varchar(1000) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `sender_email` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_outbound_email_message` (`message_id`),
  KEY `idx_outbound_email_owner` (`team_id`,`owner_id`,`sent_at`),
  KEY `idx_outbound_email_entity` (`entity_type`,`entity_id`),
  KEY `idx_outbound_email_request` (`owner_id`,`request_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `outreach_sequences`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `outreach_sequences` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `mission_run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `approval_step_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `recipient` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `channel` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `account_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `sequence_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `current_step` int NOT NULL DEFAULT '0',
  `max_sends` int NOT NULL,
  `steps_json` json NOT NULL,
  `approved_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `approved_at` datetime(3) NOT NULL,
  `next_execution_at` datetime(3) DEFAULT NULL,
  `last_sent_at` datetime(3) DEFAULT NULL,
  `stop_reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_outreach_sequence_approval` (`owner_id`,`approval_step_id`),
  KEY `idx_outreach_sequence_due` (`sequence_status`,`next_execution_at`),
  KEY `idx_outreach_sequence_owner` (`owner_id`,`created_at`),
  KEY `idx_outreach_sequence_team` (`team_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `packaging_plans`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `packaging_plans` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `plan_code` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'general',
  `product_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `product_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `product_model` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `summary` varchar(300) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `remark` text COLLATE utf8mb4_unicode_ci,
  `items_json` json DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_packaging_plans_code` (`team_id`,`plan_code`),
  KEY `idx_packaging_plans_team` (`team_id`,`updated_at`),
  KEY `idx_packaging_plans_product` (`team_id`,`product_id`),
  KEY `idx_packaging_plans_name` (`team_id`,`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `peers`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `peers` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `company` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `country` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `industry` text COLLATE utf8mb4_unicode_ci,
  `relations` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `contact` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `phone` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `email` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `wechat` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `website` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `remark` text COLLATE utf8mb4_unicode_ci,
  `source` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `pool_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'private',
  `shared_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `shared_at` datetime(3) DEFAULT NULL,
  `share_reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `shared_from_team_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `adopted_from_peer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  PRIMARY KEY (`id`),
  KEY `idx_peers_owner` (`owner_id`),
  KEY `idx_peers_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `permissions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `permissions` (
  `code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `domain_name` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'tenant',
  `module_name` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resource_name` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `action_name` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `risk_level` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_modes_json` json NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `introduced_version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`code`),
  CONSTRAINT `chk_permissions_risk` CHECK ((`risk_level` in (_utf8mb4'normal',_utf8mb4'sensitive',_utf8mb4'high',_utf8mb4'critical')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `plan_tasks`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `plan_tasks` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `phase` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `category` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `priority` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'normal',
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'planned',
  `due_at` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `target` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `completion_result` text COLLATE utf8mb4_unicode_ci,
  `completed_at` datetime DEFAULT NULL,
  `cancellation_reason` text COLLATE utf8mb4_unicode_ci,
  `cancelled_at` datetime DEFAULT NULL,
  `rescheduled_from` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `rescheduled_at` datetime DEFAULT NULL,
  `reschedule_reason` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_plan_tasks_owner` (`owner_id`),
  KEY `idx_plan_tasks_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `plan_templates`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `plan_templates` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `section_name` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `summary` text COLLATE utf8mb4_unicode_ci,
  `output_text` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `badge` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `badge_tone` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `phase` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `category` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `priority` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'normal',
  `target` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `sort_order` int DEFAULT '0',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_plan_templates_owner` (`owner_id`),
  KEY `idx_plan_templates_section` (`section_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `platform_audit_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `platform_audit_events` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_operator_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `action_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `target_type` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,
  `target_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `result_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `request_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `ip_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `summary_json` json DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_platform_audit_created` (`created_at`,`id`),
  KEY `idx_platform_audit_tenant` (`tenant_id`,`created_at`),
  KEY `fk_platform_audit_operator` (`actor_operator_id`),
  CONSTRAINT `fk_platform_audit_operator` FOREIGN KEY (`actor_operator_id`) REFERENCES `platform_operators` (`id`),
  CONSTRAINT `fk_platform_audit_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `chk_platform_audit_status` CHECK ((`result_status` in (_utf8mb4'success',_utf8mb4'rejected',_utf8mb4'failed')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `platform_mfa_challenges`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `platform_mfa_challenges` (
  `id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `operator_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `expires_at` datetime(3) NOT NULL,
  `used` tinyint(1) NOT NULL DEFAULT '0',
  `failed_attempts` int NOT NULL DEFAULT '0',
  `used_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_platform_mfa_challenge_operator` (`operator_id`,`expires_at`),
  CONSTRAINT `fk_platform_mfa_challenge_operator` FOREIGN KEY (`operator_id`) REFERENCES `platform_operators` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `platform_mfa_recovery_codes`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `platform_mfa_recovery_codes` (
  `id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `operator_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `used_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_platform_mfa_recovery_code` (`operator_id`,`code_hash`),
  CONSTRAINT `fk_platform_mfa_recovery_operator` FOREIGN KEY (`operator_id`) REFERENCES `platform_operators` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `platform_operator_mfa`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `platform_operator_mfa` (
  `operator_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `secret_encrypted` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `enabled` tinyint(1) NOT NULL DEFAULT '0',
  `last_used_step` bigint DEFAULT NULL,
  `failed_attempts` int NOT NULL DEFAULT '0',
  `locked_until` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`operator_id`),
  CONSTRAINT `fk_platform_mfa_operator` FOREIGN KEY (`operator_id`) REFERENCES `platform_operators` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `platform_operator_role_assignments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `platform_operator_role_assignments` (
  `operator_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `role_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `granted_at` datetime(3) NOT NULL,
  PRIMARY KEY (`operator_id`,`role_id`),
  KEY `fk_platform_operator_role_role` (`role_id`),
  CONSTRAINT `fk_platform_operator_role_operator` FOREIGN KEY (`operator_id`) REFERENCES `platform_operators` (`id`),
  CONSTRAINT `fk_platform_operator_role_role` FOREIGN KEY (`role_id`) REFERENCES `platform_roles` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `platform_operators`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `platform_operators` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `user_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `mfa_required` tinyint(1) NOT NULL DEFAULT '1',
  `auth_version` bigint NOT NULL DEFAULT '1',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `user_id` (`user_id`),
  CONSTRAINT `fk_platform_operator_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`),
  CONSTRAINT `chk_platform_operator_status` CHECK ((`status` in (_utf8mb4'active',_utf8mb4'suspended',_utf8mb4'disabled')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `platform_role_permissions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `platform_role_permissions` (
  `role_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `permission_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`role_id`,`permission_code`),
  CONSTRAINT `fk_platform_role_permission_role` FOREIGN KEY (`role_id`) REFERENCES `platform_roles` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `platform_roles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `platform_roles` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `is_protected` tinyint(1) NOT NULL DEFAULT '1',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `code` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `problems`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `problems` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `category` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `severity` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `related_customer` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `root_cause` text COLLATE utf8mb4_unicode_ci,
  `solution` text COLLATE utf8mb4_unicode_ci,
  `next_action` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `due_at` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `resolved_at` datetime DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_problems_owner` (`owner_id`),
  KEY `idx_problems_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `procurement_signals`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `procurement_signals` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prospect_candidate_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_prospect_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_touchpoint_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `evidence_types_json` json DEFAULT NULL,
  `evidence_summary` text COLLATE utf8mb4_unicode_ci,
  `product` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `specification` text COLLATE utf8mb4_unicode_ci,
  `quantity` int DEFAULT '0',
  `quantity_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'unknown',
  `target_price` decimal(14,2) DEFAULT '0.00',
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT 'USD',
  `price_basis` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `delivery_requirement` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `certification_requirement` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `purchase_timeline` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `project_name` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `buyer_role` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `next_action` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `confidence` int DEFAULT '0',
  `signal_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `observed_at` datetime NOT NULL,
  `valid_until` datetime NOT NULL,
  `dismissed_reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime NOT NULL,
  `updated_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_procurement_signal_touchpoint` (`team_id`,`owner_id`,`prospect_candidate_id`,`source_touchpoint_id`),
  KEY `idx_procurement_signals_candidate` (`team_id`,`owner_id`,`prospect_candidate_id`,`observed_at`),
  KEY `idx_procurement_signals_lead` (`lead_id`),
  KEY `idx_procurement_signals_customer` (`customer_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `product_certificates`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `product_certificates` (
  `id` varchar(64) NOT NULL,
  `product_id` varchar(64) NOT NULL,
  `name` varchar(200) NOT NULL,
  `cert_type` varchar(40) NOT NULL DEFAULT '',
  `cert_no` varchar(120) NOT NULL DEFAULT '',
  `issuer` varchar(200) NOT NULL DEFAULT '',
  `issued_at` varchar(20) NOT NULL DEFAULT '',
  `expires_at` varchar(20) NOT NULL DEFAULT '',
  `file_id` varchar(64) NOT NULL DEFAULT '',
  `note` varchar(1000) NOT NULL DEFAULT '',
  `created_by` varchar(64) NOT NULL DEFAULT '',
  `team_id` varchar(64) NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_product_certificates_product` (`product_id`),
  KEY `idx_product_certificates_file` (`file_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `products`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `products` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name_zh` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `name_en` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `model` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `category` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `unit` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pcs',
  `price` decimal(18,4) NOT NULL DEFAULT '0.0000',
  `currency` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'USD',
  `hs_code` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `description_zh` text COLLATE utf8mb4_unicode_ci,
  `description_en` text COLLATE utf8mb4_unicode_ci,
  `tags` json DEFAULT NULL,
  `image_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `sku` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `material` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `color` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `size_spec` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `net_weight` decimal(12,3) DEFAULT NULL,
  `pack_weight` decimal(12,3) DEFAULT NULL,
  `pack_length` decimal(10,2) DEFAULT NULL,
  `pack_width` decimal(10,2) DEFAULT NULL,
  `pack_height` decimal(10,2) DEFAULT NULL,
  `units_per_carton` int DEFAULT NULL,
  `has_battery` tinyint(1) NOT NULL DEFAULT '0',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_products_owner` (`owner_id`),
  KEY `idx_products_category` (`category`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_campaign_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_campaign_events` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `to_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `from_owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `to_owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `from_version` int NOT NULL DEFAULT '0',
  `to_version` int NOT NULL DEFAULT '0',
  `revision_no` int NOT NULL,
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_prospect_campaign_event_time` (`team_id`,`campaign_id`,`created_at`),
  CONSTRAINT `fk_prospect_campaign_event_campaign` FOREIGN KEY (`team_id`, `campaign_id`) REFERENCES `prospect_campaigns` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_campaign_event_revision` CHECK ((`revision_no` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_campaign_versions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_campaign_versions` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version_no` int NOT NULL,
  `snapshot_json` json NOT NULL,
  `content_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `change_summary` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_campaign_version` (`team_id`,`campaign_id`,`version_no`),
  KEY `idx_prospect_campaign_version_time` (`team_id`,`campaign_id`,`created_at`),
  CONSTRAINT `fk_prospect_campaign_version_campaign` FOREIGN KEY (`team_id`, `campaign_id`) REFERENCES `prospect_campaigns` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_campaign_version_no` CHECK ((`version_no` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_campaigns`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_campaigns` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `current_version` int NOT NULL,
  `revision_no` int NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `archived_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_campaign_team_id` (`team_id`,`id`),
  KEY `idx_prospect_campaign_owner_status` (`team_id`,`owner_id`,`status`),
  KEY `idx_prospect_campaign_updated` (`team_id`,`updated_at`),
  CONSTRAINT `chk_prospect_campaign_status` CHECK ((`status` in (_utf8mb4'draft',_utf8mb4'active',_utf8mb4'paused',_utf8mb4'completed',_utf8mb4'archived'))),
  CONSTRAINT `chk_prospect_campaign_versions` CHECK (((`current_version` >= 1) and (`revision_no` >= 1)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_candidate_processing`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_candidate_processing` (
  `hit_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ledger_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `processing_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `failure_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `candidate_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `source_record_id` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `source_company` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `source_country` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `source_domain` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `processed_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`hit_id`),
  UNIQUE KEY `uk_pcp_team_owner_hit` (`team_id`,`owner_id`,`hit_id`),
  KEY `idx_pcp_scope_status` (`team_id`,`owner_id`,`processing_status`,`processed_at`),
  CONSTRAINT `fk_pcp_raw_hit` FOREIGN KEY (`team_id`, `owner_id`, `hit_id`) REFERENCES `prospect_source_raw_hits` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_pcp_status` CHECK ((`processing_status` in (_utf8mb4'completed',_utf8mb4'rejected')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_coverage_contract_metadata`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_coverage_contract_metadata` (
  `id` tinyint NOT NULL,
  `contract_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `persistence_schema_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `canonical_version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `hash_algorithm` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `hkdf_version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `key_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `metadata_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  CONSTRAINT `chk_pc_metadata_singleton` CHECK ((`id` = 1)),
  CONSTRAINT `chk_pc_metadata_status` CHECK ((`status` = _utf8mb4'active'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_coverage_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_coverage_events` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prospect_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resolution_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `raw_record_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `source_hit_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `strategy_id` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `sequence_no` bigint NOT NULL,
  `event_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `disposition_action` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `classification` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `queue_action` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reason_code` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `processing_key_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `new_evidence_key_hashes_json` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `new_source_key_hashes_json` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `evidence_snapshot_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_snapshot_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `previous_event_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_pc_event_team_id` (`team_id`,`id`),
  UNIQUE KEY `uk_pc_event_processing` (`team_id`,`processing_key_hash`),
  UNIQUE KEY `uk_pc_event_prospect_sequence` (`team_id`,`prospect_id`,`sequence_no`),
  KEY `fk_pc_event_organization` (`team_id`,`organization_id`),
  KEY `fk_pc_event_resolution` (`team_id`,`owner_id`,`resolution_id`),
  KEY `fk_pc_event_raw` (`team_id`,`owner_id`,`raw_record_id`),
  KEY `fk_pc_event_hit` (`team_id`,`owner_id`,`source_hit_id`),
  CONSTRAINT `fk_pc_event_hit` FOREIGN KEY (`team_id`, `owner_id`, `source_hit_id`) REFERENCES `prospect_source_raw_hits` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_pc_event_organization` FOREIGN KEY (`team_id`, `organization_id`) REFERENCES `organizations` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_pc_event_prospect` FOREIGN KEY (`team_id`, `prospect_id`) REFERENCES `tenant_prospects` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_pc_event_raw` FOREIGN KEY (`team_id`, `owner_id`, `raw_record_id`) REFERENCES `prospect_source_raw_records` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_pc_event_resolution` FOREIGN KEY (`team_id`, `owner_id`, `resolution_id`) REFERENCES `organization_identity_resolutions` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_pc_event_queue_action` CHECK ((`queue_action` in (_utf8mb4'enqueue',_utf8mb4'suppress',_utf8mb4'none'))),
  CONSTRAINT `chk_pc_event_sequence` CHECK ((`sequence_no` >= 1)),
  CONSTRAINT `chk_pc_event_type` CHECK ((`event_type` in (_utf8mb4'coverage_classified',_utf8mb4'disposition_changed')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_coverage_team_guards`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_coverage_team_guards` (
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `guard_version` bigint NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`team_id`),
  CONSTRAINT `chk_pc_guard_version` CHECK ((`guard_version` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_execution_attempts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_execution_attempts` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `lease_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `checkpoint_no` int NOT NULL,
  `checkpoint_call_no` int NOT NULL,
  `provider_attempt_no` int NOT NULL,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `response_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `error_code` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `error_message` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `retryable` tinyint(1) NOT NULL DEFAULT '0',
  `retry_after_at` datetime(3) DEFAULT NULL,
  `usage_json` json DEFAULT NULL,
  `cost_kind` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `cost_amount` decimal(18,6) DEFAULT NULL,
  `currency` varchar(3) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `started_at` datetime(3) DEFAULT NULL,
  `finished_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `version_no` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_execution_attempt_lease` (`team_id`,`lease_id`),
  UNIQUE KEY `uk_prospect_execution_attempt_id` (`team_id`,`id`),
  KEY `fk_prospect_execution_attempt_shard` (`team_id`,`run_id`,`shard_id`),
  KEY `fk_prospect_execution_attempt_job` (`team_id`,`owner_id`,`job_id`),
  CONSTRAINT `fk_prospect_execution_attempt_job` FOREIGN KEY (`team_id`, `owner_id`, `job_id`) REFERENCES `agent_jobs` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_execution_attempt_lease` FOREIGN KEY (`team_id`, `lease_id`) REFERENCES `prospect_execution_leases` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_execution_attempt_shard` FOREIGN KEY (`team_id`, `run_id`, `shard_id`) REFERENCES `prospect_run_shards` (`team_id`, `run_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_execution_attempt_cost` CHECK (((`cost_kind` in (_utf8mb4'actual',_utf8mb4'estimated',_utf8mb4'unknown')) and ((`cost_amount` is null) or (`cost_amount` >= 0)))),
  CONSTRAINT `chk_prospect_execution_attempt_counts` CHECK (((`checkpoint_no` >= 1) and (`checkpoint_call_no` between 0 and 3) and (`provider_attempt_no` >= 0) and (`version_no` >= 1))),
  CONSTRAINT `chk_prospect_execution_attempt_status` CHECK ((`status` in (_utf8mb4'claimed',_utf8mb4'request_started',_utf8mb4'succeeded',_utf8mb4'failed',_utf8mb4'request_outcome_unknown',_utf8mb4'cancelled_late')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_execution_checkpoints`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_execution_checkpoints` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_epoch` bigint NOT NULL,
  `checkpoint_no` int NOT NULL,
  `encrypted_cursor` mediumtext COLLATE utf8mb4_unicode_ci,
  `cursor_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `page_sequence` int NOT NULL DEFAULT '0',
  `total_call_count` int NOT NULL DEFAULT '0',
  `checkpoint_call_count` int NOT NULL DEFAULT '0',
  `accepted_count` int NOT NULL DEFAULT '0',
  `raw_count` int NOT NULL DEFAULT '0',
  `invalid_count` int NOT NULL DEFAULT '0',
  `duplicate_count` int NOT NULL DEFAULT '0',
  `retry_after_at` datetime(3) DEFAULT NULL,
  `last_error_code` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_error_message` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `partial` tinyint(1) NOT NULL DEFAULT '0',
  `completion_reason` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `version_no` bigint NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_execution_checkpoint_shard` (`team_id`,`run_id`,`shard_id`),
  UNIQUE KEY `uk_prospect_execution_checkpoint_id` (`team_id`,`id`),
  KEY `fk_prospect_execution_checkpoint_job` (`team_id`,`owner_id`,`job_id`),
  CONSTRAINT `fk_prospect_execution_checkpoint_job` FOREIGN KEY (`team_id`, `owner_id`, `job_id`) REFERENCES `agent_jobs` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_execution_checkpoint_shard` FOREIGN KEY (`team_id`, `run_id`, `shard_id`) REFERENCES `prospect_run_shards` (`team_id`, `run_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_execution_checkpoint_counts` CHECK (((`run_epoch` >= 1) and (`checkpoint_no` >= 1) and (`page_sequence` >= 0) and (`total_call_count` >= 0) and (`checkpoint_call_count` between 0 and 3) and (`accepted_count` >= 0) and (`raw_count` >= 0) and (`invalid_count` >= 0) and (`duplicate_count` >= 0) and (`version_no` >= 1)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_execution_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_execution_events` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `event_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `kernel_epoch` bigint NOT NULL,
  `run_epoch` bigint NOT NULL,
  `fence_token` bigint NOT NULL,
  `detail_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_prospect_execution_event_run` (`team_id`,`run_id`,`created_at`,`id`),
  CONSTRAINT `fk_prospect_execution_event_run` FOREIGN KEY (`team_id`, `run_id`) REFERENCES `prospect_search_runs` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_execution_event_numbers` CHECK (((`kernel_epoch` >= 1) and (`run_epoch` >= 1) and (`fence_token` >= 0)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_execution_leases`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_execution_leases` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `kernel_epoch` bigint NOT NULL,
  `run_epoch` bigint NOT NULL,
  `fence_token` bigint NOT NULL,
  `claim_token_hmac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `worker_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `claimed_at` datetime(3) NOT NULL,
  `heartbeat_at` datetime(3) NOT NULL,
  `expires_at` datetime(3) NOT NULL,
  `deadline_at` datetime(3) NOT NULL,
  `request_started_at` datetime(3) DEFAULT NULL,
  `released_at` datetime(3) DEFAULT NULL,
  `release_reason` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `version_no` bigint NOT NULL,
  `active_job_id` varchar(80) COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS ((case when (`status` = _utf8mb4'active') then `job_id` else NULL end)) STORED,
  `active_run_id` varchar(80) COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS ((case when (`status` = _utf8mb4'active') then `run_id` else NULL end)) STORED,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_execution_lease_id` (`team_id`,`id`),
  UNIQUE KEY `uk_prospect_execution_fence` (`team_id`,`job_id`,`fence_token`),
  UNIQUE KEY `uk_prospect_execution_active_job` (`team_id`,`active_job_id`),
  UNIQUE KEY `uk_prospect_execution_active_run` (`team_id`,`active_run_id`),
  KEY `fk_prospect_execution_lease_shard` (`team_id`,`run_id`,`shard_id`),
  KEY `fk_prospect_execution_lease_job` (`team_id`,`owner_id`,`job_id`),
  CONSTRAINT `fk_prospect_execution_lease_job` FOREIGN KEY (`team_id`, `owner_id`, `job_id`) REFERENCES `agent_jobs` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_execution_lease_shard` FOREIGN KEY (`team_id`, `run_id`, `shard_id`) REFERENCES `prospect_run_shards` (`team_id`, `run_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_execution_lease_fence` CHECK (((`kernel_epoch` >= 1) and (`run_epoch` >= 1) and (`fence_token` >= 1) and (`version_no` >= 1))),
  CONSTRAINT `chk_prospect_execution_lease_status` CHECK ((`status` in (_utf8mb4'active',_utf8mb4'released',_utf8mb4'expired')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_execution_pages`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_execution_pages` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `attempt_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `checkpoint_no` int NOT NULL,
  `page_sequence` int NOT NULL,
  `payload_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `accepted_count` int NOT NULL,
  `raw_count` int NOT NULL,
  `invalid_count` int NOT NULL,
  `duplicate_count` int NOT NULL,
  `partial` tinyint(1) NOT NULL DEFAULT '0',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_execution_page_sequence` (`team_id`,`run_id`,`shard_id`,`page_sequence`),
  UNIQUE KEY `uk_prospect_execution_page_id` (`team_id`,`id`),
  KEY `fk_prospect_execution_page_attempt` (`team_id`,`attempt_id`),
  CONSTRAINT `fk_prospect_execution_page_attempt` FOREIGN KEY (`team_id`, `attempt_id`) REFERENCES `prospect_execution_attempts` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_execution_page_shard` FOREIGN KEY (`team_id`, `run_id`, `shard_id`) REFERENCES `prospect_run_shards` (`team_id`, `run_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_execution_page_counts` CHECK (((`checkpoint_no` >= 1) and (`page_sequence` >= 1) and (`accepted_count` >= 0) and (`raw_count` >= 0) and (`invalid_count` >= 0) and (`duplicate_count` >= 0)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_execution_throttles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_execution_throttles` (
  `id` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `available_at` datetime(3) NOT NULL,
  `version_no` bigint NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_execution_throttle_scope` (`team_id`,`provider_code`,`connection_id`),
  CONSTRAINT `chk_prospect_execution_throttle_version` CHECK ((`version_no` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_outreach_batches`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_outreach_batches` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `batch_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `policy_json` json NOT NULL,
  `items_json` json NOT NULL,
  `counts_total` int NOT NULL DEFAULT '0',
  `counts_frozen` int NOT NULL DEFAULT '0',
  `counts_skipped` int NOT NULL DEFAULT '0',
  `frozen_payload_json` json DEFAULT NULL,
  `frozen_hash` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `approved_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `approved_at` datetime(3) DEFAULT NULL,
  `pause_reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `next_send_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_prospect_outreach_batch_status` (`batch_status`,`next_send_at`),
  KEY `idx_prospect_outreach_batch_owner` (`owner_id`,`created_at`),
  KEY `idx_prospect_outreach_batch_team` (`team_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_outreach_plans`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_outreach_plans` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `plan_name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `plan_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `target_json` json NOT NULL,
  `policy_json` json NOT NULL,
  `items_json` json NOT NULL,
  `pause_reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `next_run_at` datetime(3) DEFAULT NULL,
  `last_run_at` datetime(3) DEFAULT NULL,
  `last_message` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_prospect_outreach_plan_status` (`plan_status`,`next_run_at`),
  KEY `idx_prospect_outreach_plan_owner` (`owner_id`,`created_at`),
  KEY `idx_prospect_outreach_plan_team` (`team_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_provider_request_accounting_evidence`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_provider_request_accounting_evidence` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ledger_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sequence_no` int NOT NULL,
  `provenance` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `usage_json` json DEFAULT NULL,
  `cost_amount` decimal(18,6) DEFAULT NULL,
  `currency` varchar(3) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `evidence_ref` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `evidence_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `estimation_method_version` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_provider_request_accounting_sequence` (`team_id`,`ledger_id`,`sequence_no`),
  CONSTRAINT `fk_provider_request_accounting_ledger` FOREIGN KEY (`team_id`, `ledger_id`) REFERENCES `prospect_provider_request_ledgers` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_provider_request_accounting_provenance` CHECK ((`provenance` in (_utf8mb4'unknown',_utf8mb4'estimated',_utf8mb4'provider_reported',_utf8mb4'portal_export',_utf8mb4'invoice_confirmed'))),
  CONSTRAINT `chk_provider_request_accounting_values` CHECK (((`sequence_no` >= 1) and ((`cost_amount` is null) or (`cost_amount` >= 0))))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_provider_request_attempt_bindings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_provider_request_attempt_bindings` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ledger_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `attempt_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `binding_no` int NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_provider_request_binding_ledger_attempt` (`team_id`,`ledger_id`,`attempt_id`),
  UNIQUE KEY `uk_provider_request_binding_no` (`team_id`,`ledger_id`,`binding_no`),
  KEY `fk_provider_request_binding_attempt` (`team_id`,`attempt_id`),
  CONSTRAINT `fk_provider_request_binding_attempt` FOREIGN KEY (`team_id`, `attempt_id`) REFERENCES `prospect_execution_attempts` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_provider_request_binding_ledger` FOREIGN KEY (`team_id`, `ledger_id`) REFERENCES `prospect_provider_request_ledgers` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_provider_request_binding_no` CHECK ((`binding_no` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_provider_request_dispatches`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_provider_request_dispatches` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ledger_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `attempt_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `dispatch_no` int NOT NULL,
  `operation` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `idempotency_key` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `replayed` tinyint(1) NOT NULL DEFAULT '0',
  `provider_executed` tinyint(1) NOT NULL DEFAULT '0',
  `external_request_id` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `response_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `error_code` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `started_at` datetime(3) NOT NULL,
  `confirmed_at` datetime(3) DEFAULT NULL,
  `finished_at` datetime(3) DEFAULT NULL,
  `version_no` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_provider_request_dispatch_id` (`team_id`,`id`),
  UNIQUE KEY `uk_provider_request_dispatch_no` (`team_id`,`ledger_id`,`dispatch_no`),
  KEY `fk_provider_request_dispatch_attempt` (`team_id`,`attempt_id`),
  CONSTRAINT `fk_provider_request_dispatch_attempt` FOREIGN KEY (`team_id`, `attempt_id`) REFERENCES `prospect_execution_attempts` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_provider_request_dispatch_ledger` FOREIGN KEY (`team_id`, `ledger_id`) REFERENCES `prospect_provider_request_ledgers` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_provider_request_dispatch_numbers` CHECK (((`dispatch_no` >= 1) and (`version_no` >= 1))),
  CONSTRAINT `chk_provider_request_dispatch_operation` CHECK ((`operation` in (_utf8mb4'dispatch',_utf8mb4'query_by_idempotency_key',_utf8mb4'query_by_external_request_id'))),
  CONSTRAINT `chk_provider_request_dispatch_status` CHECK ((`status` in (_utf8mb4'started',_utf8mb4'confirmed',_utf8mb4'response_received',_utf8mb4'outcome_unknown',_utf8mb4'rejected')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_provider_request_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_provider_request_events` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ledger_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `dispatch_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `attempt_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sequence_no` int NOT NULL,
  `event_type` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_status` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `to_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `detail_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_provider_request_event_sequence` (`team_id`,`ledger_id`,`sequence_no`),
  KEY `fk_provider_request_event_dispatch` (`team_id`,`dispatch_id`),
  KEY `fk_provider_request_event_attempt` (`team_id`,`attempt_id`),
  CONSTRAINT `fk_provider_request_event_attempt` FOREIGN KEY (`team_id`, `attempt_id`) REFERENCES `prospect_execution_attempts` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_provider_request_event_dispatch` FOREIGN KEY (`team_id`, `dispatch_id`) REFERENCES `prospect_provider_request_dispatches` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_provider_request_event_ledger` FOREIGN KEY (`team_id`, `ledger_id`) REFERENCES `prospect_provider_request_ledgers` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_provider_request_event_status` CHECK (((`event_type` in (_utf8mb4'prepared',_utf8mb4'dispatch_started',_utf8mb4'dispatch_confirmed',_utf8mb4'response_received',_utf8mb4'outcome_unknown',_utf8mb4'settled',_utf8mb4'cancelled_late')) and (`to_status` = `event_type`) and (`sequence_no` >= 1)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_provider_request_ledgers`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_provider_request_ledgers` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `origin_attempt_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `checkpoint_no` int NOT NULL,
  `logical_request_no` int NOT NULL,
  `provider_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_revision` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_config_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `endpoint_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `adapter_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `contract_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_schema_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `idempotency_key` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `encrypted_request_envelope` mediumtext COLLATE utf8mb4_unicode_ci,
  `request_evidence_ref` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `external_request_id` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `dispatch_confirmation_ref` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `encrypted_response_envelope` mediumtext COLLATE utf8mb4_unicode_ci,
  `response_evidence_ref` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `response_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `raw_response_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `normalized_result_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `response_accounting_evidence_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `http_status` int DEFAULT NULL,
  `provider_outcome_code` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `settlement_kind` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `settlement_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `unknown_reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `error_code` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `kernel_epoch_at_prepare` bigint NOT NULL,
  `run_epoch_at_prepare` bigint NOT NULL,
  `fence_token_at_prepare` bigint NOT NULL,
  `lease_id_at_prepare` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prepared_at` datetime(3) NOT NULL,
  `dispatch_started_at` datetime(3) DEFAULT NULL,
  `dispatch_confirmed_at` datetime(3) DEFAULT NULL,
  `response_received_at` datetime(3) DEFAULT NULL,
  `unknown_at` datetime(3) DEFAULT NULL,
  `settled_at` datetime(3) DEFAULT NULL,
  `cancelled_late_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) NOT NULL,
  `version_no` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_provider_request_ledger_id` (`team_id`,`id`),
  UNIQUE KEY `uk_provider_request_ledger_key` (`team_id`,`owner_id`,`connection_id`,`endpoint_code`,`idempotency_key`),
  UNIQUE KEY `uk_provider_request_ledger_logical` (`team_id`,`run_id`,`shard_id`,`checkpoint_no`,`logical_request_no`),
  UNIQUE KEY `uk_provider_request_ledger_external` (`team_id`,`provider_code`,`connection_id`,`endpoint_code`,`external_request_id`),
  KEY `fk_provider_request_ledger_job` (`team_id`,`owner_id`,`job_id`),
  KEY `fk_provider_request_ledger_origin_attempt` (`team_id`,`origin_attempt_id`),
  KEY `fk_provider_request_ledger_prepare_lease` (`team_id`,`lease_id_at_prepare`),
  CONSTRAINT `fk_provider_request_ledger_job` FOREIGN KEY (`team_id`, `owner_id`, `job_id`) REFERENCES `agent_jobs` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_provider_request_ledger_origin_attempt` FOREIGN KEY (`team_id`, `origin_attempt_id`) REFERENCES `prospect_execution_attempts` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_provider_request_ledger_prepare_lease` FOREIGN KEY (`team_id`, `lease_id_at_prepare`) REFERENCES `prospect_execution_leases` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_provider_request_ledger_shard` FOREIGN KEY (`team_id`, `run_id`, `shard_id`) REFERENCES `prospect_run_shards` (`team_id`, `run_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_provider_request_ledger_numbers` CHECK (((`checkpoint_no` >= 1) and (`logical_request_no` >= 1) and (`kernel_epoch_at_prepare` >= 1) and (`run_epoch_at_prepare` >= 1) and (`fence_token_at_prepare` >= 1) and (`version_no` >= 1) and ((`http_status` is null) or (`http_status` between 100 and 599)))),
  CONSTRAINT `chk_provider_request_ledger_status` CHECK ((`status` in (_utf8mb4'prepared',_utf8mb4'dispatch_started',_utf8mb4'dispatch_confirmed',_utf8mb4'response_received',_utf8mb4'outcome_unknown',_utf8mb4'settled',_utf8mb4'cancelled_late')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_qualification_contract_metadata`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_qualification_contract_metadata` (
  `id` tinyint NOT NULL,
  `contract_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `persistence_schema_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `key_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `metadata_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  CONSTRAINT `chk_pq_metadata_singleton` CHECK ((`id` = 1)),
  CONSTRAINT `chk_pq_metadata_status` CHECK ((`status` = _utf8mb4'active'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_qualification_facts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_qualification_facts` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prospect_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `record_type` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,
  `visibility_scope` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `idempotency_key_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `record_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `encrypted_payload` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `payload_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_pq_fact_team_id` (`team_id`,`id`),
  UNIQUE KEY `uk_pq_fact_idempotency` (`team_id`,`owner_id`,`record_type`,`idempotency_key_hash`),
  KEY `idx_pq_fact_owner_prospect` (`team_id`,`owner_id`,`prospect_id`,`record_type`,`created_at`),
  KEY `idx_pq_fact_organization` (`team_id`,`organization_id`,`record_type`,`created_at`),
  CONSTRAINT `chk_pq_fact_visibility` CHECK ((`visibility_scope` in (_utf8mb4'team',_utf8mb4'owner')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_qualification_team_guards`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_qualification_team_guards` (
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `guard_version` bigint NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`team_id`),
  CONSTRAINT `chk_pq_guard_version` CHECK ((`guard_version` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_run_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_run_events` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sequence_no` int NOT NULL,
  `event_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `to_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_revision` int NOT NULL,
  `to_revision` int NOT NULL,
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_run_event_sequence` (`team_id`,`run_id`,`sequence_no`),
  KEY `idx_prospect_run_event_time` (`team_id`,`run_id`,`created_at`,`id`),
  CONSTRAINT `fk_prospect_run_event_run` FOREIGN KEY (`team_id`, `run_id`) REFERENCES `prospect_search_runs` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_run_event_revision` CHECK (((`sequence_no` >= 1) and (`from_revision` >= 0) and (`to_revision` = (`from_revision` + 1)))),
  CONSTRAINT `chk_prospect_run_event_type` CHECK ((`event_type` in (_utf8mb4'created',_utf8mb4'started',_utf8mb4'pause_requested',_utf8mb4'paused',_utf8mb4'resumed',_utf8mb4'cancel_requested',_utf8mb4'cancelled',_utf8mb4'completed',_utf8mb4'failed')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_run_feed_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_run_feed_events` (
  `offset_no` bigint unsigned NOT NULL AUTO_INCREMENT,
  `event_key` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `stage` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_type` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `entity_id` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_status` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `progress` smallint DEFAULT NULL,
  `metrics_json` json NOT NULL,
  `failure_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `retryable` tinyint(1) NOT NULL DEFAULT '0',
  `message` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `occurred_at` datetime(3) NOT NULL,
  PRIMARY KEY (`offset_no`),
  UNIQUE KEY `uk_prospect_run_feed_event_key` (`event_key`),
  KEY `idx_prospect_run_feed_cursor` (`team_id`,`run_id`,`offset_no`),
  CONSTRAINT `fk_prospect_run_feed_run` FOREIGN KEY (`team_id`, `run_id`) REFERENCES `prospect_search_runs` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_run_feed_progress` CHECK (((`progress` is null) or ((`progress` >= 0) and (`progress` <= 100))))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_run_queue_child_bindings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_run_queue_child_bindings` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_type` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `parent_job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `bridge_version` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL,
  `execution_snapshot_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `binding_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_run_queue_child_shard` (`team_id`,`run_id`,`shard_id`),
  UNIQUE KEY `uk_prospect_run_queue_child_job` (`team_id`,`job_id`),
  KEY `fk_prospect_run_queue_child_parent` (`team_id`,`run_id`,`owner_id`,`parent_job_id`),
  KEY `fk_prospect_run_queue_child_job` (`team_id`,`owner_id`,`job_id`,`job_type`,`parent_job_id`),
  CONSTRAINT `fk_prospect_run_queue_child_job` FOREIGN KEY (`team_id`, `owner_id`, `job_id`, `job_type`, `parent_job_id`) REFERENCES `agent_jobs` (`team_id`, `owner_id`, `id`, `job_type`, `parent_job_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_run_queue_child_parent` FOREIGN KEY (`team_id`, `run_id`, `owner_id`, `parent_job_id`) REFERENCES `prospect_run_queue_parent_bindings` (`team_id`, `run_id`, `owner_id`, `job_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_run_queue_child_run` FOREIGN KEY (`team_id`, `run_id`) REFERENCES `prospect_search_runs` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_run_queue_child_shard` FOREIGN KEY (`team_id`, `run_id`, `shard_id`) REFERENCES `prospect_run_shards` (`team_id`, `run_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_run_queue_child_contract` CHECK (((`job_type` = _utf8mb4'prospect.provider.fetch') and (`parent_job_id` <> _utf8mb4'') and (`bridge_version` = _utf8mb4'v1')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_run_queue_parent_bindings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_run_queue_parent_bindings` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_type` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `parent_job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `bridge_version` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL,
  `execution_snapshot_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `binding_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_run_queue_parent_run` (`team_id`,`run_id`),
  UNIQUE KEY `uk_prospect_run_queue_parent_job` (`team_id`,`job_id`),
  UNIQUE KEY `uk_prospect_run_queue_parent_child_ref` (`team_id`,`run_id`,`owner_id`,`job_id`),
  KEY `fk_prospect_run_queue_parent_job` (`team_id`,`owner_id`,`job_id`,`job_type`,`parent_job_id`),
  CONSTRAINT `fk_prospect_run_queue_parent_job` FOREIGN KEY (`team_id`, `owner_id`, `job_id`, `job_type`, `parent_job_id`) REFERENCES `agent_jobs` (`team_id`, `owner_id`, `id`, `job_type`, `parent_job_id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_run_queue_parent_run` FOREIGN KEY (`team_id`, `run_id`) REFERENCES `prospect_search_runs` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_run_queue_parent_contract` CHECK (((`job_type` = _utf8mb4'prospect.orchestrate') and (`parent_job_id` = _utf8mb4'') and (`bridge_version` = _utf8mb4'v1')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_run_shards`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_run_shards` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `position_no` int NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `page_limit` int NOT NULL,
  `result_limit` int NOT NULL,
  `budget_limit` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `currency` varchar(3) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `adapter_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `contract_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `catalog_version` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `capabilities_json` json NOT NULL,
  `access_mode` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `has_cursor` tinyint(1) NOT NULL DEFAULT '0',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_run_shard_provider` (`team_id`,`run_id`,`provider_code`),
  UNIQUE KEY `uk_prospect_run_shard_team_run_id` (`team_id`,`run_id`,`id`),
  KEY `idx_prospect_run_shard_position` (`team_id`,`run_id`,`position_no`),
  CONSTRAINT `fk_prospect_run_shard_run` FOREIGN KEY (`team_id`, `run_id`) REFERENCES `prospect_search_runs` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_run_shard_cursor` CHECK ((`has_cursor` = false)),
  CONSTRAINT `chk_prospect_run_shard_limits` CHECK (((`position_no` >= 1) and (`page_limit` >= 1) and (`result_limit` >= 1))),
  CONSTRAINT `chk_prospect_run_shard_status` CHECK ((`status` in (_utf8mb4'queued',_utf8mb4'running',_utf8mb4'retry_scheduled',_utf8mb4'pause_requested',_utf8mb4'paused',_utf8mb4'cancel_requested',_utf8mb4'cancelled',_utf8mb4'succeeded',_utf8mb4'succeeded_empty',_utf8mb4'partial_success',_utf8mb4'failed')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_schedules`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_schedules` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_version` int NOT NULL,
  `strategy_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `frequency` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `timezone` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `next_run_at` datetime(3) NOT NULL,
  `last_run_at` datetime(3) DEFAULT NULL,
  `last_run_id` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_planned_at` datetime(3) DEFAULT NULL,
  `last_failure_code` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_failure_reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `recurring_cost_approved` tinyint(1) NOT NULL DEFAULT '0',
  `revision_no` int NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_schedule_team_id` (`team_id`,`id`),
  KEY `idx_prospect_schedule_due` (`team_id`,`status`,`next_run_at`),
  KEY `idx_prospect_schedule_owner` (`team_id`,`owner_id`,`status`),
  KEY `idx_prospect_schedule_strategy` (`team_id`,`strategy_id`),
  KEY `fk_prospect_schedule_strategy` (`team_id`,`campaign_id`,`campaign_version`,`strategy_id`),
  CONSTRAINT `fk_prospect_schedule_campaign_version` FOREIGN KEY (`team_id`, `campaign_id`, `campaign_version`) REFERENCES `prospect_campaign_versions` (`team_id`, `campaign_id`, `version_no`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_schedule_strategy` FOREIGN KEY (`team_id`, `campaign_id`, `campaign_version`, `strategy_id`) REFERENCES `prospect_strategies` (`team_id`, `campaign_id`, `campaign_version`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_schedule_frequency` CHECK ((`frequency` in (_utf8mb4'daily',_utf8mb4'weekly',_utf8mb4'monthly'))),
  CONSTRAINT `chk_prospect_schedule_revision` CHECK ((`revision_no` >= 1)),
  CONSTRAINT `chk_prospect_schedule_status` CHECK ((`status` in (_utf8mb4'active',_utf8mb4'paused')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_search_runs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_search_runs` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_version` int NOT NULL,
  `strategy_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `revision_no` int NOT NULL,
  `operation_code` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `idempotency_key_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `query_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `execution_snapshot_json` json NOT NULL,
  `execution_snapshot_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `queue_bridge_version` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `parent_run_id` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `paused_at` datetime(3) DEFAULT NULL,
  `cancelled_at` datetime(3) DEFAULT NULL,
  `active_team_id` varchar(64) COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS ((case when (`status` in (_utf8mb4'queued',_utf8mb4'running',_utf8mb4'pause_requested',_utf8mb4'paused',_utf8mb4'cancel_requested')) then `team_id` else NULL end)) STORED,
  `active_owner_id` varchar(64) COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS ((case when (`status` in (_utf8mb4'queued',_utf8mb4'running',_utf8mb4'pause_requested',_utf8mb4'paused',_utf8mb4'cancel_requested')) then `owner_id` else NULL end)) STORED,
  `active_query_fingerprint` char(64) COLLATE utf8mb4_unicode_ci GENERATED ALWAYS AS ((case when (`status` in (_utf8mb4'queued',_utf8mb4'running',_utf8mb4'pause_requested',_utf8mb4'paused',_utf8mb4'cancel_requested')) then `query_fingerprint` else NULL end)) STORED,
  `execution_epoch` int NOT NULL DEFAULT '1',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_run_team_id` (`team_id`,`id`),
  UNIQUE KEY `uk_prospect_run_idempotency` (`team_id`,`created_by`,`operation_code`,`idempotency_key_hash`),
  UNIQUE KEY `uk_prospect_run_active_fingerprint` (`active_team_id`,`active_owner_id`,`active_query_fingerprint`),
  KEY `idx_prospect_run_campaign` (`team_id`,`campaign_id`,`campaign_version`,`created_at`),
  KEY `idx_prospect_run_strategy` (`team_id`,`strategy_id`,`created_at`),
  KEY `idx_prospect_run_owner_status` (`team_id`,`owner_id`,`status`,`created_at`),
  KEY `fk_prospect_run_strategy` (`team_id`,`campaign_id`,`campaign_version`,`strategy_id`),
  CONSTRAINT `fk_prospect_run_campaign_version` FOREIGN KEY (`team_id`, `campaign_id`, `campaign_version`) REFERENCES `prospect_campaign_versions` (`team_id`, `campaign_id`, `version_no`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_run_strategy` FOREIGN KEY (`team_id`, `campaign_id`, `campaign_version`, `strategy_id`) REFERENCES `prospect_strategies` (`team_id`, `campaign_id`, `campaign_version`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_run_operation` CHECK ((`operation_code` = _utf8mb4'create_search_run_v1')),
  CONSTRAINT `chk_prospect_run_queue_bridge_version` CHECK (((`queue_bridge_version` is null) or (`queue_bridge_version` = _utf8mb4'v1'))),
  CONSTRAINT `chk_prospect_run_revision` CHECK ((`revision_no` >= 1)),
  CONSTRAINT `chk_prospect_run_status` CHECK ((`status` in (_utf8mb4'queued',_utf8mb4'running',_utf8mb4'pause_requested',_utf8mb4'paused',_utf8mb4'cancel_requested',_utf8mb4'cancelled',_utf8mb4'succeeded',_utf8mb4'succeeded_empty',_utf8mb4'partial_success',_utf8mb4'failed')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_source_raw_batches`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_source_raw_batches` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `attempt_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ledger_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `page_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `endpoint_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `adapter_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `response_schema_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `response_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `settlement_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `raw_artifact_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `record_count` int NOT NULL,
  `license_policy` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `retention_policy` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `retention_days` int NOT NULL,
  `retention_until` datetime(3) NOT NULL,
  `batch_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_ps_raw_batch_team_id` (`team_id`,`id`),
  UNIQUE KEY `uk_ps_raw_batch_team_owner_id` (`team_id`,`owner_id`,`id`),
  UNIQUE KEY `uk_ps_raw_batch_ledger` (`team_id`,`ledger_id`),
  UNIQUE KEY `uk_ps_raw_batch_page` (`team_id`,`page_id`),
  KEY `fk_ps_raw_batch_shard` (`team_id`,`run_id`,`shard_id`),
  KEY `fk_ps_raw_batch_job` (`team_id`,`owner_id`,`job_id`),
  KEY `fk_ps_raw_batch_attempt` (`team_id`,`attempt_id`),
  CONSTRAINT `fk_ps_raw_batch_attempt` FOREIGN KEY (`team_id`, `attempt_id`) REFERENCES `prospect_execution_attempts` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_ps_raw_batch_job` FOREIGN KEY (`team_id`, `owner_id`, `job_id`) REFERENCES `agent_jobs` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_ps_raw_batch_ledger` FOREIGN KEY (`team_id`, `ledger_id`) REFERENCES `prospect_provider_request_ledgers` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_ps_raw_batch_page` FOREIGN KEY (`team_id`, `page_id`) REFERENCES `prospect_execution_pages` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_ps_raw_batch_run` FOREIGN KEY (`team_id`, `run_id`) REFERENCES `prospect_search_runs` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_ps_raw_batch_shard` FOREIGN KEY (`team_id`, `run_id`, `shard_id`) REFERENCES `prospect_run_shards` (`team_id`, `run_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_ps_raw_batch_retention` CHECK (((`record_count` >= 0) and (`retention_days` between 1 and 3650) and (`retention_until` >= `created_at`))),
  CONSTRAINT `chk_ps_raw_batch_schema` CHECK ((`response_schema_version` = _utf8mb4'fake-provider-source-records-v1'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_source_raw_hits`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_source_raw_hits` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `batch_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `record_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `job_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `attempt_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ledger_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `page_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ordinal` int NOT NULL,
  `fetched_at` datetime(3) NOT NULL,
  `hit_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_ps_raw_hit_team_id` (`team_id`,`id`),
  UNIQUE KEY `uk_ps_raw_hit_team_owner_id` (`team_id`,`owner_id`,`id`),
  UNIQUE KEY `uk_ps_raw_hit_ordinal` (`team_id`,`batch_id`,`ordinal`),
  KEY `idx_ps_raw_hit_record` (`team_id`,`owner_id`,`record_id`),
  KEY `fk_ps_raw_hit_batch` (`team_id`,`owner_id`,`batch_id`),
  CONSTRAINT `fk_ps_raw_hit_batch` FOREIGN KEY (`team_id`, `owner_id`, `batch_id`) REFERENCES `prospect_source_raw_batches` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_ps_raw_hit_record` FOREIGN KEY (`team_id`, `owner_id`, `record_id`) REFERENCES `prospect_source_raw_records` (`team_id`, `owner_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_ps_raw_hit_ordinal` CHECK ((`ordinal` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_source_raw_records`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_source_raw_records` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `endpoint_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_identity_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `artifact_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `envelope_version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `encrypted_envelope` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `envelope_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `first_observed_at` datetime(3) NOT NULL,
  `record_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_ps_raw_record_team_id` (`team_id`,`id`),
  UNIQUE KEY `uk_ps_raw_record_team_owner_id` (`team_id`,`owner_id`,`id`),
  UNIQUE KEY `uk_ps_raw_record_version` (`team_id`,`owner_id`,`provider_code`,`connection_id`,`endpoint_code`,`source_identity_hash`,`artifact_hash`),
  CONSTRAINT `chk_ps_raw_record_envelope_version` CHECK ((`envelope_version` = _utf8mb4'provider-raw-v1'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_strategies`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_strategies` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_version` int NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `revision_no` int NOT NULL,
  `execution_epoch` int NOT NULL DEFAULT '1',
  `query_json` json NOT NULL,
  `provider_plan_json` json NOT NULL,
  `query_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `fingerprint_version` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `approved_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `approved_at` datetime(3) DEFAULT NULL,
  `disabled_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `disabled_at` datetime(3) DEFAULT NULL,
  `disable_reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_strategy_team_id` (`team_id`,`id`),
  UNIQUE KEY `uk_prospect_strategy_run_ref` (`team_id`,`campaign_id`,`campaign_version`,`id`),
  KEY `idx_prospect_strategy_campaign_status` (`team_id`,`campaign_id`,`campaign_version`,`status`),
  KEY `idx_prospect_strategy_owner_status` (`team_id`,`owner_id`,`status`),
  KEY `idx_prospect_strategy_fingerprint` (`team_id`,`campaign_id`,`campaign_version`,`query_fingerprint`),
  CONSTRAINT `fk_prospect_strategy_campaign_version` FOREIGN KEY (`team_id`, `campaign_id`, `campaign_version`) REFERENCES `prospect_campaign_versions` (`team_id`, `campaign_id`, `version_no`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_strategy_revision` CHECK ((`revision_no` >= 1)),
  CONSTRAINT `chk_prospect_strategy_status` CHECK ((`status` in (_utf8mb4'draft',_utf8mb4'approved',_utf8mb4'disabled')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_strategy_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_strategy_events` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `strategy_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `to_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_revision` int NOT NULL,
  `to_revision` int NOT NULL,
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_prospect_strategy_event_time` (`team_id`,`strategy_id`,`created_at`),
  CONSTRAINT `fk_prospect_strategy_event_strategy` FOREIGN KEY (`team_id`, `strategy_id`) REFERENCES `prospect_strategies` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_strategy_event_revision` CHECK (((`from_revision` >= 0) and (`to_revision` >= 1)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_strategy_source_positions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_strategy_source_positions` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `identity_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_version` int NOT NULL,
  `strategy_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `query_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `endpoint_code` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `adapter_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `contract_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `catalog_version` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `time_window_mode` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL,
  `time_window_from` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `time_window_to` varchar(10) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `encrypted_cursor` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `cursor_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `source_run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_shard_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_page_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_checkpoint_no` int NOT NULL,
  `source_page_sequence` int NOT NULL,
  `version_no` bigint NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_prospect_strategy_source_position_scope` (`team_id`,`owner_id`,`identity_hash`),
  UNIQUE KEY `uk_prospect_strategy_source_position_id` (`team_id`,`id`),
  KEY `idx_prospect_strategy_source_position_strategy` (`team_id`,`owner_id`,`campaign_id`,`strategy_id`,`provider_code`),
  KEY `fk_prospect_strategy_source_position_shard` (`team_id`,`source_run_id`,`source_shard_id`),
  KEY `fk_prospect_strategy_source_position_page` (`team_id`,`source_page_id`),
  CONSTRAINT `fk_prospect_strategy_source_position_page` FOREIGN KEY (`team_id`, `source_page_id`) REFERENCES `prospect_execution_pages` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_strategy_source_position_run` FOREIGN KEY (`team_id`, `source_run_id`) REFERENCES `prospect_search_runs` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `fk_prospect_strategy_source_position_shard` FOREIGN KEY (`team_id`, `source_run_id`, `source_shard_id`) REFERENCES `prospect_run_shards` (`team_id`, `run_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_prospect_strategy_source_position_cursor` CHECK ((((`status` = _utf8mb4'continuable') and (`encrypted_cursor` <> _utf8mb4'') and (`cursor_hash` <> _utf8mb4'')) or ((`status` = _utf8mb4'exhausted') and (`encrypted_cursor` = _utf8mb4'') and (`cursor_hash` = _utf8mb4'')))),
  CONSTRAINT `chk_prospect_strategy_source_position_status` CHECK ((`status` in (_utf8mb4'continuable',_utf8mb4'exhausted'))),
  CONSTRAINT `chk_prospect_strategy_source_position_values` CHECK (((`campaign_version` >= 1) and (`source_checkpoint_no` >= 1) and (`source_page_sequence` >= 1) and (`version_no` >= 1) and (`time_window_mode` in (_utf8mb4'all',_utf8mb4'fixed'))))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_strategy_suggestions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_strategy_suggestions` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_version` int DEFAULT '0',
  `strategy_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `suggestion_type` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,
  `sample_metrics_json` json DEFAULT NULL,
  `proposed_adjustments_json` json DEFAULT NULL,
  `rationale` text COLLATE utf8mb4_unicode_ci,
  `reason_codes_json` json DEFAULT NULL,
  `sample_from` datetime DEFAULT NULL,
  `sample_to` datetime DEFAULT NULL,
  `payload_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `suggestion_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reviewed_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `reviewed_at` datetime DEFAULT NULL,
  `review_note` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime NOT NULL,
  `updated_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_prospect_strategy_suggestion_payload` (`team_id`,`owner_id`,`payload_hash`),
  KEY `idx_prospect_strategy_suggestion_scope` (`team_id`,`owner_id`,`suggestion_status`,`created_at`),
  KEY `idx_prospect_strategy_suggestion_strategy` (`team_id`,`owner_id`,`campaign_id`,`strategy_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_super_search_missions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_super_search_missions` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `campaign_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `strategy_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `mission_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `revision_no` int NOT NULL,
  `mission_json` json NOT NULL,
  `rounds_json` json NOT NULL,
  `events_json` json NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_super_search_owner` (`team_id`,`owner_id`,`mission_status`),
  KEY `idx_super_search_strategy` (`team_id`,`strategy_id`,`mission_status`),
  CONSTRAINT `chk_super_search_revision` CHECK ((`revision_no` >= 1)),
  CONSTRAINT `chk_super_search_status` CHECK ((`mission_status` in (_utf8mb4'queued',_utf8mb4'running',_utf8mb4'paused',_utf8mb4'cancelled',_utf8mb4'succeeded',_utf8mb4'partial_success',_utf8mb4'failed')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `prospect_touchpoints`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `prospect_touchpoints` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prospect_candidate_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_prospect_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `channel` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `direction` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `contact_value` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `subject` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `content` text COLLATE utf8mb4_unicode_ci,
  `reply_classification` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `request_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `occurred_at` datetime NOT NULL,
  `created_at` datetime NOT NULL,
  `message_id` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `event_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_prospect_touchpoint_request` (`owner_id`,`prospect_candidate_id`,`request_id`),
  KEY `idx_prospect_touchpoints_candidate` (`team_id`,`owner_id`,`prospect_candidate_id`,`occurred_at`),
  KEY `idx_prospect_touchpoints_lead` (`lead_id`),
  KEY `idx_prospect_touchpoints_message` (`message_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `provider_catalog`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `provider_catalog` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `category` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_level` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `access_mode` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `base_url` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `official_docs_url` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `capability_json` json NOT NULL,
  `allowed_fields_json` json NOT NULL,
  `license_policy_json` json NOT NULL,
  `default_rate_policy_json` json NOT NULL,
  `retention_policy_json` json NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '1.0',
  `reviewed_at` datetime DEFAULT NULL,
  `created_at` datetime NOT NULL,
  `updated_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `code` (`code`),
  KEY `idx_provider_catalog_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `provider_connections`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `provider_connections` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'personal',
  `credential_ref` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `configuration_encrypted` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'disabled',
  `quota_policy_json` json NOT NULL,
  `budget_policy_json` json NOT NULL,
  `last_health_at` datetime DEFAULT NULL,
  `last_health_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'untested',
  `last_error_code` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_health_message` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `usage_text` text COLLATE utf8mb4_unicode_ci,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime NOT NULL,
  `updated_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `credential_ref` (`credential_ref`),
  UNIQUE KEY `uk_provider_connection_owner` (`provider_id`,`owner_id`),
  KEY `idx_provider_connection_team` (`team_id`),
  KEY `idx_provider_connection_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `provider_request_logs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `provider_request_logs` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `run_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `run_shard_id` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `endpoint_code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `http_status` int NOT NULL DEFAULT '0',
  `attempt` int NOT NULL DEFAULT '1',
  `quota_units` decimal(12,4) NOT NULL DEFAULT '0.0000',
  `cost_amount` decimal(16,6) NOT NULL DEFAULT '0.000000',
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `duration_ms` int NOT NULL DEFAULT '0',
  `response_size` bigint NOT NULL DEFAULT '0',
  `error_code` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `requested_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_provider_request_team_time` (`team_id`,`requested_at`),
  KEY `idx_provider_request_owner_time` (`owner_id`,`requested_at`),
  KEY `idx_provider_request_run` (`run_id`),
  KEY `idx_provider_request_provider` (`provider_id`,`requested_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `provider_response_cache`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `provider_response_cache` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `provider_version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `payload_encrypted` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `payload_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `fetched_at` datetime NOT NULL,
  `expires_at` datetime NOT NULL,
  `license_scope` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_provider_response_cache` (`provider_id`,`provider_version`,`request_fingerprint`,`license_scope`),
  KEY `idx_provider_response_cache_expiry` (`status`,`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `quote_history`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `quote_history` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `document_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `document_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `document_number` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `document_revision` int NOT NULL DEFAULT '1',
  `issue_date` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `customer_name` varchar(240) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deal_title` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deal_stage` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci NOT NULL,
  `total_amount` decimal(16,2) NOT NULL DEFAULT '0.00',
  `items_json` json NOT NULL,
  `changes_json` json NOT NULL,
  `fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `operator_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `operator_name` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `quoted_at` datetime(3) NOT NULL,
  `exported_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_quote_history_document_fingerprint` (`document_id`,`fingerprint`),
  KEY `idx_quote_history_scope` (`team_id`,`owner_id`,`quoted_at`),
  KEY `idx_quote_history_deal` (`deal_id`,`quoted_at`),
  KEY `idx_quote_history_customer` (`customer_id`,`quoted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `reminders`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `reminders` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `rule_text` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `due_at` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `channel` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `rule_type` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `target_stage` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `days_count` int DEFAULT '3',
  `priority` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'normal',
  `enabled` tinyint(1) DEFAULT '1',
  `generated_count` int DEFAULT '0',
  `target_owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `time_unit` varchar(10) COLLATE utf8mb4_unicode_ci DEFAULT 'day',
  `target_customer_ids_json` json DEFAULT NULL,
  `generate_todo` tinyint(1) DEFAULT '1',
  `last_run_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_run_at` timestamp NULL DEFAULT NULL,
  `last_matched_count` int DEFAULT '0',
  `last_created_count` int DEFAULT '0',
  `last_skipped_count` int DEFAULT '0',
  `last_failed_count` int DEFAULT '0',
  `last_error` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_skip_reasons` text COLLATE utf8mb4_unicode_ci,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `resource_embeddings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `resource_embeddings` (
  `resource_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resource_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `model` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `dim` int NOT NULL,
  `content_hash` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `vector_blob` longblob NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`resource_type`,`resource_id`,`model`),
  KEY `idx_resource_embeddings_model` (`model`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `resource_retrieval_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `resource_retrieval_events` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `conversation_key` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `resource_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `resource_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `score` decimal(8,4) NOT NULL DEFAULT '0.0000',
  `channel` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_resource_events_owner` (`owner_id`,`created_at`),
  KEY `idx_resource_events_resource` (`resource_type`,`resource_id`,`event_type`),
  KEY `idx_resource_events_team` (`team_id`,`event_type`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `role_permission_bindings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `role_permission_bindings` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `role_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `permission_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_mode` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `scope_config_json` json DEFAULT NULL,
  `field_policy_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `condition_policy_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_role_permission_binding` (`tenant_id`,`role_id`,`permission_code`,`scope_mode`),
  KEY `idx_role_permission_permission` (`permission_code`),
  CONSTRAINT `fk_role_permission_code` FOREIGN KEY (`permission_code`) REFERENCES `permissions` (`code`),
  CONSTRAINT `fk_role_permission_role` FOREIGN KEY (`tenant_id`, `role_id`) REFERENCES `roles` (`tenant_id`, `id`),
  CONSTRAINT `chk_role_permission_scope` CHECK ((`scope_mode` in (_utf8mb4'self',_utf8mb4'org_unit',_utf8mb4'org_subtree',_utf8mb4'tenant',_utf8mb4'public_pool',_utf8mb4'assigned_set')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `roles`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `roles` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `source` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'custom',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `is_protected` tinyint(1) NOT NULL DEFAULT '0',
  `version_no` bigint NOT NULL DEFAULT '1',
  `created_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `updated_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_roles_code` (`tenant_id`,`code`),
  UNIQUE KEY `uk_roles_scope` (`tenant_id`,`id`),
  CONSTRAINT `fk_roles_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `chk_roles_status` CHECK ((`status` in (_utf8mb4'draft',_utf8mb4'active',_utf8mb4'disabled')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sales_distillations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sales_distillations` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_user_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_user_name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `period_days` int NOT NULL,
  `metrics_json` json NOT NULL,
  `patterns_json` json NOT NULL,
  `playbook_json` json NOT NULL,
  `coaching_actions_json` json NOT NULL,
  `model_label` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `published_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `published_at` datetime(3) DEFAULT NULL,
  `training_metadata_json` json DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_sales_distillation_team` (`team_id`,`created_at`),
  KEY `idx_sales_distillation_source` (`source_user_id`,`created_at`),
  KEY `idx_sales_distillation_status` (`team_id`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sales_playbook_activations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sales_playbook_activations` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `distillation_id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `activation_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `application_count` int NOT NULL DEFAULT '0',
  `task_count` int NOT NULL DEFAULT '0',
  `last_used_at` datetime(3) DEFAULT NULL,
  `activated_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `activated_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sales_playbook_owner_distillation` (`owner_id`,`distillation_id`),
  KEY `idx_sales_playbook_owner_status` (`owner_id`,`activation_status`),
  KEY `idx_sales_playbook_team` (`team_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sales_record_audits`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sales_record_audits` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `record_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `field_name` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `old_value` text COLLATE utf8mb4_unicode_ci,
  `new_value` text COLLATE utf8mb4_unicode_ci,
  `reason` text COLLATE utf8mb4_unicode_ci,
  `operator_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `operator_name` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_sales_record_audits_record` (`record_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sales_training_runs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sales_training_runs` (
  `id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_user_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `training_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version_no` int NOT NULL DEFAULT '1',
  `progress` int NOT NULL DEFAULT '0',
  `run_json` json NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_sales_training_owner` (`created_by`,`updated_at`),
  KEY `idx_sales_training_source` (`source_user_id`,`version_no`),
  KEY `idx_sales_training_status` (`training_status`,`updated_at`),
  KEY `idx_sales_training_team` (`team_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `search_execution_kernel_state`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `search_execution_kernel_state` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `kernel_epoch` bigint NOT NULL,
  `instance_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `started_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  CONSTRAINT `chk_search_execution_kernel_epoch` CHECK ((`kernel_epoch` >= 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sender_mailboxes`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sender_mailboxes` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `label` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `email` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `from_name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `smtp_host` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `smtp_port` int NOT NULL DEFAULT '465',
  `smtp_secure` tinyint(1) NOT NULL DEFAULT '1',
  `smtp_user` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `smtp_password` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `imap_host` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `imap_port` int NOT NULL DEFAULT '993',
  `imap_user` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `imap_password` text COLLATE utf8mb4_unicode_ci NOT NULL,
  `enabled` tinyint(1) NOT NULL DEFAULT '1',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `sync_enabled` tinyint(1) NOT NULL DEFAULT '1',
  `sync_interval_minutes` int NOT NULL DEFAULT '60',
  `last_sync_at` datetime(3) DEFAULT NULL,
  `last_sync_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `last_sync_error` text COLLATE utf8mb4_unicode_ci,
  `last_sync_scanned` int NOT NULL DEFAULT '0',
  `last_sync_saved` int NOT NULL DEFAULT '0',
  `sync_cursor_json` text COLLATE utf8mb4_unicode_ci,
  `dkim_domain` varchar(180) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `dkim_selector` varchar(63) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `dkim_private_key` text COLLATE utf8mb4_unicode_ci,
  `daily_limit` int NOT NULL DEFAULT '50',
  `signature` text COLLATE utf8mb4_unicode_ci,
  PRIMARY KEY (`id`),
  KEY `idx_sender_mailbox_owner` (`owner_id`,`enabled`),
  KEY `idx_sender_mailbox_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `share_links`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `share_links` (
  `id` varchar(64) NOT NULL,
  `token` varchar(64) NOT NULL,
  `file_id` varchar(64) NOT NULL,
  `created_by` varchar(64) NOT NULL DEFAULT '',
  `team_id` varchar(64) NOT NULL DEFAULT '',
  `mode` varchar(16) NOT NULL DEFAULT 'preview',
  `password_hash` varchar(120) NOT NULL DEFAULT '',
  `expires_at` datetime(3) DEFAULT NULL,
  `max_views` int NOT NULL DEFAULT '0',
  `view_count` int NOT NULL DEFAULT '0',
  `watermark_text` varchar(120) NOT NULL DEFAULT '',
  `revoked_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_share_token` (`token`),
  KEY `idx_share_file` (`file_id`),
  KEY `idx_share_expires` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `shipments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `shipments` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `shipment_no` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `deal_title` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `customer_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `destination_country` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `destination_port` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `destination_address` text COLLATE utf8mb4_unicode_ci,
  `courier` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `tracking_code` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `tracking_image_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `status_source` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'local',
  `last_synced_at` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `sync_error` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `tracking_events` json DEFAULT NULL,
  `shipped_at` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `estimated_arrival` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `note` text COLLATE utf8mb4_unicode_ci,
  `items` json DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `order_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  PRIMARY KEY (`id`),
  KEY `idx_shipments_owner` (`owner_id`),
  KEY `idx_shipments_deal` (`deal_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `skill_resources`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `skill_resources` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,
  `category` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '1.0.0',
  `summary` varchar(1200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `usage_guide` text COLLATE utf8mb4_unicode_ci,
  `training_guide` text COLLATE utf8mb4_unicode_ci,
  `optimization_advice` text COLLATE utf8mb4_unicode_ci,
  `acquisition_instructions` text COLLATE utf8mb4_unicode_ci,
  `download_url` varchar(2048) COLLATE utf8mb4_unicode_ci NOT NULL,
  `extraction_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `tags_json` json DEFAULT NULL,
  `author` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `license_text` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `resource_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'draft',
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `access_count` int NOT NULL DEFAULT '0',
  `last_accessed_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_skill_resources_team_status` (`team_id`,`resource_status`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `storage_settings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `storage_settings` (
  `k` varchar(64) NOT NULL,
  `v` text,
  PRIMARY KEY (`k`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `suppliers`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `suppliers` (
  `id` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `supplier_code` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `company` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `company_full_name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `country` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `category` varchar(300) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `contact` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `phone` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `email` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `wechat` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `website` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `address` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `payment_term` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `lead_time_days` int NOT NULL DEFAULT '0',
  `grade` varchar(2) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'C',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `source` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `remark` text COLLATE utf8mb4_unicode_ci,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_suppliers_code` (`team_id`,`supplier_code`),
  KEY `idx_suppliers_team` (`team_id`,`updated_at`),
  KEY `idx_suppliers_owner` (`owner_id`),
  KEY `idx_suppliers_company` (`team_id`,`company`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `support_access_requests`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `support_access_requests` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `ticket_no` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `permission_codes_json` json NOT NULL,
  `requested_minutes` int NOT NULL DEFAULT '15',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',
  `requested_by` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reviewed_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `review_note` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `reviewed_at` datetime(3) DEFAULT NULL,
  `expires_at` datetime(3) NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_support_request_status` (`status`,`created_at`),
  KEY `idx_support_request_tenant` (`tenant_id`,`created_at`),
  KEY `fk_support_request_requester` (`requested_by`),
  KEY `fk_support_request_reviewer` (`reviewed_by`),
  CONSTRAINT `fk_support_request_requester` FOREIGN KEY (`requested_by`) REFERENCES `platform_operators` (`id`),
  CONSTRAINT `fk_support_request_reviewer` FOREIGN KEY (`reviewed_by`) REFERENCES `platform_operators` (`id`),
  CONSTRAINT `fk_support_request_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `chk_support_request_minutes` CHECK ((`requested_minutes` between 1 and 60)),
  CONSTRAINT `chk_support_request_status` CHECK ((`status` in (_utf8mb4'pending',_utf8mb4'approved',_utf8mb4'rejected',_utf8mb4'expired',_utf8mb4'cancelled')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `support_sessions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `support_sessions` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `request_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `operator_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `permission_codes_json` json NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `started_at` datetime(3) NOT NULL,
  `expires_at` datetime(3) NOT NULL,
  `terminated_at` datetime(3) DEFAULT NULL,
  `terminated_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `termination_reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `last_accessed_at` datetime(3) DEFAULT NULL,
  `access_count` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `request_id` (`request_id`),
  KEY `idx_support_session_active` (`operator_id`,`status`,`expires_at`),
  KEY `idx_support_session_tenant` (`tenant_id`,`started_at`),
  KEY `fk_support_session_terminator` (`terminated_by`),
  CONSTRAINT `fk_support_session_operator` FOREIGN KEY (`operator_id`) REFERENCES `platform_operators` (`id`),
  CONSTRAINT `fk_support_session_request` FOREIGN KEY (`request_id`) REFERENCES `support_access_requests` (`id`),
  CONSTRAINT `fk_support_session_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `fk_support_session_terminator` FOREIGN KEY (`terminated_by`) REFERENCES `platform_operators` (`id`),
  CONSTRAINT `chk_support_session_status` CHECK ((`status` in (_utf8mb4'active',_utf8mb4'expired',_utf8mb4'terminated')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `team_system_settings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `team_system_settings` (
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `require_document_excel_approval` tinyint(1) NOT NULL DEFAULT '0',
  `product_categories_json` json DEFAULT NULL,
  `ocr_provider_config_encrypted` text COLLATE utf8mb4_unicode_ci,
  `battery_shipment_policy` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'warn',
  `certificate_alert_days` int NOT NULL DEFAULT '60',
  `updated_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `tenant_lifecycle_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `tenant_lifecycle_events` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `event_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `previous_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `next_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reason` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL,
  `actor_operator_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_tenant_lifecycle` (`tenant_id`,`created_at`),
  KEY `fk_tenant_lifecycle_operator` (`actor_operator_id`),
  CONSTRAINT `fk_tenant_lifecycle_operator` FOREIGN KEY (`actor_operator_id`) REFERENCES `platform_operators` (`id`),
  CONSTRAINT `fk_tenant_lifecycle_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `tenant_memberships`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `tenant_memberships` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `tenant_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `user_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `employee_no` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `title` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `primary_org_unit_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `membership_auth_version` bigint NOT NULL DEFAULT '1',
  `joined_at` datetime(3) DEFAULT NULL,
  `left_at` datetime(3) DEFAULT NULL,
  `invited_by` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tenant_membership_user` (`tenant_id`,`user_id`),
  UNIQUE KEY `uk_tenant_membership_scope` (`tenant_id`,`id`),
  KEY `idx_tenant_membership_status` (`tenant_id`,`status`),
  KEY `fk_tenant_membership_user` (`user_id`),
  CONSTRAINT `fk_tenant_membership_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `fk_tenant_membership_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`),
  CONSTRAINT `chk_tenant_membership_status` CHECK ((`status` in (_utf8mb4'invited',_utf8mb4'active',_utf8mb4'suspended',_utf8mb4'left')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `tenant_prospects`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `tenant_prospects` (
  `id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `organization_id` varchar(90) COLLATE utf8mb4_unicode_ci NOT NULL,
  `lifecycle_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `last_classification` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `queue_state` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `queue_reason_code` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `first_seen_at` datetime(3) NOT NULL,
  `last_seen_at` datetime(3) NOT NULL,
  `last_material_change_at` datetime(3) NOT NULL,
  `last_queued_at` datetime(3) DEFAULT NULL,
  `last_reviewed_at` datetime(3) DEFAULT NULL,
  `next_review_at` datetime(3) DEFAULT NULL,
  `hit_count` bigint NOT NULL,
  `source_count` bigint NOT NULL,
  `evidence_count` bigint NOT NULL,
  `source_key_hashes_json` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `material_evidence_key_hashes_json` mediumtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `exclusion_scope` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `exclusion_mode` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `exclusion_reason_code` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `excluded_until` datetime(3) DEFAULT NULL,
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version_no` bigint NOT NULL,
  `event_count` bigint NOT NULL,
  `event_tail_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `prospect_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `row_mac` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_pc_prospect_team_id` (`team_id`,`id`),
  UNIQUE KEY `uk_pc_prospect_team_organization` (`team_id`,`organization_id`),
  CONSTRAINT `fk_pc_prospect_organization` FOREIGN KEY (`team_id`, `organization_id`) REFERENCES `organizations` (`team_id`, `id`) ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT `chk_pc_prospect_classification` CHECK ((`last_classification` in (_utf8mb4'net_new',_utf8mb4'new_intelligence',_utf8mb4'due_review',_utf8mb4'duplicate',_utf8mb4'excluded'))),
  CONSTRAINT `chk_pc_prospect_counts` CHECK (((`hit_count` >= 1) and (`source_count` >= 1) and (`evidence_count` >= 0) and (`version_no` >= 1) and (`event_count` >= 1))),
  CONSTRAINT `chk_pc_prospect_exclusion_mode` CHECK ((`exclusion_mode` in (_utf8mb4'none',_utf8mb4'temporary',_utf8mb4'permanent'))),
  CONSTRAINT `chk_pc_prospect_exclusion_scope` CHECK ((`exclusion_scope` in (_utf8mb4'none',_utf8mb4'organization',_utf8mb4'team'))),
  CONSTRAINT `chk_pc_prospect_queue` CHECK ((`queue_state` in (_utf8mb4'none',_utf8mb4'pending',_utf8mb4'suppressed',_utf8mb4'converted'))),
  CONSTRAINT `chk_pc_prospect_status` CHECK ((`lifecycle_status` in (_utf8mb4'active',_utf8mb4'excluded',_utf8mb4'do_not_contact',_utf8mb4'converted')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `tenants`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `tenants` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `plan_code` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'beta',
  `seat_limit` int NOT NULL DEFAULT '50',
  `trial_expires_at` datetime(3) DEFAULT NULL,
  `data_region` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `timezone` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'Asia/Shanghai',
  `locale` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'zh-CN',
  `authz_revision` bigint NOT NULL DEFAULT '1',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `code` (`code`),
  CONSTRAINT `chk_tenants_status` CHECK ((`status` in (_utf8mb4'trial',_utf8mb4'active',_utf8mb4'suspended',_utf8mb4'closed')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `todos`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `todos` (
  `id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,
  `priority` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `due_at` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `related` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `done` tinyint(1) DEFAULT '0',
  `status` varchar(24) COLLATE utf8mb4_unicode_ci DEFAULT 'pending',
  `pin_state` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `sort_order` int DEFAULT '0',
  `impact_amount` decimal(14,2) DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `history_at` timestamp NULL DEFAULT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `reminder_rule_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `trigger_key` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `snoozed_from` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `snooze_reason` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `snooze_count` int DEFAULT '0',
  `snoozed_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `completed_at` timestamp NULL DEFAULT NULL,
  `completed_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `completion_result` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `prospect_candidate_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `tenant_prospect_id` varchar(90) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `outreach_channel` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `touchpoint_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `cancelled_at` datetime DEFAULT NULL,
  `cancellation_reason` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  PRIMARY KEY (`id`),
  KEY `idx_todos_owner_history` (`owner_id`,`history_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `trade_document_import_analyses`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `trade_document_import_analyses` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_file_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_mime` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_storage_key` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_sha256` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_size` bigint unsigned NOT NULL,
  `analysis_status` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL,
  `detected_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `confidence` decimal(6,5) NOT NULL DEFAULT '0.00000',
  `extracted_document_json` json NOT NULL,
  `field_evidence_json` json DEFAULT NULL,
  `warnings_json` json DEFAULT NULL,
  `source_preview_json` json DEFAULT NULL,
  `calculated_total` decimal(18,4) NOT NULL DEFAULT '0.0000',
  `declared_total` decimal(18,4) DEFAULT NULL,
  `total_difference` decimal(18,4) DEFAULT NULL,
  `created_document_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `confirmed_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `confirmed_at` datetime(3) DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  `recognition_source` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'import',
  `recognition_template_snapshot_json` json DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_trade_document_import_team_hash` (`team_id`,`source_sha256`),
  KEY `idx_trade_document_import_owner` (`owner_id`,`created_at`),
  KEY `idx_trade_document_import_team` (`team_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `trade_document_recognition_templates`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `trade_document_recognition_templates` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `family_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `version_no` int unsigned NOT NULL,
  `template_name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,
  `document_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `source_kind` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `template_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `fingerprint_json` json NOT NULL,
  `field_rules_json` json NOT NULL,
  `item_column_rules_json` json NOT NULL,
  `sample_analysis_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_by` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `archived_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_trade_document_recognition_family_version` (`team_id`,`family_id`,`version_no`),
  KEY `idx_trade_document_recognition_active` (`team_id`,`template_status`,`source_kind`,`document_type`),
  KEY `idx_trade_document_recognition_family` (`team_id`,`family_id`,`version_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `trade_documents`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `trade_documents` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `revision` int DEFAULT '1',
  `doc_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `doc_number` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,
  `issue_date` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `buyer` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `buyer_address` text COLLATE utf8mb4_unicode_ci,
  `buyer_contact` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `seller` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `brand_mark_text` varchar(32) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_address` text COLLATE utf8mb4_unicode_ci,
  `seller_contact` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_phone` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_email` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_website` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `seller_tax_no` varchar(160) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `currency` varchar(12) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `incoterm` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `payment_term` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `shipping_method` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `port_loading` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `port_discharge` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `validity_date` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `bank_info` text COLLATE utf8mb4_unicode_ci,
  `notes` text COLLATE utf8mb4_unicode_ci,
  `template_style` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `approval_note` text COLLATE utf8mb4_unicode_ci,
  `approved_at` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `approved_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `audits_json` json DEFAULT NULL,
  `send_records_json` json DEFAULT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `items_json` json DEFAULT NULL,
  `letterhead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `stamp_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `signature_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `include_product_images` tinyint(1) NOT NULL DEFAULT '0',
  `letterhead_snapshot_json` json DEFAULT NULL,
  `stamp_snapshot_json` json DEFAULT NULL,
  `signature_snapshot_json` json DEFAULT NULL,
  `derived_from_document_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `derived_from_type` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `import_analysis_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `import_source_file_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `import_source_sha256` char(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `order_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `language` varchar(8) COLLATE utf8mb4_unicode_ci DEFAULT 'EN',
  `template_data_json` json DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_trade_documents_owner` (`owner_id`),
  KEY `idx_trade_documents_team` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `upload_sessions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `upload_sessions` (
  `id` varchar(64) NOT NULL,
  `client_token` varchar(64) NOT NULL,
  `owner_id` varchar(64) NOT NULL DEFAULT '',
  `team_id` varchar(64) NOT NULL DEFAULT '',
  `original_name` varchar(255) NOT NULL DEFAULT '',
  `size` bigint NOT NULL DEFAULT '0',
  `chunk_size` int NOT NULL DEFAULT '0',
  `received_json` json DEFAULT NULL,
  `status` varchar(16) NOT NULL DEFAULT 'open',
  `expires_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) NOT NULL,
  `file_id` varchar(64) NOT NULL DEFAULT '',
  `context_type` varchar(16) NOT NULL DEFAULT '',
  `context_id` varchar(64) NOT NULL DEFAULT '',
  `kind` varchar(30) NOT NULL DEFAULT 'other',
  `sha256` char(64) NOT NULL DEFAULT '',
  `total_chunks` int NOT NULL DEFAULT '0',
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_upload_client_token` (`client_token`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `users`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `users` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `name` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `email` varchar(180) COLLATE utf8mb4_unicode_ci NOT NULL,
  `password_hash` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `role` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `avatar` varchar(8) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `auth_version` int NOT NULL DEFAULT '1',
  `outbound_email` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `email_sender_name` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `email_signature` text COLLATE utf8mb4_unicode_ci,
  `smtp_host` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `smtp_port` int DEFAULT '465',
  `smtp_secure` tinyint(1) DEFAULT '1',
  `smtp_user` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `smtp_password` text COLLATE utf8mb4_unicode_ci,
  `last_development_email_at` datetime DEFAULT NULL,
  `last_development_email_to` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_development_email_subject` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `report_note` text COLLATE utf8mb4_unicode_ci,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `imap_host` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `imap_port` int DEFAULT '993',
  `imap_secure` tinyint(1) DEFAULT '1',
  `imap_user` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `imap_password` text COLLATE utf8mb4_unicode_ci,
  `last_inbound_uid` bigint unsigned DEFAULT '0',
  `inbound_uid_validity` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `theme` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `inbound_sync_enabled` tinyint(1) DEFAULT '0',
  `last_inbound_sync_at` datetime(3) DEFAULT NULL,
  `last_inbound_sync_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_inbound_sync_error` text COLLATE utf8mb4_unicode_ci,
  `expires_at` datetime(3) DEFAULT NULL,
  `dkim_domain` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `dkim_selector` varchar(63) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `dkim_private_key` text COLLATE utf8mb4_unicode_ci,
  PRIMARY KEY (`id`),
  UNIQUE KEY `email` (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `website_opportunities`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `website_opportunities` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `company` varchar(200) COLLATE utf8mb4_unicode_ci NOT NULL,
  `business` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `country` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `website` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `contact` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `contact_info` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `description` text COLLATE utf8mb4_unicode_ci,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `status` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `deal_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `lead_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `parse_mode` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'rule',
  `source_evidence_json` json DEFAULT NULL,
  `last_development_email_at` datetime DEFAULT NULL,
  `last_development_email_subject` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_development_email_to` varchar(180) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  `source` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `source_label` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `extracted_contacts_json` json DEFAULT NULL,
  `contact_enrichment_attempts_json` json DEFAULT NULL,
  `verification_report_json` json DEFAULT NULL,
  `search_report_json` json DEFAULT NULL,
  `scorecard_json` json DEFAULT NULL,
  `confidence` int DEFAULT NULL,
  `verified_at` datetime DEFAULT NULL,
  `status_changed_at` datetime DEFAULT NULL,
  `excluded_reason` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `shortlisted_at` datetime DEFAULT NULL,
  `shortlisted_by` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `shortlist_source_run_id` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `tenant_prospect_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `organization_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `coverage_classification` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `coverage_queue_state` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `coverage_reason_code` varchar(80) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_touchpoint_at` datetime DEFAULT NULL,
  `last_touchpoint_channel` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_reply_classification` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `next_follow_at` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `outreach_state` varchar(30) COLLATE utf8mb4_unicode_ci DEFAULT 'uncontacted',
  `invalid_contact_channels_json` json DEFAULT NULL,
  `website_probe_attempts_json` json DEFAULT NULL,
  `website_discovery_attempts_json` json DEFAULT NULL,
  `identity_bootstrap_attempts_json` json DEFAULT NULL,
  `last_opened_at` datetime(3) DEFAULT NULL,
  `last_clicked_at` datetime(3) DEFAULT NULL,
  `open_count` int DEFAULT '0',
  `click_count` int DEFAULT '0',
  PRIMARY KEY (`id`),
  KEY `idx_website_opps_owner` (`owner_id`),
  KEY `idx_website_opps_team` (`team_id`),
  KEY `idx_website_opps_shortlist` (`team_id`,`owner_id`,`shortlisted_at`),
  KEY `idx_website_opps_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `wecom_command_endpoints`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `wecom_command_endpoints` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `callback_public_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `corp_id` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL,
  `callback_token_encrypted` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `encoding_aes_key_encrypted` longtext COLLATE utf8mb4_unicode_ci NOT NULL,
  `endpoint_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_wecom_command_endpoint_public` (`callback_public_id`),
  UNIQUE KEY `uk_wecom_command_endpoint_connection` (`connection_id`),
  KEY `idx_wecom_command_endpoint_team` (`team_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `wecom_command_receipts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `wecom_command_receipts` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `endpoint_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `message_key` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,
  `wecom_user_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `response_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',
  `received_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_wecom_command_receipt` (`endpoint_id`,`message_key`),
  KEY `idx_wecom_command_receipt_team` (`team_id`,`received_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `wecom_member_bindings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `wecom_member_bindings` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `connection_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `wecom_user_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `crm_user_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `binding_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'active',
  `verified_at` datetime(3) NOT NULL,
  `created_at` datetime(3) NOT NULL,
  `updated_at` datetime(3) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_wecom_member_binding_user` (`connection_id`,`wecom_user_id`),
  UNIQUE KEY `uk_wecom_member_binding_crm` (`connection_id`,`crm_user_id`),
  KEY `idx_wecom_member_binding_team` (`team_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `wecom_messages`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `wecom_messages` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `summary` text COLLATE utf8mb4_unicode_ci,
  `owner_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `team_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `status` varchar(40) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `whatsapp_bindings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `whatsapp_bindings` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `phone_number` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `wa_profile_name` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `last_message_at` datetime DEFAULT NULL,
  `unread_count` int DEFAULT '0',
  `created_at` datetime DEFAULT NULL,
  `binding_mode` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'manual',
  `user_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `session_data` text COLLATE utf8mb4_unicode_ci,
  `twilio_phone_number` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `connection_status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT 'disconnected',
  `last_connected_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `customer_id` (`customer_id`),
  KEY `idx_whatsapp_bindings_customer` (`customer_id`),
  KEY `idx_whatsapp_bindings_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `whatsapp_messages`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `whatsapp_messages` (
  `id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `customer_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,
  `direction` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `content` text COLLATE utf8mb4_unicode_ci,
  `content_translated` text COLLATE utf8mb4_unicode_ci,
  `media_url` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `status` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `wa_message_id` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT '',
  `created_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_whatsapp_messages_customer` (`customer_id`),
  KEY `idx_whatsapp_messages_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

