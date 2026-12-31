// Actual local Go server, actual unpacked MV3 extension, actual alma CLI.
// This fixture never uses the ordinary Chrome profile, never opens an
// external site and never sends a real user action.
import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import fs from 'node:fs/promises';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { promisify } from 'node:util';
import { chromium } from 'playwright';

const [base, extension] = process.argv.slice(2);
assert.match(base ?? '', /^http:\/\/127\.0\.0\.1:\d+$/);
const root = await fs.mkdtemp(path.join(os.tmpdir(), 'd-alma-chrome-fixture-'));
const site = http.createServer((req, res) => {
    res.setHeader('content-type', 'text/html');
    res.end(req.url === '/mine'
        ? '<title>Fixture mine</title><textarea id="draft"></textarea>'
        : '<title>Fixture work</title><h1>Synthetic fixture</h1><button id="append" onclick="document.getElementById(\'result\').textContent=\'clicked fixture\'">Append</button><p id="result">before</p>');
});
await new Promise(r => site.listen(0,'127.0.0.1',r));
const local = `http://127.0.0.1:${site.address().port}`;
const cli = async (...args) => {
    const { stdout } = await promisify(execFile)(process.execPath, [path.resolve('bin/alma'), 'browser', ...args], {
        env: { ...process.env, ALMA_API_URL:base, ALMA_THREAD_ID:'fixture-thread', ALMA_MESSAGE_ID:'' },
        timeout:30000,
    });
    return stdout;
};
let ctx;
try {
    ctx = await chromium.launchPersistentContext(path.join(root,'profile'), {
        channel:'chromium',
        headless:true,
        viewport:{width:1000,height:750},
        args:[`--disable-extensions-except=${extension}`,`--load-extension=${extension}`],
    });
    const mine = ctx.pages()[0] ?? await ctx.newPage();
    await mine.goto(local+'/mine');
    await mine.locator('#draft').fill('untouched synthetic draft');
    await mine.bringToFront();
    for (let i=0;i<100;i++) {
        const status = await (await fetch(base+'/api/chrome-relay/status')).json();
        if (status.connected) break;
        if (i===99) throw Error('isolated extension never connected');
        await new Promise(r=>setTimeout(r,200));
    }
    assert.match(await cli('status'), /connected/i);
    assert.match(await cli('open',local+'/work'), /Synthetic fixture|Fixture work/);
    await cli('click','#append');
    assert.match(await cli('snapshot'), /clicked fixture/);
    assert.match(await cli('tabs'), /Fixture work/);
    assert.equal(await mine.locator('#draft').inputValue(),'untouched synthetic draft');
    assert.equal(mine.url(),local+'/mine');
    await cli('close');
    assert.equal(await mine.locator('#draft').inputValue(),'untouched synthetic draft');
    console.log('actual Go + MV3 extension + alma browser CLI: connected/open/click/snapshot/tabs/close; original synthetic tab untouched');
} finally {
    await ctx?.close();
    await new Promise(r=>site.close(r));
    await fs.rm(root,{recursive:true,force:true});
}
