package capture

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxCSSDepth      = 4
	maxRedirects     = 10
	userAgentDefault = "SiteCreator-Capture/0.1"
	manifestFileName = "manifest.json"
)

var assetSubdirs = []string{"css", "js", "images", "icons", "fonts", "other"}

// Collector 采集一个参考站点的页面与静态资源。
type Collector struct {
	opts         Options
	allowPrivate bool
	proxyURL     *url.URL
}

// New 校验选项并创建采集器。allowPrivate 仅用于本机集成测试，不对外暴露为配置项。
func New(opts Options) (*Collector, error) {
	if err := opts.normalize(); err != nil {
		return nil, err
	}
	opts.AllowedHosts = mergeAllowedHosts(opts.StartURL, opts.AllowedHosts)
	var proxyURL *url.URL
	if opts.Proxy != "" {
		parsedProxy, err := url.Parse(opts.Proxy)
		if err != nil {
			return nil, fmt.Errorf("capture: parse proxy: %w", err)
		}
		proxyURL = parsedProxy
	}
	return &Collector{opts: opts, proxyURL: proxyURL}, nil
}

// Collect 执行一次完整采集并写入 manifest.json。
func (c *Collector) Collect(ctx context.Context) (Manifest, error) {
	if err := ctx.Err(); err != nil {
		return Manifest{}, err
	}
	if err := prepareOutputDir(c.opts.OutputDir); err != nil {
		return Manifest{}, err
	}
	if err := c.checkPublicHost(ctx, c.opts.StartURL); err != nil {
		return Manifest{}, err
	}

	var (
		manifest Manifest
		err      error
	)
	if c.opts.Render {
		manifest, err = c.collectBrowser(ctx)
	} else {
		manifest, err = c.collectHTTP(ctx)
	}
	if err != nil {
		return manifest, err
	}
	if err := writeManifest(c.opts.OutputDir, manifest); err != nil {
		return manifest, err
	}
	return manifest, nil
}

// LoadManifest 读取输出目录中的采集清单。
func LoadManifest(dir string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, manifestFileName))
	if err != nil {
		return Manifest{}, fmt.Errorf("capture: read manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("capture: decode manifest: %w", err)
	}
	return manifest, nil
}

func prepareOutputDir(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "raw", "pages"), 0o755); err != nil {
		return fmt.Errorf("capture: create output directory: %w", err)
	}
	for _, sub := range assetSubdirs {
		if err := os.MkdirAll(filepath.Join(dir, "raw", "assets", sub), 0o755); err != nil {
			return fmt.Errorf("capture: create asset directory %s: %w", sub, err)
		}
	}
	return nil
}

func writeManifest(dir string, manifest Manifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("capture: encode manifest: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(dir, manifestFileName), data, 0o644); err != nil {
		return fmt.Errorf("capture: write manifest: %w", err)
	}
	return nil
}

func mergeAllowedHosts(startRaw string, provided []string) []string {
	var hosts []string
	seen := make(map[string]bool)
	add := func(host string) {
		host = strings.ToLower(strings.TrimSpace(host))
		if host == "" || seen[host] {
			return
		}
		seen[host] = true
		hosts = append(hosts, host)
	}
	if parsed, err := url.Parse(startRaw); err == nil {
		host := parsed.Hostname()
		add(host)
		add(alternateHost(host))
	}
	for _, item := range provided {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if parsed, err := url.Parse(item); err == nil && parsed.Scheme != "" {
			add(parsed.Hostname())
			continue
		}
		if host, _, err := net.SplitHostPort(item); err == nil {
			add(host)
			continue
		}
		add(item)
	}
	return hosts
}

func (o Options) hostAllowed(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	for _, allowed := range o.AllowedHosts {
		if allowed == host {
			return true
		}
	}
	return false
}

func (c *Collector) checkPublicHost(ctx context.Context, raw string) error {
	if c.allowPrivate {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("capture: parse url %s: %w", raw, err)
	}
	host := parsed.Hostname()
	if host == "" {
		return fmt.Errorf("capture: missing host in %s", raw)
	}
	if strings.EqualFold(host, "localhost") {
		return fmt.Errorf("capture: non-public address %s", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip) {
			return fmt.Errorf("capture: non-public address %s", host)
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("capture: resolve %s: %w", host, err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("capture: resolve %s: no address", host)
	}
	for _, addr := range addrs {
		if !isPublicIP(addr.IP) {
			return fmt.Errorf("capture: non-public address %s resolved for %s", addr.IP, host)
		}
	}
	return nil
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 0 || ip4[0] >= 240 {
			return false
		}
		if ip4[0] == 100 && ip4[1]&0xc0 == 64 {
			return false
		}
		if ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0 {
			return false
		}
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return false
		}
	}
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast())
}

