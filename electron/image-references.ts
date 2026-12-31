import type { UIMessage } from 'ai';

/** Model-only labels from optional, numeric UI file metadata. Neither the
 * transcript nor the source message is changed; the AI SDK gets plain text
 * immediately before each image (including each slice of a long image). */
export function withAlmaImageReferences(message: UIMessage): UIMessage {
    if (message.role !== 'user' || !Array.isArray(message.parts)) return message;
    const integer = (value: unknown): number =>
        typeof value === 'number' && Number.isInteger(value) && value >= 1 && value <= 1_000_000 ? value : 0;
    const parts: UIMessage['parts'] = [];
    let changed = false;
    for (const part of message.parts) {
        if (part.type === 'file' && part.mediaType?.startsWith('image/') && !part.mediaType.startsWith('image/svg')) {
            const p = part as typeof part & { almaImageNumber?: unknown; almaImageSlice?: unknown; almaImageSliceCount?: unknown };
            const number = integer(p.almaImageNumber);
            if (number) {
                const slice = integer(p.almaImageSlice);
                const count = integer(p.almaImageSliceCount);
                const suffix = count > 1 && slice > 0 && slice <= count ? ` (${slice}/${count})` : '';
                parts.push({ type: 'text', text: `[#image${number}]${suffix}` });
                changed = true;
                // Do not leak private UI metadata into the AI SDK/provider.
                const { almaImageNumber: _n, almaImageSlice: _s, almaImageSliceCount: _c, ...file } = p;
                parts.push(file);
                continue;
            }
        }
        parts.push(part);
    }
    return changed ? { ...message, parts } : message;
}
