package capture

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ShotOptions 描述一次单页浏览器取证。所有字段都是可复现证据的一部分。
type ShotOptions struct {
	URL               string
	BrowserExecutable string
	Proxy             string
	ViewportWidth     int
	ViewportHeight    int
	DeviceScaleFactor float64
	Mobile            bool
	Locale            string
	Timezone          string
	FullPage          bool
	Timeout           time.Duration
	WaitAfterLoad     time.Duration
}

// ShotLink 是页面内链接快照。
type ShotLink struct {
	Href     string `json:"href"`
	Text     string `json:"text"`
	Internal bool   `json:"internal"`
}

// ShotBox 是布局快照中的元素盒模型。
type ShotBox struct {
	Selector string `json:"selector"`
	Tag      string `json:"tag"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// ShotTimings 是单页导航与渲染耗时（毫秒）。
type ShotTimings struct {
	TTFBMs float64 `json:"ttfb_ms"`
	LoadMs float64 `json:"load_ms"`
	DCMMs  float64 `json:"dom_content_loaded_ms"`
	FCPMs  float64 `json:"fcp_ms"`
}

// ShotFacts 是从页面 DOM 提取的 SEO/布局事实，不包含任何脚本执行结果。
type ShotFacts struct {
	URL             string      `json:"url"`
	Title           string      `json:"title"`
	MetaDescription string      `json:"meta_description"`
	Canonical       string      `json:"canonical"`
	H1Count         int         `json:"h1_count"`
	Lang            string      `json:"lang"`
	StructuredData  []string    `json:"structured_data"`
	Links           []ShotLink  `json:"links"`
	Boxes           []ShotBox   `json:"boxes"`
	Timings         ShotTimings `json:"timings"`
	Status          int         `json:"status"`
	ReadyState      string      `json:"ready_state"`
}

// ShotResult 是单页浏览器证据。截图原始字节不会序列化进 JSON。
type ShotResult struct {
	URL             string    `json:"url"`
	FinalURL        string    `json:"final_url"`
	Status          int       `json:"status"`
	DOMHTML         string    `json:"dom_html"`
	ScreenshotPNG   []byte    `json:"-"`
	ScreenshotBytes int       `json:"screenshot_bytes"`
	Facts           ShotFacts `json:"facts"`
	ConsoleErrors   []string  `json:"console_errors"`
	NetworkFailures []string  `json:"network_failures"`
	BrowserVersion  string    `json:"browser_version"`
	ViewportWidth   int       `json:"viewport_width"`
	ViewportHeight  int       `json:"viewport_height"`
	CapturedAt      time.Time `json:"captured_at"`
}

const shotFactsExpression = `JSON.stringify((function(){
  var links=[]; var seen={};
  var anchors=document.querySelectorAll('a[href]');
  for(var i=0;i<anchors.length && links.length<200;i++){
    var a=anchors[i]; var href=a.href; if(!href) continue; if(seen[href]) continue; seen[href]=1;
    links.push({href:href, text:(a.textContent||'').trim().slice(0,80), internal:href.indexOf(location.origin)===0});
  }
  var ld=[]; var scripts=document.querySelectorAll('script[type="application/ld+json"]');
  for(var j=0;j<scripts.length;j++){ ld.push(scripts[j].textContent||''); }
  var boxes=[]; var els=document.querySelectorAll('header, nav, main > *, footer');
  for(var k=0;k<els.length && k<120;k++){
    var el=els[k]; var r=el.getBoundingClientRect();
    var sel=el.tagName.toLowerCase()+(el.id?('#'+el.id):'');
    boxes.push({selector:sel, tag:el.tagName.toLowerCase(), x:Math.round(r.x), y:Math.round(r.y),
      width:Math.round(r.width), height:Math.round(r.height)});
  }
  var nav=performance.getEntriesByType('navigation')[0]||{};
  var paints=performance.getEntriesByType('paint')||[];
  var fcp=0; for(var p=0;p<paints.length;p++){ if(paints[p].name==='first-contentful-paint'){ fcp=paints[p].startTime||0; } }
  var timing={ttfb_ms: nav.responseStart? Math.max(0, nav.responseStart-(nav.requestStart||0)):0,
    load_ms: nav.loadEventEnd||0, dom_content_loaded_ms: nav.domContentLoadedEventEnd||0, fcp_ms: fcp};
  var meta=document.querySelector('meta[name="description"]');
  var canon=document.querySelector('link[rel="canonical"]');
  return {
    url: location.href,
    title: document.title||'',
    meta_description: meta? (meta.getAttribute('content')||'') : '',
    canonical: canon? (canon.getAttribute('href')||'') : '',
    h1_count: document.querySelectorAll('h1').length,
    lang: document.documentElement.lang||'',
    structured_data: ld,
    links: links,
    boxes: boxes,
    timings: timing,
    status: (nav.responseStatus && nav.responseStatus>0) ? nav.responseStatus : 200,
    ready_state: document.readyState
  };
})())`

type shotEvents struct {
	mu              sync.Mutex
	consoleErrors   []string
	networkFailures []string
}

func (e *shotEvents) handle(msg cdpMessage) {
	if msg.Method == "" {
		return
	}
	switch msg.Method {
	case "Runtime.consoleAPICalled":
		var params struct {
			Type string `json:"type"`
			Args []struct {
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"args"`
		}
		if json.Unmarshal(msg.Params, &params) != nil {
			return
		}
		if params.Type != "error" && params.Type != "assert" {
			return
		}
		parts := make([]string, 0, len(params.Args))
		for _, arg := range params.Args {
			switch {
			case arg.Value != nil:
				parts = append(parts, fmt.Sprint(arg.Value))
			case arg.Description != "":
				parts = append(parts, arg.Description)
			}
		}
		e.append(&e.consoleErrors, strings.Join(parts, " "))
	case "Runtime.exceptionThrown":
		var params struct {
			ExceptionDetails struct {
				Text      string `json:"text"`
				Exception struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}
		if json.Unmarshal(msg.Params, &params) != nil {
			return
		}
		text := params.ExceptionDetails.Text
		if params.ExceptionDetails.Exception.Description != "" {
			text = params.ExceptionDetails.Exception.Description
		}
		if strings.TrimSpace(text) != "" {
			e.append(&e.consoleErrors, text)
		}
	case "Network.loadingFailed":
		var params struct {
			ErrorText     string `json:"errorText"`
			BlockedReason string `json:"blockedReason"`
			Type          string `json:"type"`
		}
		if json.Unmarshal(msg.Params, &params) != nil {
			return
		}
		text := params.ErrorText
		if params.BlockedReason != "" {
			text += " (" + params.BlockedReason + ")"
		}
		if strings.TrimSpace(text) != "" {
			e.append(&e.networkFailures, params.Type+": "+text)
		}
	}
}

