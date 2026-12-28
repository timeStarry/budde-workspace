import { describe, expect, it } from 'vitest';
import { formatProposalMergeError } from '../../src/features/collab/collabUtils';

describe('formatProposalMergeError', () => {
  it('maps revision conflict errors to localized Chinese guidance', () => {
    expect(formatProposalMergeError(new Error('expected_revision mismatch'))).toBe(
      '文档版本已更新，已刷新该提案的最新合并状态，请确认后再操作'
    );
    expect(formatProposalMergeError(new Error('node changed since proposal base_revision'))).toBe(
      '文档版本已更新，已刷新该提案的最新合并状态，请确认后再操作'
    );
    expect(
      formatProposalMergeError(Object.assign(new Error('conflict'), { code: 'ERR_REVISION_CONFLICT' }))
    ).toBe('文档版本已更新，已刷新该提案的最新合并状态，请确认后再操作');
  });

  it('preserves unrelated error messages and provides a safe fallback', () => {
    expect(formatProposalMergeError(new Error('提案已过期'))).toBe('提案已过期');
    expect(formatProposalMergeError(null)).toBe('批准失败（文档可能已被修改）');
  });
});
