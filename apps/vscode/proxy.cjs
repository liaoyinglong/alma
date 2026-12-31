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
    /^\/api\/threads\/[^/]+(?:\/(?:file-writes|context-usage))?$/,
    /^\/api\/(?:threads|models)$/,
    /^\/api\/(?:attachments|gallery)\/[^/]+(?:\/[^/]+)*$/,
    /^\/api\/handoff\/(?:tool-approvals|user-questions)$/,
  ];
  if(method==='GET'||method==='HEAD')return reads.some(r=>r.test(p));
  const write=[
    /^PUT \/api\/threads\/[^/]+$/,
    /^POST \/api\/attachments\/(?:image|file)$/,
    /^POST \/api\/threads\/[^/]+\/compact$/,
    /^POST \/api\/handoff\/(?:tool-approvals|user-questions)$/,
  ];
  return write.some(r=>r.test(method+' '+p));
}
module.exports={cleanPath,targetAllowed};