func (e *shotEvents) append(dst *[]string, value string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(*dst) < 100 {
		*dst = append(*dst, strings.TrimSpace(value))
	}
}

func (e *shotEvents) snapshot() ([]string, []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.consoleErrors...), append([]string(nil), e.networkFailures...)
}

// FindBrowserExecutable 返回本机可用的 Chromium/Edge 可执行文件路径。
func FindBrowserExecutable(explicit string) (string, error) {
	return findBrowserExecutable(explicit)
}

// CaptureShot 打开单个页面并采集不可变证据：截图、DOM、布局/SEO 事实、Console/Network 错误与耗时。
func CaptureShot(ctx context.Context, opts ShotOptions) (ShotResult, error) {
	opts.URL = strings.TrimSpace(opts.URL)
	parsed, err := url.Parse(opts.URL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ShotResult{}, errors.New("capture: shot url must be an absolute http(s) URL")
	}
	if parsed.User != nil {
		return ShotResult{}, errors.New("capture: shot url must not contain credentials")
	}
	if opts.ViewportWidth <= 0 {
		opts.ViewportWidth = 1440
	}
	if opts.ViewportHeight <= 0 {
		opts.ViewportHeight = 900
	}
	if opts.DeviceScaleFactor <= 0 {
		opts.DeviceScaleFactor = 1
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 30 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	proc, err := startBrowser(runCtx, Options{BrowserExecutable: opts.BrowserExecutable, Proxy: opts.Proxy})
	if err != nil {
		return ShotResult{}, err
	}
	defer proc.close()

	client, err := dialCDP(runCtx, proc.wsURL)
	if err != nil {
		return ShotResult{}, fmt.Errorf("capture: connect browser debugger: %w", err)
	}
	defer client.close()

	events := &shotEvents{}
	client.setHandler(events.handle)

	var versionInfo struct {
		Product string `json:"product"`
	}
	_ = client.call(runCtx, "", "Browser.getVersion", nil, &versionInfo)

	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := client.call(runCtx, "", "Target.createTarget", map[string]any{"url": "about:blank", "background": false}, &created); err != nil {
		return ShotResult{}, err
	}
	defer func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer closeCancel()
		_ = client.call(closeCtx, "", "Target.closeTarget", map[string]any{"targetId": created.TargetID}, nil)
	}()
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := client.call(runCtx, "", "Target.attachToTarget", map[string]any{"targetId": created.TargetID, "flatten": true}, &attached); err != nil {
		return ShotResult{}, err
	}
	sessionID := attached.SessionID
	if sessionID == "" {
		return ShotResult{}, errors.New("capture: attachToTarget returned empty sessionId")
	}
	_ = client.call(runCtx, "", "Target.activateTarget", map[string]any{"targetId": created.TargetID}, nil)

	for _, domain := range []string{"Page.enable", "Runtime.enable", "Network.enable"} {
		if err := client.call(runCtx, sessionID, domain, nil, nil); err != nil {
			return ShotResult{}, err
		}
	}
	if err := client.call(runCtx, sessionID, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": opts.ViewportWidth, "height": opts.ViewportHeight,
		"deviceScaleFactor": opts.DeviceScaleFactor, "mobile": opts.Mobile,
	}, nil); err != nil {
		return ShotResult{}, err
	}
	if strings.TrimSpace(opts.Locale) != "" {
		_ = client.call(runCtx, sessionID, "Emulation.setLocaleOverride", map[string]any{"locale": opts.Locale}, nil)
	}
	if strings.TrimSpace(opts.Timezone) != "" {
		_ = client.call(runCtx, sessionID, "Emulation.setTimezoneOverride", map[string]any{"timezoneId": opts.Timezone}, nil)
	}

	var nav struct {
		ErrorText string `json:"errorText"`
	}
	if err := client.call(runCtx, sessionID, "Page.navigate", map[string]any{"url": opts.URL}, &nav); err != nil {
		return ShotResult{}, err
	}
	if nav.ErrorText != "" {
		return ShotResult{}, fmt.Errorf("capture: navigate %s: %s", opts.URL, nav.ErrorText)
	}

	if err := waitShotReady(runCtx, client, sessionID); err != nil {
		return ShotResult{}, err
	}
	if opts.WaitAfterLoad > 0 {
		select {
		case <-runCtx.Done():
			return ShotResult{}, runCtx.Err()
		case <-time.After(opts.WaitAfterLoad):
		}
	}

	factsRaw, err := shotEvaluate(runCtx, client, sessionID, shotFactsExpression)
	if err != nil {
		return ShotResult{}, err
	}
	var facts ShotFacts
	if err := json.Unmarshal([]byte(factsRaw), &facts); err != nil {
		return ShotResult{}, fmt.Errorf("capture: decode page facts: %w", err)
	}
	domHTML, err := shotEvaluate(runCtx, client, sessionID, "document.documentElement.outerHTML")
	if err != nil {
		return ShotResult{}, err
	}

	var shot struct {
		Data string `json:"data"`
	}
	captureParams := map[string]any{"format": "png", "fromSurface": true}
	if opts.FullPage {
		captureParams["captureBeyondViewport"] = true
	}
	if err := client.call(runCtx, sessionID, "Page.captureScreenshot", captureParams, &shot); err != nil {
		return ShotResult{}, err
	}
	pngBytes, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		return ShotResult{}, fmt.Errorf("capture: decode screenshot: %w", err)
	}

	consoleErrors, networkFailures := events.snapshot()
	status := facts.Status
	if status == 0 {
		status = 200
	}
	return ShotResult{
		URL:             opts.URL,
		FinalURL:        facts.URL,
		Status:          status,
		DOMHTML:         domHTML,
		ScreenshotPNG:   pngBytes,
		ScreenshotBytes: len(pngBytes),
		Facts:           facts,
		ConsoleErrors:   consoleErrors,
		NetworkFailures: networkFailures,
		BrowserVersion:  versionInfo.Product,
		ViewportWidth:   opts.ViewportWidth,
		ViewportHeight:  opts.ViewportHeight,
		CapturedAt:      time.Now().UTC(),
	}, nil
}

func waitShotReady(ctx context.Context, client *cdpClient, sessionID string) error {
	deadline := time.Now().Add(20 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	for {
		state, err := shotEvaluate(ctx, client, sessionID, "document.readyState")
		if err == nil && (state == "complete" || state == "interactive") {
			// 再给一个渲染帧，保证截图与布局稳定。
			time.Sleep(150 * time.Millisecond)
			return nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("capture: wait page ready: %w", err)
			}
			return errors.New("capture: page did not reach ready state in time")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func shotEvaluate(ctx context.Context, client *cdpClient, sessionID, expression string) (string, error) {
	var result struct {
		Result struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := client.call(ctx, sessionID, "Runtime.evaluate", map[string]any{
		"expression": expression, "returnByValue": true, "awaitPromise": true,
	}, &result); err != nil {
		return "", err
	}
	if result.ExceptionDetails != nil {
		return "", fmt.Errorf("capture: evaluate page: %s", result.ExceptionDetails.Text)
	}
	if len(result.Result.Value) == 0 || string(result.Result.Value) == "null" {
		return "", nil
	}
	var text string
	if err := json.Unmarshal(result.Result.Value, &text); err == nil {
		return text, nil
	}
	return strings.Trim(string(result.Result.Value), `"`), nil
}
