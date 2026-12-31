// Skill chips are structured, selected prefix references in the composer.
// Only the wire/clipboard serialization contains Alma's literal <name> tokens.
export function mergeSkills(a=[],b=[]){return [...new Map([...a,...b].map(s=>[s.name,s])).values()]}
export function serializeSkills(text,skills=[]){
 const prefix=skills.map(s=>'<'+s.name+'>').join(' ');
 return prefix+(prefix&&text?' ':'')+text;
}
export function pasteSkills(text,known=[]){
 const used=[];
 const plain=String(text).replace(/(^|\s)<([^>\n]+)>(?=\s|$)/g,(all,space,name)=>{
   const sk=known.find(s=>s.name===name);
   if(!sk)return all;
   used.push(sk);return space;
 });
 return {text:used.length?plain.replace(/^[ \t]/,''):plain,skills:mergeSkills([],used)};
}
export function slashRows(items,query,expanded=[]){
 const section=x=>x.kind==='skill'?'Skills':x.kind==='prompt'?'Prompts':'Commands';
 const caps={Skills:4,Commands:5,Prompts:4};
 const groups=['Skills','Commands','Prompts'];
 const present=groups.filter(g=>items.some(x=>section(x)===g));
 const rows=[];
 // The host ranks exact commands first. Respect that order while searching.
 if(query){
   let last='';
   for(const item of items){const sec=section(item);if(sec!==last){rows.push({kind:'header',id:'h:'+sec+':'+rows.length,label:sec});last=sec;}rows.push({...item,section:sec,rowId:item.kind+':'+item.id});}
   return rows;
 }
 for(const sec of present){
   rows.push({kind:'header',id:'h:'+sec,label:sec});
   const all=items.filter(x=>section(x)===sec), truncated=present.length>1&&!expanded.includes(sec)&&all.length>caps[sec];
   rows.push(...(truncated?all.slice(0,caps[sec]):all).map(item=>({...item,section:sec,rowId:item.kind+':'+item.id})));
   if(truncated)rows.push({kind:'more',id:'more:'+sec,rowId:'more:'+sec,section:sec,label:'All '+sec.toLowerCase(),description:''});
 }
 return rows;
}
