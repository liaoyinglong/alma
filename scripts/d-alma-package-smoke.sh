#!/usr/bin/env bash
# Only run in a CI-created, loopback-only network namespace. Validate the
# actual branded foreground server entry, including a real lazy Node wake.
set -euo pipefail
[[ "${ALMA_ISOLATED_CI:-}" == 1 ]]
[[ "$(ip -o link show | awk -F ': ' '{print $2}')" == lo && -z "$(ip route show default)" ]]
exe=$(realpath "$1")
node=$(realpath "$2")
sandbox=$(mktemp -d)
pid=""
cleanup() {
  if [[ -n "$pid" ]]; then
    # Own, isolated process group; no global name matching or port killing.
    kill -TERM -- "-$pid" 2>/dev/null || true
    for i in $(seq 1 50); do kill -0 "$pid" 2>/dev/null || break; sleep .1; done
    if kill -0 "$pid" 2>/dev/null; then kill -KILL -- "-$pid" 2>/dev/null || true; fi
    wait "$pid" || true
  fi
  cat "$sandbox/server.log"
  rm -rf "$sandbox"
}
trap cleanup EXIT
mkdir -p "$sandbox/home" "$sandbox/data"
export HOME="$sandbox/home" XDG_CONFIG_HOME="$sandbox/home/config" XDG_DATA_HOME="$sandbox/home/data"
export ALMA_DATA_DIR="$sandbox/data" ALMA_PORT=23011 ALMA_LITE=1 ALMA_GO_LAZY_NODE=1
export ALMA_TEST_AUTH_BASE=http://127.0.0.1:9 ALMA_TEST_MODELS_DEV="" ALMA_AUTO_UPDATE=0
export ALMA_UPDATE_URL=http://127.0.0.1:9 ALMA_SERVER_UPDATE_URL=http://127.0.0.1:9/release.json
# This is the normal packaged command, not the Go-only screenshot test.
setsid "$exe" --serve-shared >"$sandbox/server.log" 2>&1 &
pid=$!
"$node" --input-type=module - <<'JS'
import assert from 'node:assert/strict';
const base = 'http://127.0.0.1:23011';
async function request(path, method='GET', body, expect=200, timeout=60_000) {
  const res = await fetch(base+path, {
    method, headers: {'content-type':'application/json'},
    ...(body === undefined ? {} : {body:JSON.stringify(body)}),
    signal:AbortSignal.timeout(timeout)
  });
  assert.equal(res.status,expect,`${method} ${path}`);
  return res.json();
}
let health;
for (let n=0;n<200;n++) {
  try { health=await request('/api/health','GET',undefined,200,1000); if (health.status==='ok') break; } catch {}
  await new Promise(r=>setTimeout(r,200));
}
assert.equal(health?.status,'ok');
assert.equal(health.dAlmaShared,true);
assert.equal(health.dataDir,process.env.ALMA_DATA_DIR);
assert.ok(health.version && health.version===health.goVersion);
const row=await request('/api/threads','POST',{title:'Packaged shared conversation'},201);
assert.ok(row.id);
// The native chat UI asks this metadata route. It is one of the actual
// lazy-Node proxy routes. It may be disabled in some profiles; either an
// ordinary response or a deliberate 404 must arrive, not a hung server.
const metadata=await fetch(base+'/api/legion/ops',{signal:AbortSignal.timeout(60_000)});
assert.ok([200,404].includes(metadata.status),`metadata route: ${metadata.status}`);
await metadata.text();
const sockets=[];
function connect() {
  const ws = new WebSocket('ws://127.0.0.1:23011/ws/threads');
  sockets.push(ws);
  return new Promise((resolve,reject)=>{
    const timeout=setTimeout(()=>reject(new Error('no actual generating_snapshot')),30000);
    ws.addEventListener('message',event=>{
      try {
        if (JSON.parse(event.data).type==='generating_snapshot') {
          clearTimeout(timeout); resolve(ws);
        }
      } catch(e){clearTimeout(timeout); reject(e)}
    });
    ws.addEventListener('error',()=>{clearTimeout(timeout); reject(new Error('socket error'))},{once:true});
    ws.addEventListener('close',()=>{clearTimeout(timeout); reject(new Error('socket closed before snapshot'))},{once:true});
  });
}
try {
  const [a,b]=await Promise.all([connect(),connect()]);
  const detail=await request('/api/threads/'+encodeURIComponent(row.id));
  assert.equal(detail.id,row.id);
  assert.ok(Array.isArray(detail.messages));
  a.close();
  await request('/api/threads/'+encodeURIComponent(row.id),'PUT',{title:'Shared after first client closes'});
  assert.equal((await request('/api/threads/'+encodeURIComponent(row.id))).title,'Shared after first client closes');
  assert.equal(b.readyState,WebSocket.OPEN);
  console.log('Actual packaged D-Alma shared server: Go health, real Node wake, two WebSocket snapshots, shared thread history PASS');
} finally { for (const ws of sockets) ws.close(); }
JS
grep -F '[alma-server] Node server started (pid ' "$sandbox/server.log"
# Stop only the process group created above; confirm normal backend termination.
kill -TERM -- "-$pid"
for i in $(seq 1 100); do kill -0 "$pid" 2>/dev/null || break; sleep .1; done
if kill -0 "$pid" 2>/dev/null; then
  echo "Standalone server failed to terminate in 10s" >&2; exit 1
fi
wait "$pid" || true
pid=""
