const { test } = require('node:test');
const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const ts = require('typescript');

const load = import(`data:text/javascript,${encodeURIComponent(ts.transpileModule(readFileSync('src/refinement.ts', 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText)}`);
const pick = (selector, more = {}) => ({ page: 'index.html', file: 'index.html', selector, frame: 'web', ...more });

test('picking adds elements, picking one again removes it, up to the limit', async () => {
  const { toggleTarget, MAX_TARGETS } = await load;
  let all = toggleTarget(toggleTarget([], pick('a')), pick('b'));
  assert.deepEqual(all.map((t) => t.selector), ['a', 'b']);
  // The place in the source is found later and must not make it another element.
  all = toggleTarget([{ ...all[0], file: 'src/App.tsx', line: 3 }, all[1]], pick('a'));
  assert.deepEqual(all.map((t) => t.selector), ['b']);
  assert.equal(toggleTarget(all, pick('b', { page: 'about.html' })).length, 2, 'the same address on another page is another element');
  for (let i = 0; i < 20; i++) all = toggleTarget(all, pick(`x${i}`));
  assert.equal(all.length, MAX_TARGETS);
  assert.equal(toggleTarget(all, pick('one more')), all);
  assert.equal(toggleTarget(all, pick('b')).length, MAX_TARGETS - 1);
});

test('the agent gets each element under the number the user sees', async () => {
  const { refinementNote, targetTag } = await load;
  const one = pick('html:nth-of-type(1) > h2:nth-of-type(3)', { file: 'src/Card.tsx', line: 4 });
  assert.equal(targetTag(one), 'h2');
  assert.equal(refinementNote([]), '');
  assert.equal(refinementNote([one]), '\n\nSelected preview element (location data): {"file":"src/Card.tsx","selector":"html:nth-of-type(1) > h2:nth-of-type(3)","frame":"web","line":4}');
  const lines = refinementNote([one, pick('p')]).trim().split('\n');
  assert.equal(lines.length, 3);
  assert.match(lines[1], /^1\. \{.*Card\.tsx/);
  assert.match(lines[2], /^2\. \{"file":"index\.html","selector":"p"/);
});
