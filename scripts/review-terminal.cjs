#!/usr/bin/env node
// Real daemon + browser with a fixture CLI on PATH: pick an agent, start it
// from Home, follow it live, prompt it, reload, close and reopen. No accounts
// or inference. Needs bin/pidesigner and ui/dist.
const { spawn } = require('node:child_process');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const assert = require('node:assert/strict');
(async () => {
  const root = path.resolve(__dirname, '..');
  const { chromium } = require('../ui/node_modules/playwright-core');
  const tmp = await fs.mkdtemp(path.join(os.tmpdir(), 'pi-terminal-review-'));
  const bin = path.join(tmp, 'bin'), home = path.join(tmp, 'home');
  await fs.mkdir(bin); await fs.mkdir(home);
  for (const name of ['claude', 'codex', 'pi']) await fs.symlink(path.join(root, 'scripts/fixtures/agent-cli.sh'), path.join(bin, name));
  const out = path.join(root, '.impeccable/review'); await fs.mkdir(out, { recursive: true });
  const child = spawn(path.join(root, 'bin/pidesigner'), ['--port', '0', '--print-url', '--data', path.join(tmp, 'data'), '--content', path.join(root, 'content'), '--ui', path.join(root, 'ui/dist'), '--pi', path.join(bin, 'pi')],
    { stdio: ['ignore', 'pipe', 'pipe'], env: { ...process.env, HOME: home, SHELL: '/usr/bin/false', PATH: `${bin}:${process.env.PATH}` } });
  let logs = ''; child.stderr.on('data', (b) => { logs += b; });
  let browser;
  const pass = (name) => console.log('PASS', name);
  try {
    const base = await new Promise((resolve, reject) => {
      let text = ''; const timer = setTimeout(() => reject(Error('daemon startup timeout')), 15000);
      child.stdout.on('data', (b) => { text += b; const m = text.match(/PIDESIGNER_READY (\S+)/); if (m) { clearTimeout(timer); resolve(m[1]); } });
      child.once('error', reject);
    });
    browser = await chromium.launch({ headless: true, executablePath: process.env.CHROME_PATH || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' });
    const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
    page.setDefaultTimeout(6000);
    const problems = []; page.on('pageerror', (e) => problems.push(String(e)));
    const screen = () => page.locator('.xterm-rows').innerText();
    const shows = (text) => page.waitForFunction((t) => (document.querySelector('.xterm-rows')?.textContent || '').replace(/\s/g, '').includes(t.replace(/\s/g, '')), text);
    const shot = (name) => page.screenshot({ path: path.join(out, `terminal-${name}.png`) });

    await page.goto(`${base}/#home`);
    await page.getByRole('button', { name: 'Agent: pi' }).click();
    const dialog = page.getByRole('dialog', { name: 'Choose an agent' });
    await dialog.getByText('Claude Code').waitFor();
    await shot('picker');
    await dialog.getByRole('button', { name: /Claude Code/ }).click();
    await page.getByRole('button', { name: 'Agent: Claude Code' }).waitFor();
    pass('installed agents can be chosen');
    await shot('home');

    await page.locator('#home-prompt').fill('Design a page BUILD_PAGE');
    await page.getByRole('button', { name: 'Create prototype' }).click();
    await shows('WROTE index.html');
    await page.frameLocator('.preview-pane iframe').first().getByText('Built in the terminal').waitFor();
    pass('a brief from Home runs in the terminal and the preview shows its files');
    await shot('studio');

    await page.locator('.terminal-host').click();
    await page.keyboard.type('typed by hand'); await page.keyboard.press('Enter');
    await shows('GOT[typed by hand]');
    await page.locator('#studio-prompt').fill('make it blue');
    await page.getByRole('button', { name: 'Send message' }).click();
    await shows('make it blue');
    pass('typing and composer prompts both reach the CLI');

    await page.getByRole('button', { name: 'History' }).click();
    await page.locator('.message-user').getByText('make it blue').waitFor();
    await page.getByRole('button', { name: 'Terminal', exact: true }).click();
    await page.reload();
    await shows('GOT[typed by hand]');
    assert.ok(!/\d;\d+c|rgb:/.test(await screen()), 'the replay must not type query answers into the CLI');
    pass('history keeps prompts; a reload reconnects to the same terminal');

    const box = await page.locator('.terminal-host').boundingBox();
    const rows = await page.locator('.xterm-screen').boundingBox();
    assert.ok(rows.width <= box.width + 1 && rows.height <= box.height + 1, 'terminal overflows its pane');
    await page.setViewportSize({ width: 1024, height: 700 }); await page.waitForTimeout(300);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false, 'page scrolls sideways');
    await shot('compact');
    await page.setViewportSize({ width: 1440, height: 900 });
    pass('the terminal fits its pane at normal and compact widths');

    await page.getByRole('button', { name: 'Close terminal' }).click();
    await page.getByRole('button', { name: 'Reopen' }).waitFor();
    await page.locator('.version-nav option[value="1"]').waitFor({ state: 'attached' });
    await page.getByRole('button', { name: 'Reopen' }).click();
    await page.getByText('Running', { exact: true }).waitFor();
    pass('closing saves a version and the terminal can be reopened');

    await page.getByRole('button', { name: 'Select elements to refine' }).click();
    await page.frameLocator('.preview-pane iframe').first().getByText('Built in the terminal').click();
    await page.locator('.refinement-target').waitFor();
    await page.frameLocator('.preview-pane iframe').first().locator('[data-pidesigner-mark="1"]').waitFor();
    await page.locator('#studio-prompt').fill('tighten this heading');
    await page.getByRole('button', { name: 'Send message' }).click();
    await shows('tighten this heading');
    await page.locator('.refinement-target').waitFor({ state: 'detached' });
    pass('a picked element is sent to the terminal');

    const activity = await (await fetch(`${base}/api/activity`)).json();
    assert.deepEqual(activity.activities.map((a) => a.label), ['Claude Code is open']);
    await page.goto(`${base}/#home`);
    await page.locator('.project-status').first().getByText('Claude Code is open').waitFor();
    await shot('home-open');
    await page.getByRole('button', { name: 'Agent: Claude Code' }).click();
    await dialog.getByRole('button', { name: /^pi\b/ }).click();
    await page.getByRole('button', { name: 'Agent: pi' }).waitFor();
    await page.locator('#home-prompt').fill('Second design BUILD_PAGE');
    await page.getByRole('button', { name: 'Create prototype' }).click();
    await shows('FIXTURE pi in');
    await shows('WROTE index.html');
    await page.frameLocator('.preview-pane iframe').first().getByText('Built in the terminal').waitFor();
    await shot('pi');
    pass('pi runs in the terminal like every other agent, beside another project');

    await page.goto(`${base}/#settings`);
    await page.getByRole('heading', { name: 'Your workspace', exact: true }).waitFor();
    await shot('settings');
    assert.deepEqual(problems, []);
  } catch (e) { console.error(logs.split('\n').slice(-15).join('\n')); throw e; }
  finally {
    await browser?.close(); child.kill('SIGTERM');
    await new Promise((r) => { child.once('exit', r); setTimeout(r, 5000); });
    await fs.rm(tmp, { recursive: true, force: true });
  }
})().catch((e) => { console.error(e); process.exit(1); });
