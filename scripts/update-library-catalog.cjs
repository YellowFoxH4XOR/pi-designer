#!/usr/bin/env node
// Regenerates internal/knowledge/library_catalog.json: the fixed allowlist of
// per-component documentation the daemon downloads. Run it to pick up new
// upstream components, then review the diff; the app never discovers URLs itself.
//
//   node scripts/update-library-catalog.cjs
//
// Uses the unauthenticated GitHub API; set GITHUB_TOKEN if you hit its limit.
const fs = require('node:fs');
const path = require('node:path');

const OUT = path.join(__dirname, '../internal/knowledge/library_catalog.json');
const RAW = 'https://raw.githubusercontent.com/';
const headers = process.env.GITHUB_TOKEN ? { authorization: `Bearer ${process.env.GITHUB_TOKEN}` } : {};

async function tree(repo, pattern) {
  const res = await fetch(`https://api.github.com/repos/${repo}/git/trees/HEAD?recursive=1`, { headers });
  if (!res.ok) throw new Error(`${repo}: ${res.status}`);
  const { tree: files, truncated } = await res.json();
  if (truncated) throw new Error(`${repo}: truncated tree`);
  const found = files.map((f) => f.path.match(pattern)).filter(Boolean);
  if (!found.length) throw new Error(`${repo}: nothing matches ${pattern}`);
  return found;
}
const docs = (matches, url) => matches.map((m) => ({ id: m[1], url: url(m) })).sort((a, b) => (a.id < b.id ? -1 : 1));

async function baseUI() {
  const text = await (await fetch('https://base-ui.com/llms.txt')).text();
  const found = [...new Set(text.match(/https:\/\/base-ui\.com\/react\/(?:components|handbook|utils)\/[a-z-]+\.md/g))];
  if (found.length < 30) throw new Error('base-ui: unexpected llms.txt');
  return found.map((url) => ({ id: url.match(/([a-z-]+)\.md$/)[1], url })).sort((a, b) => (a.id < b.id ? -1 : 1));
}

const EMIL = {
  'pick-ui-library': 'pick-ui-library/SKILL', 'design-engineering': 'emil-design-eng/SKILL', animate: 'animate/SKILL', 'animate-recipes': 'animate/RECIPES',
  'animation-performance': 'animation-performance/SKILL', 'apple-design': 'apple-design/SKILL', choreograph: 'choreograph/SKILL', 'choreograph-recipes': 'choreograph/RECIPES',
  gestures: 'gestures/SKILL', 'interrupt-ui': 'interrupt-ui/SKILL', 'layout-shift': 'fix-layout-shift/SKILL', 'animation-standards': 'review-animations/STANDARDS',
};
const NF = `${RAW}barvian/number-flow/main/site/src/pages/%5B...framework%5D/`;

(async () => {
  const [base, shadcn, radix, magic, rare, beautiful] = await Promise.all([
    baseUI(),
    tree('shadcn-ui/ui', /^apps\/v4\/content\/docs\/components\/base\/([a-z-]+)\.mdx$/),
    tree('radix-ui/website', /^data\/primitives\/docs\/((?:components|guides|utilities)\/([a-z-]+))\.mdx$/),
    tree('magicuidesign/magicui', /^apps\/www\/content\/docs\/components\/(?!index\.)([a-z0-9-]+)\.mdx$/),
    tree('swamimalode07/rare-ui', /^components\/ui\/([a-z-]+)\.tsx$/),
    tree('TurboKach/ai-native-react-components', /^components\/([a-z-]+)\.tsx$/),
  ]);
  const libraries = [
    { id: 'base-ui', name: 'Base UI', url: 'https://base-ui.com/', license: 'MIT', trim: 'base-ui', docs: base },
    { id: 'shadcn', name: 'shadcn/ui (Base UI variants)', url: 'https://ui.shadcn.com/', license: 'MIT', docs: docs(shadcn, (m) => `https://ui.shadcn.com/docs/components/base/${m[1]}.md`) },
    { id: 'radix', name: 'Radix Primitives', url: 'https://www.radix-ui.com/', license: 'MIT', docs: radix.map((m) => ({ id: m[2], url: `${RAW}radix-ui/website/main/${m[0]}` })).sort((a, b) => (a.id < b.id ? -1 : 1)) },
    { id: 'sonner', name: 'Sonner', url: 'https://sonner.emilkowal.ski/', license: 'MIT', docs: [
      { id: 'api', url: `${RAW}emilkowalski/skills/main/skills/ask-sonner/API.md` }, { id: 'guide', url: `${RAW}emilkowalski/skills/main/skills/ask-sonner/SKILL.md` }] },
    { id: 'cmdk', name: 'cmdk', url: 'https://cmdk.paco.me/', license: 'MIT', docs: [{ id: 'readme', url: `${RAW}dip/cmdk/main/README.md` }] },
    { id: 'number-flow', name: 'NumberFlow', url: 'https://number-flow.barvian.me/', license: 'MIT', trim: 'number-flow', docs: [
      { id: 'docs', url: `${NF}index.mdx` },
      ...['Activity', 'Countdown', 'Group', 'Input', 'Motion', 'Slider'].map((n) => ({ id: `example-${n.toLowerCase()}`, url: `${NF}examples/_${n}/react/Component.tsx`, code: true }))] },
    { id: 'emil', name: 'Emil Kowalski skills', url: 'https://github.com/emilkowalski/skills', license: 'MIT', docs: Object.entries(EMIL).map(([id, file]) => ({ id, url: `${RAW}emilkowalski/skills/main/skills/${file}.md` })) },
    { id: 'magicui', name: 'Magic UI', url: 'https://magicui.design/', license: 'MIT', docs: docs(magic, (m) => `https://magicui.design/docs/components/${m[1]}.md`) },
    { id: 'rareui', name: 'RareUI', url: 'https://rareui.com/', license: 'MIT + Commons Clause + attribution', note: 'Shipping any of this code requires a visible credit link to https://rareui.com, keeps its copyright notice, and forbids porting it or reselling the component.', docs: docs(rare, (m) => `${RAW}swamimalode07/rare-ui/main/${m[0]}`).map((d) => ({ ...d, code: true })) },
    { id: 'beautiful-ui', name: 'Beautiful UI', url: 'https://www.beautifului.dev/', license: 'MIT', note: 'Source mirror at github.com/TurboKach/ai-native-react-components. Components play their own demo loop: wire them to real state.', docs: docs(beautiful, (m) => `${RAW}TurboKach/ai-native-react-components/main/${m[0]}`).map((d) => ({ ...d, code: true })) },
  ];
  for (const lib of libraries) {
    const ids = new Set(lib.docs.map((d) => d.id));
    if (ids.size !== lib.docs.length) throw new Error(`${lib.id}: duplicate doc ids`);
    console.log(`${lib.id}: ${lib.docs.length}`);
  }
  fs.writeFileSync(OUT, `${JSON.stringify(libraries, null, 1)}\n`);
})().catch((e) => { console.error(e.message); process.exit(1); });
