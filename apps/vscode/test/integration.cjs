// Executed by the actual VS Code extension test host on an isolated runner.
const vscode = require('vscode'),
    assert = require('node:assert/strict'),
    http = require('node:http'),
    path = require('node:path'),
    fs = require('node:fs/promises');
const { WebSocketServer } = require('../ui/node_modules/ws');
const { execFile } = require('node:child_process');
const { promisify } = require('node:util');
const exec = promisify(execFile);
const pause = ms => new Promise(r => setTimeout(r, ms));
async function until(fn, name, max = 22000) {
    const start = Date.now();
    while (Date.now() - start < max) {
        if (await fn()) return Date.now() - start;
        await pause(150);
    }
    throw Error('Timed out: ' + name);
}
async function run() {
    const root = vscode.workspace.workspaceFolders[0].uri.fsPath;
    const thread = {
        id: 'fixture-thread',
        title: 'Review checkout',
        model: 'fixture:model',
        workspaceId: 'fixture-project',
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
        isGenerating: false,
    };
    const blankThread = { ...thread, id: 'fixture-blank', title: 'New conversation' };
    const foreign = { ...thread, id: 'foreign-thread', title: 'Foreign project secret', workspaceId: 'other-project' };
    const global = { ...thread, id: 'global-thread', title: 'Global history secret', workspaceId: '' };
    const createdThreads=[];
    let favorites=['magpie:gemini-helium','magpie:gemini-4-neon'],permission='ask',compactModelCatalog=false,longMcp=false;
    let sentEcho, queueEcho;
    const message = (id, role, content, depth) => ({
        id,
        threadId: thread.id,
        metadata: { depth },
        message: { id, role, parts: [{ type: 'text', text: content }] },
    });
    const replyPath=path.join(root,'src','app','[locale]','(standalone)','questions.ts');
    await fs.mkdir(path.dirname(replyPath),{recursive:true});
    await fs.writeFile(replyPath,'export const first = 1;\nexport const second = 2;\n');
    const messages = [
        message('m1', 'user', 'Review this change in src/App.tsx.', 0),
        message('m2', 'assistant', 'The implementation is in [src/App.tsx:2](src/App.tsx:2).\n\nUse the existing shared type.\n\nSee [selected lines](' + vscode.Uri.file(replyPath).toString() + '#L1C3-L2C5) for DAC-3903.', 1),
    ];
    messages[1].message.parts.push({type:'tool-shell',toolName:'shell',toolCallId:'issue-read',state:'output-available',input:{command:'acli jira workitem view DAC-3948'},output:'Read from fixture'});
    await fs.mkdir(path.join(root,'other-worktree'));
    const workspaces = [{ id: 'fixture-project', name: 'Alma demo checkout', path: root, showInList: true },
      {id:'other-project',name:'Other worktree',path:path.join(root,'other-worktree'),parentWorkspaceId:'fixture-project'}];
    const requests = [],
        approvals = [],
        questions = [];
    await exec('convert', ['-size', '120x80', 'gradient:#3067b6-#6ebfe0', path.join(root, 'fixture.png')]);
    const png = await fs.readFile(path.join(root, 'fixture.png'));
    const server = http.createServer((req, res) => {
        requests.push([req.method, req.url]);
        res.setHeader('Content-Type', 'application/json');
        const u = new URL(req.url, 'http://localhost');
        if (u.pathname === '/api/workspaces') res.end(JSON.stringify(workspaces));
        else if (u.pathname === '/api/threads' && req.method==='POST') {
            let body='';req.on('data',c=>body+=c);req.on('end',()=>{const v=JSON.parse(body);assert.equal(v.workspaceId,thread.workspaceId);const t={...thread,...v,id:'new-fixture-'+createdThreads.length};createdThreads.push(t);res.statusCode=201;res.end(JSON.stringify(t));});
        }
        else if (u.pathname === '/api/threads') res.end(JSON.stringify([thread, blankThread, foreign, global,...createdThreads]));
        else if (createdThreads.some(t=>u.pathname==='/api/threads/'+t.id)) res.end(JSON.stringify({...createdThreads.find(t=>u.pathname==='/api/threads/'+t.id),messages:[]}));
        else if (u.pathname.includes('foreign-thread')||u.pathname.includes('global-thread')) {res.statusCode=418;res.end(JSON.stringify({error:'foreign thread must never be requested'}));}

        else if (u.pathname === '/api/threads/' + blankThread.id) res.end(JSON.stringify({ ...blankThread, messages: [] }));
        else if (u.pathname.endsWith('/context-usage')) res.end(JSON.stringify({usagePercent:7,totalTokens:7000,contextWindow:100000}));
        else if (u.pathname === '/api/threads/' + thread.id + '/file-writes')
            res.end(
                JSON.stringify({ fileWrites: [{ type: 'edit', filePath: 'src/App.tsx', oldString: 'const count = 0;\n', newString: 'const count = 1;\n' }] })
            );
        else if (u.pathname === '/api/threads/' + thread.id && req.method === 'PUT') {
            let body = '';
            req.on('data', c => (body += c));
            req.on('end', () => {
                Object.assign(thread, JSON.parse(body));
                res.end(JSON.stringify(thread));
            });
        } else if (u.pathname === '/api/threads/' + thread.id) res.end(JSON.stringify({ ...thread, messages }));
        else if(u.pathname==='/api/skills')res.end(JSON.stringify({skills:[
            ...[
                ['animate','Build an animation from scratch, making the decisions in the order that determines whether it feels right — should it animate at all, what purpose does it serve?'],
                ['animation-performance','Keep web animations inside the frame budget; avoid layout recalculation.'],
                ['animation-vocabulary','Reverse-lookup glossary that turns a vague description into the right effect.'],
                ['better-accessibility','Review and fix keyboard and focus behavior.'],
                ...Array.from({length:8},(_,i)=>['design-skill-'+i,'A representative project skill for a long chooser list'])
            ].map(([name,description])=>({id:'project-'+name,name,description,source:'project',enabled:true})),
            {id:'excluded-voice',name:'voice',description:'A stale excluded bundled skill',source:'bundled',enabled:true}
        ]}));
        else if(u.pathname==='/api/prompts')res.end(JSON.stringify([{id:'saved-prompt',name:'review template',content:'Review this project carefully.'}]));
        else if(u.pathname.includes('/providers/')&&u.pathname.endsWith('/acp-commands'))res.end(JSON.stringify({commands:u.pathname.includes('/codex/')?[{name:'animate',description:'Native ACP literal command',input:{hint:'task'}},{name:'compact',description:'Agent-owned compact'}]:[]}));
        else if (u.pathname === '/api/models')
            res.end(
                JSON.stringify({
                    data: [
                        {
                            id: 'model',
                            name: 'Test Model',
                            providerId: 'fixture',
                            providerName: 'Fixture',
                            providerType: 'openai',
                            capabilities: { reasoning: true, vision: true, functionCalling:true, contextWindow:200000, reasoningLevels: ['low', 'high'] },
                        },
                        {
                            id: 'model2',
                            name: 'Second Model',
                            providerId: 'fixture',
                            providerName: 'Fixture',
                            capabilities: { reasoning: true, functionCalling:true, contextWindow:400000, reasoningLevels: ['low', 'high'] },
                        },
                        ...[
                            ['gemini-helium','Gemini Helium'],
                            ['gemini-4-neon','Gemini Neon'],
                            ['workbuddy-ai/deepseek-v4.1-flash','DeepSeek V4.1 Flash · WorkBuddy AI'],
                            ['google-vertex/gemini-3.1-flash-lite','Gemini 3.1 Flash Lite · Google Vertex AI'],
                            ['google/gemini-3.1-pro','Gemini 3.1 Pro · Google Vertex AI'],
                            ['openai/gpt-5.6-luna','GPT-5.6 Luna · zd'],
                            ['anthropic/claude-opus-5','Claude Opus 5 · Enterprise'],
                            ['google/gemini-long-context-enterprise-preview-2026-12-31','Gemini long context enterprise preview with an exceptionally long model display name'],
                        ].map(([id,name])=>({id,name,providerId:'magpie',providerName:'Magpie',providerType:'custom',providerIcon:'magpie',capabilities:{vision:true,functionCalling:true,reasoning:true,contextWindow:1000000,reasoningLevels:['low','medium','high']}})),
                        {id:'codex',name:'Codex · ACP',providerId:'codex',providerName:'Codex',providerType:'acp',capabilities:{reasoning:true,acpEffortLevels:['medium','high','ultra'],acpFastMode:true,contextWindow:400000}},
                        {id:'claude-sonnet',name:'Claude Sonnet',providerId:'anthropic-account',providerName:'Anthropic',providerType:'anthropic',capabilities:{vision:true,functionCalling:true,reasoning:true,contextWindow:200000,reasoningLevels:['medium','high']}},
                    ].filter(m=>!compactModelCatalog||['fixture','magpie'].includes(m.providerId)),
                })
            );
        else if (u.pathname === '/api/settings' && req.method==='PUT') {
            let body='';req.on('data',c=>body+=c);req.on('end',()=>{favorites=JSON.parse(body).favoriteModels;res.end('{}')});
        }
        else if (u.pathname === '/api/settings') res.end(JSON.stringify({favoriteModels:favorites,chat:{defaultModel:'fixture:model'}}));
        else if (u.pathname === '/api/mcp-servers') res.end(JSON.stringify([{id:'fixture-mcp',name:'Fixture MCP',enabled:true},{id:'off',name:'Disabled',enabled:false},...(longMcp?Array.from({length:24},(_,i)=>({id:'mcp-long-'+i,name:'Fixture MCP server '+String(i+1).padStart(2,'0')+' with a descriptive name',enabled:true})):[])]));
        else if (u.pathname === '/api/handoff/tool-approvals/grants' && req.method==='PUT') {
            let body='';req.on('data',c=>body+=c);req.on('end',()=>{const v=JSON.parse(body);assert.equal(v.threadId,thread.id);permission=v.mode;res.end('{}')});
        }
        else if (u.pathname === '/api/handoff/tool-approvals/grants') res.end(JSON.stringify({modes:{[thread.id]:permission},defaultMode:'ask',asks:true}));
        else if (u.pathname === '/api/workspaces/' + workspaces[0].id) res.end(JSON.stringify(workspaces[0]));
        else if (u.pathname === '/api/attachments/image' && req.method === 'POST') {
            const chunks = [];
            req.on('data', c => chunks.push(c));
            req.on('end', () => {
                assert.deepEqual(Buffer.concat(chunks), png);
                res.end(
                    JSON.stringify({
                        url: 'http://127.0.0.1:' + server.address().port + '/api/gallery/fixture.png',
                        filename: 'fixture.png',
                        mediaType: 'image/png',
                    })
                );
            });
        } else if (u.pathname === '/api/attachments/file' && req.method === 'POST') {
            let body = '';
            req.on('data', c => (body += c));
            req.on('end', () => {
                assert.equal(body, 'fixture notes');
                assert.equal(decodeURIComponent(req.headers['x-alma-filename']), 'review notes.txt');
                res.end(JSON.stringify({ filePath: path.join(root, 'review notes.txt'), filename: 'review notes.txt', size: body.length }));
            });
        } else if (u.pathname === '/api/gallery/fixture.png') {
            res.setHeader('Content-Type', 'image/png');
            res.end(png);
        } else if (u.pathname === '/api/handoff/tool-approvals') {
            if (req.method === 'POST') {
                let body = '';
                req.on('data', c => (body += c));
                req.on('end', () => {
                    assert.deepEqual(JSON.parse(body), { requestId: 'fixture-approval', response: { action: 'allow_once' } });
                    approvals.splice(0);
                    res.end('{}');
                });
            } else res.end(JSON.stringify(approvals));
        } else if (u.pathname === '/api/handoff/user-questions') {
            if (req.method === 'POST') {
                let body = '';
                req.on('data', c => (body += c));
                req.on('end', () => {
                    const data = JSON.parse(body);
                    assert.equal(data.requestId, 'fixture-question');
                    assert.equal(data.response.action, 'accept');
                    assert.deepEqual(data.response.answers[0].selected, ['Use existing type']);
                    questions.splice(0);
                    res.end('{}');
                });
            } else res.end(JSON.stringify(questions));
        } else if (u.pathname.includes('/api/handoff/')) res.end('[]');
        else res.end('[]');
    });
    const wss = new WebSocketServer({ noServer: true }),
        threadSockets = new Set();
    server.on('upgrade', (r, s, h) =>
        wss.handleUpgrade(r, s, h, ws => {
            if (r.url === '/ws/threads') {
                threadSockets.add(ws);
                ws.on('close', () => threadSockets.delete(ws));
            }
            ws.on('message', raw => {
                requests.push(['WS', raw.toString()]);
                const frame = JSON.parse(raw);
                if (frame.type === 'generate_response') {
                    const d = frame.data;
                    if(d.userMessage?.parts?.some(p=>p.type==='text'&&p.text==='Queued after current response')){
                        assert.equal(d.threadId,thread.id);
                        queueEcho={id:'queued-fixture',threadId:thread.id,metadata:{optimisticId:d.userMessageMetadata.optimisticId},message:{...d.userMessage,id:'queued'}};
                        return;
                    }
                    assert.equal(d.threadId, thread.id);
                    assert.equal(d.model, 'fixture:model2');
                    assert.equal(d.reasoningEffort, 'high');
                    assert.deepEqual(d.enabledMCPServerIds,['fixture-mcp']);
                    assert.equal(d.userMessage.parts.filter(p => p.type === 'file').length, 2);
                    const m = {
                        id: 'sent-fixture',
                        threadId: thread.id,
                        metadata: { optimisticId: d.userMessageMetadata.optimisticId },
                        message: { ...d.userMessage, id: 'sent' },
                    };
                    const text = d.userMessage.parts.find(p => p.type === 'text').text;
                    assert(text.startsWith('<animate> '),'selected blue chip serialized into actual prompt');
                    assert.deepEqual(d.userMessageMetadata.slashSelectedSkills,[{id:'project-animate',name:'animate'}]);
                    assert.equal(text.match(/Use the existing shared type as proposed\./g)?.length, 1);
                    assert.equal(text.match(/Review the original zero\./g)?.length, 1);
                    assert(text.includes('Existing unsent text') && text.includes('src/App.tsx:1 (tool before excerpt)') && text.includes('const count = 0;'));
                    assert(!text.includes('Discard this note'));
                    sentEcho = m; // controlled acknowledgement: no native review marked sent before this is published
                }
            });
            wss.emit('connection', ws, r);
        })
    );
    await new Promise((resolve, reject) => {
        server.once('error', reject);
        server.listen(0, '127.0.0.1', resolve);
    });
    try {
        await vscode.workspace.getConfiguration('alma').update('jiraBaseUrl','https://jira.example.invalid/team',vscode.ConfigurationTarget.Global);
        await vscode.workspace.getConfiguration('alma').update('port', server.address().port, vscode.ConfigurationTarget.Global);
        const ext = vscode.extensions.getExtension('alma-local.alma-lite');
        const { chat, reviews } = await ext.activate();
        // The editor asks for ranges before Alma has a visible Webview or
        // selected thread. The stock VS Code gutter must work in that state.
        assert(!chat.active);
        assert(ext.packageJSON.activationEvents.includes('onStartupFinished'));
        const preDoc=await vscode.workspace.openTextDocument(vscode.Uri.file(path.join(root,'src/App.tsx')));
        const preEditor=await vscode.window.showTextDocument(preDoc);
        const beforeRange=requests.length;
        const ranges=await reviews.controller.commentingRangeProvider.provideCommentingRanges(preDoc);
        assert.equal(ranges.length,1);assert.equal(ranges[0].end.line,preDoc.lineCount-1);
        assert.equal(requests.length,beforeRange,'showing native gutter never contacts Alma');
        const foreignDoc=await vscode.workspace.openTextDocument({content:'Outside workspace'});
        assert.deepEqual(await reviews.controller.commentingRangeProvider.provideCommentingRanges(foreignDoc),[]);
        const nativeCmds=new Set(await vscode.commands.getCommands(false));
        if(nativeCmds.has('workbench.action.closeSidebar'))await vscode.commands.executeCommand('workbench.action.closeSidebar');
        if(nativeCmds.has('workbench.action.closeAuxiliaryBar'))await vscode.commands.executeCommand('workbench.action.closeAuxiliaryBar');
        await pause(700);
        // Native editor line-number/comment hover and built-in Add Comment
        // entry point (same controller as clicking the actual '+' glyph).
        await exec('xdotool',['mousemove','108','129']);
        await pause(500);
        if(process.env.ALMA_VSCODE_SHOTS)await exec('import',['-window','root',path.join(process.env.ALMA_VSCODE_SHOTS,'vscode-native-gutter-before-chat.png')]);
        assert(nativeCmds.has('workbench.action.addComment'),'VS Code built-in comment entry exists');
        await vscode.commands.executeCommand('workbench.action.addComment');
        await pause(550);
        if(process.env.ALMA_VSCODE_SHOTS)await exec('import',['-window','root',path.join(process.env.ALMA_VSCODE_SHOTS,'vscode-native-comment-before-chat.png')]);
        assert(!chat.active,'opening the review input does not open a conversation');
        await exec('xdotool',['type','--clearmodifiers','Native review entered before opening Alma']);
        await pause(400);
        if(process.env.ALMA_VSCODE_SHOTS)await exec('import',['-window','root',path.join(process.env.ALMA_VSCODE_SHOTS,'vscode-native-comment-typed-before-chat.png')]);
        const submitNative=['workbench.action.submitComment','editor.action.submitComment'].find(c=>nativeCmds.has(c));
        if(submitNative)await vscode.commands.executeCommand(submitNative);
        else await exec('xdotool',['key','ctrl+Return']);
        try{await until(()=>reviews.items.some(i=>i.comment==='Native review entered before opening Alma'),'actual native Comments submit before opening Chat',30000);}
        catch(e){console.error('Native pre-chat submit diagnostics',JSON.stringify({submitNative,active:chat.active,ready:chat.ready,items:reviews.items,requests:requests.slice(-12),commentCommands:[...nativeCmds].filter(x=>/submit.*comment|comment.*submit/i.test(x))}));if(process.env.ALMA_VSCODE_SHOTS)await exec('import',['-window','root',path.join(process.env.ALMA_VSCODE_SHOTS,'vscode-native-comment-submit-failure.png')]);throw e;}
        const firstReview=reviews.items.find(i=>i.comment==='Native review entered before opening Alma');
        assert.equal(firstReview.threadId,chat.active);assert.equal(firstReview.path,'src/App.tsx');
        assert.equal(chat.active,''); assert(!chat.view,'saving a comment must not mount Chat');
        assert.equal(requests.length,beforeRange,'saving before chat never contacts the local server');
        assert.equal(createdThreads.length,0,'no chat created');
        await vscode.commands.executeCommand('workbench.action.focusCommentsPanel');
        await shotBeforeChat('vscode-offline-review-comments');
        // Use the command palette exactly as a user would, even when the
        // D-Alma sidebar has never been opened. Capture the actual OS clipboard.
        await vscode.commands.executeCommand('workbench.action.showCommands');
        await pause(250);
        await exec('xdotool',['type','--clearmodifiers','D-Alma: Copy All Reviews']);
        await shotBeforeChat('vscode-offline-review-command');
        await exec('xdotool',['key','Return']);
        await until(async()=>reviews.items.length===0 && (await vscode.env.clipboard.readText()).includes(firstReview.comment),'palette copies reviews and clears queue');
        assert((await vscode.env.clipboard.readText()).includes('src/App.tsx:'));
        assert.equal(reviews.native.size,0); assert.equal(chat.active,'');
        assert.equal(requests.length,beforeRange,'copy/clear does not wake Alma');
        await shotBeforeChat('vscode-offline-review-copied');
        await vscode.commands.executeCommand('workbench.action.closePanel');
        async function shotBeforeChat(name){
            if(process.env.ALMA_VSCODE_SHOTS){await pause(600);await exec('import',['-window','root',path.join(process.env.ALMA_VSCODE_SHOTS,name+'.png')]);}
        }
        assert.deepEqual(
            ext.packageJSON.contributes.views.alma.map(v => v.id),
            ['alma.chat'],
            'no standalone Review Center view'
        );
        assert(!(await vscode.commands.getCommands(true)).includes('alma.review.focus'), 'no custom review view command');
        await vscode.workspace.getConfiguration('diffEditor').update('renderSideBySide', true, vscode.ConfigurationTarget.Global);
        await vscode.workspace.getConfiguration('diffEditor').update('useInlineViewWhenSpaceIsLimited', false, vscode.ConfigurationTarget.Global);
        await vscode.commands.executeCommand('workbench.action.closeAuxiliaryBar').then(
            () => {},
            () => {}
        );
        const started = Date.now();
        console.log('Alma phase: focus view');
        await vscode.commands.executeCommand('alma.chat.focus');
        console.log('Alma phase: view focused');
        let wait;
        try {
            await until(() => !!chat.transport, 'local transport created', 20000);
            if (process.env.ALMA_VSCODE_SHOTS) await exec('import', ['-window', 'root', path.join(process.env.ALMA_VSCODE_SHOTS, 'vscode-startup.png')]);
            wait = await until(() => chat.ready, 'DOM renderer bridge ready');
        } catch (error) {
            console.log(
                'Alma startup diagnostic',
                JSON.stringify({ view: !!chat.view, ready: chat.ready, stages: chat.stages, counts: chat.transport?.counts })
            );
            if (process.env.ALMA_VSCODE_SHOTS)
                await exec('import', ['-window', 'root', path.join(process.env.ALMA_VSCODE_SHOTS, 'vscode-startup-failure.png')]).catch(() => {});
            throw error;
        }
        console.log('DOM bridge ready in ' + wait + ' ms');
        await until(() => chat.threads.some(t => t.id === thread.id), 'thread list');
        const dir = process.env.ALMA_VSCODE_SHOTS;
        async function shot(name) {
            if (dir) {
                await pause(700);
                await exec('import', ['-window', 'root', path.join(dir, name + '.png')]);
            }
        }
        await chat.tell({ kind: 'testProbe' });
        await until(() => chat.testState?.viewport, 'real sidebar dimensions');
        // Real split drag in the isolated official VS Code Xvfb window.
        async function resizeSidebar(target) {
            for (const gutter of [51, 48, 54, 45, 57]) {
                const w = chat.testState.viewport.width;
                if (Math.abs(w - target) < 8) break;
                const x = w + gutter;
                await exec('xdotool', [
                    'mousemove',
                    String(x),
                    '450',
                    'mousedown',
                    '1',
                    'sleep',
                    '0.1',
                    'mousemove',
                    String(x + target - w),
                    '450',
                    'sleep',
                    '0.2',
                    'mouseup',
                    '1',
                ]);
                await chat.tell({ kind: 'testProbe' });
                await pause(250);
            }
            assert(Math.abs(chat.testState.viewport.width - target) < 15, 'actual width target ' + target + ' got ' + chat.testState.viewport.width);
        }
        async function setDraft(value) {
            await chat.tell({ kind: 'testClick', target: 'setDraft', value });
            await until(() => chat.testState?.draft === value, 'real editable draft updated');
        }
        function assertLayout(label, { long = false, overflow = false } = {}) {
            const state = chat.testState,
                layout = state.layout,
                b = layout.boxes,
                geo = state.viewport;
            assert(geo.composerRight <= geo.width && geo.sendRight <= geo.width, label + ' action boundaries ' + JSON.stringify(geo));
            assert(geo.composerLeft <= 14 && geo.width - geo.composerRight <= 14, label + ' composer uses the available sidebar width ' + JSON.stringify(geo));
            for (const [name, box] of Object.entries(b)) {
                if (!box || box.w === 0) continue;
                assert(box.sw <= box.w + 2, label + ' no horizontal scroll in ' + name + ' ' + JSON.stringify(box));
                if (!['draft', 'timeline'].includes(name))
                    assert(box.sh <= box.h + 2, label + ' no nested vertical overflow in ' + name + ' ' + JSON.stringify(box));
            }
            if (long) {
                assert(b.draft.sh > b.draft.h + 2 && b.draft.h <= 282, label + ' long draft capped ' + JSON.stringify(b.draft));
            } else assert(b.draft.sh <= b.draft.h + 2, label + ' ordinary textarea has no vertical overflow ' + JSON.stringify(b.draft));
            for (const owner of layout.owners) assert(owner === 'scroll' || (long && owner === 'draft'), label + ' unexpected scroll owner ' + owner);
            for (const item of layout.longContent || []) assert(item.sw <= item.w + 2, label + ' long Markdown/code must wrap ' + JSON.stringify(item));
            if (!overflow) assert(!layout.overflowOpen && !layout.previewOpen, label + ' no popup visible');
            console.log(
                'Layout ' + label,
                JSON.stringify({
                    width: geo.width,
                    header: geo.header,
                    body: geo.body,
                    composer: geo.composer,
                    input: b.draft,
                    owners: layout.owners,
                    theme: layout.theme,
                })
            );
        }
        await resizeSidebar(400);
        console.log('Actual webview dimensions', JSON.stringify(chat.testState.viewport));
        assert(chat.testState.viewport.width >= 340 && chat.testState.viewport.width <= 460, 'sidebar width ' + chat.testState.viewport.width);
        assert(chat.testState.viewport.header <= 40, 'slim toolbar actual height ' + chat.testState.viewport.header);
        await chat.open(blankThread.id);
        await until(() => chat.testState?.active === blankThread.id && chat.testState?.text.includes('What can I help with?'), 'empty conversation');
        assertLayout('400 empty dark');
        await shot('vscode-empty-chat');
        await resizeSidebar(300);
        await setDraft('/');
        try {
            await until(()=>chat.testState?.slashVisible.some(r=>r.label==='All skills')&&chat.testState.slashVisible.find(r=>r.selected)?.label==='/skills:animate','native grouped slash menu initial highlight and preview');
        } catch (error) {
            await chat.tell({kind:'testProbe'}); await pause(150);
            console.error('Slash picker diagnostics',JSON.stringify({state:chat.testState,requests:requests.slice(-20),stages:chat.stages}));
            await shot('vscode-slash-failure-300');
            throw error;
        }
        assert(!chat.testState.slashVisible.some(r=>r.label==='/skills:voice'),'excluded bundled skill not offered');
        await shot('vscode-slash-native-preview-300');
        await chat.tell({kind:'testClick',target:'draftKey',value:'ArrowDown'});
        await until(()=>chat.testState.slashVisible.find(r=>r.selected)?.label==='/skills:animation-performance','actual Down highlights next skill');
        await chat.tell({kind:'testClick',target:'draftKey',value:'ArrowUp'});
        await until(()=>chat.testState.slashVisible.find(r=>r.selected)?.label==='/skills:animate','actual Up reselects first skill');
        for(let i=0;i<4;i++){await chat.tell({kind:'testClick',target:'draftKey',value:'ArrowDown'});await pause(70);}
        await until(()=>chat.testState.slashVisible.find(r=>r.selected)?.label==='All skills','keyboard reaches expand row');
        await chat.tell({kind:'testClick',target:'draftKey',value:'Enter'});
        await until(()=>chat.testState.slashVisible.filter(r=>r.label.startsWith('/skills:')).length===12,'All skills expands full actual list without sending');
        for(let i=0;i<8;i++){await chat.tell({kind:'testClick',target:'draftKey',value:'ArrowDown'});await pause(65);}
        await until(()=>chat.testState.anchoredPopups.find(p=>p.id==='slashPopup')?.scroll.some(s=>s.top>0),'keyboard selected item scrolled into view');
        await shot('vscode-slash-native-expanded-300');
        await setDraft('/skills:animate');
        await until(()=>chat.testState.slashVisible.find(r=>r.selected)?.label==='/skills:animate','exact skill search');
        await chat.tell({kind:'testClick',target:'draftKey',value:'Enter'});
        await until(()=>chat.testState.draftSkills.some(s=>s.id==='project-animate')&&chat.testState.draft===''&&!chat.testState.anchoredPopups.some(p=>p.id==='slashPopup'),'Enter picks real atomic chip not XML or send');
        assert(chat.testState.skillChipTexts.some(s=>s.includes('animate')&&!s.includes('<')));
        await shot('vscode-slash-native-selected-chip-300');
        await chat.tell({kind:'testClick',target:'draftType',value:'next task'});
        await until(()=>chat.testState.draft==='next task'&&chat.testState.draftCaret[0]===9,'native text and caret after selected chip');
        await chat.tell({kind:'testClick',target:'copyDraft'});
        await until(()=>chat.testState.testClipboard==='<animate> next task','copy selection serializes native skill token');
        await chat.tell({kind:'testClick',target:'skillChip',value:'animate'});
        await until(()=>chat.testState.draftSkills.length===0,'actual chip click removes skill');
        await chat.tell({kind:'testClick',target:'draftKey',value:'z',ctrl:true});
        await until(()=>chat.testState.draftSkills.length===1,'undo restores inline skill');
        await chat.tell({kind:'testClick',target:'draftKey',value:'z',ctrl:true,shift:true});
        await until(()=>chat.testState.draftSkills.length===0,'redo removes inline skill');
        await setDraft('');await chat.tell({kind:'testClick',target:'pasteDraft',value:'<animate> pasted text'});
        await until(()=>chat.testState.draftSkills.length===1&&chat.testState.draft==='pasted text','paste serialized known skill restores blue chip and normal text');
        await chat.tell({kind:'testClick',target:'draftStart'});
        await chat.tell({kind:'testClick',target:'draftKey',value:'Backspace'});
        await until(()=>!chat.testState.draftSkills.length&&chat.testState.draft==='pasted text','backspace at native caret removes only chip');
        await setDraft('');
        assert(!requests.some(r=>r[0]==='WS'&&r[1].includes('generate_response')),'slash selection never auto-sends');
        await resizeSidebar(300);
        await chat.tell({ kind: 'testProbe' });
        await pause(120);
        assertLayout('300 empty dark');
        await shot('vscode-empty-300');
        await setDraft('One short message.');
        assertLayout('300 one line dark');
        await shot('vscode-one-line-300');
        await setDraft('First line.\nSecond line.\nThird line.');
        assertLayout('300 three lines dark');
        await shot('vscode-multiline-300');
        await setDraft(Array.from({ length: 48 }, (_, i) => 'Long draft line ' + (i + 1) + ' — text for scrolling stress.').join('\n'));
        assertLayout('300 deliberately long draft', { long: true });
        await shot('vscode-long-draft-300');
        await setDraft('');
        await resizeSidebar(400);
        await chat.tell({ kind: 'testClick', target: 'history' });
        await until(() => chat.testState?.historyOpen, 'native-size history popup');
        assert.deepEqual(chat.threads.map(t=>t.id).sort(),[blankThread.id,thread.id].sort());
        assert(!chat.testState.projectSelectorPresent);
        assert(chat.testState.historyTitles.some(t=>t.includes('Review checkout')));
        assert(!chat.testState.historyTitles.some(t=>t.includes('Foreign')||t.includes('Global')));
        await assert.rejects(chat.open(foreign.id),/current VS Code workspace/);
        await shot('vscode-history');
        await chat.tell({ kind: 'testClick', target: 'history' });
        console.log('Alma phase: open thread');
        await chat.open(thread.id);
        console.log('Alma phase: open ack');
        await until(
            () => requests.some(r => r[1].startsWith('/api/threads/' + thread.id + '?')) || requests.some(r => r[1] === '/api/threads/' + thread.id),
            'real renderer requests thread'
        );
        console.log('Alma phase: draft insertion');
        await chat.insert('Existing unsent text');
        console.log('First acknowledged draft after ' + (Date.now() - started) + ' ms');
        await until(
            () => chat.testState?.draft === 'Existing unsent text' && chat.testState?.text.includes('Use the existing shared type.'),
            'real composed draft and Markdown'
        );
        console.log('Alma phase: native editor from DOM link');
        await chat.tell({ kind: 'testClick', target: 'link' });
        await until(
            () =>
                vscode.window.activeTextEditor?.document.uri.fsPath === path.join(root, 'src/App.tsx') &&
                vscode.window.activeTextEditor.selection.start.line === 1,
            'native file link clicked'
        );
        assert.equal(vscode.window.activeTextEditor.document.uri.fsPath, path.join(root, 'src/App.tsx'));
        assert.equal(vscode.window.activeTextEditor.selection.start.line, 1);
        await shot('vscode-chat');
        await chat.tell({kind:'testClick',target:'replyReference',value:'selected lines'});
        await until(()=>vscode.window.activeTextEditor?.selection.start.character===2 && vscode.window.activeTextEditor?.selection.end.character===4,'real file URI and selection');
        const selected = vscode.window.activeTextEditor;
        assert.equal(selected.document.uri.fsPath,replyPath); assert.equal(selected.selection.start.line,0); assert.equal(selected.selection.end.line,1);
        const destinations=[]; const originalOpen=chat.openExternal;
        try {
            chat.openExternal=uri=>{destinations.push(uri.toString());return Promise.resolve(true)};
            await chat.tell({kind:'testClick',target:'replyReference',value:'DAC-3903'});
            await until(()=>destinations.length>0,'Jira click from DOM');
            assert.deepEqual(destinations,['https://jira.example.invalid/team/browse/DAC-3903']);
            await chat.tell({kind:'testClick',target:'replyReferenceGroup'});
            await until(()=>chat.testState?.text.includes('acli jira workitem view DAC-3948'),'expand tool group and see command');
            await chat.tell({kind:'testClick',target:'replyReference',value:'DAC-3948'});
            await until(()=>destinations.length===2,'click issue in tool summary without executing tool');
            assert.equal(destinations[1],'https://jira.example.invalid/team/browse/DAC-3948');
            await shot('vscode-file-range-jira');
        } finally { chat.openExternal=originalOpen; }
        await chat.tell({ kind:'testClick',target:'link' });
        await until(()=>vscode.window.activeTextEditor?.selection.start.line===1,'restore original selection');

        await chat.tell({ kind: 'testClick', target: 'copySession' });
        await until(async () => (await vscode.env.clipboard.readText()) === thread.id, 'copy session ID through VS Code clipboard');
        console.log('Alma phase: actual native Comments review');
        const nativeThread = await vscode.commands.executeCommand('alma.review.add');
        assert(nativeThread && nativeThread.uri.fsPath === path.join(root, 'src/App.tsx'));
        const first = await vscode.commands.executeCommand('alma.review.reply', { thread: nativeThread, text: 'Use the existing shared type.' });
        assert(first && nativeThread.comments.length === 1 && nativeThread.comments[0].id === first.id);
        const comment = nativeThread.comments[0];
        await vscode.commands.executeCommand('alma.review.edit', comment);
        assert.equal(comment.mode, vscode.CommentMode.Editing);
        comment.body = 'Use the existing shared type as proposed.';
        await vscode.commands.executeCommand('alma.review.save', comment);
        assert.equal(comment.mode, vscode.CommentMode.Preview);
        assert.equal(reviews.items[0].comment, 'Use the existing shared type as proposed.');
        await until(() => chat.testState?.reviewCount === 1 && chat.testState?.selectedReviews.length === 1,
            'new native review starts selected in the draft');
        await chat.tell({kind:'testClick',target:'nativeComments'});
        await pause(450);
        await shot('vscode-native-comments');
        await vscode.commands.executeCommand('alma.chat.focus');
        await chat.tell({ kind: 'testClick', target: 'reviewPick' });
        await pause(500);
        await shot('vscode-native-review-picker');
        // The actual native QuickPick shown in the Xvfb screenshot is at the
        // center top of the 1440 × 960 window. Click its real checkbox and OK
        // button rather than trying to invoke private quick-input commands.
        await exec('xdotool', ['mousemove', '438', '86', 'click', '1']);
        await shot('vscode-native-review-picker-deselected');
        await exec('xdotool', ['mousemove', '997', '55', 'click', '1']);
        await until(() => chat.testState?.selectedReviews.length === 0 && chat.testState?.reviewCount === 1
            && chat.testState?.draft === 'Existing unsent text', 'deselect review without deleting comment or draft');
        await chat.tell({ kind: 'testClick', target: 'reviewPick' });
        await pause(500);
        await exec('xdotool', ['mousemove', '438', '86', 'click', '1']);
        await shot('vscode-native-review-picker-selected');
        await exec('xdotool', ['mousemove', '997', '55', 'click', '1']);
        await until(() => chat.testState?.selectedReviews.length === 1, 'native review picker selected exactly one');
        await vscode.commands.executeCommand('alma.review.insert', comment);
        await until(
            () => chat.testState?.selectedReviews.length === 1 && chat.testState?.draft === 'Existing unsent text',
            'selected review reference did not dump text or duplicate'
        );
        await chat.tell({ kind: 'testClick', target: 'reviewClear' });
        await until(() => chat.testState?.selectedReviews.length === 0, 'clear selected reference without deleting native comment');
        assert.equal(nativeThread.comments.length, 1);
        await vscode.commands.executeCommand('alma.review.insert', comment);
        await until(() => chat.testState?.selectedReviews.length === 1, 'native comment menu adds single review');
        await vscode.commands.executeCommand('workbench.action.closePanel');
        await vscode.commands.executeCommand('alma.chat.focus');
        await shot('vscode-review-selected');
        // Native comments and selected references belong to the original
        // conversation, not whatever another project/thread is being viewed.
        await chat.open(blankThread.id);
        await until(
            () => chat.testState?.active === blankThread.id && chat.testState?.selectedReviews.length === 0 && reviews.native.has(first.id),
            'native workspace comments remain visible without leaking references to another conversation'
        );
        await chat.open(thread.id);
        await until(
            () =>
                chat.testState?.active === thread.id &&
                chat.testState?.selectedReviews.length === 1 &&
                chat.testState?.draft === 'Existing unsent text' &&
                reviews.native.has(first.id),
            'original draft/review restored without duplicate'
        );
        await vscode.window.showTextDocument(await vscode.workspace.openTextDocument(vscode.Uri.file(path.join(root, 'src/App.tsx'))));

        assert.equal(requests.filter(r => r[0] === 'WS' && r[1].includes('generate_response')).length, 0, 'review must not send');
        console.log('Alma phase: Git diff');
        await chat.receive({ kind: 'diff', threadId: thread.id, value: 'src/App.tsx' });
        await shot('vscode-native-diff');
        console.log('Alma phase: recorded changes from real DOM');
        await chat.tell({ kind: 'testClick', target: 'changes' });
        await until(() => requests.some(r => r[1] === '/api/threads/' + thread.id + '/file-writes'), 'recorded changes fetched');
        await pause(300);
        await chat.tell({ kind: 'testClick', target: 'recorded' });
        await until(
            () =>
                ['count = 0', 'count = 1'].every(text =>
                    vscode.window.visibleTextEditors.some(e => e.document.uri.scheme === 'alma-before' && e.document.getText().includes(text))
                ),
            'both historical recorded diff sides'
        );
        await shot('vscode-recorded-tool-diff');
        const old = vscode.window.visibleTextEditors.find(e => e.document.uri.scheme === 'alma-before' && e.document.getText().includes('count = 0'));
        const original = old.document.uri;
        console.log('Alma phase: historical diff rendered; reveal old side');
        await vscode.commands.executeCommand('workbench.action.closeActiveEditor');
        const beforeDoc = await vscode.workspace.openTextDocument(original);
        const beforeEditor = await vscode.window.showTextDocument(beforeDoc, { viewColumn: vscode.ViewColumn.One, preserveFocus: false });
        beforeEditor.selection = new vscode.Selection(0, 0, 0, beforeDoc.lineAt(0).text.length);
        assert.equal(vscode.window.activeTextEditor.document.getText().trim(), 'const count = 0;');
        console.log('Alma phase: historical before selection');
        const oldThread = await vscode.commands.executeCommand('alma.review.add');
        const oldReview = await vscode.commands.executeCommand('alma.review.reply', { thread: oldThread, text: 'Review the original zero.' });
        assert.equal(oldReview.side, 'tool before excerpt');
        assert.equal(oldReview.line, 1);
        assert.equal(oldReview.code, 'const count = 0;');
        const discardThread = await vscode.commands.executeCommand('alma.review.add');
        const discard = await vscode.commands.executeCommand('alma.review.reply', { thread: discardThread, text: 'Discard this note' });
        await vscode.commands.executeCommand('alma.review.remove', discardThread.comments[0]);
        assert(!reviews.items.some(i => i.id === discard.id));
        await vscode.commands.executeCommand('alma.review.insertAll');
        await vscode.commands.executeCommand('alma.review.insertAll');
        await until(() => chat.testState?.selectedReviews.length === 2, 'select all native comments exactly once');
        await vscode.commands.executeCommand('alma.addSelection');
        await until(
            () => chat.testState?.draft.includes('const count = 0;') && chat.testState.draft.includes('tool before excerpt'),
            'historical before code inserted'
        );
        await vscode.commands.executeCommand('alma.chat.focus');
        await shot('vscode-before-selection-in-draft');
        console.log('Alma phase: real DOM IME composition and quoted selection');
        await chat.tell({ kind: 'testClick', target: 'composition' });
        await until(() => chat.testState?.draft.includes('中文输入测试'), 'Chinese composition retained');
        assert.equal(requests.filter(r => r[0] === 'WS' && r[1].includes('generate_response')).length, 0, 'IME Enter must not send');
        await chat.tell({ kind: 'testClick', target: 'quote' });
        await until(() => chat.testState?.draft.includes('> Use the existing shared type.'), 'selected message text quoted');
        console.log('Alma phase: attach image from native host');
        await vscode.commands.executeCommand('alma.addFile', vscode.Uri.file(path.join(root, 'fixture.png')));
        await until(() => chat.testState?.attachments.some(a => a.uploaded), 'real image attachment upload');
        await chat.tell({ kind: 'testClick', target: 'dropImage', value: png.toString('base64') });
        await until(() => chat.testState?.attachments.filter(a => a.uploaded).length === 2, 'real dropped image upload');
        const originalAttachments = chat.testState.attachments.map(a => a.id);
        await chat.tell({ kind: 'testClick', target: 'dropImage', value: png.toString('base64') });
        await chat.tell({ kind: 'testClick', target: 'dropImage', value: png.toString('base64') });
        await until(() => chat.testState?.attachments.filter(a => a.uploaded).length === 4, 'four actual uploaded attachments');
        const originalDraft = chat.testState.draft;
        await setDraft('Please review the existing type.\nKeep the implementation simple.');
        await resizeSidebar(300);
        await chat.tell({ kind: 'testProbe' });
        await pause(150);
        assertLayout('300 four attachments and selected reviews');
        assert.equal(chat.testState.layout.attachmentPreviewCount, 2, 'bounded two thumbnails');
        await shot('vscode-attachments-300');
        await chat.tell({ kind: 'testClick', target: 'attachmentMore' });
        await until(() => chat.testState?.layout.overflowOpen && chat.testState.layout.overflowRows === 4, 'all attachments accessible via overflow');
        await shot('vscode-attachments-overflow');
        await chat.tell({ kind: 'testClick', target: 'previewHidden' });
        await until(async () => {
            await chat.tell({ kind: 'testProbe' });
            return chat.testState?.layout.previewOpen && chat.testState.layout.previewLoaded;
        }, 'hidden attachment preview is real loaded image');
        await shot('vscode-attachment-preview');
        await chat.tell({ kind: 'testClick', target: 'previewEscape' });
        await until(() => !chat.testState.layout.previewOpen && chat.testState.layout.overflowOpen, 'Escape returns to attachment list');
        await chat.tell({ kind: 'testClick', target: 'removeHidden' });
        await until(() => chat.testState.attachments.length === 3, 'remove hidden attachment');
        await chat.tell({ kind: 'testClick', target: 'removeHidden' });
        await until(() => chat.testState.attachments.length === 2 && !chat.testState.layout.overflowOpen, 'remove to visible count closes overflow');
        assert.deepEqual(
            chat.testState.attachments.map(a => a.id),
            originalAttachments,
            'remaining original attachments preserved'
        );
        await chat.tell({ kind: 'testClick', target: 'previewVisible' });
        await until(async () => {
            await chat.tell({ kind: 'testProbe' });
            return chat.testState.layout.previewLoaded;
        }, 'visible thumbnail also opens preview');
        await chat.tell({ kind: 'testClick', target: 'previewEscape' });
        await until(() => !chat.testState.layout.previewOpen, 'close visible preview');
        await setDraft(originalDraft);
        await resizeSidebar(400);

        await chat.tell({ kind: 'testClick', target: 'pasteFile' });
        await until(() => chat.testState?.draft.includes('review notes.txt'), 'pasted nonimage becomes persisted path');
        async function pickerOpen(){
            await chat.tell({kind:'testClick',target:'modelOpen'});
            await until(()=>chat.testState?.modelOpen&&chat.testState?.modelSearchFocused,'actual focused Alma model combobox');
            assert(!chat.testState.modelDonePresent,'no redundant Done button');
        }
        async function pickerClose(){
            await chat.tell({kind:'testClick',target:'modelKey',value:'Escape'});
            await until(()=>!chat.testState?.modelOpen,'Escape closes actual popup');
        }
        function assertPicker(label){
            const state=chat.testState,b=state.modelPickerBounds,w=state.viewport.width;
            assert(b&&b.x>=0&&b.right<=w+1&&b.width<=311&&b.height<=336,label+' compact bounded popover '+JSON.stringify(b));
            assert(state.viewport.sendRight<=w,label+' send remains visible');
            assert(!state.reasoningOpen,label+' reasoning is a different control');
        }
        await pickerOpen();
        await until(()=>chat.testState?.modelGroups.some(t=>t.includes('Fixture'))&&chat.testState.modelRows.some(r=>r.id==='magpie:gemini-helium'),'real provider groups and ordered favorites');
        assert(chat.testState.modelRows[0].id==='magpie:gemini-helium'&&chat.testState.modelRows[0].text.includes('1M'));
        assert(chat.testState.modelStarCount>=2);
        assertPicker('400 dark many providers');
        await shot('vscode-model-picker');
        await chat.tell({kind:'testClick',target:'modelGroup',value:'magpie'});
        await until(()=>chat.testState?.modelGroupPage.includes('Magpie')&&chat.testState.modelGroups.some(t=>t.includes('Google'))&&chat.testState.modelRows.length===8,'router vendor groups actually opened');
        assert(chat.testState.modelRows.some(r=>r.id.includes('enterprise-preview')&&r.nameScroll>r.nameWidth),'long display name ellipsizes in real DOM');
        await shot('vscode-model-router-dark');
        await chat.tell({kind:'testClick',target:'modelKey',value:'ArrowLeft'});
        await until(()=>!chat.testState?.modelGroupPage&&chat.testState.modelGroups.some(t=>t.includes('Magpie')),'keyboard returns to provider list');
        await chat.tell({kind:'testClick',target:'modelSearch',value:'Second'});
        await until(()=>chat.testState?.modelRows.length===1&&chat.testState.modelRows[0].id==='fixture:model2','search yields model in real DOM');
        await shot('vscode-alma-model-search');
        await chat.tell({kind:'testClick',target:'favorite',value:'Second Model'});
        await until(()=>favorites.includes('fixture:model2')&&chat.testState.modelOpen&&chat.testState.modelStarCount>=1,'favorite persisted without selecting or closing');
        assert.equal(thread.model,'fixture:model');
        await chat.tell({kind:'testClick',target:'modelKey',value:'ArrowDown'});
        await until(()=>chat.testState?.modelHighlighted,'keyboard focus highlight');
        await chat.tell({kind:'testClick',target:'modelKey',value:'Enter'});
        await until(()=>thread.model==='fixture:model2'&&chat.testState?.model==='fixture:model2'&&!chat.testState.modelOpen,'Enter selects model, closes, persists');
        await pickerOpen();
        await chat.tell({kind:'testClick',target:'modelSearch',value:'Second'});
        await until(()=>chat.testState?.modelRows.some(r=>r.id==='fixture:model2'&&r.selected),'true selected check state');
        await shot('vscode-model-selected');
        await chat.tell({kind:'testClick',target:'modelOutside'});
        await until(()=>!chat.testState?.modelOpen,'outside click closes');
        await chat.tell({kind:'testClick',target:'effortOpen'});
        await until(()=>chat.testState?.reasoningOpen&&!chat.testState.modelOpen,'separate reasoning menu');
        await shot('vscode-reasoning-picker');
        await chat.tell({ kind: 'testClick', target: 'effort', value: 'high' });
        await until(()=>thread.reasoningEffort==='high'&&!chat.testState.reasoningOpen,'reasoning level persisted and separate menu closed');
        // Real VS Code light/dark, narrow/mid/wide sidebar geometry.
        for(const theme of ['Dark Modern','Light Modern']){
            await vscode.workspace.getConfiguration('workbench').update('colorTheme',theme,vscode.ConfigurationTarget.Global);
            await pause(500);await chat.tell({kind:'testProbe'});
            await until(()=>chat.testState.layout.theme.includes(theme.startsWith('Dark')?'vscode-dark':'vscode-light'),'actual model theme');
            for(const width of [300,440,520]){
                await resizeSidebar(width);await pickerOpen();
                await until(()=>chat.testState.modelGroups.some(t=>t.includes('Magpie')),'provider groups visible');
                assertPicker(width+' '+theme);
                await shot('vscode-model-'+width+'-'+theme.split(' ')[0].toLowerCase());
                if(width===300&&theme==='Light Modern'){
                    await chat.tell({kind:'testClick',target:'modelSearch',value:'enterprise preview'});
                    await until(()=>chat.testState?.modelRows.some(r=>r.id.includes('enterprise-preview')),'multi-word model search');
                    assert(chat.testState.modelRows.some(r=>r.nameScroll>r.nameWidth));
                    await shot('vscode-model-long-name-300-light');
                }
                await pickerClose();
            }
        }
        // A small/medium catalog expands provider/vendor headers exactly as
        // the native list; the large-catalog drill page is sidebar-specific.
        await pickerOpen();await chat.tell({kind:'testClick',target:'modelSearch',value:'Second'});
        await until(()=>chat.testState.modelRows.some(r=>r.id==='fixture:model2'&&r.selected),'favorite model remains selected');
        await chat.tell({kind:'testClick',target:'favorite',value:'Second Model'});
        await until(()=>!favorites.includes('fixture:model2')&&chat.testState.modelOpen,'favorite removal persisted');
        await chat.tell({kind:'testClick',target:'modelSearch',value:'GPT-5.6 Luna'});
        await until(()=>chat.testState.modelRows.some(r=>r.id==='magpie:openai/gpt-5.6-luna'),'real style model search');
        await chat.tell({kind:'testClick',target:'model',value:'magpie:openai/gpt-5.6-luna'});
        await until(()=>thread.model==='magpie:openai/gpt-5.6-luna'&&!chat.testState.modelOpen,'select router model');
        compactModelCatalog=true;
        await resizeSidebar(440);await pickerOpen();
        await until(()=>chat.testState.modelRows.some(r=>r.id==='magpie:google-vertex/gemini-3.1-flash-lite')&&chat.testState.modelGroups.some(t=>t.includes('Google'))&&!chat.testState.modelGroups.some(t=>t.includes('Codex')),'native expanded provider/vendor layout');
        assertPicker('440 light inline providers');
        await shot('vscode-model-native-expanded-light');
        await pickerClose();compactModelCatalog=false;
        await vscode.workspace.getConfiguration('workbench').update('colorTheme','Dark Modern',vscode.ConfigurationTarget.Global);await pause(500);await resizeSidebar(400);
        // ACP advertised model effort, including Fast, still uses real route.
        await pickerOpen();await chat.tell({kind:'testClick',target:'modelSearch',value:'Codex'});
        await until(()=>chat.testState.modelRows.some(r=>r.id==='codex:codex'),'ACP model searchable');
        await chat.tell({kind:'testClick',target:'model',value:'codex:codex'});
        await until(()=>thread.model==='codex:codex'&&!chat.testState.modelOpen,'ACP model click persists and closes');
        // The agent's same-name command has priority over host skills and
        // remains a literal command, not a blue bundled skill token.
        await chat.refresh();
        const savedComposer=chat.testState.draft;
        await setDraft('/animate');
        await until(()=>chat.testState.slashVisible.find(r=>r.selected)?.label==='/animate','exact native ACP command takes precedence');
        await chat.tell({kind:'testClick',target:'draftKey',value:'Enter'});
        await until(()=>chat.testState.draft==='/animate '&&!chat.testState.draftSkills.length,'ACP literal fills draft without sending');
        await setDraft(savedComposer);
        await chat.tell({kind:'testClick',target:'effortOpen'});
        await until(()=>chat.testState.reasoningOpen,'ACP reasoning popup');
        await chat.tell({kind:'testClick',target:'fast'});
        await until(()=>thread.fastMode===true&&chat.testState.modelFast,'ACP advertised fast switch persists');
        await chat.tell({kind:'testClick',target:'fast'});
        await until(()=>thread.fastMode===false&&!chat.testState.modelFast,'ACP fast switch can turn off');
        await chat.tell({kind:'testClick',target:'effort',value:'ultra'});
        await until(()=>thread.reasoningEffort==='ultra'&&!chat.testState.reasoningOpen,'ACP advertised effort persists');
        await pickerOpen();await chat.tell({kind:'testClick',target:'modelSearch',value:'Second'});
        await until(()=>chat.testState.modelRows.some(r=>r.id==='fixture:model2'),'return to previous model');
        await chat.tell({kind:'testClick',target:'model',value:'fixture:model2'});
        await until(()=>thread.model==='fixture:model2'&&!chat.testState.modelOpen,'restore selected model');
        await chat.tell({kind:'testClick',target:'effortOpen'});
        await until(()=>chat.testState.reasoningOpen,'restore reasoning');
        await chat.tell({kind:'testClick',target:'effort',value:'high'});
        await until(()=>thread.reasoningEffort==='high'&&!chat.testState.reasoningOpen,'restore high effort');
        await chat.tell({kind:'testClick',target:'toolsMenu'});
        await pause(120);
        await shot('vscode-alma-composer-tools');
        await chat.tell({kind:'testClick',target:'permission',value:'Auto: dangerous commands ask'});
        await until(()=>permission==='auto'&&chat.testState.permission==='auto','actual scoped permission API');
        await chat.tell({ kind: 'testClick', target: 'changes' }); // close recorded history after verifying its native Diff
        await shot('vscode-attachment');
        console.log('Alma phase: synthetic streaming message');
        await until(() => threadSockets.size > 0, 'live thread socket');
        const publish = (type, data) => {
            for (const ws of threadSockets) ws.send(JSON.stringify({ type, data, timestamp: new Date().toISOString() }));
        };
        const live = message('stream-fixture', 'assistant', 'Streaming fixture: ', 2);
        messages.push(live);
        publish('thread_generating', { id: thread.id, isGenerating: true });
        publish('message_added', live);
        await pause(250);
        const d1 = {
            type: 'text_append',
            threadId: thread.id,
            messageId: live.id,
            seq: 1,
            streamEpoch: 'fixture-stream',
            partIndex: 0,
            partType: 'text',
            text: 'chunk one; ',
        };
        publish('message_delta', { threadId: thread.id, messageId: live.id, deltas: [d1, d1] });
        await pause(150);
        publish('message_delta', { threadId: thread.id, messageId: live.id, deltas: [{ ...d1, seq: 2, text: 'chunk two.' }] });
        await until(
            () => chat.testState?.text.includes('Streaming fixture: chunk one; chunk two.'),
            'real incremental DOM rendering without duplicate sequence'
        );
        const reasoning = { type: 'reasoning', text: 'Inspect the existing shared type.', state: 'done' },
            tool = { type: 'tool-read', toolCallId: 'fixture-tool', state: 'output-available', input: { file_path: 'src/App.tsx' }, output: 'Read completed' };
        publish('message_delta', {
            threadId: thread.id,
            messageId: live.id,
            deltas: [
                { ...d1, type: 'part_add', seq: 3, partIndex: 1, part: reasoning },
                { ...d1, type: 'part_add', seq: 4, partIndex: 2, part: tool },
            ],
        });
        await until(() => chat.testState?.text.includes('Thinking') && chat.testState?.text.includes('read'), 'actual reasoning and tool presentation');
        await chat.tell({ kind: 'testClick', target: 'latest' });
        const streamGeometry = chat.testState.viewport;
        assert(
            streamGeometry.composerRight <= streamGeometry.width &&
                streamGeometry.sendRight <= streamGeometry.width &&
                streamGeometry.stopRight <= streamGeometry.width &&
                streamGeometry.reviewRight <= streamGeometry.width,
            'Send/Stop and review remain visible with multiple images ' + JSON.stringify(streamGeometry)
        );
        const fullDraft = chat.testState.draft;
        await setDraft('Review the original implementation.\nPreserve the existing shared type.');
        assertLayout('400 streaming with images and review');
        await shot('vscode-streaming-fixture');
        // Wide light theme is a real VS Code theme setting in this isolated profile.
        await resizeSidebar(520);
        await vscode.workspace.getConfiguration('workbench').update('colorTheme', 'Light Modern', vscode.ConfigurationTarget.Global);
        await pause(700);
        await chat.tell({ kind: 'testProbe' });
        await until(() => chat.testState.layout.theme.includes('vscode-light'), 'actual light theme');
        assertLayout('520 light with images and review');
        await shot('vscode-wide-light');
        await vscode.workspace.getConfiguration('workbench').update('colorTheme', 'Dark Modern', vscode.ConfigurationTarget.Global);
        await pause(700);
        await chat.tell({ kind: 'testProbe' });
        await until(() => chat.testState.layout.theme.includes('vscode-dark'), 'actual dark theme');
        await resizeSidebar(300);
        // A real Webview receives recorded-shape tool parts; no shell command or provider runs.
        const activity=message('tool-activity-fixture','assistant','Inspect repository activity',3);
        const command='git diff --stat -- src/App.tsx';
        const longOutput='src/App.tsx | 4 ++--\n'.repeat(180)+'END OF REPORT';
        activity.message.parts.push(
            {type:'tool-Bash',toolCallId:'fixture-shell',state:'output-available',input:{command},output:longOutput,durationMs:1520},
            {type:'tool-Read',state:'output-available',input:{file_path:'src/App.tsx'},output:'export const demo = true;'},
            {type:'tool-Edit',state:'input-available',input:{file_path:'src/App.tsx'}},
            {type:'dynamic-tool',toolName:'mcp__tracker__lookup',state:'output-error',input:{key:'DEMO-7'},errorText:'Fixture ticket not found'}
        );
        messages.push(activity);publish('message_added',activity);
        const tapTool=async(value,index=0)=>{await chat.tell({kind:'testClick',target:'toolFixture',value,index});await pause(140);await chat.tell({kind:'testProbe'});};
        await until(()=>chat.testState?.text.includes('Inspect repository activity'),'activity fixture arrived');
        await tapTool('open');
        await until(()=>chat.testState?.text.includes('mcp__tracker__lookup'),'group disclosure opens');
        assert(chat.testState.text.includes('1 running') && chat.testState.text.includes('1 failed'));
        await shot('vscode-tools-dark-list-300');
        await tapTool('row');await until(()=>chat.testState?.text.includes('Copy raw call'),'command details open');
        assert(!chat.testState.text.includes('END OF REPORT'),'long output starts with bounded preview');
        await tapTool('Copy Command');await until(async()=>await vscode.env.clipboard.readText()===command,'copies exact original command');
        await tapTool('Show full result');await until(()=>chat.testState?.text.includes('END OF REPORT'),'full result accessible');
        await shot('vscode-tools-dark-command-300');
        await tapTool('row');await tapTool('row',3);
        await until(()=>chat.testState?.text.includes('Fixture ticket not found'),'failure details open');
        await resizeSidebar(400);
        await vscode.workspace.getConfiguration('workbench').update('colorTheme','Light Modern',vscode.ConfigurationTarget.Global);
        await pause(600);await chat.tell({kind:'testProbe'});await until(()=>chat.testState.layout.theme.includes('vscode-light'),'tool screenshot light theme');
        await shot('vscode-tools-light-failure-400');
        await tapTool('close');await until(()=>!chat.testState?.text.includes('Fixture ticket not found'),'group closes');
        await shot('vscode-tools-light-collapsed-400');
        messages.splice(messages.indexOf(activity),1);publish('message_deleted',{threadId:thread.id,messageId:activity.id});
        await vscode.workspace.getConfiguration('workbench').update('colorTheme','Dark Modern',vscode.ConfigurationTarget.Global);await resizeSidebar(300);
        // Long Markdown code/table cells must wrap inside the sole message viewport.
        const stress = message(
            'layout-code',
            'assistant',
            'Long code layout stress\n\n```ts\n' +
                'constVeryLongIdentifier'.repeat(20) +
                '\n```\n\n| Column | Value |\n| --- | --- |\n| long | ' +
                'longValue'.repeat(20) +
                ' |',
            3
        );
        messages.push(stress);
        publish('message_added', stress);
        await until(() => chat.testState.text.includes('Long code layout stress'), 'real long Markdown rendered');
        assertLayout('300 wrapped Markdown code/table');
        await shot('vscode-long-code-300');
        messages.splice(messages.indexOf(stress), 1);
        publish('message_deleted', { threadId: thread.id, messageId: stress.id });
        await setDraft(fullDraft);
        await resizeSidebar(400);

        live.message.parts[0].text = 'Streaming fixture: chunk one; chunk two.';
        live.message.parts.push(reasoning, tool);
        publish('message_updated', live);
        publish('thread_generating', { id: thread.id, isGenerating: false });
        console.log('Alma phase: reconnect to same thread');
        const beforeReconnect = requests.filter(r => r[0] === 'GET' && r[1].startsWith('/api/threads/' + thread.id + '?')).length;
        for (const ws of threadSockets) ws.terminate();
        await until(
            () =>
                chat.testState?.connected &&
                requests.filter(r => r[0] === 'GET' && r[1].startsWith('/api/threads/' + thread.id + '?')).length > beforeReconnect &&
                chat.testState?.text.includes('Streaming fixture: chunk one; chunk two.'),
            'reconnected authoritative snapshot'
        );
        assert.equal(requests.filter(r => r[0] === 'WS' && r[1].includes('generate_response')).length, 0, 'before selection must not send');
        console.log('Alma phase: human-controlled approval');
        approvals.push({ requestId: 'fixture-approval', threadId: thread.id, title: 'Fixture: confirm tool', message: 'Read a file?', source: 'tool' });
        for (const ws of wss.clients) ws.send(JSON.stringify({ type: 'show', request: approvals[0] }));
        await until(() => chat.testState?.approvals.includes('Fixture: confirm tool'), 'approval UI');
        await chat.tell({ kind: 'testClick', target: 'allow' });
        await until(() => approvals.length === 0 && !chat.testState?.approvals.includes('Fixture: confirm tool'), 'approval accepted once');
        console.log('Alma phase: structured user question');
        questions.push({
            requestId: 'fixture-question',
            threadId: thread.id,
            questions: [
                { question: 'Which implementation?', allowCustomAnswer: false, options: [{ label: 'Use existing type' }, { label: 'Create new type' }] },
            ],
        });
        for (const ws of wss.clients) ws.send(JSON.stringify({ type: 'show', request: questions[0] }));
        await until(() => chat.testState?.approvals.includes('Which implementation?'), 'actual structured question UI');
        await shot('vscode-user-question');
        await chat.tell({ kind: 'testClick', target: 'question' });
        await until(() => questions.length === 0 && !chat.testState?.approvals.includes('Which implementation?'), 'explicit question response');
        console.log('Alma phase: explicit send only after all reviewing');
        await until(() => chat.testState?.connected, 'socket connected');
        await setDraft(chat.testState.draft+' /skills:animate');
        await until(()=>chat.testState.slashVisible.find(r=>r.selected)?.label==='/skills:animate','select real skill for outgoing turn');
        await chat.tell({kind:'testClick',target:'draftKey',value:'Enter'});
        await until(()=>chat.testState.draftSkills.some(s=>s.id==='project-animate'),'blue skill chip ready to send');
        await shot('vscode-slash-wire-skill');
        await chat.tell({ kind: 'testClick', target: 'send' });
        await until(() => requests.filter(r => r[0] === 'WS' && r[1].includes('generate_response')).length === 1, 'one deliberate send');
        assert(
            reviews.items.every(i => !i.sent),
            'native reviews remain pending until server acknowledges'
        );
        assert(sentEcho);
        messages.push(sentEcho);
        for (const t of threadSockets) t.send(JSON.stringify({ type: 'message_added', data: sentEcho }));
        await until(
            () =>
                chat.testState?.text.includes('tool before excerpt') &&
                chat.testState?.draft === '' &&
                reviews.items.every(i => i.sent) &&
                chat.testState?.selectedReviews.length === 0,
            'server-acknowledged sent fixture'
        );
        assert(reviews.items.every(i => i.sent && !i.selected));
        await shot('vscode-sent-fixture');
        const priorSends=requests.filter(r=>r[0]==='WS'&&r[1].includes('generate_response')).length;
        thread.isGenerating=true;
        publish('thread_generating',{id:thread.id,isGenerating:true});
        await until(()=>chat.testState?.viewport.stopRight,'running state for queue');
        await setDraft('Queued after current response');
        await chat.tell({kind:'testClick',target:'send'});
        await until(()=>chat.testState?.queue.includes('Queued after current response'),'real queue row');
        assert.equal(requests.filter(r=>r[0]==='WS'&&r[1].includes('generate_response')).length,priorSends);
        await shot('vscode-alma-queued');
        thread.isGenerating=false;
        publish('generation_completed',{threadId:thread.id});
        await until(()=>!!queueEcho,'queued message sent only after authoritative idle');
        messages.push(queueEcho);
        publish('message_added',queueEcho);
        await until(()=>chat.testState?.queue.length===0&&chat.testState?.text.includes('Queued after current response'),'queued message acknowledged');

        await chat.tell({kind:'testClick',target:'newChat'});
        await until(()=>createdThreads.length===1&&chat.testState?.active===createdThreads[0].id,'actual new chat bound to current VS Code workspace');
        await shot('vscode-current-project-new');
        await chat.tell({kind:'testClick',target:'history'});
        await until(()=>chat.testState?.historyOpen,'new local history');
        await chat.tell({kind:'testClick',target:'historyThread',value:thread.id});
        await until(()=>chat.testState?.active===thread.id&&chat.testState?.text.includes('Queued after current response'),'return to previous current-workspace chat using actual picker');
        await shot('vscode-current-project-restored');

        // Reproduce Leon's clipping: the current chat, a long actual MCP
        // list and a real resized VS Code window with a short sidebar.
        longMcp=true;await chat.capabilities();await pause(200);
        await resizeSidebar(300);
        // Xvfb has no EWMH window manager, so getactivewindow can fail.
        // Resolve the actual fixture top-level X11 window by title and
        // measured dimensions (never the root or a webview child).
        const ids=(await exec('xdotool',['search','--onlyvisible','--name','alma-test-repo'])).stdout.trim().split(/\s+/);
        const windows=await Promise.all(ids.map(async id=>{
            const raw=(await exec('xdotool',['getwindowgeometry','--shell',id])).stdout;
            const dimension=k=>Number(raw.match(new RegExp('^'+k+'=(\\d+)$','m'))?.[1]);
            const title=(await exec('xdotool',['getwindowname',id])).stdout.trim();
            return {id,title,width:dimension('WIDTH'),height:dimension('HEIGHT')};
        }));
        const fixtureWindow=windows.filter(w=>w.width>=900&&w.height>=600).sort((a,b)=>b.width*b.height-a.width*a.height)[0];
        assert(fixtureWindow,'actual X11 fixture window '+JSON.stringify(windows));
        const windowId=fixtureWindow.id,originalW=fixtureWindow.width,originalH=fixtureWindow.height;
        console.log('Actual fixture window',JSON.stringify(fixtureWindow));
        async function resizedWindow(w,h){
            await exec('xdotool',['windowsize',windowId,String(w),String(h)]);
            await pause(500);await chat.tell({kind:'testProbe'});
        }
        const shortShot=async name=>{if(dir){await pause(550);await exec('import',['-window',windowId,path.join(dir,name+'.png')]);}};
        const pop=id=>chat.testState?.anchoredPopups?.find(p=>p.id===id);
        const popupFits=(id,label)=>{
            const p=pop(id),v=chat.testState.viewport;
            assert(p?.placed&&p.visibility==='visible',label+' popup is actually mounted');
            assert(p.rect.x>=0&&p.rect.y>=0&&p.rect.right<=v.width+1&&p.rect.bottom<=v.height+1,label+' visible Webview bounds '+JSON.stringify(p.rect)+' '+JSON.stringify(v));
            assert(p.rows.some(row=>row.within&&row.hit),label+' visible row accepts real hit testing');
        };
        async function popupOpen(id,target){
            await chat.tell({kind:'testClick',target});
            await until(()=>pop(id)?.placed&&pop(id).visibility==='visible','actual anchored '+id);
            popupFits(id,id);
        }
        try{
            await resizedWindow(1060,410);
            await until(()=>chat.testState.viewport.height<380,'actual short VS Code Webview');
            for(const theme of ['Dark Modern','Light Modern']){
                await vscode.workspace.getConfiguration('workbench').update('colorTheme',theme,vscode.ConfigurationTarget.Global);
                await pause(500);await chat.tell({kind:'testProbe'});
                await until(()=>chat.testState.layout.theme.includes(theme.startsWith('Dark')?'vscode-dark':'vscode-light'),'actual short panel theme');
                const add=chat.testState.composerAdd;
                assert(add.rect.width>=26&&add.hit&&!add.disabled,'composer plus remains visible and clickable');
                await popupOpen('composerMore','toolsMenu');
                assert(pop('composerMore').scroll.some(x=>x.total>x.height),'long MCP list scrolls in bounded popup');
                await shortShot('vscode-short-tools-'+theme.split(' ')[0].toLowerCase());
                const last='Fixture MCP server 24 with a descriptive name';
                await chat.tell({kind:'testClick',target:'popupReveal',popup:'composerMore',value:last});
                await until(()=>pop('composerMore').rows.some(r=>r.label===last&&r.within&&r.hit),'last MCP checkbox can scroll fully into view');
                const before=pop('composerMore').rows.find(r=>r.label===last).checked;
                await chat.tell({kind:'testClick',target:'popupClick',popup:'composerMore',value:last});
                await until(()=>pop('composerMore').rows.some(r=>r.label===last&&r.checked!==before),'actual clicked last MCP checkbox toggled');
                await chat.tell({kind:'testClick',target:'popupScroll',value:'composerMore'});
                await until(()=>pop('composerMore').rows.some(r=>r.label==='Bypass: no tool approval'&&r.within&&r.hit),'bottom permission row reachable');
                await shortShot('vscode-short-tools-bottom-'+theme.split(' ')[0].toLowerCase());
                await chat.tell({kind:'testClick',target:'popupClick',popup:'composerMore',value:'Auto: dangerous commands ask'});
                await until(()=>!pop('composerMore')&&permission==='auto','permission selection at bottom actually worked');
                await popupOpen('modelPopup','modelOpen');
                await chat.tell({kind:'testClick',target:'modelKey',value:'Escape'});
                await until(()=>!pop('modelPopup'),'model escape closes short popup');
                await popupOpen('effortPopup','effortOpen');
                await chat.tell({kind:'testClick',target:'popupEscape',value:'effortPopup'});
                await until(()=>!pop('effortPopup'),'effort escape closes short popup');
                await setDraft('@App');
                await until(()=>pop('mentionPopup')?.placed,'real workspace file completion');
                popupFits('mentionPopup','file mention short viewport');
                await chat.tell({kind:'testClick',target:'draftEscape'});
                await until(()=>!pop('mentionPopup'),'file completion dismissed');
                await setDraft('/');
                await until(()=>pop('slashPopup')?.placed&&chat.testState.slashVisible.some(r=>r.label==='All skills'),'real short slash grouped completion');
                popupFits('slashPopup','slash short viewport');
                await shortShot('vscode-short-slash-'+theme.split(' ')[0].toLowerCase());
                await chat.tell({kind:'testClick',target:'draftEscape'});
                await until(()=>!pop('slashPopup'),'slash completion dismissed');
                await setDraft('');
            }
            // The overflowed attachment chooser is also portaled/bounded,
            // even when a draft has enough thumbnails and a tall input.
            for(let i=0;i<4;i++){
                await chat.tell({kind:'testClick',target:'dropImage',value:png.toString('base64')});
                await until(()=>chat.testState.attachments.length===i+1&&chat.testState.attachments.every(f=>f.uploaded),'actual short panel image upload '+i);
            }
            await setDraft('Long draft in a short pane\n'.repeat(12));
            await popupOpen('attachmentPopup','attachmentMore');
            // The real upload response can canonicalize the original file
            // name; assert against the returned attachment, not the drop name.
            const attachmentLabel='Preview '+chat.testState.attachments[0].name;
            assert(pop('attachmentPopup').rows.some(r=>r.label===attachmentLabel&&r.within&&r.hit),'attachment entry in short viewport accepts hit testing '+JSON.stringify(pop('attachmentPopup')));
            await shortShot('vscode-short-attachment-overflow');
            await chat.tell({kind:'testClick',target:'popupClick',popup:'attachmentPopup',value:attachmentLabel});
            await until(async()=>{await chat.tell({kind:'testProbe'});return chat.testState.layout.previewOpen&&chat.testState.layout.previewLoaded;},'actual short viewport attachment opens its real image');
            await chat.tell({kind:'testClick',target:'previewEscape'});
            await until(()=>!chat.testState.layout.previewOpen&&!!pop('attachmentPopup'),'short viewport Escape returns to attachment popup');
            await chat.tell({kind:'testClick',target:'popupEscape',value:'attachmentPopup'});
            await until(()=>!pop('attachmentPopup'),'short attachment popup dismissed');
            thread.isGenerating=true;publish('thread_generating',{id:thread.id,isGenerating:true});
            await until(()=>chat.testState.viewport.stopRight&&chat.testState.composerAdd.hit,'streaming stop and plus remain reachable');
            await popupOpen('composerMore','toolsMenu');await shortShot('vscode-short-streaming-menu');
            await chat.tell({kind:'testClick',target:'popupEscape',value:'composerMore'});
            await until(()=>!pop('composerMore'),'streaming menu dismissed');
            thread.isGenerating=false;publish('thread_generating',{id:thread.id,isGenerating:false});
        }finally{
            await resizedWindow(originalW,originalH);
        }
        assert(!requests.some(r=>typeof r[1]==='string'&&(r[1].includes('/foreign-thread')||r[1].includes('/global-thread'))));
    } finally {
        for (const ws of wss.clients) ws.terminate();
        wss.close();
        server.close();
    }
}
module.exports = {
    run: () => Promise.race([run(), new Promise((_, reject) => setTimeout(() => reject(Error('Whole VS Code integration timed out')), 220000))]),
};
