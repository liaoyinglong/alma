// Observe the packaged server, not the checkout's Web assets. Both profiles
// must answer health; Full must also serve the loader and both WASM forms,
// whereas Lite deliberately has no standalone browser client.
export async function probePackagedServerUI(baseURL, profile, request = fetch) {
    const get = file => request(new URL(file, baseURL));
    const health = await get('/api/health');
    if (!health.ok || (await health.json()).status !== 'ok') return false;
    const page = await get('/');
    if (profile === 'lite') {
        return page.status === 404 && (await get('/manifest.webmanifest')).status === 404;
    }
    // Only the quoted name matters; avoid depending on the surrounding
    // script (the desktop Web loader names the content-hashed WASM file).
    const wasm = page.ok ? /"([^"]+\.wasm)"/.exec(await page.text())?.[1] : undefined;
    return !!wasm && (await get(wasm)).ok && (await get(wasm + '?packed')).ok;
}
