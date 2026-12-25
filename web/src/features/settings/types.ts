export type SettingsTabId = 'general' | 'editor' | 'spaces' | 'lifecycle' | 'mcp' | 'egress' | 'storage';
export type EgressSubTab = 'shares' | 'targets';
export type StorageSubTab = 'sync' | 'portability';
export type McpSubTab = 'tokens' | 'audit';

export interface OpenSettingsOptions {
  subTab?: string;
  spaceId?: string | null;
}
