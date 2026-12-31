// Run in a real VS Code host with Alma's own Go/SQLite fixture on loopback.
// The server has fresh synthetic records and deliberately no Node/model.
const vscode=require('vscode'), assert=require('node:assert/strict'), fs=require('node:fs/promises'), path=require('node:path');
const {execFile}=require('node:child_process'),{promisify}=require('node:util');
const pause=ms=>new Promise(r=>setTimeout(r,ms));
async function until(fn,description,ms=30000){
 const start=Date.now();while(Date.now()-start<ms){if(await fn())return;await pause(120)}throw Error('Timed out: '+description);
}
async function shot(name){
 // Wait for the actual Chromium compositor after the DOM bridge reports.
 await pause(700);
 await promisify(execFile)('import',['-window','root',path.join(process.env.ALMA_VSCODE_SHOTS,name+'.png')]);
}
async function run(){
 const m=JSON.parse(await fs.readFile(process.env.D_ALMA_TEST_FIXTURE_MANIFEST,'utf8'));
 const root=vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
 assert.equal(await fs.realpath(root),await fs.realpath(path.join(m.dataDir,'shared-project')));
 await vscode.workspace.getConfiguration('alma').update('port',Number(m.port),vscode.ConfigurationTarget.Workspace);
 const ext=vscode.extensions.getExtension('alma-local.alma-lite');
 assert(ext);const {chat}=await ext.activate();
 await vscode.commands.executeCommand('alma.chat.focus');
 if((await vscode.commands.getCommands(true)).includes('workbench.action.closeAuxiliaryBar'))await vscode.commands.executeCommand('workbench.action.closeAuxiliaryBar');
 // The actual backend's persisted rows are loaded by the normal client.
 await until(()=>chat.ready&&!chat.opening&&chat.owns(m.chat),'current workspace index');
 await chat.open(m.chat);
 await until(()=>chat.testState?.connected&&chat.testState?.text.includes('Both clients read the same history'),'real SQLite chat history loaded through Alma HTTP/WS',40000);
 const exec=promisify(execFile);
 for(const gutter of [51,48,54,45,57]){
   const w=chat.testState.viewport.width;if(Math.abs(w-440)<8)break;
   const x=w+gutter;
   await exec('xdotool',['mousemove',String(x),'450','mousedown','1','sleep','0.1','mousemove',String(x+440-w),'450','sleep','0.2','mouseup','1']);
   await chat.tell({kind:'testProbe'});await pause(250);
 }
 assert(Math.abs(chat.testState.viewport.width-440)<15,'real backend actual sidebar width');
 assert.equal(chat.active,m.chat);assert.equal(chat.project,m.project);
 assert(chat.threads.every(t=>t.workspaceId===m.project));
 await chat.tell({kind:'testClick',target:'history'});
 await until(()=>chat.testState?.active===m.chat&&chat.testState?.text.includes('Both clients read the same history')&&chat.testState?.historyOpen,'current-workspace history');
 assert(!chat.testState.projectSelectorPresent);
 assert(chat.testState.historyTitles.some(t=>t.includes('Shared chat history')));
 await shot('vscode-real-alma-history');
 await chat.tell({kind:'testClick',target:'history'});
 await chat.tell({kind:'testClick',target:'modelOpen'});
 await until(()=>chat.testState?.active===m.chat&&chat.testState?.text.includes('Both clients read the same history')&&chat.testState?.modelOpen&&chat.testState.modelGroups.length>0,'real backend model catalog');
 await shot('vscode-real-alma-model');
 await chat.tell({kind:'testClick',target:'modelDone'});
 const initial=chat.threads.length;
 await chat.tell({kind:'testClick',target:'newChat'});
 try { await until(()=>chat.active!==m.chat&&chat.threads.length===initial+1&&chat.testState?.active===chat.active,'new actual project thread'); }
 catch(e){console.error('New thread diagnostics',JSON.stringify({active:chat.active,threads:chat.threads.map(t=>({id:t.id,title:t.title,workspaceId:t.workspaceId})),state:chat.testState,last:chat.lastCommand}));throw e;}
 await shot('vscode-real-alma-new');
 const response=await fetch('http://127.0.0.1:'+m.port+'/api/threads/'+encodeURIComponent(chat.active));
 assert(response.ok);
 assert.equal((await response.json()).workspaceId,m.project);
 await chat.tell({kind:'testClick',target:'history'});
 await until(()=>chat.testState?.historyOpen,'reopen actual workspace history');
 await chat.tell({kind:'testClick',target:'historyThread',value:m.chat});
 await until(()=>chat.testState?.active===m.chat&&chat.testState?.text.includes('Both clients read the same history'),'original thread restored through history picker');
 await shot('vscode-real-alma-restored');
 console.log('Actual Alma Go/SQLite + actual VS Code: scoped history, model catalog, new thread and original persisted conversation PASS');
}
module.exports={run};
