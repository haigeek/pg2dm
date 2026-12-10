package webui

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const sampleIndex = `<!doctype html><html><head><meta charset="utf-8"><script type="module" src="./assets/app.js"></script></head><body><div id="app"></div></body></html>`

type recordingHandler struct {
	next      http.Handler
	lastPath  string
	lastQuery string
}

func (recorder *recordingHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	recorder.lastPath = request.URL.Path
	recorder.lastQuery = request.URL.RawQuery
	recorder.next.ServeHTTP(writer, request)
}

// testAPI 模拟真实 API 的路径与方法处理，用于验证 API 不会被吞成 HTML。
func testAPI(recorder *recordingHandler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/tasks", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"tasks":[]}`)
	})
	mux.HandleFunc("POST /api/tasks", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(writer, `{"id":"task-1"}`)
	})
	recorder.next = mux
	return recorder
}

func testAssets(index string) fstest.MapFS {
	return fstest.MapFS{
		"index.html":     &fstest.MapFile{Data: []byte(index)},
		"assets/app.js":  &fstest.MapFile{Data: []byte("console.log('ok')")},
		"assets/app.css": &fstest.MapFile{Data: []byte("body{margin:0}")},
	}
}

func performRequest(handler http.Handler, method string, target string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(method, target, nil))
	return recorder
}

func assertStatus(t *testing.T, recorder *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if recorder.Code != expected {
		t.Fatalf("状态码 = %d，期望 %d；响应体: %s", recorder.Code, expected, recorder.Body.String())
	}
}

func assertContains(t *testing.T, content string, expected string) {
	t.Helper()
	if !strings.Contains(content, expected) {
		t.Fatalf("响应缺少 %q；响应体: %s", expected, content)
	}
}

func assertNotContains(t *testing.T, content string, unexpected string) {
	t.Helper()
	if strings.Contains(content, unexpected) {
		t.Fatalf("响应不应包含 %q；响应体: %s", unexpected, content)
	}
}

func TestRootServesInjectedIndex(t *testing.T) {
	handler := newHandler(testAPI(&recordingHandler{}), "", testAssets(sampleIndex))
	response := performRequest(handler, http.MethodGet, "/")
	assertStatus(t, response, http.StatusOK)

	body := response.Body.String()
	assertContains(t, body, `<base href="/">`)
	assertContains(t, body, `<script>window.__PG2DM_CONFIG__={"basePath":"/"};</script>`)

	basePosition := strings.Index(body, `<base href="/">`)
	configPosition := strings.Index(body, `window.__PG2DM_CONFIG__`)
	modulePosition := strings.Index(body, `<script type="module"`)
	if basePosition < 0 || configPosition < 0 || modulePosition < 0 {
		t.Fatalf("注入内容或入口脚本缺失: %s", body)
	}
	if basePosition >= modulePosition || configPosition >= modulePosition {
		t.Fatalf("运行时配置必须在入口脚本之前，响应体: %s", body)
	}
}

func TestPrefixRedirectPreservesQuery(t *testing.T) {
	handler := newHandler(testAPI(&recordingHandler{}), "/pg2dm", testAssets(sampleIndex))
	response := performRequest(handler, http.MethodGet, "/pg2dm?a=1&b=%2F")
	assertStatus(t, response, http.StatusPermanentRedirect)
	if location := response.Header().Get("Location"); location != "/pg2dm/?a=1&b=%2F" {
		t.Fatalf("Location = %q", location)
	}
}

func TestPrefixRoutesAndBoundary(t *testing.T) {
	recorder := &recordingHandler{}
	handler := newHandler(testAPI(recorder), "/pg2dm", testAssets(sampleIndex))

	response := performRequest(handler, http.MethodGet, "/pg2dm/")
	assertStatus(t, response, http.StatusOK)
	assertContains(t, response.Body.String(), `<base href="/pg2dm/">`)
	assertContains(t, response.Body.String(), `<script>window.__PG2DM_CONFIG__={"basePath":"/pg2dm"};</script>`)

	deepLink := performRequest(handler, http.MethodGet, "/pg2dm/tasks/detail-1")
	assertStatus(t, deepLink, http.StatusOK)
	assertContains(t, deepLink.Body.String(), `<base href="/pg2dm/">`)

	boundary := performRequest(handler, http.MethodGet, "/pg2dm-other")
	assertStatus(t, boundary, http.StatusNotFound)

	rootOutsidePrefix := performRequest(handler, http.MethodGet, "/")
	assertStatus(t, rootOutsidePrefix, http.StatusNotFound)

	unprefixedAPI := performRequest(handler, http.MethodGet, "/api/tasks")
	assertStatus(t, unprefixedAPI, http.StatusNotFound)
}

