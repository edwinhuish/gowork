// ai 插件 · 团队设置（对拍 TeamAiEngineSettings / ai-engine-settings.ts）
//
// 存储分两层（能力命名空间见 plugin-dev-guide.md「能力命名空间」节）：
//   1. 进程内 Map —— 读路径的同步缓存；
//   2. 宿主 storage.write / storage.read —— app_settings 持久化（重启不丢）。
// 缓存未命中时先回默认值，再由 GET /api/ai-engine/settings 异步 hydrate：
// 若宿主存储里有落库值则覆盖缓存并重新下发响应。写路径 PUT 先更新缓存立即返回，
// 同时异步落库（落库失败仅记日志，缓存值在进程内仍然生效）。
import {
  AI_ENGINE_CLI_MODEL_DEFAULT,
  AI_ENGINE_CODEX_MODEL_DEFAULT,
  AI_ENGINE_MUSE_MODEL_DEFAULT,
  AI_ENGINE_CLI_TIMEOUT_DEFAULT
} from './constants';
import type { LifecycleContext, PluginApp } from '@edwinhuish/gowork-plugin-sdk';

export interface TeamSettings {
  researchSource: string;
  emailSource: string;
  cliAdapter: string;
  cliModel: string;
  cliEffort: string;
  codexModel: string;
  codexEffort: string;
  museModel: string;
  cliWorkspace: string;
  cliTimeoutSeconds: number;
  runnerId: string;
  updatedBy: string;
  updatedAt: string;
}

const teamSettings = new Map<string, TeamSettings>();

export function defaultSettings(): TeamSettings {
  return {
    researchSource: 'ai',
    emailSource: 'ai',
    cliAdapter: 'workbuddy',
    cliModel: AI_ENGINE_CLI_MODEL_DEFAULT,
    cliEffort: '',
    codexModel: AI_ENGINE_CODEX_MODEL_DEFAULT,
    codexEffort: '',
    museModel: AI_ENGINE_MUSE_MODEL_DEFAULT,
    cliWorkspace: '',
    cliTimeoutSeconds: AI_ENGINE_CLI_TIMEOUT_DEFAULT,
    runnerId: '',
    updatedBy: '',
    updatedAt: ''
  };
}

export function teamIdOf(headers: Record<string, string>): string {
  return String(headers['x-team-id'] || 'default');
}

export function settingsFor(teamId: string): TeamSettings {
  if (!teamSettings.has(teamId)) teamSettings.set(teamId, defaultSettings());
  return teamSettings.get(teamId) as TeamSettings;
}

export function saveSettings(teamId: string, next: TeamSettings): void {
  teamSettings.set(teamId, next);
}

const storageKey = (teamId: string): string => 'ai_engine_settings:' + teamId;

/** 启动期预取：各已知团队的落库设置回填缓存（尽力而为，失败不阻断装载）。 */
export async function hydrateSettings(lctx: LifecycleContext, teamIds: string[]): Promise<void> {
  for (const teamId of teamIds) {
    try {
      const { value } = await lctx.storage.read(storageKey(teamId));
      const stored = JSON.parse(value) as Partial<TeamSettings>;
      teamSettings.set(teamId, Object.assign(defaultSettings(), stored));
    } catch {
      // 未落库 / 存储不可用：保持出厂默认
    }
  }
}

/** 落库（尽力而为）：序列化当前缓存值写宿主存储；失败记日志不影响进程内生效。 */
export async function persistSettings(app: PluginApp, teamId: string): Promise<void> {
  try {
    const settings = settingsFor(teamId);
    await app.storage.write(storageKey(teamId), JSON.stringify(settings));
  } catch (err) {
    console.warn('AI 引擎设置落库失败（进程内缓存仍生效）', String(err));
  }
}

/** GET 时的异步回填：宿主存储有落库值则覆盖缓存并返回 true（调用方重新下发响应）。 */
export async function refreshFromStore(app: PluginApp, teamId: string): Promise<boolean> {
  try {
    const { value } = await app.storage.read(storageKey(teamId));
    const stored = JSON.parse(value) as Partial<TeamSettings>;
    const merged = Object.assign(defaultSettings(), stored);
    teamSettings.set(teamId, merged);
    return true;
  } catch {
    return false;
  }
}
