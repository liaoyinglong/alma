// Uses the repository's existing Playwright dev dependency. Run from the
// repository root: pnpm exec node docs/design/chrome-visual-preview/test-preview.mjs
// CHROME_BIN may point to an already-installed Chromium.
// PREVIEW_SHOTS optionally selects a directory for PNGs.
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { createServer } from 'node:http';
import { mkdir, readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const require = createRequire(path.join(process.cwd(), 'package.json'));
const { chromium } = require('playwright');
const fixture = path.dirname(fileURLToPath(import.meta.url));
const files = new Map([
  ['/', ['index.html', 'text/html']],
  ['/preview.js', ['preview.js', 'text/javascript']],
  ['/preview.css', ['preview.css', 'text/css']],
]);
const server = createServer(async (req, res) => {
  const item = files.get(req.url);
  if (!item) { res.writeHead(404).end(); return; }
  res.writeHead(200, { 'Content-Type': item[1] });
  res.end(await readFile(path.join(fixture, item[0])));
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const origin = `http://127.0.0.1:${server.address().port}`;
let browser;
try {
  browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || undefined, args: ['--disable-dev-shm-usage'] });
  const shots = process.env.PREVIEW_SHOTS;
  if (shots) await mkdir(shots, { recursive: true });
  for (const [scheme, width] of [['light', 960], ['dark', 960], ['dark', 390]]) {
    const context = await browser.newContext({ colorScheme: scheme, reducedMotion: 'reduce', viewport: { width, height: width < 500 ? 750 : 760 } });
    // The design fixture must not contact any external service.
    const outside = [];
    await context.route('**/*', route => {
      if (route.request().url().startsWith(origin + '/')) return route.continue();
      outside.push(route.request().url());
      return route.abort();
    });
    const page = await context.newPage();
    const errors = [];
    page.on('pageerror', err => errors.push(err));
    await page.goto(origin);
    const overlay = page.locator('#presentation');
    const ring = page.locator('#ring');
    const label = page.locator('#action');
    await page.getByRole('button', { name: 'Replay preview' }).click();
    await label.waitFor({ state: 'visible' });
    assert.equal(await label.textContent(), 'Move pointer');
    await ring.waitFor({ state: 'visible' });
    assert.equal(await label.textContent(), 'Click');
    assert.equal(await overlay.evaluate(e => getComputedStyle(e).pointerEvents), 'none');
    assert.equal(await page.evaluate(() => document.activeElement.id), 'replay');
    if (shots) await page.screenshot({ path: path.join(shots, `${scheme}-${width}-full.png`), animations: 'disabled' });
    await page.getByRole('radio', { name: 'Minimal' }).check();
    await ring.waitFor({ state: 'visible' });
    assert.equal(await label.isVisible(), false);
    if (shots && width === 960 && scheme === 'light') {
      await page.screenshot({ path: path.join(shots, 'light-960-minimal.png'), animations: 'disabled' });
    }
    await page.getByRole('radio', { name: 'Off' }).check();
    assert.equal(await overlay.isVisible(), false);
    assert.equal(await page.getByRole('button', { name: 'Replay preview' }).isEnabled(), false);
    // A pending click phase must not resurrect the overlay after Off.
    await page.waitForTimeout(500);
    assert.equal(await overlay.isVisible(), false);
    if (shots && width === 960 && scheme === 'light') {
      await page.screenshot({ path: path.join(shots, 'light-960-off.png'), animations: 'disabled' });
    }
    await page.getByRole('radio', { name: 'Full' }).check();
    await ring.waitFor({ state: 'visible' });
    await overlay.waitFor({ state: 'hidden', timeout: 4000 });
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
    assert.equal(page.url(), origin + '/');
    assert.deepEqual(outside, []);
    assert.deepEqual(errors, []);
    await context.close();
    console.log(`PASS ${scheme} ${width}px: Full, Minimal, Off, focus, timeout, viewport, no external requests`);
  }
} finally {
  await browser?.close();
  await new Promise(resolve => server.close(resolve));
}
