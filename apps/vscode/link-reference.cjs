const jiraKey = /^[A-Z][A-Z0-9_]+-[1-9]\d*$/;
function jiraUrl(base,key) {
    if (!jiraKey.test(key)) return null;
    try {
        const u = new URL(base);
        if (!/^https?:$/.test(u.protocol) || u.username || u.password || u.search || u.hash) return null;
        u.pathname = u.pathname.replace(/\/+$/, '') + '/browse/' + key;
        return u.href;
    } catch { return null; }
}
function parseReference(raw, requireFileShape=true) {
    if (typeof raw !== 'string' || raw.length >= 4096 || /[\x00-\x1f]/.test(raw)) return null;
    let value = raw.trim().replace(/^<(.*)>$/,'$1');
    const m = /(?:#L?(\d+)(?:C(\d+))?(?:-L?(\d+)(?:C(\d+))?)?|:(\d+)(?:-(\d+)|:(\d+))?)$/i.exec(value);
    if (m) value = value.slice(0,m.index);
    if (/^file:/i.test(value)) {
        if (!/^file:\/\/\/(?!\/)/i.test(value)) return null;
        value = value.slice(7);
        if (/^\/[A-Z]:\//i.test(value)) value = value.slice(1);
    }
    try { value = decodeURIComponent(value); } catch { return null; }
    if (!value || /^[\\/]{2}|^~|[\x00-\x1f*?<>|]/.test(value) || (/^[a-z][a-z\d+.-]*:/i.test(value) && !/^[a-z]:[\\/]/i.test(value)) || value.replace(/^[a-z]:[\\/]/i,'').includes(':')) return null;
    if (requireFileShape && !/[\\/]/.test(value) && !/\.[\w+-]+$/.test(value) && !/^(Makefile|Dockerfile|README|LICENSE)$/i.test(value)) return null;
    const n = (v,max=1e7)=>Math.max(1,Math.min(max,Number(v)||1));
    return {value,line:n(m?.[1] || m?.[5]),col:n(m?.[2] || m?.[7],1e6),...(m?.[3]||m?.[6]?{endLine:n(m[3]||m[6]),endCol:m[4]?n(m[4],1e6):null}:{})};
}
module.exports={jiraKey,jiraUrl,parseReference};
