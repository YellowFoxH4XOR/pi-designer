import type { Frame } from './state';

/** An element picked in the preview. page and selector identify it; the rest says where it is written. */
export interface RefinementTarget {
  /** The previewed page. */ page: string;
  selector: string;
  frame: Frame;
  file: string;
  /** Line of the element in a React source file. */ line?: number;
  /** Its other places in the source, such as the shared component it renders through ("file:line"). */ via?: string[];
}

/** Single digits keep the numbers readable in the preview and the prompt short. */
export const MAX_TARGETS = 9;

export const sameTarget = (a: RefinementTarget, b: RefinementTarget) => a.page === b.page && a.selector === b.selector;

/** Adds a picked element, or removes it when it was already picked. */
export function toggleTarget(all: RefinementTarget[], target: RefinementTarget) {
  if (all.some((t) => sameTarget(t, target))) return all.filter((t) => !sameTarget(t, target));
  return all.length < MAX_TARGETS ? [...all, target] : all;
}

/** Such as "h2", for the element a selector ends in. */
export const targetTag = (t: RefinementTarget) => t.selector.split(' > ').pop()!.replace(/:.*$/, '');

export const targetPlace = (t: RefinementTarget) => (t.line ? `${t.file}:${t.line}` : t.file);

/** What the agent is told about the picked elements, after the user's own words. */
export function refinementNote(all: RefinementTarget[]) {
  if (!all.length) return '';
  const data = all.map(({ page: _, ...target }) => JSON.stringify(target));
  return all.length === 1 ? `\n\nSelected preview element (location data): ${data[0]}`
    : `\n\nSelected preview elements, by the numbers the user sees (location data):\n${data.map((d, i) => `${i + 1}. ${d}`).join('\n')}`;
}