func (c *Collector) newHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if c.proxyURL != nil {
				return dialer.DialContext(ctx, network, address)
			}
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			var lastErr error
			for _, addr := range addrs {
				if !c.allowPrivate && !isPublicIP(addr.IP) {
					lastErr = fmt.Errorf("capture: non-public address %s", addr.IP)
					continue
				}
				conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(addr.IP.String(), port))
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			if lastErr == nil {
				lastErr = fmt.Errorf("capture: no address for %s", host)
			}
			return nil, lastErr
		},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: c.opts.Timeout,
	}
	if c.proxyURL != nil {
		transport.Proxy = http.ProxyURL(c.proxyURL)
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("capture: too many redirects")
			}
			return nil
		},
	}
}

type httpFetchResult struct {
	Body        []byte
	StatusCode  int
	ContentType string
	FinalURL    string
}

func (c *Collector) fetchHTTP(ctx context.Context, client *http.Client, rawURL string, maxBytes int64) (httpFetchResult, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.opts.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return httpFetchResult{}, err
	}
	req.Header.Set("User-Agent", c.opts.UserAgent)
	req.Header.Set("Accept", "*/*")
	resp, err := client.Do(req)
	if err != nil {
		return httpFetchResult{}, err
	}
	defer resp.Body.Close()

	result := httpFetchResult{
		StatusCode:  resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		FinalURL:    resp.Request.URL.String(),
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return result, fmt.Errorf("capture: HTTP %d for %s", resp.StatusCode, rawURL)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return result, err
	}
	if int64(len(body)) > maxBytes {
		return result, fmt.Errorf("capture: response exceeds %d bytes", maxBytes)
	}
	result.Body = body
	return result, nil
}

func isHTMLContentType(contentType string, body []byte) bool {
	lower := strings.ToLower(contentType)
	if strings.Contains(lower, "text/html") || strings.Contains(lower, "application/xhtml+xml") {
		return true
	}
	if strings.TrimSpace(lower) != "" {
		return false
	}
	head := strings.ToLower(string(body))
	if len(head) > 1024 {
		head = head[:1024]
	}
	return strings.Contains(head, "<!doctype html") || strings.Contains(head, "<html")
}

func kindFromContentType(contentType string) string {
	base := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch {
	case base == "text/css":
		return "stylesheet"
	case base == "text/javascript", base == "application/javascript", base == "application/x-javascript", base == "application/ecmascript":
		return "script"
	case base == "image/x-icon", base == "image/vnd.microsoft.icon":
		return "icon"
	case strings.HasPrefix(base, "image/"):
		return "image"
	case strings.HasPrefix(base, "font/"), base == "application/font-woff", base == "application/font-woff2", base == "application/x-font-ttf", base == "application/x-font-opentype":
		return "font"
	default:
		return ""
	}
}

func canonicalStartURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Fragment = ""
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return parsed.String(), nil
}

type captureRun struct {
	opts        Options
	manifest    Manifest
	pageSeen    map[string]bool
	captured    map[string]bool
	assetIndex  map[string]int
	skippedSeen map[string]bool
	totalBytes  int64
}

func newCaptureRun(opts Options, mode string) *captureRun {
	return &captureRun{
		opts: opts,
		manifest: Manifest{
			GeneratedAt:  time.Now().UTC(),
			StartURL:     opts.StartURL,
			Mode:         mode,
			AllowedHosts: append([]string(nil), opts.AllowedHosts...),
			Limits:       limitsFrom(opts),
			Pages:        []Page{},
			Assets:       []Asset{},
			Skipped:      []Skipped{},
		},
		pageSeen:    make(map[string]bool),
		captured:    make(map[string]bool),
		assetIndex:  make(map[string]int),
		skippedSeen: make(map[string]bool),
	}
}

func (r *captureRun) skip(rawURL, reason string) {
	key := rawURL + "\x00" + reason
	if r.skippedSeen[key] {
		return
	}
	r.skippedSeen[key] = true
	r.manifest.Skipped = append(r.manifest.Skipped, Skipped{URL: rawURL, Reason: reason})
}

func (r *captureRun) addAsset(asset Asset) int {
	if idx, ok := r.assetIndex[asset.URL]; ok {
		return idx
	}
	idx := len(r.manifest.Assets)
	r.manifest.Assets = append(r.manifest.Assets, asset)
	r.assetIndex[asset.URL] = idx
	return idx
}

