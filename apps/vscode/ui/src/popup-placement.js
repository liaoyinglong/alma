// Viewport coordinates; never let a long menu escape the Webview.
export function popupPlacement(viewport, anchor, natural, prefer = 'up', align = 'start', margin = 6, gap = 5) {
    const width = Math.max(0, Math.min(natural.width, viewport.width - margin * 2));
    const top = Math.min(viewport.height - margin, Math.max(margin, anchor.top));
    const bottom = Math.min(viewport.height - margin, Math.max(margin, anchor.bottom));
    const above = Math.max(0, top - margin - gap);
    const below = Math.max(0, viewport.height - margin - bottom - gap);
    const preferred = prefer === 'down' ? below : above;
    const other = prefer === 'down' ? above : below;
    let side = preferred >= natural.height || preferred >= other ? prefer : prefer === 'up' ? 'down' : 'up';
    let available = side === 'up' ? above : below;
    // On a tiny split pane where neither side can expose even a menu row,
    // use a bounded viewport overlay. Escape/outside always still dismisses.
    if (available < Math.min(72, natural.height) && viewport.height - margin * 2 > available) {
        side = 'overlay';
        available = viewport.height - margin * 2;
    }
    const height = Math.max(0, Math.min(natural.height, available));
    const left = Math.max(margin, Math.min(align === 'end' ? anchor.right - width : anchor.left, viewport.width - margin - width));
    const y = side === 'up' ? top-gap-height : side === 'down' ? bottom+gap : (viewport.height-height)/2;
    return { left, top: Math.max(margin, Math.min(y,viewport.height-margin-height)), width, height, maxHeight: Math.max(0,available), side };
}
