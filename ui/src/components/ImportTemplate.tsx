import { useState } from 'preact/hooks';
import { api } from '../api';
import { Dialog } from './common';

export function ImportTemplate({ onOpen, onClose }: { onOpen: (id: string) => void; onClose: () => void }) {
  const [file, setFile] = useState<File | null>(null);
  const [canReuse, setCanReuse] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function submit() {
    if (!file || !canReuse || busy) return;
    if (!/\.html?$/i.test(file.name) || !file.size || file.size > 1024 * 1024) {
      setError('Choose a nonempty .html or .htm file no larger than 1 MiB.'); return;
    }
    setBusy(true); setError('');
    try {
      const html = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer());
      const { project } = await api.createProject({ name: file.name.replace(/\.html?$/i, '') || 'Imported template', template: { html, canReuse } });
      onOpen(project.id);
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); }
    finally { setBusy(false); }
  }
  return <Dialog title="Import template" onClose={() => { if (!busy) onClose(); }}>
    <p class="dialog-intro">Start a new project from one self-contained HTML file. Include styles and images in the file; linked assets aren’t imported. No design run starts.</p>
    <form onSubmit={(e) => { e.preventDefault(); void submit(); }}>
      <label>HTML template <input type="file" accept=".html,.htm,text/html" disabled={busy} onChange={(e) => { setFile(e.currentTarget.files?.[0] || null); setCanReuse(false); setError(''); }}/></label>
      <p><label><input type="checkbox" checked={canReuse} disabled={!file || busy} onChange={(e) => setCanReuse(e.currentTarget.checked)}/> I own this template or have permission to reuse it.</label></p>
      {error && <p class="inline-error" role="alert">{error}</p>}
      <div class="dialog-actions"><button type="button" class="button secondary" onClick={onClose} disabled={busy}>Cancel</button><button type="submit" class="button primary" disabled={!canReuse || !file || busy}>{busy ? 'Importing…' : 'Create from template'}</button></div>
    </form>
  </Dialog>;
}
