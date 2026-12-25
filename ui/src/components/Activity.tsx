import { useEffect, useState } from 'preact/hooks';
import { elapsed, type Activity } from '../activity';
import { Dialog } from './common';
import { Icon } from './Icon';

export function ProjectStatus({ activity }: { activity?: Activity }) {
  if (!activity) return null;
  return <span class="project-status is-running"><Icon name="terminal" size={13}/><span>{activity.label}</span></span>;
}

export function ActivityCenter({ open, error, onOpen }: { open: Record<string, Activity>; error?: string; onOpen: (a: Activity) => void }) {
  const [shown, setShown] = useState(false);
  const [, tick] = useState(0);
  const items = Object.values(open).sort((a, b) => b.startedAt - a.startedAt);
  useEffect(() => {
    if (!shown || !items.length) return;
    const timer = setInterval(() => tick((n) => n + 1), 1000);
    return () => clearInterval(timer);
  }, [shown, items.length]);
  return <>
    <button class="activity-center-button" onClick={() => setShown(true)} aria-haspopup="dialog"><Icon name="activity" size={16}/><span>{error ? 'Activity disconnected' : items.length ? `${items.length} open` : 'Activity'}</span></button>
    {shown && <Dialog title="Open agents" onClose={() => setShown(false)} class="activity-dialog">
      <p class="dialog-intro">Agents with an open terminal. They keep running when you close the window.</p>
      {error && <p class="inline-error" role="status">{error}</p>}
      {!items.length ? <p class="activity-empty">No agent is open. Start with a brief on Home.</p> : <ul class="activity-project-list">{items.map((a) => <li key={a.runId}><button onClick={() => { setShown(false); onOpen(a); }}>
        <span class="activity-project-title">{a.projectName}<Icon name="chevron" size={14}/></span><ProjectStatus activity={a}/><span class="activity-project-meta">Open for {elapsed(a.startedAt)}</span>
      </button></li>)}</ul>}
    </Dialog>}
  </>;
}
