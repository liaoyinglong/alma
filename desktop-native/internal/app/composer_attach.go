package app

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif" // decoders compressAndUploadImage's <img> reads
	"image/jpeg"
	_ "image/png"
	"log"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Attachments: PromptInputFileUpload's picker, PromptInput's drop target,
// PromptInputTextarea's image paste, and PromptInputAttachments' chips
// (src/components/ai-elements/prompt-input.tsx).

// cmpMaxBytes is the largest picture file that is read and drawn smaller to
// be sent. It was 10 MB and a larger one was refused, though the same
// picture pasted went in; a larger one now goes as a file, by its path.
const cmpMaxBytes = 40 << 20

// cmpMediaType is getFileMediaType: the type by extension.
func cmpMediaType(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".txt":
		return "text/plain"
	case ".md":
		return "text/markdown"
	case ".json":
		return "application/json"
	case ".csv":
		return "text/csv"
	case ".pdf":
		return "application/pdf"
	case ".doc":
		return "application/msword"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".ppt":
		return "application/vnd.ms-powerpoint"
	case ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case ".heic", ".heif", ".avif": // ux_heic.go: not in every system's table
		return "image/" + ext[1:]
	// The kinds every chat sees are named here, not by the system's table:
	// on Windows that is the registry, where any program may write its own
	// name for .svg (image/svg, image/svg-xml) and make it a picture to
	// compress, which failed (X: @JcPu121734).
	case ".svg", ".svgz":
		return "image/svg+xml"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png", ".gif", ".webp", ".bmp":
		return "image/" + ext[1:]
	}
	if t := mime.TypeByExtension(ext); t != "" {
		if i := strings.IndexByte(t, ';'); i >= 0 {
			t = t[:i]
		}
		return t
	}
	return "application/octet-stream"
}

// cmpBitmap: an image the compressor turns into a picture. An SVG is
// drawing source, so it goes as a document by its path, which the agent
// reads; compressing it failed every one with "Failed to attach"
// (Discord: fyqiao).
func cmpBitmap(mt string) bool {
	return strings.HasPrefix(mt, "image/") && !strings.HasPrefix(mt, "image/svg")
}

