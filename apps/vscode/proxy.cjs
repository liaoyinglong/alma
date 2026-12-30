// Route policy shared by the extension host transport. No listener or iframe proxy.
function cleanPath(raw,prefix){
  const q=raw.indexOf('?'), p=q<0?raw:raw.slice(0,q);
  if(!p.startsWith(prefix)) return null;
  let decoded;try{decoded=decodeURIComponent(p.slice(prefix.length))}catch{return null}
  if(/%2f|%5c/i.test(p)||/[\x00-\x1f\x7f]/.test(decoded)||decoded.includes('\\')||decoded.includes('\0')||decoded.split('/').some(x=>x==='.'||x==='..'))return null;
  return '/'+p.slice(prefix.length)+(q<0?'':raw.slice(q));
}
function targetAllowed(route,method){
  let p;
  try { p=decodeURIComponent(route.split('?')[0]); } catch { return false }
  if(/%(?:2e|2f|5c)|[\x00-\x1f\x7f]/i.test(p)||p.includes('//')||p.split('/').some(v=>v==='.'||v==='..'))return false;
  const reads=[
    /^\/api\/(?:threads|messages|side-chats|models|settings|providers|tool-model|skills|prompts|search|refs|attachments|gallery|files-abs|files-abs-binary|handoff|workspaces|mcp-client|acp|usage)(?:\/|$)/
  ];
  if(/^\/api\/(?:providers|settings)\//.test(p))return false; // no keys, OAuth or settings subroutes
  if(method==='GET'||method==='HEAD')return reads.some(r=>r.test(p));
  const write=[
    /^(?:POST) \/api\/threads$/,
    /^(?:POST|PUT|DELETE) \/api\/threads\/[^/]+(?:\/(?:read|branch|activate|compact|regenerate-title|dedupe-replies|context-images|scheduled-send|sidebar-pin))?$/,
    /^(?:POST|DELETE) \/api\/messages\/[^/]+(?:\/(?:reactions|switch-version))?$/,
    /^POST \/api\/attachments\/(?:image|file|chunk|chunk\/finish)$/,
    /^(?:POST|PUT|DELETE) \/api\/handoff\/(?:tool-approvals(?:\/grants)?|user-questions)$/,
    /^POST \/api\/(?:prompt\/optimize|refs\/resolve|refs\/unlink)$/,
  ];
  return write.some(r=>r.test(method+' '+p));
}
module.exports={cleanPath,targetAllowed};
