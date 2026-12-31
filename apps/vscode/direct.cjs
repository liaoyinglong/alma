const path=require('node:path'),crypto=require('node:crypto');
function directHTML(webview,dir,toUri,test=false,jira=false){
 const nonce=crypto.randomBytes(16).toString('hex'),script=n=>'<script nonce="'+nonce+'" src="'+toUri(path.join(dir,n))+'"></script>';
 return `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'nonce-${nonce}'; style-src ${webview.cspSource}; img-src blob: data:; font-src none; connect-src none; form-action none; base-uri none"><link rel="stylesheet" href="${toUri(path.join(dir,'chat.css'))}"></head><body data-jira="${jira===true}" data-test="${test}">
 <div id="app"></div>
 ${script('bridge-mailbox.js')}${script('chat-state.js')}${script('webview-runtime.js')}${script('media/chat.js')}</body></html>`
}
module.exports={directHTML};
