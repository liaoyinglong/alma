const path=require('node:path');
function formatReview(items){
  if(!items.length)return '';
  return 'Please review these code comments:\n\n'+items.map(c=>{
    const loc=c.path+':'+c.line+(c.endLine!==c.line?'-'+c.endLine:'')+(c.side?' ('+c.side+')':'');
    return loc+'\n'+(c.code?'\n'+c.code.split('\n').map(s=>'    '+s).join('\n')+'\n':'')+'\n'+c.comment
  }).join('\n\n');
}
const {parseReference}=require('./link-reference.cjs');
const splitLocation=raw=>parseReference(raw,false); // existing tool/diff targets can be extensionless
function contained(root,file){const r=path.relative(root,file);return r!=='..'&&!r.startsWith('..'+path.sep)&&!path.isAbsolute(r)}
module.exports={formatReview,splitLocation,contained};
