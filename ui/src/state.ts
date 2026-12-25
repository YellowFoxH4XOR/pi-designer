import { useEffect, useRef, useState } from 'preact/hooks';
import { api } from './api';
import type { Activity } from './activity';
import type { IconName } from './components/Icon';

export type Frame = 'web' | 'mobile' | 'desktop';
export const frames: Record<Frame, { w: number; h: number; label: string }> = {
  web: { w: 1440, h: 900, label: 'Web' }, mobile: { w: 390, h: 844, label: 'Mobile' }, desktop: { w: 1280, h: 800, label: 'Desktop' },
};
export const workflows: { id: string; name: string; icon: IconName; description: string; frame?: Frame }[] = [
  { id: 'web-prototype', name: 'Prototype', icon: 'web', description: 'A working interface, built from your brief.' },
  { id: 'web-app', name: 'Web app', icon: 'panel', description: 'A complete web application, with real screens and data.', frame: 'web' },
  { id: 'iphone-app', name: 'iPhone app', icon: 'mobile', description: 'An app that follows iOS conventions.', frame: 'mobile' },
  { id: 'android-app', name: 'Android app', icon: 'mobile', description: 'An app that follows Material Design.', frame: 'mobile' },
  { id: 'mac-app', name: 'Mac app', icon: 'desktop', description: 'A desktop app that follows macOS conventions.', frame: 'desktop' },
  { id: 'motion-design', name: 'Motion design', icon: 'motion', description: 'Bring a page or interaction to life.' },
  { id: 'simple-deck', name: 'Slide deck', icon: 'deck', description: 'A swipeable presentation, slide by slide.' },
  { id: 'web-clone', name: 'Website clone', icon: 'clone', description: 'Rebuild a reference website.' },
];
export const skillNames: Record<string, string> = {
  'web-app': 'Web app', 'iphone-app': 'iPhone app', 'android-app': 'Android app', 'mac-app': 'Mac app',
  'web-prototype': 'Prototype', 'web-artifacts-builder': 'Prototype', 'motion-design': 'Motion design', 'web-clone': 'Website clone',
  'simple-deck': 'Slide deck', 'emilkowalski-motion': 'Interaction motion', 'web-design-guidelines': 'Interface review',
};
/** Pages a project can show. A bundler app's index.html is only its shell, so its built page stands in for it. */
export function pageFiles(paths: string[]) {
  const all = new Set(paths);
  return paths.filter((p) => {
    if (!/\.html?$/i.test(p)) return false;
    const dir = p.endsWith('index.html') ? p.slice(0, -'index.html'.length) : null;
    return dir === null || !(all.has(`${dir}package.json`) && all.has(`${dir}dist/index.html`));
  });
}
/** The file to open in the code view: an app's source rather than its bundled output. */
export function sourceFile(entry: string, paths: string[]) {
  const dir = entry.match(/^(.*\/)?(?:dist\/)?index\.html$/) ? entry.replace(/(?:dist\/)?index\.html$/, '') : null;
  return (dir !== null && ['src/App.tsx', 'src/App.jsx', 'src/main.tsx', 'src/main.jsx'].map((f) => dir + f).find((f) => paths.includes(f))) || entry;
}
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
