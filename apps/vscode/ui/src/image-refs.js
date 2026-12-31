// Inline image reference helpers shared by the VS Code composer UI and tests.
// Matches the desktop app's [#imageN] token format and imageNumber metadata.

export function imageToken(num) {
    return Number.isInteger(num) && num > 0 ? `[#image${num}]` : '';
}

export function nextImageNumber(files = [], seq = 0, text = '') {
    let n = Number.isInteger(seq) && seq > 0 ? seq : 0;
    for (const f of files) {
        if (Number.isInteger(f?.imageNumber) && f.imageNumber > n) n = f.imageNumber;
    }
    const s = String(text || '');
    while (s.includes(imageToken(n + 1))) {
        n++;
    }
    return n + 1;
}

export function insertImageTokens(text, start, end, tokens) {
    const s = String(text || '');
    const tok = String(tokens || '');
    if (!tok) return { text: s, caret: Math.max(0, Math.min(start ?? s.length, s.length)) };
    let a = Math.max(0, Math.min(start ?? s.length, s.length));
    let b = Math.max(0, Math.min(end ?? a, s.length));
    if (a > b) [a, b] = [b, a];
    let inserted = tok;
    if (a > 0 && !/\s/.test(s[a - 1])) inserted = ' ' + inserted;
    if (b === s.length || !/\s/.test(s[b])) inserted += ' ';
    return {
        text: s.slice(0, a) + inserted + s.slice(b),
        caret: a + inserted.length,
    };
}

export function removeImageTokenText(text, token) {
    let s = String(text || '');
    if (!token) return s;
    for (;;) {
        let i = s.indexOf(token);
        if (i < 0) return s;
        let j = i + token.length;
        while (i > 0 && (s[i - 1] === ' ' || s[i - 1] === '\t')) i--;
        while (j < s.length && (s[j] === ' ' || s[j] === '\t')) j++;
        const sep = i > 0 && j < s.length && !/\s/.test(s[i - 1]) && !/\s/.test(s[j]) ? ' ' : '';
        s = s.slice(0, i) + sep + s.slice(j);
    }
}

export function deleteImageTokenAtCaret(text, files = [], caret, back) {
    const s = String(text || '');
    if (!files.length || !s.includes('[#image')) return null;
    for (const f of files) {
        const token = imageToken(f?.imageNumber);
        if (!token) continue;
        for (let offset = 0; offset < s.length; ) {
            const i = s.indexOf(token, offset);
            if (i < 0) break;
            const start = i;
            const end = start + token.length;
            let from = -1;
            let to = -1;
            if (back && end === caret) {
                from = start;
                to = end;
            } else if (back && end + 1 === caret && s[end] === ' ') {
                from = start;
                to = end + 1;
            } else if (!back && start === caret) {
                from = start;
                to = end;
            }
            if (from >= 0) {
                return { text: s.slice(0, from) + s.slice(to), caret: from, file: f };
            }
            offset = end;
        }
    }
    return null;
}

export function removedImageFiles(files = [], prevText = '', nextText = '') {
    const prev = String(prevText || '');
    const next = String(nextText || '');
    if (!prev.includes('[#image') || !files.length) return [];
    const removed = [];
    for (const f of files) {
        const token = imageToken(f?.imageNumber);
        if (token && prev.includes(token) && !next.includes(token)) {
            removed.push(f);
        }
    }
    return removed;
}