// cmpPickFiles is the paperclip: the system open panel, then processFile
// for each pick.
func (a *App) cmpPickFiles(key string) {
	if a.win == nil {
		return
	}
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Multiple: true, Filters: c2QcFilters(a)}) // c2_qc.go
		if err != nil {
			log.Printf("attach files: %v", err)
			a.update(func() { a.showError(err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.cmpAddPaths(key, paths)
	}()
}

// cmpAddPath is processFile for a file on disk (picked or dropped): images
// are compressed and uploaded; other files are sent by path, which the
// size limit does not apply to.
func (a *App) cmpAddPath(key, path string) {
	a.cmpAddPaths(key, []string{path})
}

// Reserve every slot on the UI thread in the order supplied by the OS.
// Reading, compressing and uploading happen afterwards, independently;
// their completion order must never change a draft's image references.
func (a *App) cmpAddPaths(key string, paths []string) {
	paths = append([]string(nil), paths...)
	a.update(func() { a.cmpReservePaths(key, paths, false) })
}

// UI-thread entry, also used by paste so its editor gets the references
// at the same time the placeholders take their numbers.
func (a *App) cmpReservePaths(key string, paths []string, inline bool) []string {
	cl, remote := a.client, a.rcRemote() || webFileUI
	var tokens []string
	for _, path := range paths {
		if !a.n1DropPathOK(path) {
			continue
		}
		name := filepath.Base(path)
		mt := cmpMediaType(name)
		ph := a.ux24Placeholder(key, name, mt, 0)
		if inline && ph.imageNumber > 0 {
			tokens = append(tokens, cmpAttImageLabel(ph))
		}
		go a.cmpReadPath(cl, key, ph, path, name, mt, remote)
	}
	return tokens
}

func (a *App) cmpPathFailed(key string, ph *cmpAtt, why string) {
	a.update(func() {
		if !a.attHas(key, ph) {
			return
		}
		if why != "" {
			a.showError(why)
		}
		a.ux24Failed(key)
		a.cmpRemoveAtt(key, ph.id)
	})
}

func (a *App) cmpReadPath(cl *api.Client, key string, ph *cmpAtt, path, name, mt string, remote bool) {
	st, err := os.Stat(path)
	if err != nil {
		a.cmpPathFailed(key, ph, "")
		return
	}
	if st.IsDir() {
		a.update(func() {
			if !a.attHas(key, ph) {
				return
			}
			if !remote {
				if held, ok := a.cmp.held[key]; ok {
					a.cmp.held[key] = cmpDraftWithPath(held, path)
				} else {
					a.draft[key] = cmpDraftWithPath(a.draft[key], path)
				}
			}
			a.cmpRemoveAtt(key, ph.id)
		})
		return
	}
	if cmpBitmap(mt) && st.Size() > cmpMaxBytes {
		mt = "application/octet-stream"
	}
	if !cmpBitmap(mt) {
		if remote {
			a.rcAttachFileInto(cl, key, ph, path, name, mt, st.Size())
		} else {
			a.update(func() {
				a.ux24Replace(key, ph, []*cmpAtt{{name: name, mediaType: mt, size: st.Size(), filePath: path}})
			})
		}
		return
	}
	if cl == nil {
		a.cmpPathFailed(key, ph, "")
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.cmpPathFailed(key, ph, i18n.T("chat.attachFailedToast", "Couldn't attach {{name}}. Please try again.", "name", name))
		return
	}
	a.cmpProcessImage(cl, key, ph, name, data, "image/jpeg", st.Size(), path, remote)
}

// cmpAttachFailed says that the file of this name was not attached.
func (a *App) cmpAttachFailed(name string) {
	a.showError(i18n.T("chat.attachFailedToast", "Couldn't attach {{name}}. Please try again.", "name", name))
}

// cmpAddImage is compressAndUploadImage: down to 2000×2000 at most (a
// long image as 1024×1536 slices, d1_image_slices.go), JPEG at 0.9, uploaded to the attachment cache; the chip shows the result.
// mediaType is what the draft records (a drop says image/jpeg, a paste
// keeps the clipboard's type).
func (a *App) cmpAddImage(key, name string, data []byte, mediaType string, size int64) {
	a.cmpAddImageOr(key, name, data, mediaType, size, "")
}

// cmpAddImageOr is cmpAddImage of the file at path ("": of no file). One
// whose type says image and whose bytes nothing here can draw (a Photoshop
// or CAD file, a format the system has no codec for) goes as a document,
// like any other file, where it used to be refused.
func (a *App) cmpAddImageOr(key, name string, data []byte, mediaType string, size int64, path string) {
	a.update(func() {
		cl, remote := a.client, a.rcRemote() || webFileUI
		if cl == nil {
			return
		}
		ph := a.ux24Placeholder(key, name, mediaType, size)
		go a.cmpProcessImage(cl, key, ph, name, data, mediaType, size, path, remote)
	})
}

func (a *App) cmpProcessImage(cl *api.Client, key string, ph *cmpAtt, name string, data []byte, mt string, size int64, path string, remote bool) {
	if !imgDecodable(data) {
		if j, err := osTranscodeJPEG(data); err == nil {
			data, mt = j, "image/jpeg"
		}
	}
	parts, err := d1CompressSlices(data)
	if err != nil {
		if path == "" {
			a.cmpPathFailed(key, ph, fmt.Sprintf("Failed to attach %q. Please try again.", name))
			return
		}
		const doc = "application/octet-stream"
		if remote {
			a.update(func() {
				if !a.attHas(key, ph) {
					return
				}
				a.cmpRemoveImageToken(key, ph)
				ph.mediaType, ph.imageNumber = doc, 0
				go a.rcAttachFileInto(cl, key, ph, path, name, doc, size)
			})
			return
		}
		a.update(func() { a.ux24Replace(key, ph, []*cmpAtt{{name: name, mediaType: doc, size: size, filePath: path}}) })
		return
	}
	a.cmpUploadParts(cl, key, ph, name, mt, size, parts)
}

// A long image stays one chip and its slices go out in its place. Keep
// the same placeholder (and number) through errors and retry.
func (a *App) cmpUploadParts(cl *api.Client, key string, ph *cmpAtt, name, mt string, size int64, parts []d1ImagePart) {
	at := &cmpAtt{name: name, mediaType: mt, size: size}
	for i, part := range parts {
		up, err := cl.CmpUploadImage(a.ctx, part.Data, part.MediaType)
		if err != nil {
			a.update(func() {
				a.attUploadFailed(key, ph, name, parts, func() { a.cmpUploadParts(cl, key, ph, name, mt, size, parts) })
			})
			return
		}
		if i == 0 {
			at.dataURL = up.URL
			at.mediaType = part.MediaType
			if part.Thumb != nil {
				at.thumb = ui.NewBitmap(part.Thumb)
			}
		}
		if len(parts) > 1 {
			at.slices = append(at.slices, cmpSlice{name: d1SliceName(name, i, len(parts), part.MediaType), url: up.URL, mediaType: part.MediaType})
		}
	}
	a.update(func() { a.ux24Replace(key, ph, []*cmpAtt{at}) })
}

func (a *App) cmpAppend(key string, at *cmpAtt) {
	if a.cmp.atts == nil {
		a.cmp.atts = map[string][]*cmpAtt{}
	}
	if cmpBitmap(at.mediaType) {
		if a.cmp.imageSeq == nil {
			a.cmp.imageSeq = map[string]int{}
		}
		n := a.cmp.imageSeq[key]
		for _, old := range a.cmp.atts[key] {
			n = max(n, old.imageNumber, old.imageHighWater)
		}
		if at.imageNumber == 0 {
			// Do not claim a manually typed/copied dangling reference either.
			for strings.Contains(a.draft[key], fmt.Sprintf("[#image%d]", n+1)) || strings.Contains(a.cmp.held[key], fmt.Sprintf("[#image%d]", n+1)) {
				n++
			}
			at.imageNumber = n + 1
		}
		a.cmp.imageSeq[key] = max(n, at.imageNumber, at.imageHighWater)
	}
	a.cmp.attSeq++
	at.id = "att-" + strconv.Itoa(a.cmp.attSeq)
	a.cmp.atts[key] = append(a.cmp.atts[key], at)
}

func (a *App) cmpRemoveAtt(key, id string) {
	list := a.cmp.atts[key]
	for i, at := range list {
		if at.id == id {
			a.asForget(at) // its hidden Appshot context goes too (as_composer.go)
			a.cmpRemoveImageToken(key, at)
			a.cmp.atts[key] = append(list[:i:i], list[i+1:]...)
			break
		}
	}
	if len(a.cmp.atts[key]) == 0 {
		delete(a.cmp.atts, key)
	}
	a.ux24Landed(key) // ux24_upload.go: the last upload taken out
}

// cmpCompress scales an image into 1024×1024 (aspect kept, box filter as
// canvas drawImage's smoothing approximates) and encodes JPEG q80; it
// also returns a 80px thumbnail for the chip (size-10 at 2x).
func cmpCompress(data []byte) ([]byte, image.Image, error) {
	src, _, err := ui.DecodeUpright(data)
	if err != nil {
		return nil, nil, err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, nil, fmt.Errorf("empty image")
	}
	nw, nh := w, h
	if nw > 1024 || nh > 1024 {
		if w >= h {
			nw, nh = 1024, max(1, h*1024/w)
		} else {
			nw, nh = max(1, w*1024/h), 1024
		}
	}
	scaled := cmpScale(src, nw, nh)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, scaled, &jpeg.Options{Quality: 80}); err != nil {
		return nil, nil, err
	}
	// object-cover thumbnail: the centered square, 80px.
	side := min(nw, nh)
	x0, y0 := (nw-side)/2, (nh-side)/2
	sq := scaled.SubImage(image.Rect(x0, y0, x0+side, y0+side))
	thumb := cmpScale(sq, min(80, side), min(80, side))
	return buf.Bytes(), thumb, nil
}

// cmpScale is an area-average resize into an RGBA of nw×nh.
func cmpScale(src image.Image, nw, nh int) *image.RGBA {
	b := src.Bounds()
	rgba, ok := src.(*image.RGBA)
	if !ok || rgba.Rect.Min != (image.Point{}) {
		rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Rect, src, b.Min, draw.Src)
	}
	w, h := rgba.Rect.Dx(), rgba.Rect.Dy()
	if w == nw && h == nh {
		return rgba
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy0, sy1 := y*h/nh, max((y+1)*h/nh, y*h/nh+1)
		for x := 0; x < nw; x++ {
			sx0, sx1 := x*w/nw, max((x+1)*w/nw, x*w/nw+1)
			var r, g, bl, al, n uint32
			for sy := sy0; sy < sy1; sy++ {
				o := sy*rgba.Stride + sx0*4
				for sx := sx0; sx < sx1; sx++ {
					r += uint32(rgba.Pix[o])
					g += uint32(rgba.Pix[o+1])
					bl += uint32(rgba.Pix[o+2])
					al += uint32(rgba.Pix[o+3])
					o += 4
					n++
				}
			}
			d := y*dst.Stride + x*4
			dst.Pix[d], dst.Pix[d+1], dst.Pix[d+2], dst.Pix[d+3] = uint8(r/n), uint8(g/n), uint8(bl/n), uint8(al/n)
		}
	}
	return dst
}

