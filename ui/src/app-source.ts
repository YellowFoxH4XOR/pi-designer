export interface SourcePlace { file: string; line?: number }
export interface LiveApp { url: string; /** Project-relative app directory, "." for the root. */ dir: string }

export interface Readers {
  /** A module as the dev server serves it. */ module: (url: string) => Promise<string>;
  /** A project file as written. */ file: (path: string) => Promise<string>;
}

/**
 * Turns what React reports about a picked element into project files and
 * lines, nearest first. The app is untrusted: only files of the project count.
 */
export async function appSources(raw: unknown, app: LiveApp, paths: string[], read: Readers): Promise<SourcePlace[]> {
  if (!Array.isArray(raw)) return [];
  const root = app.dir && app.dir !== '.' ? `${app.dir}/` : '';
  let sources: Promise<[string, string][]> | undefined;
  const places = await Promise.all(raw.slice(0, 12).map(async (s): Promise<SourcePlace & { definition?: true } | null> => {
    if (typeof s?.component === 'string') { // only the component's name is known
      if (!/^[A-Z][\w$]{0,80}$/.test(s.component)) return null;
      sources ??= Promise.all(paths.filter((p) => p.startsWith(root) && !p.startsWith(`${root}dist/`) && /\.[jt]sx?$/.test(p)).slice(0, 200)
        .map(async (p): Promise<[string, string]> => [p, await read.file(p).catch(() => '')]));
      return definition(s.component, await sources);
    }
    if (typeof s?.path !== 'string' || s.path.length > 1024 || !Number.isInteger(s.line) || s.line < 1) return null;
    if (s.original) { // React 18 reports the absolute file and the line as written
      const file = paths.filter((p) => s.path.endsWith(`/${p}`)).sort((a, b) => b.length - a.length)[0];
      return file ? { file, line: s.line } : null;
    }
    const relative = s.path.replace(/^\//, ''), file = root + relative;
    if (!paths.includes(file)) return null;
    const line = Number.isInteger(s.column) ? await read.module(app.url + relative).then((code) => originalLine(code, s.line, s.column)).catch(() => undefined) : undefined;
    return line ? { file, line } : { file };
  }));
  const out: SourcePlace[] = [];
  for (const place of places) {
    if (!place || out.some((p) => p.file === place.file && (place.definition || p.line === place.line))) continue;
    out.push(place.line ? { file: place.file, line: place.line } : { file: place.file });
  }
  return out.slice(0, 3);
}

/** Where a component is defined, preferring the file named after it. */
function definition(name: string, sources: [string, string][]) {
  const pattern = new RegExp(`^\\s*(?:export\\s+)?(?:default\\s+)?(?:async\\s+)?(?:function|const|let|var|class)\\s+${name.replaceAll('$', '\\$')}(?![\\w$])`, 'm');
  const found = sources.flatMap(([file, code]) => {
    const at = code.match(pattern);
    return at ? [{ file, line: code.slice(0, at.index! + at[0].length).split('\n').length, definition: true as const }] : [];
  });
  return found.find((f) => f.file.replace(/^.*\/|\.[^.]+$/g, '').toLowerCase() === name.toLowerCase()) || found[0] || null;
}

/** The place to change: where the page uses a shared UI component, rather than the component itself. */
export function mainSource(places: SourcePlace[]) {
  return places.find((p) => !/(^|\/)components\/ui\//.test(p.file)) || places[0];
}

export async function readModule(url: string) {
  const r = await fetch(url, { signal: AbortSignal.timeout(2000) });
  if (!r.ok) throw new Error(String(r.status));
  return r.text();
}

const DIGITS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';

/** Maps a 1-based position in a served module to its source line, using the inline source map Vite adds. */
export function originalLine(code: string, line: number, column: number): number | undefined {
  const map = [...code.matchAll(/\/\/# sourceMappingURL=data:application\/json;(?:charset=[\w-]+;)?base64,([\w+/=]+)/g)].at(-1);
  if (!map) return undefined;
  const mappings = JSON.parse(atob(map[1])).mappings;
  if (typeof mappings !== 'string') return undefined;
  let source = 0, found: number | undefined;
  const rows = mappings.split(';');
  for (let row = 0; row < rows.length && row < line; row++) {
    let at = 0;
    for (const segment of rows[row].split(',')) {
      const fields: number[] = [];
      let value = 0, shift = 0;
      for (const c of segment) {
        const digit = DIGITS.indexOf(c);
        value += (digit & 31) << shift;
        if (digit & 32) { shift += 5; continue; }
        fields.push(value & 1 ? -(value >> 1) : value >> 1);
        value = shift = 0;
      }
      at += fields[0] || 0;
      if (fields.length < 4) continue;
      source += fields[2];
      if (row === line - 1 && (found === undefined || at <= column - 1)) found = source + 1;
    }
  }
  return found;
}
