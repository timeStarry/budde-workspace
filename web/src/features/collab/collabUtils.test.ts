import { describe, expect, it } from 'vitest';
import {
  buildMcpClientSnippet,
  buildMcpConnectionPrompt,
  computeSimpleLineDiff,
  formatActionLabel,
  formatOutcomeLabel,
  MCP_TOOL_OPTIONS,
  resolveAgentDisplayName,
} from './collabUtils';

describe('collabUtils', () => {
  it('formats action and outcome labels cleanly', () => {
    expect(formatActionLabel('patched')).toBe('局部修订');
    expect(formatActionLabel('proposal_submitted')).toBe('提交修改提案');
    expect(formatOutcomeLabel('success').tone).toBe('ok');
    expect(formatOutcomeLabel('rate_limited').tone).toBe('warn');
    expect(formatOutcomeLabel('denied_scope').tone).toBe('danger');
  });

  it('builds Streamable HTTP /mcp client snippet', () => {
    const snippet = buildMcpClientSnippet('http://127.0.0.1:8080/', 'bdw_mcp_test');
    const parsed = JSON.parse(snippet) as { mcpServers: { budde: { url: string; headers: { Authorization: string } } } };
    expect(parsed.mcpServers.budde.url).toBe('http://127.0.0.1:8080/mcp');
    expect(parsed.mcpServers.budde.headers.Authorization).toBe('Bearer bdw_mcp_test');
  });

  it('computes simple line diff highlighting removed and added lines', () => {
    const diff = computeSimpleLineDiff('# Title\nold', '# Title\nnew');
    expect(diff).toContain('  # Title');
    expect(diff).toContain('- old');
    expect(diff).toContain('+ new');
  });

  it('resolves agent display names with fallback and lists profile MCP tools', () => {
    expect(resolveAgentDisplayName('Raw Bot', { display_name: 'Architect Agent' })).toBe('Architect Agent');
    expect(resolveAgentDisplayName('Raw Bot', { display_name: '   ' })).toBe('Raw Bot');
    expect(resolveAgentDisplayName('', null)).toBe('MCP Agent');
    expect(MCP_TOOL_OPTIONS).toContain('get_agent_profile');
    expect(MCP_TOOL_OPTIONS).toContain('update_agent_profile');
  });

  it('builds OAuth and token-bearing MCP connection prompts', () => {
    const oauthPrompt = buildMcpConnectionPrompt('https://notes.example.com/');
    expect(oauthPrompt).toContain('https://notes.example.com/mcp');
    expect(oauthPrompt).toContain('OAuth 2.1');
    expect(oauthPrompt).toContain('list_spaces');

    const tokenPrompt = buildMcpConnectionPrompt('https://notes.example.com', {
      token: 'bdw_mcp_secret_demo',
      tokenName: 'Antigravity',
      authorizedSpaces: ['技术与工程(read/write)'],
    });
    expect(tokenPrompt).toContain('Authorization: Bearer bdw_mcp_secret_demo');
    expect(tokenPrompt).toContain('技术与工程(read/write)');
    expect(tokenPrompt).toContain('patch_node');
  });
});