// cmpPaste is handlePaste: an image on the clipboard is attached (as
// "image.png", keeping its type) instead of pasted; files copied in
// Finder attach as a drop would. It reports whether it took the paste.
func (a *App) cmpPaste(svc ui.Services, key, text string, insert func(string)) bool {
	// Files first, text or not: a Finder copy carries the file's name as
	// text beside its URL, and Composer's onPaste attaches
	// clipboardData.files whenever there are any. The window's clipboard
	// (ui.Services), which a test sets (z5).
	if files, err := svc.ReadClipboardData(transfer.FileList, transfer.URIList).Files(); err == nil && len(files) > 0 {
		if a.cmpPasteAgain(key, []byte(strings.Join(files, "\n"))) { // cmp_paste_once.go
			return true
		}
		if tokens := a.cmpReservePaths(key, files, true); len(tokens) > 0 {
			insert(strings.Join(tokens, " "))
		}
		return true
	}
	if text != "" {
		// session_link.go: a conversation's link goes in as its reference.
		return a.sessionLinkPaste(key, text)
	}
	// w4_composer.go: any image/* the clipboard holds, else its PNG.
	formats := svc.ClipboardFormats()
	mt, data, ok := w4ClipImage(formats, func(f transfer.Format) ([]byte, error) {
		return svc.ReadClipboardData(f).Read(f)
	})
	name := "image.png"
	if ok {
		name = w4ImageName(mt)
	} else {
		var err error
		if data, err = svc.ReadClipboardData(transfer.PNG).Read(transfer.PNG); err != nil || len(data) == 0 {
			// A picture is there and can't be had: said, where the key seemed
			// to do nothing (GitHub: #1351).
			if slices.ContainsFunc(formats, func(f transfer.Format) bool { return strings.HasPrefix(string(f), "image/") }) {
				log.Printf("paste: the clipboard's picture %q: %v", formats, err)
				a.showError(i18n.T("chat.pasteImageUnreadable", "Couldn't read the picture on the clipboard. Save it as a file and attach that."))
				return true
			}
			return false
		}
		mt = "image/png"
	}
	if a.cmpPasteAgain(key, data) {
		return true
	}
	cl := a.client
	if cl == nil {
		return true
	}
	ph := a.ux24Placeholder(key, name, mt, int64(len(data)))
	insert(cmpAttImageLabel(ph))
	go a.cmpProcessImage(cl, key, ph, name, data, mt, int64(len(data)), "", a.rcRemote() || webFileUI)
	return true
}

