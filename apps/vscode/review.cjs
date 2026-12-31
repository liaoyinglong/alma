const path=require('node:path');
function dedent(code){
  const lines=String(code).replace(/\t/g,'  ').split('\n');
  const indents=lines.filter(l=>l.trim()).map(l=>l.match(/^ */)[0].length);
  const min=indents.length?Math.min(...indents):0;
  return min?lines.map(l=>l.slice(min)).join('\n'):lines.join('\n');
}
function formatReview(items){
  if(!items.length)return '';
  return 'Code review comments:\n\n'+items.map((c,idx)=>{
    const side=c.side&&c.side!=='current'?' ('+c.side+')':'';
    const loc=c.path+':'+c.line+(c.endLine!==c.line?'-'+c.endLine:'')+side;
    const code=c.code?'\n   ```\n'+dedent(c.code).split('\n').map(l=>'   '+l).join('\n')+'\n   ```':'';
    return `${idx+1}. ${loc}${code}\n   ${c.comment}`;
  }).join('\n\n');
}
const {parseReference}=require('./link-reference.cjs');
const splitLocation=raw=>parseReference(raw,false); // existing tool/diff targets can be extensionless
function contained(root,file){const r=path.relative(root,file);return r!=='..'&&!r.startsWith('..'+path.sep)&&!path.isAbsolute(r)}
module.exports={formatReview,splitLocation,contained};