func (r *captureRun) appendReferrer(rawURL, referrer string) {
	idx, ok := r.assetIndex[rawURL]
	if !ok || referrer == "" {
		return
	}
	asset := &r.manifest.Assets[idx]
	for _, existing := range asset.Referrers {
		if existing == referrer {
			return
		}
	}
	asset.Referrers = append(asset.Referrers, referrer)
}

func (r *captureRun) saveFile(localPath string, body []byte) (string, int64, error) {
	full := filepath.Join(r.opts.OutputDir, filepath.FromSlash(localPath))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", 0, fmt.Errorf("capture: create directory for %s: %w", localPath, err)
	}
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	if err := os.WriteFile(full, body, 0o644); err != nil {
		return "", 0, fmt.Errorf("capture: write %s: %w", localPath, err)
	}
	size := int64(len(body))
	r.totalBytes += size
	return digest, size, nil
}

func (r *captureRun) finalize() Manifest {
	manifest := r.manifest
	manifest.Stats.PageCount = len(manifest.Pages)
	for _, asset := range manifest.Assets {
		if asset.Error == "" && asset.LocalPath != "" {
			manifest.Stats.AssetCount++
		} else {
			manifest.Stats.AssetErrorCount++
		}
	}
	manifest.Stats.SkippedCount = len(manifest.Skipped)
	manifest.Stats.TotalBytes = r.totalBytes
	return manifest
}

func sanitizeFilePart(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-.")
}

func fileNameForURL(rawURL, defaultExt string) string {
	parsed, err := url.Parse(rawURL)
	base := "index"
	ext := ""
	if err == nil {
		decoded, decodeErr := url.PathUnescape(path.Base(parsed.Path))
		if decodeErr == nil {
			base = decoded
		} else {
			base = path.Base(parsed.Path)
		}
		base = strings.TrimSpace(base)
		if base == "" || base == "/" || base == "." {
			base = "index"
		}
		ext = path.Ext(base)
		base = strings.TrimSuffix(base, ext)
	}
	base = sanitizeFilePart(base)
	if base == "" {
		base = "index"
	}
	if len(base) > 60 {
		base = base[:60]
	}
	ext = sanitizeExtension(strings.ToLower(ext))
	if ext == "" && defaultExt != "" {
		ext = defaultExt
	}
	sum := sha256.Sum256([]byte(rawURL))
	return base + "-" + hex.EncodeToString(sum[:4]) + ext
}

func sanitizeExtension(ext string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(ext) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' {
			b.WriteRune(r)
		}
	}
	result := b.String()
	if len(result) < 2 || len(result) > 12 || !strings.HasPrefix(result, ".") {
		return ""
	}
	return result
}

func pageLocalPath(rawURL string) string {
	return path.Join("raw", "pages", fileNameForURL(rawURL, ".html"))
}

func assetLocalPath(rawURL, kind string) string {
	return path.Join("raw", "assets", assetDirKind(kind), fileNameForURL(rawURL, ""))
}

type pageTask struct {
	URL   string
	Depth int
}

type pendingAsset struct {
	URL      string
	Kind     string
	Referrer string
	CSSDepth int
}