// cmpFileSize is formatFileSize.
func cmpFileSize(n int64) string {
	switch {
	case n < 1024:
		return strconv.FormatInt(n, 10) + " B"
	case n < 1024*1024:
		return strconv.FormatFloat(float64(n)/1024, 'f', 1, 64) + " kB"
	}
	return strconv.FormatFloat(float64(n)/(1024*1024), 'f', 1, 64) + " MB"
}

// cmpFileGlyph is the white document glyph on the pink tile.
var cmpFileGlyph = svgLit(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8l-6-6zm-1 2l5 5h-5V4zM6 20V4h5v7h7v9H6z"/></svg>`)

// cmpAttachments is PromptInputAttachments: the chips over the textarea.
func (a *App) cmpAttachments(c *ui.Context, p *theme.Palette, key string) {
	list := a.cmp.atts[key]
	if len(list) == 0 {
		return
	}
	a.ux24HeldLine(c, p, key) // ux24_upload.go
	ui.Row(c).Wrap().Gap(6.5).Padding(9.75, 9.75, 0, 9.75).Children(func() {
		for _, at := range list {
			a.cmpAttChip(c.Key(at.id), p, key, at)
		}
	})
}

func cmpAttImageLabel(at *cmpAtt) string {
	if at.imageNumber > 0 && cmpBitmap(at.mediaType) {
		return fmt.Sprintf("[#image%d]", at.imageNumber)
	}
	return ""
}

// Match VS Code Chat's inline image reference insertion, but use rune
// offsets (MyGo's native editor), not JavaScript UTF-16 positions.
func cmpInsertImageTokens(text string, start, end int, tokens string) (string, int) {
	r := []rune(text)
	start, end = max(0, min(start, len(r))), max(0, min(end, len(r)))
	if start > end {
		start, end = end, start
	}
	if start > 0 && !unicode.IsSpace(r[start-1]) {
		tokens = " " + tokens
	}
	if end == len(r) || !unicode.IsSpace(r[end]) {
		tokens += " "
	}
	return string(r[:start]) + tokens + string(r[end:]), start + utf8.RuneCountInString(tokens)
}

// Remove just this token, preserving unrelated text and line breaks.
// Replace a run of horizontal whitespace around it by a single separator
// when words remain on both sides.
func cmpRemoveImageTokenText(text, token string) string {
	if token == "" {
		return text
	}
	for {
		i := strings.Index(text, token)
		if i < 0 {
			return text
		}
		j := i + len(token)
		for i > 0 && (text[i-1] == ' ' || text[i-1] == '\t') {
			i--
		}
		for j < len(text) && (text[j] == ' ' || text[j] == '\t') {
			j++
		}
		sep := ""
		if i > 0 && j < len(text) {
			left, _ := utf8.DecodeLastRuneInString(text[:i])
			right, _ := utf8.DecodeRuneInString(text[j:])
			if !unicode.IsSpace(left) && !unicode.IsSpace(right) {
				sep = " "
			}
		}
		text = text[:i] + sep + text[j:]
	}
}

func (a *App) cmpRemoveImageToken(key string, at *cmpAtt) {
	if token := cmpAttImageLabel(at); token != "" {
		// A held prompt explicitly referring to a now-missing image
		// should return to the editor, not silently send without it.
		if held, ok := a.cmp.held[key]; ok && strings.Contains(held, token) {
			a.ux24Failed(key)
		}
		a.draft[key] = cmpRemoveImageTokenText(a.draft[key], token)
	}
}

// cmpImageTokenDelete is the atomic delete for [#imageN] tokens:
// Backspace right after a token (or after it and one space), or Delete
// right before one, removes the token whole. When no other copy of the
// token remains in the returned text, callers should remove the returned
// attachment too.
func (a *App) cmpImageTokenDelete(key, text string, caret int, back bool) (string, int, *cmpAtt, bool) {
	list := a.cmp.atts[key]
	if len(list) == 0 || !strings.Contains(text, "[#image") {
		return "", 0, nil, false
	}
	b := cmpRuneByte(text, caret)
	for _, at := range list {
		token := cmpAttImageLabel(at)
		if token == "" {
			continue
		}
		for offset := 0; offset < len(text); {
			i := strings.Index(text[offset:], token)
			if i < 0 {
				break
			}
			start := offset + i
			end := start + len(token)
			from, to := -1, -1
			switch {
			case back && end == b:
				from, to = start, end
			case back && end+1 == b && text[end] == ' ':
				from, to = start, end+1
			case !back && start == b:
				from, to = start, end
			}
			if from >= 0 {
				return text[:from] + text[to:], utf8.RuneCountInString(text[:from]), at, true
			}
			offset = end
		}
	}
	return "", 0, nil, false
}

// cmpSyncRemovedImageTokens removes attachments whose inline [#imageN]
// token was present in prev and is no longer present in text. Images
// attached via picker/drop without an inline token in prev stay intact.
func (a *App) cmpSyncRemovedImageTokens(key, prev, text string) {
	if !strings.Contains(prev, "[#image") {
		return
	}
	list := append([]*cmpAtt(nil), a.cmp.atts[key]...)
	for _, at := range list {
		token := cmpAttImageLabel(at)
		if token == "" {
			continue
		}
		if strings.Contains(prev, token) && !strings.Contains(text, token) {
			a.ux27RemoveAttBefore(key, at, prev)
		}
	}
}

func (a *App) cmpImageTokenDecorations(key, text string, p *theme.Palette) ([]ui.TextRange, []ui.TextBox) {
	if !strings.Contains(text, "[#image") {
		return nil, nil
	}
	var ranges []ui.TextRange
	var boxes []ui.TextBox
	for _, at := range a.cmp.atts[key] {
		token := cmpAttImageLabel(at)
		if token == "" {
			continue
		}
		for offset := 0; offset < len(text); {
			i := strings.Index(text[offset:], token)
			if i < 0 {
				break
			}
			i += offset
			start := utf8.RuneCountInString(text[:i])
			end := start + len(token) // ASCII marker
			ranges = append(ranges, ui.TextRange{Start: start, End: end, Color: p.Foreground, Weight: 500})
			boxes = append(boxes, ui.TextBox{Start: start, End: end, Background: p.Foreground.Alpha(.07), Ring: p.Foreground.Alpha(.17), Radius: 3})
			offset = i + len(token)
		}
	}
	return ranges, boxes
}

func (a *App) cmpAttChip(c *ui.Context, p *theme.Palette, key string, at *cmpAtt) {
	label, tip := at.name, at.name
	if img := cmpAttImageLabel(at); img != "" {
		label, tip = img, img+" · "+at.name
	}
	chip := ui.ButtonBase(c).Radius(radiusXl).Background(p.Muted.Alpha(0.6)).Border(1, p.Border.Alpha(0.5)).
		Padding(4.875, 26, 4.875, 6.5).Gap(6.5).AlignItems(ui.Center).MaxWidth(162.5).Label(label).Tooltip(tip)
	preview := at.filePath != "" && !cmpBitmap(at.mediaType) // previewPath: documents only (an appshot is an image with a path)
	if preview {
		chip.Tooltip(i18n.T("chat.endResource.reviewInSidebar", "Review in sidebar"))
		if chip.Hovered() {
			chip.Background(p.Muted)
		}
		chip.Transition(colorFade(hoverDuration))
	}
	chip.Children(func() {
		thumbState := "file"
		switch {
		case at.failed:
			thumbState = "failed"
		case at.uploading:
			thumbState = "uploading"
		case at.thumb != nil:
			thumbState = "image"
		}
		slot := ui.Box(c.Key("att-slot")).Size(32.5, 32.5).Shrink(0)
		mcContentSwap(c, slot, thumbState)
		slot.Children(func() {
			if at.failed { // ux_attretry.go
				a.attFailedThumb(c, p, at)
			} else if at.uploading { // ux24_upload.go
				ui.Box(c).Size(32.5, 32.5).Radius(cmpRadiusLg).Shrink(0).Background(p.Muted).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					pjSpinner(c, 16.25, p.MutedForeground)
				})
			} else if at.thumb != nil {
				ui.Box(c).Size(32.5, 32.5).Shrink(0).Children(func() {
					ui.Image(c, at.thumb).Size(32.5, 32.5).Radius(cmpRadiusLg)
					a.asChipBadge(c, p, at) // the Appshot's source-app icon (as_composer.go)
				})
			} else {
				ui.Box(c).Size(32.5, 32.5).Radius(cmpRadiusLg).Shrink(0).Background(ui.Hex("#b38094")).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, cmpFileGlyph).Size(16.25, 16.25).TextColor(colorWhite)
				})
			}
		})
		ui.Column(c).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, label).FontSize(textSm).LineHeight(lhSm).FontWeight(500).TextColor(p.Foreground).MaxLines(1).Ellipsis("…")
			if at.failed {
				ui.Text(c, i18n.T("chat.uploadFailedRetry", "Upload failed · Retry")).FontSize(textXs).LineHeight(lhXs).TextColor(p.Destructive).MaxLines(1)
			} else if cmpAttImageLabel(at) != "" {
				ui.Text(c, at.name).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground).MaxLines(1).Ellipsis("…")
			} else if at.size > 0 {
				ui.Text(c, cmpFileSize(at.size)).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground)
			}
		})
		x := ui.ButtonBase(c).Absolute().Right(4.875).Top(0).Bottom(0).Width(19.5).Height(19.5).Margin(0).Radius(9.75).
			Justify(ui.Center).AlignItems(ui.Center).Label(i18n.T("common.remove", "Remove"))
		if x.Hovered() {
			x.Background(p.MutedForeground.Alpha(0.2))
		}
		x.Transition(colorFade(hoverDuration)).Children(func() {
			ui.Icon(c, luX).Size(13, 13).TextColor(p.Foreground)
		})
		if x.Clicked() {
			a.ux27RemoveAtt(key, at) // ⌘Z brings it back (ux27_attundo.go)
		}
	})
	if at.failed {
		chip.Border(1, p.Destructive.Alpha(.5)).Cursor(ui.CursorPointer).Tooltip(i18n.T("chat.retryUpload", "Retry upload"))
		if chip.Clicked() && at.retry != nil {
			at.retry()
		}
		return
	}
	view := ux25AttViewable(at) // ux25_queuepics.go
	if view {
		chip.Cursor(ui.CursorPointer)
	}
	if chip.Clicked() && view {
		a.ux25AttOpen(c, key, at)
	}
	if chip.Clicked() && preview {
		// The artifact sidebar's file preview belongs to the side panel; open
		// the file with the system until that panel lands here.
		a.w4OpenDocChip(at.filePath) // w4_open.go: sidebar preview, else the system viewer
	}
}

// cmpDataURLText is the text-file data URL readFileAsText builds.
func cmpDataURLText(mt, text string) string {
	return "data:" + mt + ";charset=utf-8," + strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
}

const cmpRadiusLg = 8.125 // rounded-lg

// cmpZapFill is Zap with fill-current (Fast on).
var cmpZapFill = svgLit(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 14a1 1 0 0 1-.78-1.63l9.9-10.2a.5.5 0 0 1 .86.46l-1.92 6.02A1 1 0 0 0 13 10h7a1 1 0 0 1 .78 1.63l-9.9 10.2a.5.5 0 0 1-.86-.46l1.92-6.02A1 1 0 0 0 11 14z"></path></svg>`)

// cmpSquareFill is Square with fill-current (the stop button).
var cmpSquareFill = svgLit(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2"></rect></svg>`)

// cmpDraftWithPath appends path to the draft, quoted when it has a space,
// with a space on each side.
func cmpDraftWithPath(draft, path string) string {
	if strings.ContainsAny(path, " \t") {
		path = `"` + path + `"`
	}
	if draft != "" && !strings.HasSuffix(draft, " ") && !strings.HasSuffix(draft, "\n") {
		draft += " "
	}
	return draft + path + " "
}
