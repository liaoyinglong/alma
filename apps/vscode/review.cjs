const path=require('node:path');
function formatReview(items){
  if(!items.length)return '';
  return 'Please review these code comments:\n\n'+items.map(c=>{
    const loc=c.path+':'+c.line+(c.endLine!==c.line?'-'+c.endLine:'')+(c.side?' ('+c.side+')':'');
    return loc+'\n'+(c.code?'\n'+c.code.split('\n').map(s=>'    '+s).join('\n')+'\n':'')+'\n'+c.comment
  }).join('\n\n');
}
function splitLocation(raw){
  let value=String(raw||'').trim().replace(/^<|>$/g,'');
  if(!value||value.includes('\0')||value.includes('\n')||/^(https?|command|data|vscode):/i.test(value))return null;
  if(value.startsWith('file://')){try{value=require('node:url').fileURLToPath(value)}catch{return null}}
  const m=value.match(/(?::(\d+)(?::(\d+))?|#L(\d+))$/);if(m)value=value.slice(0,m.index);
  if(value.startsWith('\\\\')||value.startsWith('//')||value.startsWith('~'))return null;
  return {value,line:Math.max(1,Math.min(1e7,Number(m?.[1]||m?.[3]||1))),col:Math.max(1,Math.min(1e6,Number(m?.[2]||1)))};
}
function contained(root,file){const r=path.relative(root,file);return r!=='..'&&!r.startsWith('..'+path.sep)&&!path.isAbsolute(r)}
module.exports={formatReview,splitLocation,contained};