func (c *Collector) collectHTTP(ctx context.Context) (Manifest, error) {
	run := newCaptureRun(c.opts, "http")
	client := c.newHTTPClient()
	pageQueue := []pageTask{{URL: c.opts.StartURL, Depth: 0}}
	run.pageSeen[c.opts.StartURL] = true
	var assetQueue []pendingAsset

	for len(pageQueue) > 0 {
		if err := ctx.Err(); err != nil {
			return run.finalize(), err
		}
		task := pageQueue[0]
		pageQueue = pageQueue[1:]
		if len(run.manifest.Pages) >= c.opts.MaxPages {
			run.skip(task.URL, "maximum pages reached")
			continue
		}

		fetched, err := c.fetchHTTP(ctx, client, task.URL, c.opts.MaxPageBytes)
		if err != nil {
			run.skip(task.URL, "page fetch failed: "+err.Error())
			continue
		}
		if !isHTMLContentType(fetched.ContentType, fetched.Body) {
			run.skip(task.URL, "non-html response")
			continue
		}
		if !c.opts.hostAllowed(fetched.FinalURL) {
			run.skip(task.URL, "redirected outside allowed scope: "+fetched.FinalURL)
			continue
		}
		if fetched.FinalURL != task.URL && run.captured[fetched.FinalURL] {
			run.skip(task.URL, "redirected to already captured page")
			continue
		}
		if c.opts.MaxTotalBytes > 0 && run.totalBytes+int64(len(fetched.Body)) > c.opts.MaxTotalBytes {
			return run.finalize(), fmt.Errorf("capture: maximum total bytes exceeded")
		}

		baseURL, parseErr := url.Parse(fetched.FinalURL)
		if parseErr != nil {
			run.skip(task.URL, "invalid final URL: "+parseErr.Error())
			continue
		}
		title, links, refs := parseHTML(baseURL, fetched.Body)
		localPath := pageLocalPath(task.URL)
		digest, size, err := run.saveFile(localPath, fetched.Body)
		if err != nil {
			return run.finalize(), err
		}
		run.captured[fetched.FinalURL] = true
		run.pageSeen[fetched.FinalURL] = true
		run.manifest.Pages = append(run.manifest.Pages, Page{
			URL:         task.URL,
			FinalURL:    fetched.FinalURL,
			Depth:       task.Depth,
			StatusCode:  fetched.StatusCode,
			ContentType: fetched.ContentType,
			Title:       title,
			LocalPath:   localPath,
			SHA256:      digest,
			Size:        size,
			Resources:   refs,
		})

		for _, ref := range refs {
			if _, exists := run.assetIndex[ref.URL]; exists {
				run.appendReferrer(ref.URL, task.URL)
				continue
			}
			if len(run.manifest.Assets) >= c.opts.MaxAssets {
				run.skip(ref.URL, "maximum assets reached")
				continue
			}
			run.addAsset(Asset{URL: ref.URL, Kind: ref.Kind, Referrers: []string{task.URL}})
			assetQueue = append(assetQueue, pendingAsset{URL: ref.URL, Kind: ref.Kind})
		}

		for _, link := range links {
			if !isPageCandidate(link) {
				continue
			}
			if run.pageSeen[link] {
				continue
			}
			if !c.opts.hostAllowed(link) {
				run.skip(link, "outside allowed scope")
				continue
			}
			if task.Depth+1 > c.opts.MaxDepth {
				run.skip(link, "maximum depth reached")
				continue
			}
			run.pageSeen[link] = true
			pageQueue = append(pageQueue, pageTask{URL: link, Depth: task.Depth + 1})
		}
	}

	for len(assetQueue) > 0 {
		if err := ctx.Err(); err != nil {
			return run.finalize(), err
		}
		ref := assetQueue[0]
		assetQueue = assetQueue[1:]
		idx := run.assetIndex[ref.URL]

		fetched, err := c.fetchHTTP(ctx, client, ref.URL, c.opts.MaxAssetBytes)
		if err != nil {
			run.manifest.Assets[idx].Error = err.Error()
			if fetched.StatusCode != 0 {
				run.manifest.Assets[idx].StatusCode = fetched.StatusCode
			}
			continue
		}
		if c.opts.MaxTotalBytes > 0 && run.totalBytes+int64(len(fetched.Body)) > c.opts.MaxTotalBytes {
			run.skip(ref.URL, "maximum total bytes reached")
			run.manifest.Assets[idx].Error = "capture: maximum total bytes exceeded"
			continue
		}
		kind := ref.Kind
		if detected := kindFromContentType(fetched.ContentType); detected != "" && (kind == "" || kind == "other" || (kind == "image" && detected == "icon")) {
			kind = detected
		}
		if kind == "" {
			kind = "other"
		}
		run.manifest.Assets[idx].Kind = kind
		localPath := assetLocalPath(ref.URL, kind)
		digest, size, err := run.saveFile(localPath, fetched.Body)
		if err != nil {
			return run.finalize(), err
		}
		run.manifest.Assets[idx].StatusCode = fetched.StatusCode
		run.manifest.Assets[idx].ContentType = fetched.ContentType
		run.manifest.Assets[idx].LocalPath = localPath
		run.manifest.Assets[idx].SHA256 = digest
		run.manifest.Assets[idx].Size = size

		if kind != "stylesheet" || ref.CSSDepth+1 >= maxCSSDepth {
			continue
		}
		cssBase, parseErr := url.Parse(fetched.FinalURL)
		if parseErr != nil {
			continue
		}
		for _, cssRef := range parseCSSRefs(cssBase, string(fetched.Body)) {
			if _, exists := run.assetIndex[cssRef.URL]; exists {
				run.appendReferrer(cssRef.URL, ref.URL)
				continue
			}
			if len(run.manifest.Assets) >= c.opts.MaxAssets {
				run.skip(cssRef.URL, "maximum assets reached")
				continue
			}
			run.addAsset(Asset{URL: cssRef.URL, Kind: cssRef.Kind, Referrers: []string{ref.URL}})
			assetQueue = append(assetQueue, pendingAsset{URL: cssRef.URL, Kind: cssRef.Kind, CSSDepth: ref.CSSDepth + 1})
		}
	}

	return run.finalize(), nil
}
