import assert from 'node:assert/strict';
import test from 'node:test';
import { probePackagedServerUI } from './package-smoke-ui.mjs';

const BASE = 'http://localhost:1/';
const health = new Response('{"status":"ok"}');

function fixture(table) {
    return async url => {
        const value = table[url.pathname + url.search];
        assert.ok(value, 'Unexpected smoke request ' + url.pathname + url.search);
        return value.clone();
    };
}
test('Lite accepts real health plus absent Web; rejects accidentally shipped loader or manifest', async () => {
    const table = {
        '/api/health': health,
        '/': new Response('Not Found', { status: 404 }),
        '/manifest.webmanifest': new Response('Not Found', { status: 404 }),
    };
    assert.equal(await probePackagedServerUI(BASE, 'lite', fixture(table)), true);
    table['/'] = new Response('<html>accidental Full loader</html>');
    assert.equal(await probePackagedServerUI(BASE, 'lite', fixture(table)), false);
    table['/'] = new Response(null, { status: 404 });
    table['/manifest.webmanifest'] = new Response('{}');
    assert.equal(await probePackagedServerUI(BASE, 'lite', fixture(table)), false);
    table['/api/health'] = new Response('{"status":"error"}');
    assert.equal(await probePackagedServerUI(BASE, 'lite', fixture(table)), false);
});
test('Full still requires healthy API, loader, WASM and packed WASM responses', async () => {
    const table = {
        '/api/health': health,
        '/': new Response('<script>load("alma.fixture.wasm")</script>'),
        '/alma.fixture.wasm': new Response('fixture Wasm'),
        '/alma.fixture.wasm?packed': new Response('fixture packed Wasm'),
    };
    assert.equal(await probePackagedServerUI(BASE, 'full', fixture(table)), true);
    table['/alma.fixture.wasm?packed'] = new Response(null, { status: 404 });
    assert.equal(await probePackagedServerUI(BASE, 'full', fixture(table)), false);
    table['/alma.fixture.wasm?packed'] = new Response('fixture packed Wasm');
    table['/alma.fixture.wasm'] = new Response(null, { status: 404 });
    assert.equal(await probePackagedServerUI(BASE, 'full', fixture(table)), false);
    table['/'] = new Response(null, { status: 404 });
    assert.equal(await probePackagedServerUI(BASE, 'full', fixture(table)), false);
});
