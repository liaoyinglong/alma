// Exercise the extension-host review service against the same persisted rows,
// Range/CommentThread boundary, and clipboard contract as the native commands.
// The opt-in official editor test separately uses the actual gutter and palette.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const Module = require('node:module');
const source = require.resolve('../native-review.cjs');
const tick = () => new Promise(r => setImmediate(r));
class Range {
    constructor(a,b,c,d) { this.start = typeof a==='object'?a:{line:a,character:b}; this.end = typeof b==='object'?b:{line:c,character:d}; }
}
class MarkdownString { appendText(text) { this.value=text;return this; } }
const uri = file => ({ scheme:'file', fsPath:file, toString(){return 'file://'+file;} });
async function fixture(t) {
    const dir = await fs.mkdtemp(path.join(os.tmpdir(),'d-alma-review-'));
    t.after(()=>fs.rm(dir,{recursive:true,force:true}));
    const roots = await Promise.all(['main','feature'].map(async name=>{
        const root=path.join(dir,name);await fs.mkdir(root);await fs.writeFile(path.join(root,'code.ts'),'const n = 1;\nreturn n;\n');return root;
    }));
    const folders=roots.map(root=>({name:path.basename(root),uri:uri(root)}));
    const notices=[],warnings=[],events=[];const svc={rows:[],fail:false,clipboard:'',restore:null,choice:undefined};
    const state={get:()=>structuredClone(svc.rows),update:async(key,rows)=>{
        assert.equal(key,'alma.review');if(svc.fail)throw Error('local persistence unavailable');
        svc.rows=structuredClone(rows);
    }};
    const fake={
        env:{clipboard:{writeText:async text=>{svc.clipboard=text;}}},
        Range,MarkdownString,CommentMode:{Preview:0,Editing:1},CommentThreadState:{Resolved:1,Unresolved:0},
        CommentThreadCollapsibleState:{Collapsed:0,Expanded:1},
        Uri:{file:uri,parse:value=>({scheme:'alma-before',query:value.split('?')[1],toString:()=>value})},
        window:{activeTextEditor:{document:{uri:uri(path.join(roots[0],'code.ts'))}},
            showInformationMessage:async(text,undo)=>{notices.push(text);if(undo)return await new Promise(resolve=>{svc.restore=resolve;});},
            showErrorMessage:async text=>{warnings.push(text);},showQuickPick:async list=>list[svc.choice]},
        comments:{createCommentController:()=>({createCommentThread:(u,range,comments)=>({uri:u,range,comments,dispose(){this.disposed=true;}})})},
        workspace:{workspaceFolders:folders,getWorkspaceFolder:u=>folders.find(f=>u.fsPath?.startsWith(f.uri.fsPath+path.sep)),openTextDocument:async u=>{
            const lines=u.scheme==='alma-before'?['original line']: (await fs.readFile(u.fsPath,'utf8')).split('\n');
            return {uri:u,lineCount:lines.length,lineAt:i=>({text:lines[i]}),getText:r=>lines.slice(r.start.line,r.end.line+1).join('\n')};
        }},
    };
    const mod=new Module(source,module);mod.filename=source;mod.paths=module.paths;
    const req=mod.require.bind(mod);mod.require=id=>id==='vscode'?fake:req(id);
    mod._compile(await fs.readFile(source,'utf8'),source);
    const chat={active:'',workspaceRoot:'',owns:id=>['A','B'].includes(id),tell:m=>{events.push(m);}};
    const snapshots=new Map(), make=()=>new mod.exports.Reviews({subscriptions:[],workspaceState:state},chat,snapshots);
    const reviews=make();
    async function add(body,idx=0,range=new Range(0,0,1,0),u=uri(path.join(roots[idx],'code.ts'))) {
        const th=reviews.controller.createCommentThread(u,range,[]);
        return {thread:th,item:await reviews.reply({thread:th,text:body})};
    }
    return {svc, reviews, roots, folders, chat, snapshots, fake, events, warnings, notices, make, add};
}
test('native offline export is durable, local, explicit, revision-safe and undoable',async t=>{
    const {svc,reviews:r,roots,chat,events,add,make}=await fixture(t);
    const {item,thread}=await add('Guard this value.');
    assert.equal(item.threadId,''); assert.equal(item.line,1);assert.equal(item.endLine,1);assert.equal(item.selected,false);
    assert.equal(svc.rows.length,1);assert.equal(chat.active,'');
    const restored=make();await restored.restore();assert(restored.native.has(item.id));
    const sibling=await add('Other worktree only.',1);
    assert.equal(await r.copyAll(),1);
    assert.match(svc.clipboard,/code.ts:1\n.*\n *const n = 1;/);assert.match(svc.clipboard,/Guard this value/);
    assert(!svc.clipboard.includes('Other worktree'));assert(thread.disposed);assert(!sibling.thread.disposed);
    assert.deepEqual(svc.rows.map(i=>i.root),[roots[1]]);const original=svc.clipboard;
    svc.restore('Undo Clear');await tick();await r.writes;await r.restore();
    assert.deepEqual(new Set(svc.rows.map(i=>i.id)),new Set([item.id,sibling.item.id]));
    assert(r.native.has(item.id));assert.equal(svc.clipboard,original);
    assert(events.every(e=>e.kind==='reviews'));assert.equal(chat.active,'');
});
test('never clear on clipboard/write failure; keep updates and additions during a slow copy',async t=>{
    const {svc,reviews:r,fake,add}=await fixture(t);const a=await add('old text');
    fake.env.clipboard.writeText=async()=>{throw Error('clipboard denied');};
    await assert.rejects(r.copyAll(),/clipboard denied/);assert(!a.thread.disposed);assert.equal(svc.rows.length,1);
    fake.env.clipboard.writeText=async text=>{svc.clipboard=text;};svc.fail=true;
    await assert.rejects(r.copyAll(),/Copied reviews, but could not clear/);assert(!a.thread.disposed);assert.equal(r.items.length,1);
    svc.fail=false;
    r.edit(a.thread.comments[0]);await r.copyAll();
    assert.equal(svc.rows.length,1,'do not discard an open native editor with unsaved text');
    r.cancelEdit(a.thread.comments[0]);
    let finish,ready;const began=new Promise(r=>{ready=r;});
    fake.env.clipboard.writeText=text=>{svc.clipboard=text;ready();return new Promise(r=>{finish=r;});};
    const copying=r.copyAll();await began;
    const c=a.thread.comments[0];r.edit(c);c.body='edited meanwhile';await r.saveEdit(c);await add('new note');
    finish();await copying;assert.match(svc.clipboard,/old text/);assert(!svc.clipboard.includes('new note'));
    assert.deepEqual(svc.rows.map(i=>i.comment),['edited meanwhile','new note']);assert.equal(svc.rows[0].revision,2);
});
test('multi-root picker cancellation, scoped choice, historical side and remote boundaries',async t=>{
    const {reviews:r,fake,svc,roots,add,snapshots}=await fixture(t);
    await add('first');const oldURI={scheme:'alma-before',query:'demo',toString:()=>'alma-before:/code.ts?demo'};
    snapshots.set('demo',{root:roots[1],file:path.join(roots[1],'code.ts'),side:'tool before excerpt',text:'original line',excerpt:true});
    const diff=await add('original-side note',1,new Range(0,0,0,5),oldURI);assert.equal(diff.item.code,'original line');
    fake.window.activeTextEditor=null;await r.copyAll();assert.equal(svc.rows.length,2);assert.equal(svc.clipboard,'');
    svc.choice=1;await r.copyAll();assert.match(svc.clipboard,/tool before excerpt/);assert.match(svc.clipboard,/original line/);
    assert(!svc.clipboard.includes('first'));assert.equal(svc.rows.length,1);
    fake.env.remoteName='ssh-remote';await assert.rejects(r.copyAll(),/local VS Code/);
    assert.deepEqual(await r.controller.commentingRangeProvider.provideCommentingRanges({uri:oldURI}),[]);
});
test('legacy thread bindings and send acknowledgments survive; offline reviews attach explicitly',async t=>{
    const {reviews:r,svc,chat,roots,add,make}=await fixture(t);
    const draft=await add('offline'), row=svc.rows[0];
    svc.rows.push({...row,id:'legacy',threadId:'B',selected:true,comment:'legacy comment'}); // pre-upgrade format
    const upgraded=make();await upgraded.restore();
    chat.active='A';chat.workspaceRoot=roots[0];assert.deepEqual(upgraded.pending().map(i=>i.id),[draft.item.id]);
    assert.equal(upgraded.pending()[0].selected,false);
    await upgraded.select({id:draft.item.id});assert.equal(upgraded.items[0].threadId,'A');
    await assert.rejects(upgraded.select({id:'legacy'}),/same worktree/);
    await upgraded.sent('B',[{id:draft.item.id,revision:1}]);assert.equal(upgraded.items.length,2);
    await upgraded.sent('A',[{id:draft.item.id,revision:99}]);assert.equal(upgraded.items.length,2);
    await upgraded.sent('A',[{id:draft.item.id,revision:1}]);assert.deepEqual(upgraded.items.map(i=>i.id),['legacy']);
    chat.active='B';assert.deepEqual(upgraded.pending().map(i=>i.id),['legacy']);
    assert.equal(upgraded.pending()[0].selected,true);assert(upgraded.native.has('legacy'));assert.equal(r.items.length,1);
});
test('Copy All is a standard command and a native Comments view title action',()=>{
    const {contributes}=require('../package.json');
    assert(contributes.commands.some(c=>c.command==='alma.review.copyAll'&&c.title==='D-Alma: Copy All Reviews'));
    assert(contributes.menus['view/title'].some(c=>c.command==='alma.review.copyAll'&&c.when.includes('view == workbench.panel.comments')));
});
