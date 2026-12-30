package factory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/discovery"
)

func multipartEvidenceBody(t *testing.T, fields map[string]string, filename string, content []byte) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

func serveEvidenceRoute(t *testing.T, env *runtimeHTTPEnvironment, method, project, sourceKey, captureID, leaf,
	cookie, origin, contentType string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	pattern := method + " /api/sitecreator/projects/{project}/sources/{sourceKey}"
	target := "/api/sitecreator/projects/" + project + "/sources/" + sourceKey
	pathValues := map[string]string{"project": project, "sourceKey": sourceKey}
	if leaf == "edges" {
		pattern += "/edges"
		target += "/edges"
	} else {
		pattern += "/captures"
		target += "/captures"
		if captureID != "" {
			pattern += "/{captureID}"
			target += "/" + captureID
			pathValues["captureID"] = captureID
			if leaf != "" {
				pattern += "/" + leaf
				target += "/" + leaf
			}
		}
	}
	handler := env.registrar.routes[pattern]
	if handler == nil {
		t.Fatalf("route %q not registered", pattern)
	}
	request := runtimeRequest(method, "http://example.test"+target, cookie, origin, body)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	for key, value := range pathValues {
		request.SetPathValue(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestEvidenceHTTPUploadReadFindingsEdgesRetentionAndAudit(t *testing.T) {
	env := newRuntimeHTTPEnvironment(t, &runtimeTestExecutor{spec: agent.ExecutorSpec{
		Key: "provider.test", Version: "1", Description: "evidence HTTP test executor",
		Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
		DefaultTimeoutMillis: 10000, MaxTimeoutMillis: 60000,
	}})
	for _, pattern := range []string{
		"GET /api/sitecreator/projects/{project}/sources/{sourceKey}/captures",
		"POST /api/sitecreator/projects/{project}/sources/{sourceKey}/captures",
		"GET /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}",
		"GET /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/content",
		"DELETE /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}",
		"POST /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/assets",
		"POST /api/sitecreator/projects/{project}/sources/{sourceKey}/captures/{captureID}/findings",
		"POST /api/sitecreator/projects/{project}/sources/{sourceKey}/edges",
	} {
		if env.registrar.routes[pattern] == nil {
			t.Errorf("route %q not registered", pattern)
		}
	}
	createSource := map[string]any{
		"source_key": "reference", "source_type": "website", "uri": "https://example.com/",
	}
	if recorder := serveDiscoveryRoute(t, env, http.MethodPost, "demo", "", env.adminCookie, "http://example.test", createSource); recorder.Code != http.StatusOK {
		t.Fatalf("create source status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	if recorder := serveEvidenceRoute(t, env, http.MethodGet, "demo", "reference", "", "", "", "", "", nil); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated capture list status = %d", recorder.Code)
	}
	if recorder := serveEvidenceRoute(t, env, http.MethodGet, "demo", "reference", "", "", env.viewerCookie, "", "", nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer capture list status = %d", recorder.Code)
	}
	if recorder := serveEvidenceRoute(t, env, http.MethodGet, "other", "reference", "", "", env.adminCookie, "", "", nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project capture list status = %d", recorder.Code)
	}
	if recorder := serveEvidenceRoute(t, env, http.MethodGet, "demo", "missing", "", "", env.adminCookie, "", "", nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing source capture list status = %d", recorder.Code)
	}

	page := []byte("<html><body>immutable evidence</body></html>")
	fields := map[string]string{
		"location": "https://example.com/", "final_location": "https://example.com/home",
		"extractor_version": "capture/http@1", "rights_state": "cleared", "metadata": `{"title":"Home"}`,
	}
	body, contentType := multipartEvidenceBody(t, fields, "index.html", page)
	if recorder := serveEvidenceRoute(t, env, http.MethodPost, "demo", "reference", "", "", env.adminCookie, "", contentType, body); recorder.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF capture upload status = %d", recorder.Code)
	}
	recorder := serveEvidenceRoute(t, env, http.MethodPost, "demo", "reference", "", "", env.adminCookie, "http://example.test", contentType, body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("capture upload status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var created struct {
		Item discovery.SourceCapture `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &created); !envelope.OK || created.Item.ID == "" {
		t.Fatalf("capture upload envelope=%#v item=%#v", envelope, created.Item)
	}
	sum := sha256.Sum256(page)
	if created.Item.SHA256 != hex.EncodeToString(sum[:]) || created.Item.Size != int64(len(page)) ||
		!strings.HasPrefix(created.Item.MIME, "text/html") || created.Item.RightsState != discovery.RightsCleared {
		t.Fatalf("created capture = %#v", created.Item)
	}
	captureID := created.Item.ID

	recorder = serveEvidenceRoute(t, env, http.MethodGet, "demo", "reference", "", "", env.adminCookie, "", "", nil)
	var listed struct {
		Items []discovery.SourceCapture `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &listed); !envelope.OK || len(listed.Items) != 1 || listed.Items[0].ID != captureID {
		t.Fatalf("capture list = %#v", listed.Items)
	}
	recorder = serveEvidenceRoute(t, env, http.MethodGet, "demo", "reference", captureID, "", env.adminCookie, "", "", nil)
	var fetched struct {
		Item discovery.SourceCapture `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &fetched); !envelope.OK || fetched.Item.ID != captureID {
		t.Fatalf("capture get = %#v", fetched.Item)
	}
	recorder = serveEvidenceRoute(t, env, http.MethodGet, "demo", "reference", captureID, "content", env.adminCookie, "", "", nil)
	if recorder.Code != http.StatusOK || !bytes.Equal(recorder.Body.Bytes(), page) ||
		recorder.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(recorder.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("capture content status=%d headers=%#v body=%q", recorder.Code, recorder.Header(), recorder.Body.String())
	}

	findingBody, _ := json.Marshal(map[string]any{
		"kind": "page.hero", "statement": "hero exists",
		"anchor":  map[string]any{"kind": "dom", "url": "https://example.com/", "selector": "main > section.hero"},
		"details": map[string]any{"heading": "Hello"}, "extractor_version": "analysis/html@1", "rights_state": "cleared",
	})
	recorder = serveEvidenceRoute(t, env, http.MethodPost, "demo", "reference", captureID, "findings", env.adminCookie, "http://example.test", "application/json", findingBody)
	if recorder.Code != http.StatusOK {
		t.Fatalf("finding create status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var createdFinding struct {
		Item discovery.EvidenceFinding `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &createdFinding); !envelope.OK || createdFinding.Item.Anchor.Selector != "main > section.hero" {
		t.Fatalf("finding create = %#v", createdFinding.Item)
	}
	recorder = serveEvidenceRoute(t, env, http.MethodGet, "demo", "reference", captureID, "findings", env.adminCookie, "", "", nil)
	var listedFindings struct {
		Items []discovery.EvidenceFinding `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &listedFindings); !envelope.OK || len(listedFindings.Items) != 1 {
		t.Fatalf("finding list = %#v", listedFindings.Items)
	}

	edgeBody, _ := json.Marshal(map[string]any{
		"from_location": "https://example.com/", "to_location": "https://example.com/about",
		"relation": "link", "status": "skipped", "skip_reason": "max-pages", "depth": 2,
	})
	recorder = serveEvidenceRoute(t, env, http.MethodPost, "demo", "reference", "", "edges", env.adminCookie, "http://example.test", "application/json", edgeBody)
	if recorder.Code != http.StatusOK {
		t.Fatalf("edge create status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = serveEvidenceRoute(t, env, http.MethodGet, "demo", "reference", "", "edges", env.adminCookie, "", "", nil)
	var listedEdges struct {
		Items []discovery.CrawlEdge `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &listedEdges); !envelope.OK || len(listedEdges.Items) != 1 || listedEdges.Items[0].SkipReason != "max-pages" {
		t.Fatalf("edge list = %#v", listedEdges.Items)
	}

	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d}
	assetBody, assetContentType := multipartEvidenceBody(t, map[string]string{
		"location": "https://example.com/static/hero.png", "asset_kind": "image",
		"extractor_version": "capture/http@1", "rights_state": "cleared",
	}, "hero.png", png)
	recorder = serveEvidenceRoute(t, env, http.MethodPost, "demo", "reference", captureID, "assets", env.adminCookie, "http://example.test", assetContentType, assetBody)
	if recorder.Code != http.StatusOK {
		t.Fatalf("asset create status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var createdAsset struct {
		Item discovery.SourceAsset `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &createdAsset); !envelope.OK || createdAsset.Item.MIME != "image/png" || createdAsset.Item.AssetKind != "image" {
		t.Fatalf("asset create = %#v", createdAsset.Item)
	}
	recorder = serveEvidenceRoute(t, env, http.MethodGet, "demo", "reference", captureID, "assets", env.adminCookie, "", "", nil)
	var listedAssets struct {
		Items []discovery.SourceAsset `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &listedAssets); !envelope.OK || len(listedAssets.Items) != 1 {
		t.Fatalf("asset list = %#v", listedAssets.Items)
	}

	recorder = serveEvidenceRoute(t, env, http.MethodDelete, "demo", "reference", captureID, "", env.adminCookie, "http://example.test", "", nil)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("delete referenced capture status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	legalBody, legalContentType := multipartEvidenceBody(t, map[string]string{
		"location": "https://example.com/legal", "extractor_version": "capture/http@1", "legal_hold": "true",
	}, "legal.html", []byte("legal evidence"))
	recorder = serveEvidenceRoute(t, env, http.MethodPost, "demo", "reference", "", "", env.adminCookie, "http://example.test", legalContentType, legalBody)
	if recorder.Code != http.StatusOK {
		t.Fatalf("legal capture status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if envelope := decodeEnvelope(t, recorder, &created); !envelope.OK {
		t.Fatal("decode legal capture failed")
	}
	legalID := created.Item.ID
	recorder = serveEvidenceRoute(t, env, http.MethodDelete, "demo", "reference", legalID, "", env.adminCookie, "http://example.test", "", nil)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("delete legal hold status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	deleteBody, deleteContentType := multipartEvidenceBody(t, map[string]string{
		"location": "https://example.com/delete-me", "extractor_version": "capture/http@1",
	}, "delete.html", []byte("temporary capture"))
	recorder = serveEvidenceRoute(t, env, http.MethodPost, "demo", "reference", "", "", env.adminCookie, "http://example.test", deleteContentType, deleteBody)
	if recorder.Code != http.StatusOK {
		t.Fatalf("temporary capture status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if envelope := decodeEnvelope(t, recorder, &created); !envelope.OK {
		t.Fatal("decode temporary capture failed")
	}
	temporaryID := created.Item.ID
	recorder = serveEvidenceRoute(t, env, http.MethodDelete, "demo", "reference", temporaryID, "", env.adminCookie, "http://example.test", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("delete temporary capture status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = serveEvidenceRoute(t, env, http.MethodGet, "demo", "reference", temporaryID, "", env.adminCookie, "", "", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("deleted capture get status=%d", recorder.Code)
	}

	smallSource := map[string]any{
		"source_key": "small", "source_type": "website", "uri": "https://small.example/",
		"limits": map[string]any{"max_page_bytes": 4, "max_asset_bytes": 4, "max_total_bytes": 64},
	}
	if recorder := serveDiscoveryRoute(t, env, http.MethodPost, "demo", "", env.adminCookie, "http://example.test", smallSource); recorder.Code != http.StatusOK {
		t.Fatalf("create small source status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	largeBody, largeContentType := multipartEvidenceBody(t, map[string]string{
		"location": "https://small.example/large", "extractor_version": "capture/http@1",
	}, "large.txt", []byte("too many bytes"))
	recorder = serveEvidenceRoute(t, env, http.MethodPost, "demo", "small", "", "", env.adminCookie, "http://example.test", largeContentType, largeBody)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized capture status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	prohibitedBody, prohibitedContentType := multipartEvidenceBody(t, map[string]string{
		"location": "https://example.com/prohibited", "extractor_version": "capture/http@1", "rights_state": "prohibited",
	}, "prohibited.html", []byte("forbidden"))
	recorder = serveEvidenceRoute(t, env, http.MethodPost, "demo", "reference", "", "", env.adminCookie, "http://example.test", prohibitedContentType, prohibitedBody)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("prohibited capture status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	audits, err := env.sys.ListAudit(t.Context(), 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[string]bool{
		"sitecreator.evidence.capture.create": false,
		"sitecreator.evidence.asset.create":   false,
		"sitecreator.evidence.finding.create": false,
		"sitecreator.evidence.edge.create":    false,
		"sitecreator.evidence.capture.delete": false,
	}
	for _, item := range audits {
		if _, ok := wanted[item.Action]; ok {
			wanted[item.Action] = true
		}
	}
	for action, found := range wanted {
		if !found {
			t.Errorf("audit action %q was not persisted", action)
		}
	}
}
