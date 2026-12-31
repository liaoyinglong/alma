import { afterEach, expect, it, vi } from 'vitest';
import { buildInitialActiveTools, earlierLoadedTools } from './activeToolSet';
import { gateChosenTools } from '../turn-tool-gate';
import { liteBuiltinMatches } from './liteBuiltinDiscovery';

afterEach(() => vi.unstubAllEnvs());
it('Lite keeps optional schemas discoverable without advertising them on every step', () => {
    vi.stubEnv('ALMA_LITE','1');
    const names = ['ToolSearch','AskUserQuestion','barChart','pieChart','PresentationCreate','Read','fixture__echo'];
    const catalog = new Set(names);
    expect(buildInitialActiveTools([],catalog,false)).toEqual(['ToolSearch','AskUserQuestion']);
    expect(liteBuiltinMatches('图表',names,1)).toEqual(['pieChart']);
    expect(liteBuiltinMatches('slides', names,3)).toEqual([]);
    expect(liteBuiltinMatches('BrowserOpen',names,10)).toEqual([]);
    expect(liteBuiltinMatches('浏览器',[...names,'BrowserOpen','ChromeRelayListTabs','ChromeRelayNavigate'],10)).toEqual(['ChromeRelayListTabs','ChromeRelayNavigate']);
    const prior=earlierLoadedTools([{loadedTools:['pieChart','BrowserOpen']}],catalog);
    expect(prior).toEqual(['pieChart']);
    expect(buildInitialActiveTools(prior,catalog,false)).toContain('pieChart');
    const chosen=gateChosenTools(Object.fromEntries(names.map(n=>[n,true])),[],{toolKeys:['barChart','fixture__echo'],skillRequiredTools:[],artifacts:false});
    expect(Object.keys(chosen.catalog)).toEqual(['AskUserQuestion','barChart','fixture__echo']);
    vi.stubEnv('ALMA_LITE','0');
    expect(buildInitialActiveTools([],catalog,false)).toContain('widgetRenderer');
});
