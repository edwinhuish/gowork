// ai 插件 · 常量（对拍 ai-engine-settings.ts；白名单升级时两处一起改）

export const RESEARCH_ENGINE_SOURCES = ['crm', 'ai', 'cli'];
export const EMAIL_ENGINE_SOURCES = ['template', 'ai', 'cli'];
export const AI_ENGINE_ADAPTERS = ['workbuddy', 'codex', 'muse'];
export const AI_ENGINE_CLI_TIMEOUT_DEFAULT = 900;
export const AI_ENGINE_CLI_TIMEOUT_MIN = 60;
export const AI_ENGINE_CLI_TIMEOUT_MAX = 86400;
export const AI_ENGINE_CLI_EFFORTS = ['minimal', 'low', 'medium', 'high', 'xhigh', 'max'];
export const AI_ENGINE_CODEX_EFFORTS = ['minimal', 'low', 'medium', 'high'];
export const AI_ENGINE_CLI_MODELS = [
  { id: 'fast-model', label: 'fast-model · 最快' },
  { id: 'balanced-model', label: 'balanced-model · 均衡' },
  { id: 'deep-model', label: 'deep-model · 深度' },
  { id: 'deepseek-v4-pro', label: 'deepseek-v4-pro' },
  { id: 'deepseek-v4.1-flash', label: 'deepseek-v4.1-flash · 系统默认' },
  { id: 'hy4-preview', label: 'hy4-preview（混元）' },
  { id: 'hy4-preview-f', label: 'hy4-preview-f（混元快版）' },
  { id: 'hy3', label: 'hy3（混元 3）' },
  { id: 'hy3-x', label: 'hy3-x（混元 3 加强档）' },
  { id: 'space-bunny', label: 'space-bunny' },
  { id: 'glm-5.3', label: 'glm-5.3（智谱）' },
  { id: 'glm-5.3-flash', label: 'glm-5.3-flash' },
  { id: 'glm-5.2', label: 'glm-5.2' },
  { id: 'glm-5.1', label: 'glm-5.1' },
  { id: 'glm-5v-turbo', label: 'glm-5v-turbo（视觉）' },
  { id: 'minimax-m3', label: 'minimax-m3' },
  { id: 'kimi-k3-1', label: 'kimi-k3-1' },
  { id: 'kimi-k2.8-preview', label: 'kimi-k2.8-preview' },
  { id: 'kimi-k2.7', label: 'kimi-k2.7' },
  { id: 'kimi-k2.6', label: 'kimi-k2.6' }
];
export const AI_ENGINE_CLI_MODEL_DEFAULT = 'deepseek-v4.1-flash';
export const AI_ENGINE_CODEX_MODELS = [{ id: 'gpt-5.6-sol', label: 'gpt-5.6-sol · 系统默认' }];
export const AI_ENGINE_CODEX_MODEL_DEFAULT = 'gpt-5.6-sol';
export const AI_ENGINE_CODEX_MODEL_PATTERN = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$/;
export const AI_ENGINE_MUSE_MODELS = [
  { id: 'muse-spark-1.3', label: 'muse-spark-1.3 · 系统默认' },
  { id: 'muse-wonder-1.0', label: 'muse-wonder-1.0（预览）' }
];
export const AI_ENGINE_MUSE_MODEL_DEFAULT = 'muse-spark-1.3';
export const AI_ENGINE_MUSE_MODEL_PATTERN = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$/;

export const PLUGIN_VERSION = '0.1.0';
