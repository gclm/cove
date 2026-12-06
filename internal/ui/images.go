package coveui

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"cove/internal/components"
	"cove/internal/git"
	"cove/internal/process"

	"github.com/egoist/mygo/ui"
)

const (
	maxLocalImageBytes  = 20 << 20 // 20 MiB
	maxRemoteImageBytes = 15 << 20 // 15 MiB
	maxGalleryImages    = 8
)

var (
	// Matches Markdown images ![alt](dest) and links [text](dest), capturing the
	// optional leading "!" and the raw destination inside parentheses.
	reMarkdownLinkOrImage = regexp.MustCompile(`(!?)\[[^\]]*\]\(([^)\n]+)\)`)
	// Matches inline code spans like `/path/to/file.png` or `file:///path/to/file.png`.
	reBacktickSpan = regexp.MustCompile("`([^`\n]+)`")
	// Matches bare file:// URLs outside Markdown link parens.
	reBareFileURL = regexp.MustCompile(`file://[^\s)>"'` + "`" + `]+`)
	// Matches #L12, #L12-L34, or #L12:5 line/column fragments.
	reHashLineFrag = regexp.MustCompile(`^L?(\d+)(?::(\d+))?(?:-L?\d+(?::\d+)?)?$`)
	// Matches trailing :12 or :12:5 line/column suffixes on file paths.
	reColonLineSuffix = regexp.MustCompile(`^(.*?):(\d+)(?::(\d+))?$`)
)

type cachedImage struct {
	mu   sync.Mutex
	src  ui.ImageSource
	w, h float32
	err  error
	done bool
}

func isSupportedImageExt(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg":
		return true
	default:
		return false
	}
}

// cleanMarkdownDest strips optional `<...>` angle brackets and trailing title
// text from a Markdown link/image destination.
func cleanMarkdownDest(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "<") {
		if end := strings.Index(s, ">"); end > 1 {
			return strings.TrimSpace(s[1:end])
		}
	}
	// Strip optional title separated by whitespace ("title" or 'title').
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			rest := strings.TrimSpace(s[i+1:])
			if strings.HasPrefix(rest, `"`) || strings.HasPrefix(rest, `'`) || strings.HasPrefix(rest, "(") {
				s = s[:i]
				break
			}
		}
	}
	return strings.TrimSpace(s)
}

// resolveLocalFilePath converts a file:// URL, ~/ path, absolute path, or
// worktree-relative path into a clean OS filesystem path. Returns "" for web
// URLs, data URIs, anchors, or empty inputs.
func resolveLocalFilePath(rawURL, worktreePath string) string {
	p, _, _ := parseLocalFileRef(rawURL, worktreePath)
	return p
}

// parseLocalFileRef resolves a local file reference and extracts optional line
// and column numbers from either `#L10-L20` fragments or `:10:5` suffixes.
func parseLocalFileRef(rawURL, worktreePath string) (string, int, int) {
	s := cleanMarkdownDest(rawURL)
	if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "data:") {
		return "", 0, 0
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") {
		return "", 0, 0
	}

	var (
		path      string
		line, col int
	)
	if strings.HasPrefix(lower, "file://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", 0, 0
		}
		unescaped, err := url.PathUnescape(u.Path)
		if err != nil {
			unescaped = u.Path
		}
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			unescaped = "/" + u.Host + unescaped
		}
		// On Windows file:///C:/foo parses with a leading slash before drive letter.
		if runtime.GOOS == "windows" && len(unescaped) >= 3 && unescaped[0] == '/' && unescaped[2] == ':' {
			unescaped = unescaped[1:]
		}
		path = filepath.FromSlash(unescaped)
		if u.Fragment != "" {
			line, col = parseLineFragment(u.Fragment)
		}
	} else {
		raw := s
		if hashIdx := strings.IndexByte(raw, '#'); hashIdx > 0 {
			line, col = parseLineFragment(raw[hashIdx+1:])
			raw = raw[:hashIdx]
		}
		path = expandHome(raw)
	}

	if line == 0 {
		if stripped, l, c := splitColonLineSuffix(path); stripped != "" && l > 0 {
			path, line, col = stripped, l, c
		}
	}
	if path == "" {
		return "", 0, 0
	}
	if !filepath.IsAbs(path) && worktreePath != "" {
		path = filepath.Join(expandHome(worktreePath), filepath.FromSlash(path))
	}
	return filepath.Clean(path), line, col
}

