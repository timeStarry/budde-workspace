import { mediaApi } from '../../../shared/api/endpoints';

async function sha256Hex(file: File): Promise<string> {
  const buf = await file.arrayBuffer();
  const digest = await crypto.subtle.digest('SHA-256', buf);
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('');
}

export interface UploadedMediaRef {
  assetRef: string;
  markdown: string;
  deduplicated: boolean;
}

/**
 * Space-scoped SHA-256 preflight + streaming multipart upload fallback.
 * Returns canonical assets/<p2>/<sha256>.<ext> Markdown reference.
 */
export async function uploadMediaFile(spaceId: string, file: File): Promise<UploadedMediaRef> {
  const hash = await sha256Hex(file);
  const pf = await mediaApi.preflight(spaceId, {
    sha256: hash,
    byte_size: file.size,
    filename: file.name,
  });

  let assetRef: string;
  let deduplicated = false;
  if (pf.exists && pf.asset_ref) {
    assetRef = pf.asset_ref;
    deduplicated = true;
  } else {
    const res = await mediaApi.upload(spaceId, file, false);
    assetRef = res.asset_ref;
    deduplicated = res.deduplicated;
  }

  const isImg = file.type.startsWith('image/');
  const safeAlt = file.name.replace(/[\[\]]/g, '').trim() || 'file';
  const markdown = isImg ? `![${safeAlt}](${assetRef})` : `[${safeAlt}](${assetRef})`;
  return { assetRef, markdown, deduplicated };
}

/** Resolves assets/<p2>/<sha256>.<ext> inside Markdown preview HTML to authenticated API URL while preserving original ref. */
export function resolveSpaceAssetUrls(html: string, spaceId: string): string {
  return html.replace(
    /(src|href)=["'](assets\/([0-9a-f]{2})\/([0-9a-f]{64}\.[a-z0-9]{1,16}))["']/gi,
    (_m, attr: string, assetRef: string, _p2: string, filename: string) => {
      const sha = filename.slice(0, 64);
      return `${attr}="${mediaApi.hashUrl(spaceId, sha)}" data-budde-asset-ref="${assetRef}"`;
    }
  );
}
