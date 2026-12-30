package factory

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/content"
)

func makeContentPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 90, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func serveContentRoute(t *testing.T, env *runtimeHTTPEnvironment, method, project, pathAndQuery, assetID, cookie, origin string, body any) *httptest.ResponseRecorder {
	t.Helper()
	target := "/api/sitecreator/projects/" + project + pathAndQuery
	patternPath := "/api/sitecreator/projects/{project}" + pathAndQuery
	if index := strings.Index(patternPath, "?"); index >= 0 {
		patternPath = patternPath[:index]
	}
	patternPath = regexp.MustCompile(`/content/assets/[^/]+`).ReplaceAllString(patternPath, "/content/assets/{assetID}")
	pattern := method + " " + patternPath
	handler := env.registrar.routes[pattern]
	if handler == nil {
		t.Fatalf("route %q not registered", pattern)
	}
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := runtimeRequest(method, "http://example.test"+target, cookie, origin, encoded)
	request.SetPathValue("project", project)
	if assetID == "" {
		if matched := regexp.MustCompile(`/content/assets/([^/?]+)`).FindStringSubmatch(pathAndQuery); len(matched) == 2 {
			assetID = matched[1]
		}
	}
	if assetID != "" {
		request.SetPathValue("assetID", assetID)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func newContentHTTPEnvironment(t *testing.T) *runtimeHTTPEnvironment {
	t.Helper()
	return newRuntimeHTTPEnvironment(t, &runtimeTestExecutor{spec: agent.ExecutorSpec{
		Key: "provider.content", Version: "1", Description: "content HTTP test executor",
		Capabilities: []string{"text"}, MaxConcurrentRuns: 1,
		DefaultTimeoutMillis: 10000, MaxTimeoutMillis: 60000,
	}})
}

func TestContentHTTPAuthScopeAndCSRF(t *testing.T) {
	env := newContentHTTPEnvironment(t)
	query := "?experience=site"

	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/types"+query, "", "", "", nil); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", recorder.Code)
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/types"+query, "", env.viewerCookie, "", nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d, want 403", recorder.Code)
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "other", "/content/types"+query, "", env.adminCookie, "", nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("cross-project status = %d, want 404", recorder.Code)
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/types", "", env.adminCookie, "", nil); recorder.Code != http.StatusBadRequest {
		t.Fatalf("missing experience status = %d, want 400", recorder.Code)
	}
	body := map[string]any{"key": "article", "version": "1.0.0", "pack": "editorial", "lifecycle": "active", "schema": map[string]any{"type": "object"}}
	if recorder := serveContentRoute(t, env, http.MethodPost, "demo", "/content/types"+query, "", env.adminCookie, "", body); recorder.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d, want 403", recorder.Code)
	}
	recorder := serveContentRoute(t, env, http.MethodPost, "demo", "/content/types"+query, "", env.adminCookie, "http://example.test", body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("register type status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestContentHTTPEntryWorkflowLocalizationLifecycle(t *testing.T) {
	env := newContentHTTPEnvironment(t)
	origin := "http://example.test"
	query := "?experience=site"
	post := func(path string, payload any) *httptest.ResponseRecorder {
		return serveContentRoute(t, env, http.MethodPost, "demo", path+query, "", env.adminCookie, origin, payload)
	}

	schema := map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema", "type": "object",
		"properties": map[string]any{"name": map[string]any{"type": "string"}}, "required": []string{"name"},
		"additionalProperties": false,
	}
	if recorder := post("/content/types", map[string]any{
		"key": "fabric", "version": "1.0.0", "pack": "textile", "lifecycle": "active", "schema": schema,
	}); recorder.Code != http.StatusOK {
		t.Fatalf("register type status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/types"+query, "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("list types status = %d", recorder.Code)
	}

	createBody := map[string]any{"key": "fabric-a", "content_type": "fabric", "content_type_version": "1.0.0", "payload": map[string]any{"name": "Cotton"}}
	if recorder := post("/content/entries", createBody); recorder.Code != http.StatusOK {
		t.Fatalf("create entry status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/entries", createBody); recorder.Code != http.StatusConflict {
		t.Fatalf("duplicate entry status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/entries", map[string]any{"key": "fabric-b", "content_type": "fabric", "content_type_version": "1.0.0", "payload": map[string]any{"name": "Linen"}}); recorder.Code != http.StatusOK {
		t.Fatalf("create second entry status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/entries", map[string]any{"key": "fabric-bad", "content_type": "fabric", "content_type_version": "1.0.0", "payload": map[string]any{"name": 1}}); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid payload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/entry"+query+"&key=fabric-a", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("get entry status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/entry"+query+"&key=missing", "", env.adminCookie, "", nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("missing entry status = %d, want 404", recorder.Code)
	}

	draftBody := map[string]any{"key": "fabric-a", "expected_revision": 1, "payload": map[string]any{"name": "Cotton Poplin"}, "note": "修订"}
	if recorder := serveContentRoute(t, env, http.MethodPut, "demo", "/content/entry/draft"+query, "", env.adminCookie, origin, draftBody); recorder.Code != http.StatusOK {
		t.Fatalf("update draft status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodPut, "demo", "/content/entry/draft"+query, "", env.adminCookie, origin, draftBody); recorder.Code != http.StatusConflict {
		t.Fatalf("stale draft status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/entry/revisions"+query+"&key=fabric-a", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("revisions status = %d", recorder.Code)
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/entry/revision"+query+"&key=fabric-a&number=2", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("revision status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/entry/diff"+query+"&key=fabric-a&from=1&to=2", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("diff status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/entry/restore", map[string]any{"key": "fabric-a", "number": 1}); recorder.Code != http.StatusOK {
		t.Fatalf("restore status = %d body=%s", recorder.Code, recorder.Body.String())
	}

	if recorder := post("/content/entry/transition", map[string]any{"key": "fabric-a", "to": "published", "role": "publisher"}); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("illegal transition status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/entry/transition", map[string]any{"key": "fabric-a", "to": "in_review", "role": "author"}); recorder.Code != http.StatusOK {
		t.Fatalf("submit review status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/entry/transition", map[string]any{"key": "fabric-a", "to": "approved", "role": "reviewer"}); recorder.Code != http.StatusOK {
		t.Fatalf("approve status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	due := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	if recorder := post("/content/entry/schedule", map[string]any{"key": "fabric-a", "role": "publisher", "scheduled_for": due.Format(time.RFC3339)}); recorder.Code != http.StatusOK {
		t.Fatalf("schedule status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/scheduled/publish", map[string]any{"now": time.Now().UTC().Format(time.RFC3339)}); recorder.Code != http.StatusOK {
		t.Fatalf("publish early status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder := post("/content/scheduled/publish", map[string]any{"now": due.Add(time.Minute).Format(time.RFC3339)})
	if recorder.Code != http.StatusOK {
		t.Fatalf("publish due status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var published struct {
		Items []content.TransitionRecord `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &published); !envelope.OK || len(published.Items) != 1 || published.Items[0].To != content.StatePublished {
		t.Fatalf("published = %#v", published.Items)
	}
	recorder = serveContentRoute(t, env, http.MethodGet, "demo", "/content/entry/history"+query+"&key=fabric-a", "", env.adminCookie, "", nil)
	var history struct {
		Items []content.TransitionRecord `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &history); !envelope.OK || len(history.Items) != 4 {
		t.Fatalf("history = %#v", history.Items)
	}

	if recorder := post("/content/relations", map[string]any{"from_key": "fabric-a", "to_key": "fabric-b", "type": "related"}); recorder.Code != http.StatusOK {
		t.Fatalf("add relation status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/relations"+query+"&key=fabric-a", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("list relations status = %d", recorder.Code)
	}
	if recorder := serveContentRoute(t, env, http.MethodDelete, "demo", "/content/relations"+query+"&from=fabric-a&to=fabric-b&type=related", "", env.adminCookie, origin, nil); recorder.Code != http.StatusOK {
		t.Fatalf("remove relation status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/terms", map[string]any{"key": "cotton", "label": "Cotton"}); recorder.Code != http.StatusOK {
		t.Fatalf("create term status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/entry/terms", map[string]any{"key": "fabric-a", "term_key": "cotton"}); recorder.Code != http.StatusOK {
		t.Fatalf("bind term status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/terms"+query, "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("list terms status = %d", recorder.Code)
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/entry/terms"+query+"&key=fabric-a", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("entry terms status = %d", recorder.Code)
	}

	if recorder := post("/content/locales/variant", map[string]any{
		"key": "fabric-a", "locale": "zh-CN", "source_locale": "en", "revision": 1,
		"payload": map[string]any{"name": "棉"}, "fallback_locale": "en",
	}); recorder.Code != http.StatusOK {
		t.Fatalf("set variant status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/locales/approve", map[string]any{"key": "fabric-a", "locale": "zh-CN"}); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("approve unreviewed status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/locales/review", map[string]any{"key": "fabric-a", "locale": "zh-CN"}); recorder.Code != http.StatusOK {
		t.Fatalf("review variant status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := post("/content/locales/approve", map[string]any{"key": "fabric-a", "locale": "zh-CN"}); recorder.Code != http.StatusOK {
		t.Fatalf("approve variant status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = serveContentRoute(t, env, http.MethodGet, "demo", "/content/locales/resolve"+query+"&key=fabric-a&locale=ja", "", env.adminCookie, "", nil)
	var resolved struct {
		Item content.ResolvedLocale `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &resolved); !envelope.OK || !resolved.Item.FallbackUsed || resolved.Item.EffectiveStatus != content.TranslationFallback {
		t.Fatalf("resolved fallback = %#v", resolved.Item)
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/locales"+query+"&key=fabric-a", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("list variants status = %d", recorder.Code)
	}

	audits, err := env.sys.ListAudit(context.Background(), 100, 0)
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	found := false
	for _, item := range audits {
		if item.Action == "sitecreator.content.entry.create" && item.TargetType == "content_entry" && item.TargetID == "fabric-a" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("content entry create audit not persisted")
	}
}

func TestContentHTTPAssetLifecycle(t *testing.T) {
	env := newContentHTTPEnvironment(t)
	origin := "http://example.test"
	query := "?experience=site"
	imageBytes := makeContentPNG(t, 640, 480)

	recorder := serveContentRoute(t, env, http.MethodPost, "demo", "/content/assets"+query, "", env.adminCookie, origin, map[string]any{
		"file_name": "photo.png", "media_type": "image/png",
		"data_base64": base64.StdEncoding.EncodeToString(imageBytes), "source": "capture:demo",
		"rights": map[string]any{"status": "unknown"},
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var uploaded struct {
		Item content.Asset `json:"item"`
	}
	if envelope := decodeEnvelope(t, recorder, &uploaded); !envelope.OK || uploaded.Item.ID == "" {
		t.Fatalf("upload envelope = %#v", uploaded.Item)
	}
	assetID := uploaded.Item.ID

	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/assets/"+assetID, "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("get asset status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/assets/"+assetID+"/content?use=preview", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK || !bytes.Equal(recorder.Body.Bytes(), imageBytes) {
		t.Fatalf("preview content status = %d, equal=%t", recorder.Code, bytes.Equal(recorder.Body.Bytes(), imageBytes))
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/assets/"+assetID+"/content?use=production", "", env.adminCookie, "", nil); recorder.Code != http.StatusForbidden {
		t.Fatalf("production before rights status = %d, want 403", recorder.Code)
	}
	if recorder := serveContentRoute(t, env, http.MethodPut, "demo", "/content/assets/"+assetID+"/rights", "", env.adminCookie, origin, map[string]any{
		"rights": map[string]any{"license": "owned", "allowed_uses": []string{"production"}, "status": "cleared"},
	}); recorder.Code != http.StatusOK {
		t.Fatalf("set rights status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/assets/"+assetID+"/content?use=production", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("production after rights status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodPost, "demo", "/content/assets/"+assetID+"/references", "", env.adminCookie, origin, map[string]any{"reference": "product/linen-01"}); recorder.Code != http.StatusOK {
		t.Fatalf("add reference status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	recorder = serveContentRoute(t, env, http.MethodGet, "demo", "/content/assets/"+assetID+"/references", "", env.adminCookie, "", nil)
	var refs struct {
		Items []string `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &refs); !envelope.OK || len(refs.Items) != 1 || refs.Items[0] != "product/linen-01" {
		t.Fatalf("references = %#v", refs.Items)
	}
	if recorder := serveContentRoute(t, env, http.MethodDelete, "demo", "/content/assets/"+assetID, "", env.adminCookie, origin, nil); recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("delete referenced status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodDelete, "demo", "/content/assets/"+assetID+"/references?reference=product/linen-01", "", env.adminCookie, origin, nil); recorder.Code != http.StatusOK {
		t.Fatalf("remove reference status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodPost, "demo", "/content/assets/"+assetID+"/renditions", "", env.adminCookie, origin, map[string]any{"kind": "thumbnail"}); recorder.Code != http.StatusOK {
		t.Fatalf("create rendition status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/assets/"+assetID+"/renditions", "", env.adminCookie, "", nil); recorder.Code != http.StatusOK {
		t.Fatalf("list renditions status = %d", recorder.Code)
	}
	recorder = serveContentRoute(t, env, http.MethodGet, "demo", "/content/assets/"+assetID+"/audit", "", env.adminCookie, "", nil)
	var audit struct {
		Items []content.AssetAuditEvent `json:"items"`
	}
	if envelope := decodeEnvelope(t, recorder, &audit); !envelope.OK || len(audit.Items) < 2 {
		t.Fatalf("audit items = %#v", audit.Items)
	}
	if recorder := serveContentRoute(t, env, http.MethodDelete, "demo", "/content/assets/"+assetID+"?force=true", "", env.adminCookie, origin, nil); recorder.Code != http.StatusOK {
		t.Fatalf("delete asset status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := serveContentRoute(t, env, http.MethodGet, "demo", "/content/assets/"+assetID+"/content?use=preview", "", env.adminCookie, "", nil); recorder.Code != http.StatusNotFound {
		t.Fatalf("deleted asset content status = %d, want 404", recorder.Code)
	}
}