func parseLineFragment(frag string) (int, int) {
	m := reHashLineFrag.FindStringSubmatch(strings.TrimSpace(frag))
	if m == nil {
		return 0, 0
	}
	line, _ := strconv.Atoi(m[1])
	var col int
	if m[2] != "" {
		col, _ = strconv.Atoi(m[2])
	}
	return line, col
}

func splitColonLineSuffix(p string) (string, int, int) {
	m := reColonLineSuffix.FindStringSubmatch(p)
	if m == nil || m[1] == "" {
		return "", 0, 0
	}
	// Avoid misinterpreting a bare Windows drive prefix like "C:" as a line suffix.
	if len(m[1]) == 1 && ((m[1][0] >= 'A' && m[1][0] <= 'Z') || (m[1][0] >= 'a' && m[1][0] <= 'z')) {
		return "", 0, 0
	}
	line, _ := strconv.Atoi(m[2])
	var col int
	if m[3] != "" {
		col, _ = strconv.Atoi(m[3])
	}
	return m[1], line, col
}

func isEditableCodeExt(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".py", ".rs", ".java", ".kt", ".swift",
		".c", ".cc", ".cpp", ".h", ".hpp", ".cs", ".rb", ".php", ".sh", ".bash", ".zsh", ".fish", ".ps1",
		".md", ".mdx", ".txt", ".json", ".jsonc", ".yaml", ".yml", ".toml", ".ini", ".env", ".xml",
		".css", ".scss", ".less", ".html", ".htm", ".sql", ".graphql", ".proto", ".dockerfile", ".vue", ".svelte":
		return true
	}
	base := strings.ToLower(filepath.Base(p))
	switch base {
	case "makefile", "dockerfile", "justfile", "gemfile", "rakefile", "procfile":
		return true
	}
	return false
}

