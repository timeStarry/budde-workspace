/**
 * Reliable clipboard copy with textarea fallback for older WebViews / restricted contexts.
 */
export async function copyToClipboard(text: string): Promise<boolean> {
  if (!text) return false;
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fall through to legacy execCommand copy.
  }
  if (typeof document === 'undefined') return false;
  try {
    const el = document.createElement('textarea');
    el.value = text;
    el.setAttribute('readonly', '');
    el.style.position = 'fixed';
    el.style.left = '-9999px';
    el.style.top = '0';
    document.body.appendChild(el);
    el.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(el);
    return ok;
  } catch {
    return false;
  }
}

export function formatAgentNodeCitation(title: string, nodeId: string, spaceId?: string | null): string {
  const cleanTitle = (title || '未命名文档').trim();
  if (spaceId) {
    return `文档「${cleanTitle}」(node_id: ${nodeId}, space_id: ${spaceId})`;
  }
  return `文档「${cleanTitle}」(node_id: ${nodeId})`;
}

export function buildDocumentUrl(spaceSlug: string, nodeId: string): string {
  if (typeof window === 'undefined') return `/w/${spaceSlug}/n/${nodeId}`;
  return `${window.location.origin}/w/${spaceSlug}/n/${nodeId}`;
}
