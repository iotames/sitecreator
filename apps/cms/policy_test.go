package cms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iotames/sitecreator/lib/rendering"
)

func enableReleaseApprovalForTest(m *Module) {
	enabled := true
	m.releaseApproval = &enabled
}

func enableLocalesForTest(m *Module, codes ...string) {
	raw := strings.Join(codes, ",")
	m.enabledLocales = &raw
}

type policyTestEnv struct {
	module    *Module
	registrar *testRegistrar
	public    *publicSiteHandler
	cookie    string
}

func newPolicyTestEnv(t *testing.T) *policyTestEnv {
	t.Helper()
	ctx := context.Background()
	database := newTestDatabase(t)
	cookie := newPreviewAdminCookie(t, database)
	siteDir := writeMirrorSiteFixture(t)
	listen := "127.0.0.1:0"
	project := "example"
	m, err := New(database, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.siteDir = &siteDir
	m.siteKey = &project
	m.siteListen = &listen
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	registrar := &testRegistrar{routes: map[string]http.Handler{}}
	if err := m.Register(registrar); err != nil {
		t.Fatal(err)
	}
	return &policyTestEnv{module: m, registrar: registrar, public: &publicSiteHandler{module: m}, cookie: cookie}
}

func (env *policyTestEnv) render(path string) (int, string) {
	recorder := httptest.NewRecorder()
	env.public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://example.test"+path, nil))
	return recorder.Code, recorder.Body.String()
}

func TestParseAllowedLocalesFallsBackToEnglish(t *testing.T) {
	cases := []struct {
		raw  string
		want []string
	}{
		{"", []string{"en-US"}},
		{"   ", []string{"en-US"}},
		{"zh-CN", []string{"zh-CN"}},
		{"zh", []string{"zh-CN"}},
		{"en-US, zh-CN, en-US", []string{"en-US", "zh-CN"}},
		{"fr-FR; en", []string{"en-US"}},
	}
	for _, item := range cases {
		got := parseAllowedLocales(item.raw)
		if strings.Join(got, ",") != strings.Join(item.want, ",") {
			t.Fatalf("parseAllowedLocales(%q) = %v, want %v", item.raw, got, item.want)
		}
	}
}

func TestApplyLocalePolicyClampsToEnglishAndKeepsTranslations(t *testing.T) {
	enabledLocales := "en-US"
	releaseApproval := false
	m := &Module{enabledLocales: &enabledLocales, releaseApproval: &releaseApproval}
	site := rendering.SiteContent{
		DefaultLocale: rendering.LocaleChinese,
		Language:      rendering.LocaleChinese,
		Locales:       rendering.DefaultLocaleConfigs(),
		Translations:  map[string]rendering.SiteLocalization{rendering.LocaleChinese: {Name: "示例站点"}},
	}
	got := m.applyLocalePolicy(site)
	if got.DefaultLocale != rendering.LocaleEnglish || got.Language != rendering.LocaleEnglish {
		t.Fatalf("default locale = %q language = %q, want en-US", got.DefaultLocale, got.Language)
	}
	for _, locale := range got.Locales {
		if locale.Code == rendering.LocaleChinese && locale.Enabled {
			t.Fatalf("zh-CN must be disabled by default policy: %#v", got.Locales)
		}
		if locale.Code == rendering.LocaleEnglish && !locale.Enabled {
			t.Fatalf("en-US must stay enabled: %#v", got.Locales)
		}
	}
	if got.Translations[rendering.LocaleChinese].Name != "示例站点" {
		t.Fatalf("translation payload must be preserved for future multi-language: %#v", got.Translations)
	}
}

func TestCMSDefaultSingleLocaleAndInstantSave(t *testing.T) {
	env := newPolicyTestEnv(t)

	if code, body := env.render("/"); code != http.StatusOK || !strings.Contains(body, "Original Hero") {
		t.Fatalf("default public render status=%d body=%s", code, body)
	} else if strings.Contains(body, "site-locale-switcher") {
		t.Fatalf("单语言站点不应渲染语言切换器：%s", body)
	}
	if code, _ := env.render("/zh"); code != http.StatusNotFound {
		t.Fatalf("/zh status=%d, want 404 under default en-US policy", code)
	}

	recorder := httptest.NewRecorder()
	env.registrar.routes["GET /api/sitecreator/cms/site"].ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/site?project=example", env.cookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("get site status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	siteData := decodeData(t, recorder)
	if siteData["release_approval_enabled"] != false {
		t.Fatalf("release_approval_enabled=%#v, want false by default", siteData["release_approval_enabled"])
	}
	enabledLocales, _ := siteData["enabled_locales"].([]any)
	if len(enabledLocales) != 1 || enabledLocales[0] != rendering.LocaleEnglish {
		t.Fatalf("enabled_locales=%#v, want [en-US]", siteData["enabled_locales"])
	}

	recorder = httptest.NewRecorder()
	env.registrar.routes["POST /api/sitecreator/cms/releases"].ServeHTTP(recorder, newRequest(http.MethodPost,
		"http://example.test/api/sitecreator/cms/releases?project=example", env.cookie, "http://example.test", nil))
	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), "SITECREATOR_CMS_RELEASE_APPROVAL_DISABLED") {
		t.Fatalf("create release status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	env.registrar.routes["GET /api/sitecreator/cms/page"].ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/page?project=example&route=%2F", env.cookie, "", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("get page status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var pageResponse struct {
		Data struct {
			Version  int64                 `json:"version"`
			Document rendering.PageContent `json:"document"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &pageResponse); err != nil {
		t.Fatal(err)
	}
	document := pageResponse.Data.Document
	document.Mirror.TextBlocks[0].Value = "Instant Hero"
	payload, err := json.Marshal(map[string]any{"base_version": pageResponse.Data.Version, "document": document})
	if err != nil {
		t.Fatal(err)
	}
	recorder = httptest.NewRecorder()
	env.registrar.routes["PUT /api/sitecreator/cms/page"].ServeHTTP(recorder, newRequest(http.MethodPut,
		"http://example.test/api/sitecreator/cms/page?project=example&route=%2F", env.cookie, "http://example.test", payload))
	if recorder.Code != http.StatusOK {
		t.Fatalf("update page status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if code, body := env.render("/"); code != http.StatusOK || !strings.Contains(body, "Instant Hero") {
		t.Fatalf("保存后公开站点未即时生效：status=%d body=%s", code, body)
	}

	recorder = httptest.NewRecorder()
	env.registrar.routes["GET /api/sitecreator/cms/site"].ServeHTTP(recorder, newRequest(http.MethodGet,
		"http://example.test/api/sitecreator/cms/site?project=example", env.cookie, "", nil))
	siteData = decodeData(t, recorder)
	siteDocument, ok := siteData["document"].(map[string]any)
	if !ok {
		t.Fatalf("site document missing: %#v", siteData)
	}
	siteDocument["default_locale"] = rendering.LocaleChinese
	payload, err = json.Marshal(map[string]any{"base_version": siteData["version"], "document": siteDocument})
	if err != nil {
		t.Fatal(err)
	}
	recorder = httptest.NewRecorder()
	env.registrar.routes["PUT /api/sitecreator/cms/site"].ServeHTTP(recorder, newRequest(http.MethodPut,
		"http://example.test/api/sitecreator/cms/site?project=example", env.cookie, "http://example.test", payload))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("out-of-policy default_locale status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
