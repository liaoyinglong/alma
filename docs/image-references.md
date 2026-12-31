# Desktop image references

Paste an image into the chat composer to insert an inline reference such as `[#image1]` at the current caret (or replace the selected text). For multiple pasted images their references follow the clipboard's file order, not the order in which compression and uploads finish. The matching attachment has the same label. Ordinary files do not use an image number. Images selected through the file dialog or dropped onto the conversation also have numbered chips; you can type the corresponding reference into the draft.

- A long screenshot is one attachment with one reference, even when split for readable model input. Every model-visible slice carries the same reference plus its slice index.
- References are local to the authored message, starting at 1 for a new draft. Taking out an image clears its exact token from the draft. Deleting the last inline reference to an image from the draft (via atomic Backspace/Delete, selection delete, cut, or partial edit) also removes that attachment; picked or dropped images without an inline token in the draft stay attached. Numbers of remaining images stay fixed, and removed numbers are not recycled in that draft. Undo of a landed attachment's removal restores it at its original position along with the original text.
- Retried uploads keep their original reference. The queue preserves separate messages when image numbers are involved, even when using Send now; text-only Send now can still combine messages. Edit reopens the same reference numbers and groups long-image slices.
- Prompts are optimized only if their existing image-reference tokens survive the rewrite unchanged. A rewrite that adds, removes, or renumbers them is rejected, leaving the original draft intact.
- The native client stores optional numerical metadata on the existing UI file part. The Go and Node model conversion paths synthesize a plain text label immediately before the actual image block; no extra text is stored in the transcript, and filenames remain unchanged. The ACP driver receives those same text and image blocks. Older clients can omit this metadata and historical unnumbered parts remain unchanged. Use the updated server for model-visible image labels; a provider/router that cannot accept image data is still subject to normal vision capability handling.

Example model request content for a draft `Compare [#image3] with [#image1]`:

```text
Compare [#image3] with [#image1]
[#image1]
<image block>
/path/to/notes.txt
[#image3] (1/2)
<image block>
[#image3] (2/2)
<image block>
```

The example's angle-bracket lines signify actual multimodal content blocks, not text placeholders. The tests exercise a controlled native clipboard, loopback attachment/socket server, Go prompt conversion into an actual OpenAI-compatible HTTP request and ACP prompt blocks, and Node's AI SDK conversion; no live model account is required.
