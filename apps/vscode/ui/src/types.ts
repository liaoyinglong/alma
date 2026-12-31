// Structural UI projection of shared/types/chat.ts and
// electron/streaming-delta-types.ts. The actual wire row is retained as-is by
// chat-state.js; only fields needed by the view are typed here.
export interface Part {
    type: string;
    text?: string;
    state?: string;
    toolName?: string;
    toolCallId?: string;
    durationMs?: number;
    input?: Record<string, unknown>;
    output?: unknown;
    errorText?: string;
    stream?: { stdout?: string; stderr?: string };
    filename?: string;
    mediaType?: string;
    url?: string;
    imageNumber?: number;
    title?: string;
    sourceId?: string;
    data?: unknown;
}
export interface Row {
    id: string;
    threadId: string;
    metadata?: Record<string, unknown>;
    message: { id: string; role: string; parts: Part[]; metadata?: Record<string, unknown> };
}
export interface Option {
    id: string;
    title: string;
    provider?: string;
    providerId?: string;
    providerType?: string;
    providerIcon?: string;
    modelId?: string;
    capabilities?: {vision?: boolean; functionCalling?: boolean; functionCallingViaXml?: boolean; reasoning?: boolean; contextWindow?: number};
    description?: string;
    updatedAt?: string;
}
export interface DraftSkill {id:string;name:string;source?:string}
export interface SlashItem extends DraftSkill {label:string;description:string;value:string;kind:string;hint?:string}
export interface Attachment {
    id: string;
    name: string;
    url?: string;
    mediaType?: string;
    imageNumber?: number;
    preview?: string;
    uploading?: boolean;
}
export interface Change {
    path: string;
    before: string | null;
    after: string;
    excerpt: boolean;
}
export interface Approval {
    requestId: string;
    threadId: string;
    title?: string;
    message?: string;
    confirmLabel?: string;
    cancelLabel?: string;
    type?: string;
}

export interface QuestionOption {
    label: string;
    description?: string;
}
export interface Question {
    header?: string;
    question?: string;
    multiSelect?: boolean;
    isSecret?: boolean;
    allowCustomAnswer?: boolean;
    options?: QuestionOption[];
}
export interface QuestionRequest {
    requestId: string;
    threadId: string;
    questions: Question[];
}
export interface Answer {
    selected: string[];
    custom?: string;
}
export interface ViewState {
    active: string;
    activeTitle: string;
    reviewCount: number;
    selectedReviews: { id: string; revision: number; label: string }[];
    connected: boolean;
    notice: string;
    activity: string;
    generating: boolean;
    awaiting: boolean;
    recover: boolean;
    sendDisabled: boolean;
    threadReady: boolean;
    project: string;
    workspaceName: string;
    workspaceReady: boolean;
    threads: Option[];
    remote: boolean;
    model: string;
    models: Option[];
    favorites: string[];
    permission: string;
    mcp: Option[];
    enabledMcp: string[];
    toolMode: string;
    contextUsage: {usagePercent:number;totalTokens:number;contextWindow:number}|null;
    supportsFast: boolean;
    fast: boolean;
    queue: {id:string; text:string; fileCount:number}[];
    mentions: {name:string;path:string}[];
    slashes: SlashItem[];
    slashPending: boolean;
    skillOptions: DraftSkill[];
    draftSkills: DraftSkill[];
    effort: string;
    efforts: Option[];
    effortDisabled: boolean;
    draft: string;
    attachments: Attachment[];
    older: boolean;
    changesOpen: boolean;
    changes: Change[];
    approvals: Approval[];
    questions: QuestionRequest[];
    quotation: string;
}
export const initialView: ViewState = {
    active: '',
    activeTitle: '',
    reviewCount: 0,
    selectedReviews: [],
    connected: false,
    notice: '',
    activity: '',
    generating: false,
    awaiting: false,
    recover: false,
    sendDisabled: true,
    threadReady: false,
    project: '',
    workspaceName: "",
    workspaceReady: false,
    threads: [],
    remote: false,
    model: '',
    models: [],
    favorites: [],
    permission: "",
    mcp: [],
    enabledMcp: [],
    toolMode: "auto",
    contextUsage: null,
    supportsFast: false,
    fast: false,
    queue: [],
    mentions: [],
    slashes: [],
    slashPending:false,
    skillOptions:[],
    draftSkills:[],
    effort: '',
    efforts: [],
    effortDisabled: true,
    draft: '',
    attachments: [],
    older: false,
    changesOpen: false,
    changes: [],
    approvals: [],
    questions: [],
    quotation: '',
};
export interface Actions {
    refresh(): void;
    copySession(): void;
    copy(text:string):void;
    reviewPick(): void;
    reviewClear(): void;
    openComments(): void;
    open(id: string): void;
    newThread(): void;
    rename(id:string):void;
    deleteThread(id:string):void;
    edit(text: string): void;
    editSkills(text:string,skills:DraftSkill[]):void;
    send(steer?: boolean): void;
    queueAction(id:string, action:"steer"|"restore"|"remove"): void;
    favorite(id:string): void;
    refreshModels():void;
    permission(mode:string): void;
    toolMode(mode:string): void;
    toggleMcp(id:string): void;
    fast():void;
    mention(query:string):void;
    slash(query:string):void;
    stop(): void;
    retry(id: string): void;
    recover(): void;
    model(id: string): void;
    effort(value: string): void;
    older(): void;
    changes(): void;
    file(target: string, kind?: 'file' | 'diff' | 'toolDiff'): void;
    upload(file: File, options?: { inline?: boolean; selection?: [number, number] }): void;
    removeAttachment(file: Attachment): void;
    quote(): void;
    selection(text: string): void;
    imageURL(url: string): Promise<string | null>;
    approve(id: string, action: string, reason?:string): void;
    answer(id: string, action: string, answers?: Answer[]): void;
}
