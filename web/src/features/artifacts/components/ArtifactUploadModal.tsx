import { type FormEvent, useState } from 'react';
import { artifactsApi } from '../../../shared/api/endpoints';
import { ApiError } from '../../../shared/api/client';
import type { ArtifactUploadResponse } from '../../../shared/api/types';
import { Dialog } from '../../../shared/ui/Dialog';

/**
 * Uploads single-file .html or multi-file .zip HTML artifacts, seamlessly supporting
 * 2-phase 422 ERR_ARTIFACT_AMBIGUOUS_ENTRY entry selection without re-uploading the ZIP.
 */
export function ArtifactUploadModal({
  open,
  spaceId,
  parentId,
  onClose,
  onUploaded,
}: {
  open: boolean;
  spaceId: string;
  parentId: string | null;
  onClose: () => void;
  onUploaded: (res: ArtifactUploadResponse) => void;
}) {
  const [title, setTitle] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [stagingId, setStagingId] = useState<string | null>(null);
  const [candidates, setCandidates] = useState<string[]>([]);
  const [selectedEntry, setSelectedEntry] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const reset = () => {
    setTitle('');
    setFile(null);
    setStagingId(null);
    setCandidates([]);
    setSelectedEntry('');
    setError('');
  };

  const handleClose = () => {
    reset();
    onClose();
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      if (stagingId && selectedEntry) {
        const res = await artifactsApi.confirmStaged(spaceId, {
          staging_upload_id: stagingId,
          entry_path: selectedEntry,
          title: title.trim() || 'HTML Artifact',
          parent_id: parentId,
        });
        onUploaded(res);
        handleClose();
        return;
      }
      if (!file) {
        setError('请选择 .html 或 .zip 文件');
        setBusy(false);
        return;
      }
      const res = await artifactsApi.upload(spaceId, file, {
        parentId,
        title: title.trim() || file.name.replace(/\.(html|htm|zip)$/i, ''),
      });
      onUploaded(res);
      handleClose();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'ERR_ARTIFACT_AMBIGUOUS_ENTRY') {
        const d = err.details as { staging_upload_id?: string; candidate_entries?: string[] };
        if (d.staging_upload_id && Array.isArray(d.candidate_entries)) {
          setStagingId(d.staging_upload_id);
          setCandidates(d.candidate_entries);
          setSelectedEntry(d.candidate_entries[0] ?? '');
          setError('检测到多个入口 HTML 文件，请选择入口后继续（无需重新上传压缩包）');
          return;
        }
      }
      setError(err instanceof Error ? err.message : '上传失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(v) => !v && handleClose()} title={stagingId ? '选择产物入口文件' : '上传交互式 HTML 产物'}>
      <form onSubmit={handleSubmit}>
        <div className="budde-dialog-body">
          <label className="auth-field">
            <span className="auth-label">标题</span>
            <input className="budde-input" value={title} placeholder="留空则使用文件名" onChange={(e) => setTitle(e.target.value)} />
          </label>
          {stagingId ? (
            <div className="auth-field">
              <span className="auth-label">入口文件</span>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
                {candidates.map((c) => (
                  <button
                    key={c}
                    type="button"
                    className={`budde-btn ${selectedEntry === c ? 'is-selected' : ''}`}
                    style={{ justifyContent: 'flex-start' }}
                    onClick={() => setSelectedEntry(c)}
                  >
                    {c}
                  </button>
                ))}
              </div>
            </div>
          ) : (
            <label className="auth-field">
              <span className="auth-label">选择文件（.html / .zip）</span>
              <input
                type="file"
                accept=".html,.htm,.zip"
                onChange={(e) => setFile(e.target.files?.[0] ?? null)}
              />
            </label>
          )}
          {error ? <div role="alert" className="auth-error">{error}</div> : null}
        </div>
        <div className="budde-dialog-footer">
          <button type="button" className="budde-btn" onClick={handleClose}>取消</button>
          <button type="submit" className="budde-btn is-primary" disabled={busy}>
            {busy ? '处理中…' : stagingId ? '确认入口并入库' : '上传产物'}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
