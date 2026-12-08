// ai 插件 · 设置清洗（sanitize 对拍 ai-engine-settings.ts）
// 白名单外回落旧值；模型接受白名单内或安全字符自定义名；超时 clamp 到 [60, 86400]。
import {
  RESEARCH_ENGINE_SOURCES,
  EMAIL_ENGINE_SOURCES,
  AI_ENGINE_ADAPTERS,
  AI_ENGINE_CLI_MODELS,
  AI_ENGINE_CLI_EFFORTS,
  AI_ENGINE_CODEX_MODELS,
  AI_ENGINE_CODEX_EFFORTS,
  AI_ENGINE_CODEX_MODEL_PATTERN,
  AI_ENGINE_MUSE_MODELS,
  AI_ENGINE_MUSE_MODEL_PATTERN,
  AI_ENGINE_CLI_TIMEOUT_MIN,
  AI_ENGINE_CLI_TIMEOUT_MAX,
  AI_ENGINE_CLI_TIMEOUT_DEFAULT
} from './constants';
import { defaultSettings, TeamSettings } from './settings';

export function sanitize(next: Record<string, unknown>, current: TeamSettings): TeamSettings {
  const s: TeamSettings = { ...current };
  if (next.researchSource !== undefined && RESEARCH_ENGINE_SOURCES.includes(next.researchSource as string)) s.researchSource = next.researchSource as string;
  if (next.emailSource !== undefined && EMAIL_ENGINE_SOURCES.includes(next.emailSource as string)) s.emailSource = next.emailSource as string;
  if (next.cliAdapter !== undefined && AI_ENGINE_ADAPTERS.includes(next.cliAdapter as string)) s.cliAdapter = next.cliAdapter as string;
  if (next.cliModel !== undefined) {
    s.cliModel = String(next.cliModel).trim().slice(0, 60);
    if (s.cliModel && !AI_ENGINE_CLI_MODELS.some((m) => m.id === s.cliModel)) s.cliModel = '';
  }
  if (next.cliEffort !== undefined) {
    s.cliEffort = String(next.cliEffort).trim().slice(0, 20);
    if (s.cliEffort && !AI_ENGINE_CLI_EFFORTS.includes(s.cliEffort)) s.cliEffort = '';
  }
  if (next.codexModel !== undefined) {
    s.codexModel = String(next.codexModel).trim().slice(0, 64);
    if (s.codexModel && !AI_ENGINE_CODEX_MODELS.some((m) => m.id === s.codexModel)
      && !AI_ENGINE_CODEX_MODEL_PATTERN.test(s.codexModel)) s.codexModel = current.codexModel;
  }
  if (next.codexEffort !== undefined) {
    s.codexEffort = String(next.codexEffort).trim().slice(0, 20);
    if (s.codexEffort && !AI_ENGINE_CODEX_EFFORTS.includes(s.codexEffort)) s.codexEffort = '';
  }
  if (next.museModel !== undefined) {
    s.museModel = String(next.museModel).trim().slice(0, 64);
    if (s.museModel && !AI_ENGINE_MUSE_MODELS.some((m) => m.id === s.museModel)
      && !AI_ENGINE_MUSE_MODEL_PATTERN.test(s.museModel)) s.museModel = current.museModel;
  }
  if (next.cliWorkspace !== undefined) s.cliWorkspace = String(next.cliWorkspace).trim().slice(0, 1000);
  if (next.cliTimeoutSeconds !== undefined) {
    const v = Number(next.cliTimeoutSeconds);
    s.cliTimeoutSeconds = Number.isFinite(v)
      ? Math.max(AI_ENGINE_CLI_TIMEOUT_MIN, Math.min(AI_ENGINE_CLI_TIMEOUT_MAX, Math.floor(v)))
      : AI_ENGINE_CLI_TIMEOUT_DEFAULT;
  }
  if (next.runnerId !== undefined) s.runnerId = String(next.runnerId).trim().slice(0, 80);
  return s;
}

// 出厂默认的兜底：normalize 时如果传入的 current 缺字段，用出厂默认补齐。
export function withDefaults(current: Partial<TeamSettings>): TeamSettings {
  return { ...defaultSettings(), ...current };
}
