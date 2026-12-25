import { useCallback, useEffect, useState } from 'react';

/**
 * State that survives a reload where the browser allows it. πDesigner's preview
 * blocks storage, so there it lasts until the page reloads. Use this instead of
 * localStorage, which throws in the preview and would blank the page.
 */
export function useStoredState<T>(key: string, initial: T) {
  const [value, setValue] = useState<T>(() => {
    try {
      const saved = localStorage.getItem(key);
      return saved === null ? initial : (JSON.parse(saved) as T);
    } catch {
      return initial;
    }
  });
  useEffect(() => {
    try {
      localStorage.setItem(key, JSON.stringify(value));
    } catch {
      // Storage is unavailable; the value stays in memory.
    }
  }, [key, value]);
  return [value, setValue] as const;
}

function currentRoute() {
  const hash = window.location.hash.slice(1);
  try {
    return decodeURI(hash) || '/';
  } catch {
    return hash; // a stray % is not worth a blank page
  }
}

/** The current screen, kept in the URL hash so Back, reload and links work in a single-file build. */
export function useRoute() {
  const [route, setRoute] = useState(currentRoute);
  useEffect(() => {
    const update = () => setRoute(currentRoute());
    window.addEventListener('hashchange', update);
    return () => window.removeEventListener('hashchange', update);
  }, []);
  const navigate = useCallback((to: string) => {
    window.location.hash = to;
  }, []);
  return [route, navigate] as const;
}
