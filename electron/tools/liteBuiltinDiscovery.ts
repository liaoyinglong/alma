import { liteDisabledBuiltin } from '../lite-profile';
/** Local hints for the common idle case, before attempting secondary model
 * inference. Search only the *current turn's* allowed built-in names. */
export function liteBuiltinMatches(query: string, allowed: readonly string[], limit: number): string[] {
    const q = query.trim().toLowerCase();
    if (!q || limit < 1) return [];
    allowed = allowed.filter(n => !liteDisabledBuiltin(n));
    const exact = allowed.find(n => n.toLowerCase() === q);
    if (exact) return [exact];
    const aliases: Record<string, readonly string[]> = {
        chart: ['pieChart','barChart'], charts: ['pieChart','barChart'], '图表': ['pieChart','barChart'],
        widget: ['widgetReadme','widgetRenderer'], '组件': ['widgetReadme','widgetRenderer'],
        slides: ['PresentationCreate','PresentationUpsertSlide','PresentationRender'],
        presentation: ['PresentationCreate','PresentationUpsertSlide','PresentationRender'],
        ppt: ['PresentationCreate','PresentationUpsertSlide','PresentationRender'],
        '幻灯片': ['PresentationCreate','PresentationUpsertSlide','PresentationRender'],
        files: ['Read','Glob','Grep','Write','Edit'], '文件': ['Read','Glob','Grep','Write','Edit'],
        ...Object.fromEntries(['chrome','browser','浏览器'].map(q => [q,['ChromeRelayListTabs','ChromeRelayNavigate','ChromeRelayReadDom','ChromeRelayRead','ChromeRelayClick']])),
    };
    return (aliases[q] ?? []).filter(n => allowed.includes(n)).slice(0, limit);
}
