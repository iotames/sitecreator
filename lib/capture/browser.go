package capture

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	browserStartupTimeout = 15 * time.Second
	browserSettleDelay    = 500 * time.Millisecond
	browserBufferTotal    = 256 << 20
	browserBufferResource = 32 << 20
	scrollScript          = `(async () => {
  const step = Math.max(window.innerHeight, 600);
  for (let i = 0, y = 0; i < 20 && y < document.documentElement.scrollHeight; i++, y += step) {
    window.scrollTo(0, y);
    await new Promise((resolve) => setTimeout(resolve, 120));
  }
  window.scrollTo(0, 0);
  return true;
})()`
	pageHTMLScript = `(() => {
  const dt = document.doctype;
  const doctype = dt ? '<!DOCTYPE ' + dt.name + '>' : '';
  return doctype + '\n' + document.documentElement.outerHTML;
})()`
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type browserProcess struct {
	cmd         *exec.Cmd
	wsURL       string
	userDataDir string
	stderr      *lockedBuffer
}

func findBrowserExecutable(explicit string) (string, error) {
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		info, err := os.Stat(explicit)
		if err != nil {
			return "", fmt.Errorf("capture: browser executable %q: %w", explicit, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("capture: browser executable %q is a directory", explicit)
		}
		return explicit, nil
	}

	var candidates []string
	switch runtime.GOOS {
	case "windows":
		for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
			if base == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
			)
		}
	case "darwin":
		candidates = append(candidates,
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		)
	default:
		for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "msedge"} {
			if found, err := exec.LookPath(name); err == nil {
				candidates = append(candidates, found)
			}
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("capture: no Chromium/Edge browser found; install Edge/Chrome or pass --browser")
}

func startBrowser(ctx context.Context, opts Options) (*browserProcess, error) {
	executable, err := findBrowserExecutable(opts.BrowserExecutable)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("capture: allocate browser debug port: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	userDataDir, err := os.MkdirTemp("", "sitecreator-browser-*")
	if err != nil {
		return nil, fmt.Errorf("capture: create browser profile: %w", err)
	}
	stderr := &lockedBuffer{}
	args := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--disable-background-networking",
		"--disable-sync",
		"--disable-translate",
		"--mute-audio",
		"--hide-scrollbars",
		"--window-size=1440,900",
		"--user-data-dir=" + userDataDir,
		"--remote-debugging-port=" + strconv.Itoa(port),
	}
	if strings.TrimSpace(opts.Proxy) != "" {
		args = append(args, "--proxy-server="+strings.TrimSpace(opts.Proxy))
	}
	args = append(args, "about:blank")
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Stderr = stderr
	cmd.Stdout = io.Discard
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(userDataDir)
		return nil, fmt.Errorf("capture: start browser %s: %w", executable, err)
	}
	proc := &browserProcess{cmd: cmd, userDataDir: userDataDir, stderr: stderr}
	wsURL, err := waitBrowserWS(ctx, port, browserStartupTimeout)
	if err != nil {
		proc.close()
		return nil, fmt.Errorf("capture: browser debug endpoint unavailable: %w (stderr: %s)", err, tailText(stderr.String(), 400))
	}
	proc.wsURL = wsURL
	return proc, nil
}

