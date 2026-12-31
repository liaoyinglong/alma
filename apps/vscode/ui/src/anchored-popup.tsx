import { onCleanup, createEffect } from 'solid-js';
import { Portal, type JSX } from '@solidjs/web';
import { popupPlacement } from './popup-placement';

// All composer popovers are portaled to the Webview body: footer, composer,
// scroll containers and VS Code's own statusbar cannot become their parents.
// Resize/scroll and dynamic content changes re-fit the same real menu.
export function AnchoredPopup(props: {
    id: string; class: string; anchor: () => HTMLElement | null;
    width: number | (() => number); maxHeight: number; prefer?: 'up'|'down'; align?: 'start'|'end';
    role?: string; label?: string; onKeyDown?: (e: KeyboardEvent)=>void; onPanel?: (el: HTMLDivElement)=>void; autoFocus?:()=>HTMLElement|undefined;
    children: JSX.Element;
}) {
    let dispose: (()=>void)|undefined, refit: (()=>void)|undefined;
    createEffect(()=>props.anchor(),()=>refit?.());
    onCleanup(()=>dispose?.());
    function mount(panel:HTMLDivElement) {
        props.onPanel?.(panel);
        let frame=0, disposed=false;
        const schedule=()=>{
            if(disposed||frame)return;
            frame=requestAnimationFrame(()=>{
                frame=0;
                const anchor=props.anchor();
                if(!panel.isConnected||!anchor?.isConnected)return;
                const viewport={width:document.documentElement.clientWidth,height:document.documentElement.clientHeight};
                const maxWidth=typeof props.width==='function'?props.width():props.width;
                const placedBefore=!!panel.dataset.popupPlaced;
                // A live list update/resize must not reset the user's scroll.
                const scroll=[panel,...panel.querySelectorAll<HTMLElement>('.model-results,.reasoning-levels,.attachment-list')].map(el=>[el,el.scrollTop] as const);
                // First measure preferred content at its actual clamped
                // width; CSS keeps only the menu's own rows scrollable.
                const width=Math.max(0,Math.min(maxWidth,viewport.width-12));
                panel.style.width=width+'px';
                panel.style.maxHeight=Math.max(0,Math.min(props.maxHeight,viewport.height-12))+'px';
                const natural={width,height:panel.getBoundingClientRect().height};
                const rect=anchor.getBoundingClientRect();
                const fit=popupPlacement(viewport,rect,natural,props.prefer||'up',props.align||'start');
                panel.style.maxHeight=Math.min(props.maxHeight,fit.maxHeight)+'px';
                // Flex/scroll containers can produce slightly smaller final
                // heights; align to the measured result, not nominal space.
                const real=panel.getBoundingClientRect().height;
                const placed=popupPlacement(viewport,rect,{width,height:real},props.prefer||'up',props.align||'start');
                panel.style.left=fit.left+'px';
                const y=fit.side==='up'?rect.top-5-real:fit.side==='down'?rect.bottom+5:placed.top;
                panel.style.top=Math.max(6,Math.min(y,viewport.height-6-real))+'px';
                panel.dataset.popupSide=fit.side;
                panel.dataset.popupPlaced='true';
                for(const [el,y] of scroll)el.scrollTop=y;
                if(!placedBefore)props.autoFocus?.()?.focus({preventScroll:true});
            });
        };
        const ro=new ResizeObserver(schedule), mo=new MutationObserver(schedule);
        ro.observe(document.documentElement);
        ro.observe(panel);
        let observedAnchor:HTMLElement|null=null;
        refit=()=>{const anchor=props.anchor();if(observedAnchor!==anchor){if(observedAnchor)ro.unobserve(observedAnchor);if(anchor)ro.observe(anchor);observedAnchor=anchor;}schedule();};
        refit();
        const composer=document.querySelector('.composer');
        if(composer)ro.observe(composer);
        mo.observe(panel,{childList:true,subtree:true,characterData:true});
        window.addEventListener('resize',schedule);
        const scrollEvent=(e:Event)=>{if(e.target instanceof Node&&panel.contains(e.target))return;schedule();};
        window.addEventListener('scroll',scrollEvent,true);
        schedule();
        dispose=()=>{disposed=true;cancelAnimationFrame(frame);ro.disconnect();mo.disconnect();window.removeEventListener('resize',schedule);window.removeEventListener('scroll',scrollEvent,true);refit=undefined;};
    }
    return <Portal mount={document.body}><div id={props.id} class={props.class} data-anchored-popup="" role={props.role as JSX.HTMLAttributes<HTMLDivElement>['role']} aria-label={props.label} ref={mount} onKeyDown={props.onKeyDown}>{props.children}</div></Portal>;
}
export const composerWidth=(desired:number)=>()=>Math.min(desired,document.querySelector<HTMLElement>('.composer-toolbar')?.clientWidth||desired);
