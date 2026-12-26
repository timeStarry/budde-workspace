export type SettingsTabId = 'general' | 'editor' | 'spaces' | 'lifecycle' | 'mcp' | 'secrets' | 'egress' | 'storage';
export type EgressSubTab = 'shares' | 'targets';
export type StorageSubTab = 'policies' | 'endpoints' | 'portability';
export type McpSubTab = 'tokens' | 'audit';

export interface OpenSettingsOptions {
  subTab?: string;
  spaceId?: string | null;
}
