// ai 插件 · 团队设置（骨架期单团队内存态；键名对拍 TeamAiEngineSettings）
// 团队隔离靠请求头 X-Team-Id（宿主反代时透传用户态，当前骨架按头区分，缺省 'default'）。
import {
  AI_ENGINE_CLI_MODEL_DEFAULT,
  AI_ENGINE_CODEX_MODEL_DEFAULT,
  AI_ENGINE_MUSE_MODEL_DEFAULT,
  AI_ENGINE_CLI_TIMEOUT_DEFAULT
} from './constants';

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
