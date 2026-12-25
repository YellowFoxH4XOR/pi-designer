import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import type { RefObject } from 'preact';
import { api, previewURL, type FileEntry } from '../api';
import { appSources, mainSource, readModule, type LiveApp } from '../app-source';
import type { RefinementTarget } from '../refinement';
import type { Frame } from '../state';
import { Icon } from './Icon';

export function ElementPicker({ iframe, project, files, frame, entry, scale, app, targets, onPick, onDone }: {
  iframe: RefObject<HTMLIFrameElement>; project: string; files: FileEntry[]; frame: Frame;
  /** The previewed page and its zoom. */ entry: string; scale: number;
  /** Set when the preview is a live app rather than a page of the project. */ app?: LiveApp;
  targets: RefinementTarget[];
  /** Toggles an element. located resolves to its place in the source of a live app. */
  onPick: (target: RefinementTarget, located?: Promise<Partial<RefinementTarget>>) => void;
  onDone: () => void;
}) {
  const [token, setToken] = useState('');
  const button = useRef<HTMLButtonElement>(null);
  const page = app ? `${app.dir !== '.' ? `${app.dir}/` : ''}index.html` : entry;
  function done() { setToken(''); button.current?.focus(); onDone(); }
  useLayoutEffect(() => {
    if (!token) return;
    const element = iframe.current, target = element?.contentWindow;
    if (!target || !element) { setToken(''); return; }
    function receive(e: MessageEvent) {
      const d = e.data;
      if (e.source !== target || e.origin !== 'null' || d?.source !== 'pidesigner-preview' || d.type !== 'element-picked' || d.token !== token) return;
      if (d.selector === '') { done(); return; } // Escape in the preview
      const file = files.find(f => app ? f.path === page : /\.html?$/i.test(f.path) && (previewURL(project, f.path) === d.pathname || (f.path.endsWith('index.html') && previewURL(project, f.path).replace(/index\.html$/, '') === d.pathname)));
      if (!file || typeof d.selector !== 'string' || d.selector.length > 2048 || !/^[a-z][a-z0-9-]*:nth-of-type\([1-9]\d*\)( > [a-z][a-z0-9-]*:nth-of-type\([1-9]\d*\))*$/.test(d.selector)) return;
      const located = app && appSources(d.sources, app, files.map(f => f.path), { module: readModule, file: async (path) => (await api.file(project, path)).content }).then((places) => {
        const main = mainSource(places), via = places.filter(p => p !== main).map(p => p.line ? `${p.file}:${p.line}` : p.file);
        return {...main, ...(via.length ? {via} : {})};
      });
      onPick({page: file.path, file: file.path, selector: d.selector, frame}, located);
    }
    const escape = (e: KeyboardEvent) => { if (e.key === 'Escape') done(); };
    // Typing the request ends picking, so the preview works normally again.
    const typing = (e: FocusEvent) => { if (e.target instanceof HTMLTextAreaElement) setToken(''); };
    const arm = () => target.postMessage({source:'pidesigner', type:'pick-element', token}, '*'); // sandbox has an opaque origin
    window.addEventListener('message', receive);
    window.addEventListener('keydown', escape);
    window.addEventListener('focusin', typing);
    element.addEventListener('load', arm);
    arm();
    element.focus();
    return () => {
      window.removeEventListener('message', receive); window.removeEventListener('keydown', escape);
      window.removeEventListener('focusin', typing);
      element.removeEventListener('load', arm);
      target.postMessage({source:'pidesigner', type:'pick-element', token:null}, '*');
    };
  }, [token, iframe, project, files, frame, page, app?.url, onPick, onDone]);
  // Picked elements stay numbered in the preview, also after it reloads.
  const marks = JSON.stringify(targets.map((t) => t.page === page ? t.selector : ''));
  useEffect(() => {
    const element = iframe.current;
    if (!element) return;
    const mark = () => element.contentWindow?.postMessage({source:'pidesigner', type:'mark-elements', selectors:JSON.parse(marks), scale}, '*');
    mark();
    element.addEventListener('load', mark);
    return () => element.removeEventListener('load', mark);
  }, [marks, scale, iframe, app?.url]);
  return <button ref={button} class="fit-button pick-element" aria-label={token ? 'Finish selecting elements' : 'Select elements to refine'} aria-pressed={!!token}
    title={token ? 'Click elements to add or remove them, or Tab and Enter. Escape finishes.' : 'Select elements to refine'}
    onClick={() => token ? done() : setToken(crypto.randomUUID())}><Icon name="message" size={16}/>{token ? `Done${targets.length ? ` (${targets.length})` : ''}` : 'Refine'}</button>;
}