// resolveCodeLink implements markdown.Options.CodeLink so inline code spans
// like `internal/ui/chat.go:120` become clickable links that jump to the
// user's configured IDE (or open the Lightbox for local images).
func (a *App) resolveCodeLink(code string) (string, bool) {
	s := strings.TrimSpace(code)
	if s == "" || len(s) > 260 || strings.ContainsAny(s, " \t\r\n") {
		return "", false
	}
	var worktree string
	if th := a.activeThread(); th != nil {
		worktree = th.WorktreePath
	}
	path, line, col := parseLocalFileRef(s, worktree)
	if path == "" {
		return "", false
	}
	hasSep := strings.ContainsAny(s, `/\`)
	if !hasSep && !isEditableCodeExt(path) && !isSupportedImageExt(path) {
		return "", false
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return "", false
	}
	u := (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
	if line > 0 {
		if col > 0 {
			u += fmt.Sprintf("#L%d:%d", line, col)
		} else {
			u += fmt.Sprintf("#L%d", line)
		}
	}
	return u, true
}

func existingLocalImagePath(rawURL, worktreePath string) string {
	p := resolveLocalFilePath(rawURL, worktreePath)
	if p == "" || !isSupportedImageExt(p) {
		return ""
	}
	st, err := os.Stat(p)
	if err != nil || st.IsDir() || st.Size() <= 0 || st.Size() > maxLocalImageBytes {
		return ""
	}
	return p
}

// extractLinkedLocalImages finds unique existing local image files referenced
// in an assistant Markdown message (via [name](file:///...), bare file:// URLs,
// or backtick paths) that are NOT already rendered inline as `![alt](...)`.
func extractLinkedLocalImages(mdText, worktreePath string) []string {
	if strings.TrimSpace(mdText) == "" {
		return nil
	}
	inlineRendered := make(map[string]bool)
	seen := make(map[string]bool)
	var out []string

	matches := reMarkdownLinkOrImage.FindAllStringSubmatch(mdText, -1)
	for _, m := range matches {
		if m[1] == "!" {
			if p := existingLocalImagePath(m[2], worktreePath); p != "" {
				inlineRendered[p] = true
			}
		}
	}
	appendIfNew := func(raw string) {
		if len(out) >= maxGalleryImages {
			return
		}
		p := existingLocalImagePath(raw, worktreePath)
		if p == "" || inlineRendered[p] || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}

	for _, m := range matches {
		if m[1] == "" {
			appendIfNew(m[2])
		}
	}
	for _, m := range reBacktickSpan.FindAllStringSubmatch(mdText, -1) {
		candidate := strings.TrimSpace(m[1])
		// Only auto-preview backtick spans that look like explicit paths or file URLs
		// (avoid treating bare filenames like `icon.png` in prose as absolute refs unless
		// they contain a path separator or file:// scheme).
		if strings.Contains(candidate, "/") || strings.Contains(candidate, `\`) || strings.HasPrefix(strings.ToLower(candidate), "file://") {
			appendIfNew(candidate)
		}
	}
	for _, raw := range reBareFileURL.FindAllString(mdText, -1) {
		appendIfNew(strings.TrimRight(raw, ".,;:"))
	}
	return out
}

// loadMarkdownImage implements markdown.Options.LoadImage for Cove: unlike
// markdown.FileImages (which rejects file:// URLs), this loader supports
// file:// URLs, ~/ and absolute/worktree-relative paths, data:image URIs, and
// remote http(s) images.
func (a *App) loadMarkdownImage(rawURL string) (ui.ImageSource, error) {
	s := cleanMarkdownDest(rawURL)
	if s == "" {
		return nil, os.ErrNotExist
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "data:image/") {
		comma := strings.IndexByte(s, ',')
		if comma < 0 {
			return nil, fmt.Errorf("invalid data URI")
		}
		meta := strings.ToLower(s[:comma])
		payload := s[comma+1:]
		var data []byte
		var err error
		if strings.Contains(meta, ";base64") {
			data, err = base64.StdEncoding.DecodeString(payload)
		} else {
			unescaped, uerr := url.QueryUnescape(payload)
			if uerr != nil {
				return nil, uerr
			}
			data = []byte(unescaped)
		}
		if err != nil {
			return nil, err
		}
		return ui.DecodeImage(data)
	}
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Get(s)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("image HTTP %d", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxRemoteImageBytes+1))
		if err != nil {
			return nil, err
		}
		if len(data) > maxRemoteImageBytes {
			return nil, fmt.Errorf("remote image exceeds size limit")
		}
		return ui.DecodeImage(data)
	}

	var worktree string
	if th := a.activeThread(); th != nil {
		worktree = th.WorktreePath
	}
	localPath := resolveLocalFilePath(s, worktree)
	if localPath == "" {
		return nil, os.ErrNotExist
	}
	return decodeLocalImageFile(localPath)
}

func decodeLocalImageFile(path string) (ui.ImageSource, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() || st.Size() <= 0 || st.Size() > maxLocalImageBytes {
		return nil, fmt.Errorf("invalid image file size: %d", st.Size())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ui.DecodeImage(data)
}

// openMarkdownLink handles clicks on Markdown links inside assistant messages.
// Local image links open in Cove's in-app Lightbox; code files (and links with
// line numbers) open in the user's configured IDE at the target line; other
// local files open in the OS default application; web links open in the browser.
func (a *App) openMarkdownLink(rawURL string) {
	s := cleanMarkdownDest(rawURL)
	if s == "" {
		return
	}
	var worktree string
	if th := a.activeThread(); th != nil {
		worktree = th.WorktreePath
	}
	localPath, line, col := parseLocalFileRef(s, worktree)
	if localPath != "" {
		if st, err := os.Stat(localPath); err == nil {
			if !st.IsDir() && isSupportedImageExt(localPath) && st.Size() > 0 && st.Size() <= maxLocalImageBytes {
				a.LightboxImagePath = localPath
				return
			}
			if !st.IsDir() && (line > 0 || isEditableCodeExt(localPath)) {
				if a.openEditorFileFunc != nil {
					a.openEditorFileFunc(a.ExternalEditor, localPath, line, col)
					return
				}
				if err := git.OpenFileInEditor(a.ExternalEditor, localPath, line, col); err == nil {
					return
				}
			}
			a.openExternalURL(localPath)
			return
		}
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") {
		a.openExternalURL(s)
	}
}

func (a *App) revealLocalFile(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	go func() {
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			cmd = exec.Command("open", "-R", path)
		case "windows":
			cmd = exec.Command("explorer", "/select,"+path)
			process.HideConsoleWindow(cmd)
		default:
			cmd = exec.Command("xdg-open", filepath.Dir(path))
		}
		_ = cmd.Start()
	}()
}

// loadCachedImage loads and caches a local image for inline message previews
// and the Lightbox. In live desktop mode (a.Win != nil), decoding runs on a
// background goroutine and triggers a redraw when ready so the UI thread never
// stalls on disk I/O. In headless tests (a.Win == nil), decoding runs
// synchronously so snapshots render deterministically on the first frame.
func (a *App) loadCachedImage(c *ui.Context, path string) *cachedImage {
	v, loaded := a.imageCache.LoadOrStore(path, &cachedImage{})
	entry := v.(*cachedImage)
	if !loaded {
		loadFn := func() {
			src, err := decodeLocalImageFile(path)
			var w, h float32
			if src != nil {
				w, h = ui.ImageSize(src)
			}
			entry.mu.Lock()
			entry.src, entry.w, entry.h, entry.err, entry.done = src, w, h, err, true
			entry.mu.Unlock()
		}
		if a.Win == nil {
			loadFn()
		} else {
			services := c.Services()
			go func() {
				loadFn()
				services.Invalidate()
			}()
		}
	}
	return entry
}

// fitImageSize scales (natW, natH) to fit within (maxW, maxH) preserving aspect
// ratio without enlarging images smaller than the bounding box.
func fitImageSize(natW, natH, maxW, maxH float32) (float32, float32) {
	if natW <= 0 || natH <= 0 {
		return maxW, maxH
	}
	w, h := natW, natH
	if w > maxW {
		scale := maxW / w
		w *= scale
		h *= scale
	}
	if h > maxH {
		scale := maxH / h
		w *= scale
		h *= scale
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

func (a *App) renderMessageImageGallery(c *ui.Context, pal components.Palette, t *Thread, m *Message, displayText string) {
	if t == nil || m == nil || displayText == "" {
		return
	}
	paths := extractLinkedLocalImages(displayText, t.WorktreePath)
	if len(paths) == 0 {
		return
	}
	ui.Row(c.Key("msg-imgs-" + m.ID)).FillWidth().Wrap().Gap(10).AlignItems(ui.Start).Children(func() {
		for idx, p := range paths {
			imgPath := p
			entry := a.loadCachedImage(c, imgPath)
			entry.mu.Lock()
			src, natW, natH, done := entry.src, entry.w, entry.h, entry.done
			entry.mu.Unlock()

			baseName := filepath.Base(imgPath)
			card := ui.Column(c.Key(fmt.Sprintf("msg-img-%s-%d", m.ID, idx))).
				Radius(12).
				Background(pal.Surface).
				Border(1, pal.BorderSubtle).
				Clip().
				MaxWidth(360)

			card.Children(func() {
				if src != nil {
					dispW, dispH := fitImageSize(natW, natH, 340, 380)
					previewBtn := ui.ButtonBase(c.Key(fmt.Sprintf("msg-img-open-%s-%d", m.ID, idx))).
						Cursor(ui.CursorPointer).
						Label(baseName).
						Background(pal.SurfaceMuted)
					previewBtn.Children(func() {
						ui.Image(c, src).Size(dispW, dispH)
					})
					if previewBtn.Clicked() {
						a.LightboxImagePath = imgPath
					}
				} else if !done {
					ui.Box(c).Size(220, 140).Background(pal.SurfaceMuted).Center().Children(func() {
						ui.Text(c, baseName).FontSize(11.5).TextColor(pal.TextMuted)
					})
				}

				// Compact caption bar with filename, dimensions, and external open button.
				ui.Row(c.Key(fmt.Sprintf("msg-img-bar-%s-%d", m.ID, idx))).
					FillWidth().
					Padding(7, 10).
					Gap(8).
					AlignItems(ui.Center).
					Justify(ui.SpaceBetween).
					BorderWidth(1, 0, 0, 0).
					BorderColor(pal.BorderSubtle).
					Children(func() {
						labelBtn := ui.ButtonBase(c.Key(fmt.Sprintf("msg-img-cap-%s-%d", m.ID, idx))).
							Grow(1).
							MinWidth(0).
							Cursor(ui.CursorPointer).
							Label(baseName)
						labelBtn.Children(func() {
							ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, truncateRunes(baseName, 30)).
									FontSize(11.5).
									FontWeight(500).
									TextColor(pal.Text).
									SingleLine()
								if natW > 0 && natH > 0 {
									ui.Text(c, fmt.Sprintf("%.0f×%.0f", natW, natH)).
										Font(components.MonoFont).
										FontSize(10.5).
										TextColor(pal.TextMuted).
										SingleLine()
								}
							})
						})
						if labelBtn.Clicked() {
							a.LightboxImagePath = imgPath
						}

						extBtn := ui.ButtonBase(c.Key(fmt.Sprintf("msg-img-ext-%s-%d", m.ID, idx))).
							Size(22, 22).
							Radius(6).
							Center().
							Cursor(ui.CursorPointer).
							Label("Open " + baseName).
							Transition(components.HoverTransition)
						if extBtn.Hovered() {
							extBtn.Background(pal.SurfaceHover)
						}
						extBtn.Children(func() {
							ui.Icon(c, icons.external).FontSize(12).TextColor(pal.TextMuted)
						})
						if extBtn.Clicked() {
							a.openExternalURL(imgPath)
						}
					})
			})
		}
	})
}

func (a *App) renderImageLightbox(c *ui.Context, pal components.Palette, winBounds ui.Rect) {
	if a.LightboxImagePath == "" {
		return
	}

	imgPath := a.LightboxImagePath
	baseName := filepath.Base(imgPath)
	entry := a.loadCachedImage(c, imgPath)
	entry.mu.Lock()
	src, natW, natH := entry.src, entry.w, entry.h
	entry.mu.Unlock()

	maxW := float32(760)
	maxH := float32(580)
	if winBounds.W > 240 {
		maxW = winBounds.W * 0.80
	}
	if winBounds.H > 240 {
		maxH = winBounds.H*0.78 - 56
	}
	if maxW < 280 {
		maxW = 280
	}
	if maxH < 220 {
		maxH = 220
	}

	open := true
	ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.72)).Center().Transition(components.ModalBackdropTransition)
		panel.
			Radius(14).
			Background(pal.Surface).
			Border(1, pal.Border).
			Shadow(0, 18, 48, 0, ui.RGBA(0, 0, 0, 0.45)).
			Clip().
			Transition(components.ModalPanelTransition).
			Children(func() {
				ui.Column(c.Key("img-lightbox-card")).Children(func() {
					// Header toolbar: filename + dimensions + Reveal / Open / Close.
					ui.Row(c.Key("img-lightbox-head")).
						FillWidth().
						Padding(10, 14).
						Gap(10).
						AlignItems(ui.Center).
						Justify(ui.SpaceBetween).
						BorderWidth(0, 0, 1, 0).
						BorderColor(pal.BorderSubtle).
						Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
								ui.Text(c, baseName).FontSize(12.5).FontWeight(500).TextColor(pal.Text).SingleLine()
								if natW > 0 && natH > 0 {
									ui.Text(c, fmt.Sprintf("%.0f×%.0f", natW, natH)).
										Font(components.MonoFont).
										FontSize(11).
										TextColor(pal.TextMuted).
										SingleLine()
								}
							})
							ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
								revealBtn := ui.ButtonBase(c.Key("img-lightbox-reveal")).
									Padding(4, 8).
									Radius(7).
									Gap(5).
									AlignItems(ui.Center).
									Cursor(ui.CursorPointer).
									Label("Reveal " + baseName).
									Transition(components.HoverTransition)
								if revealBtn.Hovered() {
									revealBtn.Background(pal.SurfaceHover)
								}
								revealBtn.Children(func() {
									ui.Icon(c, icons.folder).FontSize(12).TextColor(pal.TextSecondary)
								})
								if revealBtn.Clicked() {
									a.revealLocalFile(imgPath)
								}

								openBtn := ui.ButtonBase(c.Key("img-lightbox-open")).
									Padding(4, 8).
									Radius(7).
									Gap(5).
									AlignItems(ui.Center).
									Cursor(ui.CursorPointer).
									Label("Open " + baseName).
									Transition(components.HoverTransition)
								if openBtn.Hovered() {
									openBtn.Background(pal.SurfaceHover)
								}
								openBtn.Children(func() {
									ui.Icon(c, icons.external).FontSize(12).TextColor(pal.TextSecondary)
								})
								if openBtn.Clicked() {
									a.openExternalURL(imgPath)
								}

								closeBtn := ui.ButtonBase(c.Key("img-lightbox-close")).
									Size(26, 26).
									Radius(7).
									Center().
									Cursor(ui.CursorPointer).
									Label(a.t(c, "menu.close")).
									Transition(components.HoverTransition)
								if closeBtn.Hovered() {
									closeBtn.Background(pal.SurfaceHover)
								}
								closeBtn.Children(func() {
									ui.Icon(c, icons.closeX).FontSize(12).TextColor(pal.TextSecondary)
								})
								if closeBtn.Clicked() {
									open = false
								}
							})
						})

					// Image viewport.
					if src != nil {
						dispW, dispH := fitImageSize(natW, natH, maxW, maxH)
						ui.Box(c.Key("img-lightbox-body")).
							Padding(14).
							Background(pal.SurfaceMuted).
							Center().
							Children(func() {
								ui.Image(c, src).Size(dispW, dispH).Radius(8)
							})
					} else {
						ui.Box(c.Key("img-lightbox-loading")).
							Size(320, 200).
							Background(pal.SurfaceMuted).
							Center().
							Children(func() {
								ui.Text(c, baseName).FontSize(12).TextColor(pal.TextMuted)
							})
					}
				})
			})
	})
	if !open {
		a.LightboxImagePath = ""
	}
}