func TestMultiLevelPrefix(t *testing.T) {
	handler := newHandler(testAPI(&recordingHandler{}), "/team/pg2dm", testAssets(sampleIndex))

	redirect := performRequest(handler, http.MethodGet, "/team/pg2dm")
	assertStatus(t, redirect, http.StatusPermanentRedirect)
	if location := redirect.Header().Get("Location"); location != "/team/pg2dm/" {
		t.Fatalf("Location = %q", location)
	}

	page := performRequest(handler, http.MethodGet, "/team/pg2dm/tasks")
	assertStatus(t, page, http.StatusOK)
	assertContains(t, page.Body.String(), `<base href="/team/pg2dm/">`)
	assertContains(t, page.Body.String(), `{"basePath":"/team/pg2dm"}`)

	other := performRequest(handler, http.MethodGet, "/team/pg2dm-other")
	assertStatus(t, other, http.StatusNotFound)
}

func TestNormalizeBasePath(t *testing.T) {
	valid := map[string]string{
		"":        "",
		"/":       "",
		"/pg2dm":  "/pg2dm",
		"/pg2dm/": "/pg2dm",
		"/a/b/":   "/a/b",
		" /a&b ":  "/a&b",
		"/带中文前缀":  "/带中文前缀",
	}
	for input, expected := range valid {
		actual, err := normalizeBasePath(input)
		if err != nil {
			t.Fatalf("normalizeBasePath(%q) 返回错误: %v", input, err)
		}
		if actual != expected {
			t.Fatalf("normalizeBasePath(%q) = %q，期望 %q", input, actual, expected)
		}
	}

	invalid := []string{
		"pg2dm",
		"//",
		"/pg2dm//x",
		"/pg2dm/./x",
		"/pg2dm/../x",
		"/pg2dm?x=1",
		"/pg2dm#frag",
		"/pg2dm%20x",
		`/pg2dm\x`,
		"/pg2dm x",
		"/pg2dm\tx",
		`/pg2dm/<x>`,
		`/pg2dm/'x'`,
		`/pg2dm/"x"`,
	}
	for _, input := range invalid {
		if _, err := normalizeBasePath(input); err == nil {
			t.Fatalf("normalizeBasePath(%q) 应返回错误", input)
		}
	}

	if _, err := New(nil, ""); err == nil {
		t.Fatal("New(nil, ...) 应返回错误")
	}
	if _, err := New(http.NotFoundHandler(), "/bad//base"); err == nil {
		t.Fatal("New 应拒绝非法前缀")
	}
	if _, err := New(http.NotFoundHandler(), "/pg2dm/"); err != nil {
		t.Fatalf("New 应接受尾部斜杠: %v", err)
	}
}

func TestStaticAssetsAndSPAFallback(t *testing.T) {
	handler := newHandler(testAPI(&recordingHandler{}), "/pg2dm", testAssets(sampleIndex))

	asset := performRequest(handler, http.MethodGet, "/pg2dm/assets/app.js")
	assertStatus(t, asset, http.StatusOK)
	assertContains(t, asset.Body.String(), "console.log('ok')")

	headAsset := performRequest(handler, http.MethodHead, "/pg2dm/assets/app.js")
	assertStatus(t, headAsset, http.StatusOK)
	if headAsset.Body.Len() != 0 {
		t.Fatalf("HEAD 不应返回响应体: %q", headAsset.Body.String())
	}

	indexHead := performRequest(handler, http.MethodHead, "/pg2dm/")
	assertStatus(t, indexHead, http.StatusOK)
	if indexHead.Body.Len() != 0 {
		t.Fatalf("首页 HEAD 不应返回响应体")
	}

	for _, target := range []string{
		"/pg2dm/assets",
		"/pg2dm/assets/",
		"/pg2dm/assets/missing.js",
		"/pg2dm/unknown.txt",
		"/pg2dm/config/datasources.json",
		"/pg2dm/internal/webui/assets/index.html",
	} {
		response := performRequest(handler, http.MethodGet, target)
		assertStatus(t, response, http.StatusNotFound)
	}

	spaRoute := performRequest(handler, http.MethodGet, "/pg2dm/unknown-route")
	assertStatus(t, spaRoute, http.StatusOK)
	assertContains(t, spaRoute.Body.String(), `<base href="/pg2dm/">`)

	staticPost := performRequest(handler, http.MethodPost, "/pg2dm/tasks")
	assertStatus(t, staticPost, http.StatusMethodNotAllowed)
	if allow := staticPost.Header().Get("Allow"); !strings.Contains(allow, "GET") {
		t.Fatalf("Allow = %q", allow)
	}
}

