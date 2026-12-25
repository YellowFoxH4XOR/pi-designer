import { useState } from 'preact/hooks';
import type { Project } from '../api';
import { Dialog } from './common';
import { Icon } from './Icon';

// Deleting is permanent: the daemon removes the project's files, renders,
// agent sessions, and conversations together.
export function DeleteProjectDialog({ project, terminal = '', onClose, onDelete }: {
  project: Project; terminal?: string; onClose: () => void; onDelete: (p: Project) => Promise<void>;
}) {
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState('');
  async function confirm() {
    setDeleting(true); setError('');
    try { await onDelete(project); }
    catch (e) { setError(String(e).replace(/^Error: /, '')); setDeleting(false); }
  }
  return <Dialog title="Delete project" onClose={() => { if (!deleting) onClose(); }}>
    <p class="dialog-intro">Delete <strong>{project.name}</strong>? Its files, versions, renders and conversations are removed permanently. This can’t be undone.</p>
    {terminal && <p class="inline-error">{terminal} is open in this project. Close its terminal before deleting it.</p>}
    {error && <p class="inline-error" role="alert">{error}</p>}
    <div class="dialog-actions">
      <button class="button secondary" onClick={onClose} disabled={deleting}>Cancel</button>
      <button class="button danger" onClick={confirm} disabled={deleting || !!terminal}><Icon name="trash" size={16}/>{deleting ? 'Deleting…' : 'Delete project'}</button>
    </div>
  </Dialog>;
}
