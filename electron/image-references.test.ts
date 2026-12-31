import { describe, expect, it } from 'vitest';
import { convertToModelMessages, type UIMessage } from 'ai';
import { withAlmaImageReferences } from './image-references';

describe('desktop image references', () => {
    it('inserts the exact inline label next to each image and keeps UI history clean', async () => {
        const file = (number: number, slice?: number, count?: number) => ({
            type: 'file' as const, url: 'data:image/png;base64,AAAA', mediaType: 'image/png',
            filename: 'image.png', almaImageNumber: number, almaImageSlice: slice, almaImageSliceCount: count,
        });
        const message: UIMessage = {
            id: 'u', role: 'user', parts: [
                { type: 'text', text: 'compare [#image3] and [#image1]' },
                file(1), { type: 'text', text: '/notes.txt' }, file(3, 1, 2), file(3, 2, 2),
            ],
        };
        const original = JSON.stringify(message);
        for (let i = 0; i < 2; i++) {
            const [converted] = await convertToModelMessages([withAlmaImageReferences(message)]);
            expect(Array.isArray(converted.content) && converted.content.map(p => p.type === 'text' ? p.text : p.type)).toEqual([
                'compare [#image3] and [#image1]', '[#image1]', 'file', '/notes.txt', '[#image3] (1/2)', 'file', '[#image3] (2/2)', 'file',
            ]);
        }
        expect(JSON.stringify(message)).toBe(original);
    });
    it('leaves unnumbered, non-image, and malformed metadata untouched', () => {
        const message = { id: 'u', role: 'user', parts: [
            { type: 'file', mediaType: 'image/png', url: 'data:image/png;base64,AAAA' },
            { type: 'file', mediaType: 'image/png', url: 'data:image/png;base64,AAAA', almaImageNumber: 'injected' },
            { type: 'file', mediaType: 'image/png', url: 'data:image/png;base64,AAAA', almaImageNumber: 1.5 },
            { type: 'file', mediaType: 'application/pdf', url: 'data:application/pdf;base64,AAAA', almaImageNumber: 1 },
        ] } as unknown as UIMessage;
        expect(withAlmaImageReferences(message)).toBe(message);
    });
});