func waitBrowserWS(ctx context.Context, port int, timeout time.Duration) (string, error) {
	client := &http.Client{
		Transport: &http.Transport{Proxy: nil},
		Timeout:   2 * time.Second,
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/json/version", port)
	deadline := time.Now().Add(timeout)
	for {
		reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
		if err == nil {
			resp, doErr := client.Do(req)
			if doErr == nil {
				var version struct {
					WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
				}
				decodeErr := json.NewDecoder(resp.Body).Decode(&version)
				_ = resp.Body.Close()
				cancel()
				if decodeErr == nil && version.WebSocketDebuggerURL != "" {
					return version.WebSocketDebuggerURL, nil
				}
			} else {
				cancel()
			}
		} else {
			cancel()
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if time.Now().After(deadline) {
			return "", errors.New("timed out waiting for browser")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (p *browserProcess) close() {
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	if p.cmd != nil {
		_ = p.cmd.Wait()
	}
	if p.userDataDir != "" {
		for i := 0; i < 3; i++ {
			if err := os.RemoveAll(p.userDataDir); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func tailText(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return value[len(value)-limit:]
}

type browserResponse struct {
	RequestID    string
	URL          string
	Status       int
	MimeType     string
	ResourceType string
	FromCache    bool
	Finished     bool
	Failed       bool
	ErrorText    string
}

type browserPageState struct {
	mu        sync.Mutex
	targetID  string
	loaded    chan struct{}
	loadOnce  sync.Once
	responses map[string]*browserResponse
	order     []string
}

func newBrowserPageState(targetID string) *browserPageState {
	return &browserPageState{
		targetID:  targetID,
		loaded:    make(chan struct{}),
		responses: make(map[string]*browserResponse),
	}
}

func (s *browserPageState) markLoaded() {
	s.loadOnce.Do(func() { close(s.loaded) })
}

func (s *browserPageState) addResponse(reqID, rawURL string, status int, mimeType, resourceType string, fromCache bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	resp, ok := s.responses[reqID]
	if !ok {
		resp = &browserResponse{RequestID: reqID}
		s.responses[reqID] = resp
		s.order = append(s.order, reqID)
	}
	resp.URL = rawURL
	resp.Status = status
	resp.MimeType = mimeType
	resp.ResourceType = resourceType
	resp.FromCache = fromCache
}

func (s *browserPageState) markFinished(reqID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if resp, ok := s.responses[reqID]; ok {
		resp.Finished = true
	}
}

func (s *browserPageState) markFailed(reqID, errorText string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if resp, ok := s.responses[reqID]; ok {
		resp.Failed = true
		resp.ErrorText = errorText
	}
}

func (s *browserPageState) snapshot() []browserResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]browserResponse, 0, len(s.order))
	for _, id := range s.order {
		if resp, ok := s.responses[id]; ok {
			out = append(out, *resp)
		}
	}
	return out
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

type browserCollector struct {
	c      *Collector
	client *cdpClient
	run    *captureRun
	mu     sync.RWMutex
	states map[string]*browserPageState
}

func (c *Collector) collectBrowser(ctx context.Context) (Manifest, error) {
	proc, err := startBrowser(ctx, c.opts)
	if err != nil {
		return Manifest{}, err
	}
	defer proc.close()

	client, err := dialCDP(ctx, proc.wsURL)
	if err != nil {
		return Manifest{}, fmt.Errorf("capture: connect browser debugger: %w", err)
	}
	defer client.close()

	b := &browserCollector{
		c:      c,
		client: client,
		run:    newCaptureRun(c.opts, "browser"),
		states: make(map[string]*browserPageState),
	}
	client.setHandler(b.handleEvent)
	return b.collect(ctx)
}

func (b *browserCollector) handleEvent(msg cdpMessage) {
	state := b.stateFor(msg.SessionID)
	if state == nil {
		return
	}
	switch msg.Method {
	case "Page.loadEventFired":
		state.markLoaded()
	case "Network.responseReceived":
		var params struct {
			RequestID string `json:"requestId"`
			Type      string `json:"type"`
			Response  struct {
				URL               string `json:"url"`
				Status            int    `json:"status"`
				MimeType          string `json:"mimeType"`
				FromDiskCache     bool   `json:"fromDiskCache"`
				FromServiceWorker bool   `json:"fromServiceWorker"`
			} `json:"response"`
		}
		if err := json.Unmarshal(msg.Params, &params); err == nil {
			state.addResponse(params.RequestID, params.Response.URL, params.Response.Status, params.Response.MimeType,
				params.Type, params.Response.FromDiskCache || params.Response.FromServiceWorker)
		}
	case "Network.loadingFinished":
		var params struct {
			RequestID string `json:"requestId"`
		}
		if err := json.Unmarshal(msg.Params, &params); err == nil {
			state.markFinished(params.RequestID)
		}
	case "Network.loadingFailed":
		var params struct {
			RequestID string `json:"requestId"`
			ErrorText string `json:"errorText"`
		}
		if err := json.Unmarshal(msg.Params, &params); err == nil {
			state.markFailed(params.RequestID, params.ErrorText)
		}
	}
}

func (b *browserCollector) registerState(sessionID string, state *browserPageState) {
	b.mu.Lock()
	b.states[sessionID] = state
	b.mu.Unlock()
}

func (b *browserCollector) unregisterState(sessionID string) {
	b.mu.Lock()
	delete(b.states, sessionID)
	b.mu.Unlock()
}

func (b *browserCollector) stateFor(sessionID string) *browserPageState {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.states[sessionID]
}

func (b *browserCollector) openTab(ctx context.Context) (targetID, sessionID string, err error) {
	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := b.client.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank", "background": false}, &created); err != nil {
		return "", "", err
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := b.client.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": created.TargetID, "flatten": true}, &attached); err != nil {
		return "", "", err
	}
	if attached.SessionID == "" {
		return "", "", errors.New("cdp: attachToTarget returned empty sessionId")
	}
	_ = b.client.call(ctx, "", "Target.activateTarget", map[string]any{"targetId": created.TargetID}, nil)
	return created.TargetID, attached.SessionID, nil
}

func (b *browserCollector) closeTab(targetID string) {
	if targetID == "" {
		return
	}
	closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = b.client.call(closeCtx, "", "Target.closeTarget", map[string]any{"targetId": targetID}, nil)
}

func (b *browserCollector) enablePageDomains(ctx context.Context, sessionID string) error {
	if err := b.client.call(ctx, sessionID, "Page.enable", nil, nil); err != nil {
		return err
	}
	if err := b.client.call(ctx, sessionID, "Runtime.enable", nil, nil); err != nil {
		return err
	}
	return b.client.call(ctx, sessionID, "Network.enable", map[string]any{
		"maxTotalBufferSize":    browserBufferTotal,
		"maxResourceBufferSize": browserBufferResource,
	}, nil)
}

func (b *browserCollector) evaluate(ctx context.Context, sessionID, expression string) (string, error) {
	var result struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	callCtx, cancel := context.WithTimeout(ctx, b.c.opts.Timeout)
	defer cancel()
	params := map[string]any{"expression": expression, "returnByValue": true, "awaitPromise": true}
	if err := b.client.call(callCtx, sessionID, "Runtime.evaluate", params, &result); err != nil {
		return "", err
	}
	if result.ExceptionDetails != nil {
		return "", fmt.Errorf("javascript exception: %s", result.ExceptionDetails.Text)
	}
	if value, ok := result.Result.Value.(string); ok {
		return value, nil
	}
	return "", nil
}

func (b *browserCollector) getBody(ctx context.Context, sessionID, requestID string) ([]byte, error) {
	var result struct {
		Body          string `json:"body"`
		Base64Encoded bool   `json:"base64Encoded"`
	}
	callCtx, cancel := context.WithTimeout(ctx, b.c.opts.Timeout)
	defer cancel()
	if err := b.client.call(callCtx, sessionID, "Network.getResponseBody", map[string]any{"requestId": requestID}, &result); err != nil {
		return nil, err
	}
	if result.Base64Encoded {
		data, err := base64.StdEncoding.DecodeString(result.Body)
		if err != nil {
			return nil, fmt.Errorf("decode response body: %w", err)
		}
		return data, nil
	}
	return []byte(result.Body), nil
}

func (b *browserCollector) collect(ctx context.Context) (Manifest, error) {
	run := b.run
	pageQueue := []pageTask{{URL: b.c.opts.StartURL, Depth: 0}}
	run.pageSeen[b.c.opts.StartURL] = true

	for len(pageQueue) > 0 {
		if err := ctx.Err(); err != nil {
			return run.finalize(), err
		}
		task := pageQueue[0]
		pageQueue = pageQueue[1:]
		if len(run.manifest.Pages) >= b.c.opts.MaxPages {
			run.skip(task.URL, "maximum pages reached")
			continue
		}

		page, links, refs, skipReason, err := b.capturePage(ctx, task)
		if err != nil {
			if ctx.Err() != nil {
				return run.finalize(), ctx.Err()
			}
			return run.finalize(), fmt.Errorf("capture: page %s: %w", task.URL, err)
		}
		if skipReason != "" {
			run.skip(task.URL, skipReason)
			continue
		}
		if page == nil {
			continue
		}
		if page.FinalURL != task.URL && run.captured[page.FinalURL] {
			run.skip(task.URL, "redirected to already captured page")
			continue
		}
		page.Resources = refs
		run.captured[page.FinalURL] = true
		run.pageSeen[page.FinalURL] = true
		run.manifest.Pages = append(run.manifest.Pages, *page)

		for _, link := range links {
			if !isPageCandidate(link) {
				continue
			}
			if run.pageSeen[link] {
				continue
			}
			if !b.c.opts.hostAllowed(link) {
				run.skip(link, "outside allowed scope")
				continue
			}
			if task.Depth+1 > b.c.opts.MaxDepth {
				run.skip(link, "maximum depth reached")
				continue
			}
			run.pageSeen[link] = true
			pageQueue = append(pageQueue, pageTask{URL: link, Depth: task.Depth + 1})
		}
	}
	return run.finalize(), nil
}

func (b *browserCollector) capturePage(ctx context.Context, task pageTask) (*Page, []string, []ResourceRef, string, error) {
	openCtx, openCancel := context.WithTimeout(ctx, b.c.opts.Timeout)
	targetID, sessionID, err := b.openTab(openCtx)
	openCancel()
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, nil, "", ctx.Err()
		}
		return nil, nil, nil, "page fetch failed: " + err.Error(), nil
	}
	state := newBrowserPageState(targetID)
	b.registerState(sessionID, state)
	defer func() {
		b.unregisterState(sessionID)
		b.closeTab(targetID)
	}()

	enableCtx, enableCancel := context.WithTimeout(ctx, b.c.opts.Timeout)
	err = b.enablePageDomains(enableCtx, sessionID)
	enableCancel()
	if err != nil {
		return nil, nil, nil, "page fetch failed: " + err.Error(), nil
	}
	var frameTree struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	frameCtx, frameCancel := context.WithTimeout(ctx, b.c.opts.Timeout)
	_ = b.client.call(frameCtx, sessionID, "Page.getFrameTree", nil, &frameTree)
	frameCancel()
	frameID := frameTree.FrameTree.Frame.ID

	var navResult struct {
		ErrorText string `json:"errorText"`
	}
	navCtx, navCancel := context.WithTimeout(ctx, b.c.opts.Timeout)
	err = b.client.call(navCtx, sessionID, "Page.navigate", map[string]any{"url": task.URL}, &navResult)
	navCancel()
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, nil, "", ctx.Err()
		}
		return nil, nil, nil, "page fetch failed: " + err.Error(), nil
	}
	if navResult.ErrorText != "" {
		return nil, nil, nil, "page fetch failed: " + navResult.ErrorText, nil
	}

	loadCtx, loadCancel := context.WithTimeout(ctx, b.c.opts.Timeout)
	select {
	case <-state.loaded:
	case <-loadCtx.Done():
	}
	loadCancel()
	if ctx.Err() != nil {
		return nil, nil, nil, "", ctx.Err()
	}

	select {
	case <-ctx.Done():
		return nil, nil, nil, "", ctx.Err()
	case <-time.After(browserSettleDelay):
	}
	scrollCtx, scrollCancel := context.WithTimeout(ctx, 10*time.Second)
	_, _ = b.evaluate(scrollCtx, sessionID, scrollScript)
	scrollCancel()
	select {
	case <-ctx.Done():
		return nil, nil, nil, "", ctx.Err()
	case <-time.After(browserSettleDelay):
	}

	finalURL, err := b.evaluate(ctx, sessionID, "location.href")
	if err != nil || strings.TrimSpace(finalURL) == "" || finalURL == "about:blank" {
		return nil, nil, nil, "page fetch failed: empty document location", nil
	}
	if !b.c.opts.hostAllowed(finalURL) {
		return nil, nil, nil, "redirected outside allowed scope: " + finalURL, nil
	}
	html, err := b.evaluate(ctx, sessionID, pageHTMLScript)
	if err != nil {
		return nil, nil, nil, "page fetch failed: " + err.Error(), nil
	}
	if strings.TrimSpace(html) == "" {
		return nil, nil, nil, "page fetch failed: empty DOM", nil
	}
	htmlBytes := []byte(html)
	if int64(len(htmlBytes)) > b.c.opts.MaxPageBytes {
		return nil, nil, nil, fmt.Sprintf("page exceeds %d bytes", b.c.opts.MaxPageBytes), nil
	}
	baseURL, err := url.Parse(finalURL)
	if err != nil {
		return nil, nil, nil, "page fetch failed: " + err.Error(), nil
	}
	title, links, refs := parseHTML(baseURL, htmlBytes)
	if domTitle, titleErr := b.evaluate(ctx, sessionID, "document.title"); titleErr == nil && strings.TrimSpace(domTitle) != "" {
		title = strings.TrimSpace(domTitle)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, "", err
	}

	responses := state.snapshot()
	statusCode := http.StatusOK
	contentType := "text/html; charset=utf-8"
	for _, resp := range responses {
		if strings.EqualFold(resp.ResourceType, "Document") && resp.Status >= 200 && resp.Status < 400 {
			statusCode = resp.Status
			if resp.MimeType != "" {
				contentType = resp.MimeType
			}
			break
		}
	}
	if b.c.opts.MaxTotalBytes > 0 && b.run.totalBytes+int64(len(htmlBytes)) > b.c.opts.MaxTotalBytes {
		return nil, nil, nil, "", fmt.Errorf("capture: maximum total bytes exceeded")
	}
	localPath := pageLocalPath(task.URL)
	digest, size, err := b.run.saveFile(localPath, htmlBytes)
	if err != nil {
		return nil, nil, nil, "", err
	}
	page := &Page{
		URL:         task.URL,
		FinalURL:    finalURL,
		Depth:       task.Depth,
		StatusCode:  statusCode,
		ContentType: contentType,
		Title:       title,
		LocalPath:   localPath,
		SHA256:      digest,
		Size:        size,
	}

	capturedThisPage := make(map[string]bool)
	for _, resp := range responses {
		normalized, ok := normalizeURL(baseURL, resp.URL)
		if !ok || capturedThisPage[normalized] {
			continue
		}
		if strings.EqualFold(resp.ResourceType, "Document") {
			continue
		}
		if resp.Failed || resp.Status < 200 || resp.Status >= 300 || resp.Status == http.StatusNoContent {
			continue
		}
		kind := kindFromBrowserResponse(&resp)
		if _, exists := b.run.assetIndex[normalized]; exists {
			b.run.appendReferrer(normalized, task.URL)
			continue
		}
		if len(b.run.manifest.Assets) >= b.c.opts.MaxAssets {
			b.run.skip(normalized, "maximum assets reached")
			continue
		}
		idx := b.run.addAsset(Asset{URL: normalized, Kind: kind, Referrers: []string{task.URL}})
		capturedThisPage[normalized] = true

		body, bodyErr := b.getBody(ctx, sessionID, resp.RequestID)
		if bodyErr != nil {
			if ctx.Err() != nil {
				return nil, nil, nil, "", ctx.Err()
			}
			b.run.manifest.Assets[idx].Error = "response body unavailable: " + bodyErr.Error()
			continue
		}
		if int64(len(body)) > b.c.opts.MaxAssetBytes {
			b.run.manifest.Assets[idx].Error = fmt.Sprintf("capture: response exceeds %d bytes", b.c.opts.MaxAssetBytes)
			continue
		}
		if b.c.opts.MaxTotalBytes > 0 && b.run.totalBytes+int64(len(body)) > b.c.opts.MaxTotalBytes {
			b.run.skip(normalized, "maximum total bytes reached")
			b.run.manifest.Assets[idx].Error = "capture: maximum total bytes exceeded"
			continue
		}
		if detected := kindFromContentType(resp.MimeType); detected != "" && (kind == "" || kind == "other" || (kind == "image" && detected == "icon")) {
			kind = detected
			b.run.manifest.Assets[idx].Kind = kind
		}
		assetPath := assetLocalPath(normalized, kind)
		assetDigest, assetSize, saveErr := b.run.saveFile(assetPath, body)
		if saveErr != nil {
			return nil, nil, nil, "", saveErr
		}
		asset := &b.run.manifest.Assets[idx]
		asset.StatusCode = resp.Status
		asset.ContentType = resp.MimeType
		asset.LocalPath = assetPath
		asset.SHA256 = assetDigest
		asset.Size = assetSize
	}

	var fallback []ResourceRef
	fallbackSeen := make(map[string]bool)
	addFallback := func(ref ResourceRef) {
		if ref.URL == "" || fallbackSeen[ref.URL] {
			return
		}
		if _, exists := b.run.assetIndex[ref.URL]; exists {
			b.run.appendReferrer(ref.URL, task.URL)
			return
		}
		if capturedThisPage[ref.URL] || ref.URL == finalURL {
			return
		}
		fallbackSeen[ref.URL] = true
		fallback = append(fallback, ref)
	}
	for _, ref := range refs {
		addFallback(ref)
	}
	for _, resp := range responses {
		if !strings.EqualFold(kindFromBrowserResponse(&resp), "stylesheet") {
			continue
		}
		normalized, ok := normalizeURL(baseURL, resp.URL)
		if !ok {
			continue
		}
		idx, exists := b.run.assetIndex[normalized]
		if !exists {
			continue
		}
		asset := b.run.manifest.Assets[idx]
		if asset.LocalPath == "" {
			continue
		}
		cssData, readErr := os.ReadFile(filepath.Join(b.c.opts.OutputDir, filepath.FromSlash(asset.LocalPath)))
		if readErr != nil {
			continue
		}
		cssBase := baseURL
		if parsed, parseErr := url.Parse(normalized); parseErr == nil {
			cssBase = parsed
		}
		for _, cssRef := range parseCSSRefs(cssBase, string(cssData)) {
			addFallback(cssRef)
		}
	}

	for _, ref := range fallback {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, "", err
		}
		if _, exists := b.run.assetIndex[ref.URL]; exists {
			b.run.appendReferrer(ref.URL, task.URL)
			continue
		}
		if len(b.run.manifest.Assets) >= b.c.opts.MaxAssets {
			b.run.skip(ref.URL, "maximum assets reached")
			continue
		}
		if err := b.c.checkPublicHost(ctx, ref.URL); err != nil {
			b.run.addAsset(Asset{URL: ref.URL, Kind: ref.Kind, Referrers: []string{task.URL}, Error: err.Error()})
			continue
		}
		idx := b.run.addAsset(Asset{URL: ref.URL, Kind: ref.Kind, Referrers: []string{task.URL}})
		body, status, mimeType, fetchErr := b.loadResourceViaPage(ctx, sessionID, frameID, ref.URL)
		if fetchErr != nil {
			if ctx.Err() != nil {
				return nil, nil, nil, "", ctx.Err()
			}
			b.run.manifest.Assets[idx].Error = fetchErr.Error()
			continue
		}
		if int64(len(body)) > b.c.opts.MaxAssetBytes {
			b.run.manifest.Assets[idx].Error = fmt.Sprintf("capture: response exceeds %d bytes", b.c.opts.MaxAssetBytes)
			continue
		}
		if b.c.opts.MaxTotalBytes > 0 && b.run.totalBytes+int64(len(body)) > b.c.opts.MaxTotalBytes {
			b.run.manifest.Assets[idx].Error = "capture: maximum total bytes exceeded"
			continue
		}
		kind := ref.Kind
		if detected := kindFromContentType(mimeType); detected != "" && (kind == "" || kind == "other" || (kind == "image" && detected == "icon")) {
			kind = detected
		}
		if kind == "" {
			kind = "other"
		}
		b.run.manifest.Assets[idx].Kind = kind
		assetPath := assetLocalPath(ref.URL, kind)
		assetDigest, assetSize, saveErr := b.run.saveFile(assetPath, body)
		if saveErr != nil {
			return nil, nil, nil, "", saveErr
		}
		asset := &b.run.manifest.Assets[idx]
		asset.StatusCode = status
		asset.ContentType = mimeType
		asset.LocalPath = assetPath
		asset.SHA256 = assetDigest
		asset.Size = assetSize
	}

	return page, links, refs, "", nil
}

