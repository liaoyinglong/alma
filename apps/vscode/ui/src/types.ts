// Structural UI projection of shared/types/chat.ts and
// electron/streaming-delta-types.ts. The actual wire row is retained as-is by
// chat-state.js; only fields needed by the view are typed here.
export interface Part {
    type: string;
    text?: string;
    state?: string;
    toolName?: string;
    toolCallId?: string;
    input?: Record<string, unknown>;
    output?: unknown;
    errorText?: string;
    stream?: { stdout?: string; stderr?: string };
    filename?: string;
    mediaType?: string;
    url?: string;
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
}
export interface Attachment {
    id: string;
    name: string;
    url?: string;
    mediaType?: string;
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
    projects: Option[];
    threads: Option[];
    remote: boolean;
    model: string;
    models: Option[];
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
    projects: [],
    threads: [],
    remote: false,
    model: '',
    models: [],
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
    reviewPick(): void;
    reviewClear(): void;
    openComments(): void;
    project(id: string): void;
    open(id: string): void;
    newThread(): void;
    addProject(): void;
    edit(text: string): void;
    send(): void;
    stop(): void;
    retry(id: string): void;
    recover(): void;
    model(id: string): void;
    effort(value: string): void;
    older(): void;
    changes(): void;
    file(target: string, kind?: 'file' | 'diff' | 'toolDiff'): void;
    upload(file: File): void;
    removeAttachment(file: Attachment): void;
    quote(): void;
    selection(text: string): void;
    imageURL(url: string): Promise<string | null>;
    approve(id: string, action: string): void;
    answer(id: string, action: string, answers?: Answer[]): void;
}
