import assert from 'node:assert/strict';
import test from 'node:test';
import { violations, extensionPackageIssues } from './check-package-manager.mjs';
test('detects realistic first-party command boundaries without banning npm registry/examples',()=>{
    for(const bad of ['npm ci','CI=1 npm rebuild','cd src && npx tsc','x; yarn install','bun install','echo ok\nnpm run build','(cd dir && npm ci)','npm.cmd install'])assert.equal(violations(bad),true,bad);
    for(const good of ['pnpm install','pnpm exec npm-check-updates','echo npm install','node script.mjs','https://registry.npmjs.org','pnpm dlx wrangler@4.156.0','echo "npm is a registry"'])assert.equal(violations(good),false,good);
});

test('future extension manifests must use the root pnpm pin and pnpm build scripts',()=>{
    const pinned='pnpm@10.14.0';
    assert.deepEqual(extensionPackageIssues({packageManager:pinned,scripts:{build:'node build.js',deps:'pnpm install --frozen-lockfile'}},pinned),[]);
    assert.deepEqual(extensionPackageIssues({packageManager:'npm@11',scripts:{build:'npx esbuild',deps:'npm install'}},pinned),['packageManager must equal pnpm@10.14.0','scripts.build','scripts.deps']);
    assert.deepEqual(extensionPackageIssues({scripts:{build:'pnpm exec esbuild'}},pinned),['packageManager must equal pnpm@10.14.0']);
});
