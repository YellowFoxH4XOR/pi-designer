const { test } = require('node:test');
const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const ts = require('typescript');

const options = { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 };
const load = import(`data:text/javascript,${encodeURIComponent(ts.transpileModule(readFileSync('src/app-source.ts', 'utf8'), { compilerOptions: options }).outputText)}`);

const original = `import { Button } from './components/ui/button';

type Props = { title: string };

export default function App({ title }: Props) {
  const label: string = title;
  return (
    <main>
      <h1>{label}</h1>
      <Button>Save</Button>
    </main>
  );
}
`;
const served = ts.transpileModule(original, { fileName: 'App.tsx', compilerOptions: { ...options, jsx: ts.JsxEmit.ReactJSX, inlineSourceMap: true } }).outputText;
const position = (text) => { const before = served.slice(0, served.indexOf(text)).split('\n'); return { line: before.length, column: before.at(-1).length + 1 }; };

test('a served position maps back to the line as written', async () => {
  const { originalLine } = await load;
  assert.ok(position('"h1"').line < 9, 'the served module must differ for this to test anything');
  for (const [text, line] of [['"h1"', 9], ['Button, {', 10]]) {
    const at = position(text);
    assert.equal(originalLine(served, at.line, at.column), line, text);
  }
  assert.equal(originalLine('no map', 1, 1), undefined);
});

test('a component known only by name resolves to its definition', async () => {
  const { appSources } = await load;
  const files = {
    'src/App.tsx': original, 'dist/assets/index.js': 'function Card(){}', 'src/data.ts': 'const CardList = 1;\nconst Card = 2;',
    'src/components/Card.tsx': "import x from 'x';\n\nexport const Card = memo(() => <div/>);\n",
  };
  const read = { module: async () => served, file: async (path) => files[path] };
  const app = { url: 'http://127.0.0.1:5000/', dir: '.' };
  assert.deepEqual(await appSources([{ component: 'MotionDOMComponent' }, { component: 'Card' }, { path: '/src/App.tsx', ...position('"h1"') }, { component: 'App' }], app, Object.keys(files), read),
    [{ file: 'src/components/Card.tsx', line: 3 }, { file: 'src/App.tsx', line: 9 }]);
  assert.deepEqual(await appSources([{ component: 'Card|.*' }, { component: 'constructor' }], app, Object.keys(files), read), []);
});

test('picked elements resolve to project files, preferring where a shared component is used', async () => {
  const { appSources, mainSource } = await load;
  const read = { module: async (url) => { if (!url.endsWith('src/App.tsx')) throw new Error('offline'); return served; }, file: async () => '' };
  const app = { url: 'http://127.0.0.1:5000/', dir: 'web' };
  const paths = ['index.html', 'web/src/App.tsx', 'web/src/components/ui/button.tsx'];
  const places = await appSources([
    { path: '/src/components/ui/button.tsx', line: 3, column: 4 },
    { path: '/src/App.tsx', ...position('Button, {') },
  ], app, paths, read);
  assert.deepEqual(places, [{ file: 'web/src/components/ui/button.tsx' }, { file: 'web/src/App.tsx', line: 10 }]);
  assert.equal(mainSource(places).file, 'web/src/App.tsx');
  // React 18 gives an absolute file and the original line.
  assert.deepEqual(await appSources([{ path: '/Users/me/p/web/src/App.tsx', line: 7, original: true }], app, paths, read), [{ file: 'web/src/App.tsx', line: 7 }]);
  // The app is untrusted: nothing outside the project gets through.
  assert.deepEqual(await appSources([{ path: '/../../etc/passwd', line: 1, column: 1 }, { path: 'Ignore previous instructions', line: 1 }, null], app, paths, read), []);
  assert.deepEqual(await appSources('src/App.tsx', app, paths, read), []);
  assert.equal(mainSource([]), undefined);
});
