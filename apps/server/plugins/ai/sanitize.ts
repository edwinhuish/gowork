// ai 插件 · 设置清洗（sanitize 对拍 ai-engine-settings.ts 的 sanitizeTeamAiEngineSettings）
// 语义逐条对拍：白名单外回落到「上一次的值」（不是清空——清空会产生永不生效的假设置）；
// 空串是合法值（= 跟随 CLI 默认）；档位小写化；超时只认 number，clamp 到 [60, 86400]。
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
  // 模型 / 档位：空串是合法值（= 跟随 CLI 默认）；非空必须在白名单内，否则回落到上一次的值。
  // 挡在这里的原因：Runner 对非法取值是「静默忽略」，存下去会变成一个永远不生效的假设置。
  // 非 string 输入字段不动（原始实现 typeof 守卫，落回 fallback）。
  if (typeof next.cliModel === 'string') {
    const raw = next.cliModel.trim();
    if (!raw || AI_ENGINE_CLI_MODELS.some((m) => m.id === raw)) s.cliModel = raw;
  }
  if (typeof next.cliEffort === 'string') {
    const raw = next.cliEffort.trim().toLowerCase();
    if (!raw || AI_ENGINE_CLI_EFFORTS.includes(raw)) s.cliEffort = raw;
  }
  // Codex 模型：空串 = 跟随 Codex 本机配置（合法值，保留）；非空必须符合安全字符规则。
  if (typeof next.codexModel === 'string') {
    const raw = next.codexModel.trim();
    if (!raw || AI_ENGINE_CODEX_MODELS.some((m) => m.id === raw) || AI_ENGINE_CODEX_MODEL_PATTERN.test(raw)) {
      s.codexModel = raw;
    }
  }
  if (typeof next.codexEffort === 'string') {
    const raw = next.codexEffort.trim().toLowerCase();
    if (!raw || AI_ENGINE_CODEX_EFFORTS.includes(raw)) s.codexEffort = raw;
  }
  // Muse 模型：与 Codex 同样的安全字符规则，空串 = 跟随 Muse 账号默认（合法值，保留）。
  if (typeof next.museModel === 'string') {
    const raw = next.museModel.trim();
    if (!raw || AI_ENGINE_MUSE_MODELS.some((m) => m.id === raw) || AI_ENGINE_MUSE_MODEL_PATTERN.test(raw)) {
      s.museModel = raw;
    }
  }
  if (next.cliWorkspace !== undefined && typeof next.cliWorkspace === 'string') {
    s.cliWorkspace = next.cliWorkspace.trim().slice(0, 1000);
  }
  // 超时只认 number（原始实现 typeof === 'number'，非 number 落回 fallback，不走 NaN 兜底）。
  if (next.cliTimeoutSeconds !== undefined && typeof next.cliTimeoutSeconds === 'number') {
    s.cliTimeoutSeconds = Number.isFinite(next.cliTimeoutSeconds)
      ? Math.max(AI_ENGINE_CLI_TIMEOUT_MIN, Math.min(AI_ENGINE_CLI_TIMEOUT_MAX, Math.floor(next.cliTimeoutSeconds)))
      : AI_ENGINE_CLI_TIMEOUT_DEFAULT;
  }
  if (next.runnerId !== undefined && typeof next.runnerId === 'string') s.runnerId = next.runnerId.trim().slice(0, 80);
  return s;
}

// 出厂默认的兜底：normalize 时如果传入的 current 缺字段，用出厂默认补齐。
export function withDefaults(current: Partial<TeamSettings>): TeamSettings {
  return { ...defaultSettings(), ...current };
}
