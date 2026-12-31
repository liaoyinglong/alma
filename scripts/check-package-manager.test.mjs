import assert from 'node:assert/strict';
import test from 'node:test';
import { violations } from './check-package-manager.mjs';
test('detects realistic first-party command boundaries without banning npm registry/examples',()=>{
    for(const bad of ['npm ci','CI=1 npm rebuild','cd src && npx tsc','x; yarn install','bun install','echo ok\nnpm run build','(cd dir && npm ci)','npm.cmd install'])assert.equal(violations(bad),true,bad);
    for(const good of ['pnpm install','pnpm exec npm-check-updates','echo npm install','node script.mjs','https://registry.npmjs.org','pnpm dlx wrangler@4.156.0','echo "npm is a registry"'])assert.equal(violations(good),false,good);
});