func TestAPIRequestsAreStrippedAndNeverHTML(t *testing.T) {
	recorder := &recordingHandler{}
	handler := newHandler(testAPI(recorder), "/pg2dm", testAssets(sampleIndex))

	list := performRequest(handler, http.MethodGet, "/pg2dm/api/tasks?kind=pg")
	assertStatus(t, list, http.StatusOK)
	assertContains(t, list.Body.String(), `{"tasks":[]}`)
	if recorder.lastPath != "/api/tasks" || recorder.lastQuery != "kind=pg" {
		t.Fatalf("API 收到 path=%q query=%q", recorder.lastPath, recorder.lastQuery)
	}

	create := performRequest(handler, http.MethodPost, "/pg2dm/api/tasks")
	assertStatus(t, create, http.StatusCreated)
	if recorder.lastPath != "/api/tasks" {
		t.Fatalf("API 收到 path=%q", recorder.lastPath)
	}

	unknown := performRequest(handler, http.MethodGet, "/pg2dm/api/does-not-exist")
	assertStatus(t, unknown, http.StatusNotFound)
	assertNotContains(t, unknown.Body.String(), "<html")
	assertNotContains(t, unknown.Body.String(), "__PG2DM_CONFIG__")

	wrongMethod := performRequest(handler, http.MethodDelete, "/pg2dm/api/tasks")
	assertStatus(t, wrongMethod, http.StatusMethodNotAllowed)
	assertNotContains(t, wrongMethod.Body.String(), "<html")
	if allow := wrongMethod.Header().Get("Allow"); !strings.Contains(allow, "GET") {
		t.Fatalf("Allow = %q", allow)
	}
}

func TestMissingBundleKeepsAPIAvailable(t *testing.T) {
	assets := fstest.MapFS{
		".gitkeep": &fstest.MapFile{Data: []byte{}},
	}
	handler := newHandler(testAPI(&recordingHandler{}), "/pg2dm", assets)

	page := performRequest(handler, http.MethodGet, "/pg2dm/")
	assertStatus(t, page, http.StatusServiceUnavailable)
	assertContains(t, page.Body.String(), "make build")

	api := performRequest(handler, http.MethodGet, "/pg2dm/api/tasks")
	assertStatus(t, api, http.StatusOK)

	asset := performRequest(handler, http.MethodGet, "/pg2dm/assets/app.js")
	assertStatus(t, asset, http.StatusNotFound)
}

func TestInjectionEscapesBasePath(t *testing.T) {
	content, err := injectRuntimeConfig([]byte(`<html><head></head><body></body></html>`), "/a&b")
	if err != nil {
		t.Fatalf("injectRuntimeConfig 返回错误: %v", err)
	}
	body := string(content)
	assertContains(t, body, `<base href="/a&amp;b/">`)
	assertContains(t, body, `\u0026`)
	assertNotContains(t, body, `basePath":"/a&b"`)

	if _, err := injectRuntimeConfig([]byte(`<html><body></body></html>`), ""); err == nil {
		t.Fatal("缺少 head 时应返回错误")
	}
}

func TestHandlerPreservesRequestContext(t *testing.T) {
	type contextKey string
	const key contextKey = "trace"

	var received any
	api := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		received = request.Context().Value(key)
		writer.WriteHeader(http.StatusNoContent)
	})
	handler := newHandler(api, "/pg2dm", testAssets(sampleIndex))

	request := httptest.NewRequest(http.MethodGet, "/pg2dm/api/tasks", nil)
	request = request.WithContext(context.WithValue(request.Context(), key, "trace-1"))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	assertStatus(t, recorder, http.StatusNoContent)
	if received != "trace-1" {
		t.Fatalf("API 未收到原始请求 context: %v", received)
	}
}