// loadResourceViaPage 在页面上下文中直接读取资源流，避免把字体等资源当文档导航时被浏览器中止。
func (b *browserCollector) loadResourceViaPage(ctx context.Context, sessionID, frameID, rawURL string) ([]byte, int, string, error) {
	params := map[string]any{
		"url":     rawURL,
		"options": map[string]any{"disableCache": false, "includeCredentials": false},
	}
	if frameID != "" {
		params["frameId"] = frameID
	}
	callCtx, cancel := context.WithTimeout(ctx, b.c.opts.Timeout)
	defer cancel()
	var result struct {
		Resource struct {
			NetError       int               `json:"netError"`
			NetErrorName   string            `json:"netErrorName"`
			HTTPStatusCode int               `json:"httpStatusCode"`
			Stream         string            `json:"stream"`
			Headers        map[string]string `json:"headers"`
		} `json:"resource"`
	}
	if err := b.client.call(callCtx, sessionID, "Network.loadNetworkResource", params, &result); err != nil {
		return nil, 0, "", err
	}
	if result.Resource.NetError != 0 {
		return nil, result.Resource.HTTPStatusCode, "", fmt.Errorf("%s (net error %d)",
			firstNonEmptyString(result.Resource.NetErrorName, "network error"), result.Resource.NetError)
	}
	if result.Resource.HTTPStatusCode >= 400 {
		return nil, result.Resource.HTTPStatusCode, "", fmt.Errorf("HTTP %d", result.Resource.HTTPStatusCode)
	}
	if result.Resource.Stream == "" {
		return nil, result.Resource.HTTPStatusCode, "", errors.New("empty resource stream")
	}
	stream := result.Resource.Stream
	defer func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer closeCancel()
		_ = b.client.call(closeCtx, sessionID, "IO.close", map[string]any{"handle": stream}, nil)
	}()

	var body []byte
	for {
		readCtx, readCancel := context.WithTimeout(ctx, b.c.opts.Timeout)
		var chunk struct {
			Data          string `json:"data"`
			Base64Encoded bool   `json:"base64Encoded"`
			EOF           bool   `json:"eof"`
		}
		err := b.client.call(readCtx, sessionID, "IO.read", map[string]any{"handle": stream, "size": 1 << 20}, &chunk)
		readCancel()
		if err != nil {
			return nil, result.Resource.HTTPStatusCode, "", err
		}
		if chunk.Base64Encoded {
			decoded, decodeErr := base64.StdEncoding.DecodeString(chunk.Data)
			if decodeErr != nil {
				return nil, result.Resource.HTTPStatusCode, "", fmt.Errorf("decode resource stream: %w", decodeErr)
			}
			body = append(body, decoded...)
		} else {
			body = append(body, []byte(chunk.Data)...)
		}
		if int64(len(body)) > b.c.opts.MaxAssetBytes {
			return nil, result.Resource.HTTPStatusCode, "", fmt.Errorf("capture: response exceeds %d bytes", b.c.opts.MaxAssetBytes)
		}
		if chunk.EOF || chunk.Data == "" {
			break
		}
	}
	contentType := ""
	for key, value := range result.Resource.Headers {
		if strings.EqualFold(key, "content-type") {
			contentType = value
			break
		}
	}
	return body, result.Resource.HTTPStatusCode, contentType, nil
}

func kindFromBrowserResponse(resp *browserResponse) string {
	switch strings.ToLower(resp.ResourceType) {
	case "stylesheet":
		return "stylesheet"
	case "script":
		return "script"
	case "image":
		return "image"
	case "font":
		return "font"
	case "document", "xhr", "fetch", "eventsource", "websocket", "manifest":
		return "other"
	}
	if kind := kindFromContentType(resp.MimeType); kind != "" {
		return kind
	}
	return kindFromURL(resp.URL)
}
