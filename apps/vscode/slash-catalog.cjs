// Native composer_slash.go's skill-first sections and exact ACP precedence.
// The UI renders the offered catalog; no excluded skill is invented here.
const squash = s => s.replace(/[\W_]/g,'');
const score=(item,q)=>{
    if(!q)return 0;
    const n=item.name.toLowerCase(),label=item.label.toLowerCase(),desc=(item.description||'').toLowerCase();
    const prefix=item.kind==='skill'?'skills:':item.kind==='prompt'?'prompts:':'';
    const term=prefix&&q.startsWith(prefix)?q.slice(prefix.length):q;
    if(!term||n.startsWith(term)||label.startsWith('/'+q))return 0;
    if(n.includes(term)||squash(n).includes(squash(term)))return 1;
    return desc.includes(q)?2:-1;
};
function slashCatalog(skills,prompts,commands,query){
    const agent=commands.filter(c=>typeof c.name==='string'&&c.name.trim()).map(c=>{const name=c.name.replace(/^\//,'');return{id:'agent:'+name,name,label:'/'+name,description:typeof c.description==='string'?c.description:'',hint:typeof c.input?.hint==='string'?c.input.hint:typeof c.inputHint==='string'?c.inputHint:'',source:'Agent command',value:'/'+name,kind:'agent'};});
    const native=agent.some(c=>c.name.toLowerCase()==='compact')?[]:[{id:'compact',name:'compact',label:'/compact',description:'Compress conversation history to save tokens',value:'/compact',kind:'command'}];
    const sk=skills.map(s=>({id:s.id,name:s.name,label:'/skills:'+s.name,description:typeof s.description==='string'?s.description:'',source:({bundled:'Bundled Skill',personal:'Personal Skill',project:'Project Skill'})[s.source]||'External Skill',value:'<'+s.name+'>',kind:'skill'}));
    const pr=prompts.filter(p=>typeof p.name==='string'&&typeof p.content==='string').map(p=>({id:p.id,name:p.name,label:'/prompts:'+p.name,description:p.content,value:p.content,kind:'prompt'}));
    const q=String(query||'').toLowerCase(),ranked=list=>list.map((v,i)=>({v,i,rank:score(v,q)})).filter(x=>x.rank>=0).sort((a,b)=>a.rank-b.rank||a.i-b.i).map(x=>({...x.v,description:x.v.description.replace(/\s+/g,' ').trim().slice(0,1500)}));
    const groups=[ranked(sk),ranked([...agent,...native]),ranked(pr)];
    const exact=v=>v.name.toLowerCase()===q||v.label.toLowerCase()==='/'+q;
    let items;
    if(q){
        const lead=[...groups[1],...groups[0],...groups[2]].filter(exact);
        items=[...lead,...groups.flat().filter(v=>!exact(v))];
    }else items=groups.flat();
    return {items,skills:sk,agentNames:agent.map(a=>a.name.toLowerCase())};
}
module.exports={slashCatalog};
