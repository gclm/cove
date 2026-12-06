package coveui

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writeSyntheticJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8((x * 255) / max(w, 1)), G: uint8((y * 255) / max(h, 1)), B: 180, A: 255})
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSyntheticPNGBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 70, G: 140, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestResolveLocalImagePathAndExtractLinkedLocalImages(t *testing.T) {
	tmp := t.TempDir()
	portrait := filepath.Join(tmp, "dir with space", "portrait_1.jpg")
	inlineImg := filepath.Join(tmp, "already_inline.png")
	backtickImg := filepath.Join(tmp, "snap.png")
	nonImg := filepath.Join(tmp, "main.go")

	writeSyntheticJPEG(t, portrait, 300, 400)
	if err := os.WriteFile(inlineImg, writeSyntheticPNGBytes(t, 120, 80), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backtickImg, writeSyntheticPNGBytes(t, 100, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nonImg, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	md := "已生成照片：\n\n" +
		"- 图片文件：[portrait_1.jpg](file://" + filepath.ToSlash(filepath.Join(tmp, "dir%20with%20space", "portrait_1.jpg")) + ")\n" +
		"- 重复引用：[again](file://" + filepath.ToSlash(filepath.Join(tmp, "dir%20with%20space", "portrait_1.jpg")) + ")\n" +
		"- 代码文件：[main.go](file://" + filepath.ToSlash(nonImg) + ")\n" +
		"- 内联图片：![inline](file://" + filepath.ToSlash(inlineImg) + ")\n" +
		"- 截图路径：`" + backtickImg + "`\n" +
		"- 不存在：[missing.png](file://" + filepath.ToSlash(filepath.Join(tmp, "missing.png")) + ")\n"

	got := extractLinkedLocalImages(md, tmp)
	if len(got) != 2 {
		t.Fatalf("extractLinkedLocalImages() returned %d items (%v), want 2 ([portrait, backtickImg])", len(got), got)
	}
	if got[0] != portrait {
		t.Fatalf("got[0] = %q, want %q", got[0], portrait)
	}
	if got[1] != backtickImg {
		t.Fatalf("got[1] = %q, want %q", got[1], backtickImg)
	}
}

func TestLoadMarkdownImageSupportsFileURLRelativeAndDataURI(t *testing.T) {
	tmp := t.TempDir()
	jpgPath := filepath.Join(tmp, "sample.jpg")
	writeSyntheticJPEG(t, jpgPath, 240, 320)

	app := NewApp()
	app.DisableLiveTerminal()
	app.Threads[0].WorktreePath = tmp
	app.ActiveThreadID = app.Threads[0].ID

	// 1. file:// URL
	src, err := app.loadMarkdownImage("file://" + filepath.ToSlash(jpgPath))
	if err != nil || src == nil {
		t.Fatalf("loadMarkdownImage(file://) failed: src=%v err=%v", src, err)
	}
	if w, h := ui.ImageSize(src); w != 240 || h != 320 {
		t.Fatalf("file:// image size = %.0fx%.0f, want 240x320", w, h)
	}

	// 2. Relative path against active thread WorktreePath
	relSrc, err := app.loadMarkdownImage("sample.jpg")
	if err != nil || relSrc == nil {
		t.Fatalf("loadMarkdownImage(relative) failed: src=%v err=%v", relSrc, err)
	}

	// 3. data:image/png;base64,... URI
	pngBytes := writeSyntheticPNGBytes(t, 32, 24)
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	dataSrc, err := app.loadMarkdownImage(dataURI)
	if err != nil || dataSrc == nil {
		t.Fatalf("loadMarkdownImage(data URI) failed: src=%v err=%v", dataSrc, err)
	}
	if w, h := ui.ImageSize(dataSrc); w != 32 || h != 24 {
		t.Fatalf("data URI image size = %.0fx%.0f, want 32x24", w, h)
	}
}

func TestChatRendersLinkedImagePreviewAndLightbox(t *testing.T) {
	tmp := t.TempDir()
	jpgPath := filepath.Join(tmp, "portrait_demo.jpg")
	writeSyntheticJPEG(t, jpgPath, 300, 400)

	app, tester := newHeadlessApp(false, "zh-Hans")
	th := app.activeThread()
	th.WorktreePath = tmp
	th.Messages = []*Message{
		{ID: "m-u1", IsUser: true, Text: "生成一张示例图片"},
		{
			ID:   "m-a1",
			Text: "已为你生成照片：\n\n- 图片文件：[portrait_demo.jpg](file://" + filepath.ToSlash(jpgPath) + ")\n",
		},
	}

	tester.Frame()
	if _, ok := tester.Find("portrait_demo.jpg"); !ok {
		t.Fatalf("expected linked image preview caption portrait_demo.jpg to render")
	}

	// Clicking the image preview opens the in-app Lightbox.
	if err := tester.Click("portrait_demo.jpg"); err != nil {
		t.Fatalf("click image preview: %v", err)
	}
	if app.LightboxImagePath != jpgPath {
		t.Fatalf("expected LightboxImagePath = %q, got %q", jpgPath, app.LightboxImagePath)
	}
	tester.Frame()

	// Pressing Esc closes the Lightbox.
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if app.LightboxImagePath != "" {
		t.Fatalf("expected Esc to close lightbox, got %q", app.LightboxImagePath)
	}
}

func TestParseLocalFileRefCodeLinkAndEditorLineJump(t *testing.T) {
	tmp := t.TempDir()
	codeFile := filepath.Join(tmp, "internal", "chat.go")
	if err := os.MkdirAll(filepath.Dir(codeFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(codeFile, []byte("package internal\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p1, l1, c1 := parseLocalFileRef("file://"+filepath.ToSlash(codeFile)+"#L42-L58", tmp)
	if p1 != codeFile || l1 != 42 || c1 != 0 {
		t.Fatalf("parseLocalFileRef(#L42-L58) = (%q, %d, %d), want (%q, 42, 0)", p1, l1, c1, codeFile)
	}
	p2, l2, c2 := parseLocalFileRef("internal/chat.go:120:8", tmp)
	if p2 != codeFile || l2 != 120 || c2 != 8 {
		t.Fatalf("parseLocalFileRef(:120:8) = (%q, %d, %d), want (%q, 120, 8)", p2, l2, c2, codeFile)
	}

	app := NewApp()
	app.DisableLiveTerminal()
	app.ExternalEditor = 1 // Cursor
	app.Threads[0].WorktreePath = tmp
	app.ActiveThreadID = app.Threads[0].ID

	dest, ok := app.resolveCodeLink("internal/chat.go:15:3")
	if !ok || dest == "" {
		t.Fatalf("expected resolveCodeLink to match existing code file, got (%q, %v)", dest, ok)
	}
	if _, ok := app.resolveCodeLink("sync.Mutex"); ok {
		t.Fatalf("expected non-file identifier sync.Mutex not to become a CodeLink")
	}

	var gotEditor int
	var gotPath string
	var gotLine, gotCol int
	app.openEditorFileFunc = func(editorIdx int, path string, line, col int) {
		gotEditor, gotPath, gotLine, gotCol = editorIdx, path, line, col
	}
	app.openMarkdownLink(dest)
	if gotEditor != 1 || gotPath != codeFile || gotLine != 15 || gotCol != 3 {
		t.Fatalf("openMarkdownLink called editor with (%d, %q, %d, %d), want (1, %q, 15, 3)", gotEditor, gotPath, gotLine, gotCol, codeFile)
	}
}
