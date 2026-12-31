import os from 'os';
import { afterAll, expect, it, vi } from 'vitest';

const previous = vi.hoisted(() => {
    const value=process.env.ALMA_LITE;
    process.env.ALMA_LITE='1';
    return value;
});
vi.mock('./headless/electron-shim', () => ({
    app: { getPath: () => os.tmpdir(), getAppPath: () => process.cwd(), isPackaged:false,getVersion:()=> '0.0.0',on:()=>{} },
    safeStorage: {isEncryptionAvailable:()=>false}, shell:{}, BrowserWindow:class {},
    ...Object.fromEntries(['keychainSafeStorage','ipcMain','nativeImage','Notification','net','session','dialog','clipboard','screen','desktopCapturer','systemPreferences','globalShortcut','powerMonitor','nativeTheme','protocol','utilityProcess','crashReporter','contextBridge','ipcRenderer','Tray','Menu','webContents'].map(k=>[k,undefined])),
}));
import { builtInTools } from './tools/builtInTools';
afterAll(() => {
    if (previous === undefined) delete process.env.ALMA_LITE;
    else process.env.ALMA_LITE=previous;
});
it('actual Lite Node registry restores exactly 13 ChromeRelay tools, not in-app Browser or PPT', () => {
    const names=Object.keys(builtInTools);
    expect(names.filter(n=>n.startsWith('ChromeRelay')).sort()).toEqual([
        'ChromeRelayListTabs','ChromeRelayNavigate','ChromeRelayClick','ChromeRelayType','ChromeRelayScreenshot','ChromeRelayRead','ChromeRelayReadDom','ChromeRelayEval','ChromeRelayScroll','ChromeRelayUpload','ChromeRelayBack','ChromeRelayForward','ChromeRelayCloseTab',
    ].sort());
    expect(names.filter(n=>n.startsWith('Browser')||n.startsWith('Presentation'))).toEqual([]);
    expect(names).toEqual(expect.arrayContaining(['Read','Bash','ToolSearch','WebSearch','WebFetch']));
});
