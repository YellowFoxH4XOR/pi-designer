import { useEffect, useRef, useState } from 'preact/hooks';
import { api } from './api';
import type { Activity } from './activity';

export type Frame = 'web' | 'mobile' | 'desktop';
export const frames: Record<Frame, { w: number; h: number; label: string }> = {
  web: { w: 1440, h: 900, label: 'Web' }, mobile: { w: 390, h: 844, label: 'Mobile' }, desktop: { w: 1280, h: 800, label: 'Desktop' },
};
export const workflows = [
  { id: 'web-prototype', name: 'Prototype', icon: 'web' as const, description: 'A working interface, built from your brief.' },
  { id: 'motion-design', name: 'Motion design', icon: 'motion' as const, description: 'Bring a page or interaction to life.' },
  { id: 'simple-deck', name: 'Slide deck', icon: 'deck' as const, description: 'A swipeable presentation, slide by slide.' },
  { id: 'web-clone', name: 'Website clone', icon: 'clone' as const, description: 'Rebuild a reference website.' },
];
export const skillNames: Record<string, string> = {
  'web-prototype': 'Prototype', 'web-artifacts-builder': 'Prototype', 'motion-design': 'Motion design', 'web-clone': 'Website clone',
  'simple-deck': 'Slide deck', 'emilkowalski-motion': 'Interaction motion', 'web-design-guidelines': 'Interface review',
};
export function canLeaveSource() {
  return window.dispatchEvent(new Event('pidesigner:navigate', { cancelable: true }));
}
export function useRoute() {
  const [route, setRoute] = useState(location.hash.slice(1) || 'home');
  useEffect(() => {
    let current = location.hash.slice(1) || 'home';
    const h = () => {
      const next = location.hash.slice(1) || 'home';
      if (next === current) return;
      if (current.split('?')[0] !== next.split('?')[0] && !canLeaveSource()) {
        history.replaceState(null, '', `${location.pathname}${location.search}#${current}`);
        return;
      }
      current = next; setRoute(next);
    };
    window.addEventListener('hashchange', h);
    return () => window.removeEventListener('hashchange', h);
  }, []);
  return [route, (next: string) => { location.hash = next; }] as const;
}
/**
 * Open agent terminals by project, from any window or client. onProjects fires
 * when the project list changed elsewhere (MCP, another window).
 */
export function useActivity(onProjects: () => void | Promise<void>) {
  const [open, setOpen] = useState<Record<string, Activity>>({});
  const [activityError, setActivityError] = useState('');
  const projectsChanged = useRef(onProjects); projectsChanged.current = onProjects;
  useEffect(() => {
    let mounted = true, pending = false; let projects: string | undefined;
    async function sync() {
      if (pending || document.visibilityState === 'hidden') return; pending = true;
      try {
        const { activities, projects: stamp } = await api.activity();
        if (!mounted) return;
        setActivityError('');
        setOpen(Object.fromEntries(activities.map((a) => [a.projectId, a])));
        // Refresh on the first snapshot too: the initial project-list request
        // may have finished before an external creation during page load.
        // Do not acknowledge a revision until the list loaded successfully;
        // a transient request failure must be retried on the next poll.
        if (stamp !== projects) await projectsChanged.current();
        if (!mounted) return;
        projects = stamp;
      } catch { if (mounted) setActivityError('Activity disconnected. Reconnecting…'); }
      finally { pending = false; }
    }
    void sync(); const timer = window.setInterval(sync, 1500);
    document.addEventListener('visibilitychange', sync);
    return () => { mounted = false; clearInterval(timer); document.removeEventListener('visibilitychange', sync); };
  }, []);
  return { open, activityError };
}
