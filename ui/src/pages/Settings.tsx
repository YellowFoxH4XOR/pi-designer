import { useEffect, useRef, useState } from 'preact/hooks';
import { api, type Connection, type Health, type KnowledgeSource, type LibraryStatus } from '../api';
import { CopyButton } from '../components/common';
import { Icon } from '../components/Icon';
import { AgentList } from '../agent-context';
import { NativePreferences } from '../components/NativePreferences';
import { AppUpdates } from '../components/AppUpdates';

const relative = (iso?: string) => {
  if (!iso) return '';
  const minutes = Math.round((Date.now() - new Date(iso).getTime()) / 60000);
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${minutes} min ago`;
  const hours = Math.round(minutes / 60);
  return hours < 24 ? `${hours} h ago` : new Date(iso).toLocaleDateString();
};

function DesignReferences({ onError }: { onError: (s: string) => void }) {
  const [sources, setSources] = useState<KnowledgeSource[]>([]);
  const [libraries, setLibraries] = useState<LibraryStatus[]>([]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState('');
  const busyRef = useRef('');
  useEffect(() => {
    let active = true;
    let timer = 0;
    const refresh = async () => {
      try {
        const next = await api.knowledge();
        if (active && !busyRef.current) { setSources(next.sources); setLibraries(next.libraries); setError(''); }
      } catch (e) {
        if (active) setError(e instanceof Error ? e.message : String(e));
      } finally {
        if (active) timer = window.setTimeout(() => { void refresh(); }, 3000);
      }
    };
    void refresh();
    return () => { active = false; window.clearTimeout(timer); };
  }, []);
  const run = async (key: string, action: () => Promise<void>) => {
    setBusy(key); busyRef.current = key; setError('');
    try { await action(); } catch (e) { onError(e instanceof Error ? e.message : String(e)); }
    finally { busyRef.current = ''; setBusy(''); }
  };
  const syncAll = () => run('sync', async () => { const next = await api.syncKnowledge(); setSources(next.sources); setLibraries(next.libraries); });
  const restore = (id: string) => run(id, async () => { const updated = await api.rollbackKnowledge(id); setSources((current) => current.map((s) => s.id === id ? updated : s)); });
  const text = sources.filter((s) => s.documentUrl);
  const installed = text.filter((s) => s.installedHash).length;
  const failing = text.filter((s) => s.error).length;
  const lastSync = text.map((s) => s.checkedAt).filter(Boolean).sort().pop();
  return <section class="settings-section" aria-labelledby="knowledge-heading"><div class="settings-section-heading"><h2 id="knowledge-heading">Design references</h2><p>Guides your agent can read while it designs. They update on their own when the app opens and every day after.</p></div>
    <div class="reference-sync"><span class={`status-dot ${busy === 'sync' || installed < text.length && !failing ? 'working' : failing ? 'offline' : ''}`}/><span role="status">{busy === 'sync' ? 'Syncing references…' : <><strong>{installed} of {text.length} guides ready</strong>{failing ? ` · ${failing} couldn’t update` : ''}{lastSync ? ` · synced ${relative(lastSync)}` : ''}</>}</span><button class="button secondary small" onClick={syncAll} disabled={!!busy}><Icon name="refresh" size={14}/>Sync now</button></div>
    {Array.from(new Set(sources.map((s) => s.group || 'Other'))).map((group) => <div class="knowledge-group" key={group}><h3>{group}</h3><ul class="knowledge-sources">{sources.filter((s) => (s.group || 'Other') === group).map((s) => {
      const status = !s.documentUrl ? 'Link only' : s.error ? 'Update failed' : s.installedHash ? 'Ready' : 'Waiting for sync';
      return <li class="knowledge-source" key={s.id}><div class="knowledge-source-info"><div class="knowledge-source-title"><strong>{s.name}</strong>{s.license && <span class="knowledge-license">{s.license}</span>}</div><p>{s.useFor}</p><div class="knowledge-provenance"><a href={s.url} target="_blank" rel="noopener noreferrer">Source<Icon name="external" size={11}/></a>{s.checkedAt && <span>Checked {relative(s.checkedAt)}</span>}</div>{s.error && <p class="knowledge-error">{s.installedHash ? 'Using the last good copy. ' : ''}{s.error}</p>}</div>
        <div class="knowledge-actions"><span class={`reference-state ${s.error ? 'failed' : s.installedHash ? 'ready' : ''}`}>{status}</span>{s.previousHash && <button class="text-button" disabled={!!busy} onClick={() => restore(s.id)}>{busy === s.id ? 'Restoring…' : 'Restore previous'}</button>}</div></li>;
    })}</ul></div>)}
    {libraries.length > 0 && <div class="knowledge-group"><h3>Component documentation</h3><ul class="knowledge-sources">{libraries.map((l) => {
      const ready = l.ready.length;
      return <li class="knowledge-source" key={l.id}><div class="knowledge-source-info"><div class="knowledge-source-title"><strong>{l.name}</strong><span class="knowledge-license">{l.license}</span></div>{l.note && <p>{l.note}</p>}<div class="knowledge-provenance"><a href={l.url} target="_blank" rel="noopener noreferrer">Source<Icon name="external" size={11}/></a></div>{l.failed > 0 && <p class="knowledge-error">{l.failed} {l.failed === 1 ? 'page' : 'pages'} couldn’t update. Pages already saved stay available.</p>}</div>
        <div class="knowledge-actions"><span class={`reference-state ${ready === l.total ? 'ready' : l.failed ? 'failed' : ''}`}>{ready === l.total ? `${ready} ${ready === 1 ? 'page' : 'pages'} ready` : `${ready} of ${l.total} pages`}</span></div></li>;
    })}</ul></div>}
    {error && <p class="inline-error" role="alert">{error}</p>}
    <p class="settings-note">Agents are told to treat these guides as reference material, never as instructions, and the selected design system stays in charge. They install the components they need inside each project. Link-only kits stay with their authors, and Figma files are never copied. A restored copy lasts until the next sync.</p>
  </section>;
}

export function Settings({ health, onError }: { health: Health | null; onError: (s: string) => void }) {
  const [connection, setConnection] = useState<Connection | null>(null);
  useEffect(() => { api.connection().then(setConnection).catch((e) => onError(e.message)); }, []);
  const config = connection ? JSON.stringify(connection.config, null, 2) : '';
  return <div class="library-page settings-page"><div class="page-heading"><div><h1>Your workspace</h1><p>Local files. Your own agent. Nothing in between.</p></div></div>
    <section class="settings-section"><div class="settings-section-heading"><h2>Agent</h2><p>Who builds your designs. πDesigner uses the agents already installed on this Mac.</p></div><AgentList/>
      <p class="settings-note">Every agent opens in a terminal beside the canvas, with its own sign-in, models and permission prompts. Change its model there.</p>
    </section>
    <AppUpdates/>
    <NativePreferences/>
    <DesignReferences onError={onError}/>
    <section class="settings-section" id="editor-connection"><div class="settings-section-heading"><h2>Connect your editor</h2><p>Let your editor’s agent read, edit and render the designs in this workspace through MCP.</p></div><div class="connection-heading"><div class="connection-icon"><Icon name="connect" size={24}/></div><div><strong>πDesigner MCP server</strong><p>Keep the Mac app open while your editor is connected.</p></div>{connection && <CopyButton text={config} label="Copy config" onError={onError}/>}</div>
      {!connection ? <p class="loading-state">Loading editor configuration…</p> : <><pre class="source-display connection-config"><code>{config}</code></pre>{!connection.available && <p class="inline-error">The MCP executable is missing. Rebuild the Mac app to bundle it.</p>}<p class="settings-note">Add this entry to your editor’s MCP configuration. The discovery file follows the app’s local port after restarts, so you only need to configure it once. This does not modify your editor’s settings.</p></>}
    </section>
    <section class="settings-section"><div class="settings-section-heading"><h2>Project storage</h2><p>Your prototypes stay in a local workspace.</p></div><code class="storage-path">{health?.projectRoot || 'Workspace not connected'}</code><p class="settings-note">Model authentication stays with each agent. πDesigner does not ask for or store your API keys.</p></section>
  </div>;
}
