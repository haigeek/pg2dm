package webui

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"
)

//go:embed all:assets
var embeddedAssets embed.FS

type handler struct {
	api      http.Handler
	basePath string
	assets   fs.FS
}

type runtimeConfig struct {
	BasePath string `json:"basePath"`
}

// New 组合 API 与嵌入式前端。basePath 为空或 / 表示根路径。
func New(apiHandler http.Handler, basePath string) (http.Handler, error) {
	if apiHandler == nil {
		return nil, errors.New("API handler 不能为空")
	}
	normalized, err := normalizeBasePath(basePath)
	if err != nil {
		return nil, err
	}
	// 以 dist 根目录作为静态文件根，index.html 与 assets/ 保持构建产物原样。
	assetsRoot, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		return nil, fmt.Errorf("嵌入式前端资源不可用: %w", err)
	}
	return newHandler(apiHandler, normalized, assetsRoot), nil
}

func newHandler(apiHandler http.Handler, basePath string, assets fs.FS) http.Handler {
	return &handler{api: apiHandler, basePath: basePath, assets: assets}
}

func (server *handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	requestPath := request.URL.Path
	relativePath := requestPath
	if server.basePath != "" {
		if requestPath == server.basePath {
			target := server.basePath + "/"
			if request.URL.RawQuery != "" {
				target += "?" + request.URL.RawQuery
			}
			http.Redirect(writer, request, target, http.StatusPermanentRedirect)
			return
		}
		if !strings.HasPrefix(requestPath, server.basePath+"/") {
			http.NotFound(writer, request)
			return
		}
		relativePath = strings.TrimPrefix(requestPath, server.basePath)
	}
	relativePath = path.Clean("/" + strings.TrimPrefix(relativePath, "/"))

	if isAPIRequest(relativePath) {
		clone := request.Clone(request.Context())
		clone.URL = cloneURL(request.URL, relativePath)
		server.api.ServeHTTP(writer, clone)
		return
	}

	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.Header().Set("Allow", "GET, HEAD")
		http.Error(writer, "静态资源仅支持 GET/HEAD", http.StatusMethodNotAllowed)
		return
	}

	if relativePath == "/assets" {
		http.NotFound(writer, request)
		return
	}
	if strings.HasPrefix(relativePath, "/assets/") {
		server.serveAsset(writer, request, relativePath)
		return
	}
	if relativePath == "/" || relativePath == "/index.html" {
		server.serveIndex(writer, request)
		return
	}
	if path.Ext(relativePath) != "" {
		http.NotFound(writer, request)
		return
	}
	// 无扩展名的前端路由使用 SPA 回退；缺失资源不会伪装成 HTML。
	server.serveIndex(writer, request)
}

func (server *handler) serveAsset(writer http.ResponseWriter, request *http.Request, requestPath string) {
	name := strings.TrimPrefix(requestPath, "/")
	content, err := fs.ReadFile(server.assets, name)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	http.ServeContent(writer, request, path.Base(name), time.Time{}, bytes.NewReader(content))
}

func (server *handler) serveIndex(writer http.ResponseWriter, request *http.Request) {
	index, err := fs.ReadFile(server.assets, "index.html")
	if err != nil {
		http.Error(writer, "前端资源未打包：请运行 make build，或使用 Vite 开发模式。", http.StatusServiceUnavailable)
		return
	}
	content, err := injectRuntimeConfig(index, server.basePath)
	if err != nil {
		http.Error(writer, "前端入口注入失败", http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(writer, request, "index.html", time.Time{}, bytes.NewReader(content))
}

func injectRuntimeConfig(index []byte, basePath string) ([]byte, error) {
	lower := strings.ToLower(string(index))
	headStart := strings.Index(lower, "<head")
	if headStart < 0 {
		return nil, errors.New("index.html 缺少 head")
	}
	headEndOffset := strings.IndexByte(lower[headStart:], '>')
	if headEndOffset < 0 {
		return nil, errors.New("index.html head 标签不完整")
	}
	insertAt := headStart + headEndOffset + 1

	baseHref := "/"
	if basePath != "" {
		baseHref = basePath + "/"
	}
	displayBasePath := basePath
	if displayBasePath == "" {
		displayBasePath = "/"
	}
	config, err := json.Marshal(runtimeConfig{BasePath: displayBasePath})
	if err != nil {
		return nil, err
	}
	// base 与运行时配置必须最先出现在 head 中，确保相对资源与路由在脚本执行前生效。
	injection := fmt.Sprintf(`<base href="%s"><script>window.__PG2DM_CONFIG__=%s;</script>`,
		html.EscapeString(baseHref), config)

	result := make([]byte, 0, len(index)+len(injection))
	result = append(result, index[:insertAt]...)
	result = append(result, injection...)
	result = append(result, index[insertAt:]...)
	return result, nil
}

func normalizeBasePath(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || value == "/" {
		return "", nil
	}
	if !strings.HasPrefix(value, "/") {
		return "", errors.New("PG2DM_BASE_PATH 必须是以 / 开头的绝对路径")
	}
	if strings.HasSuffix(value, "/") {
		value = strings.TrimSuffix(value, "/")
	}
	if value == "" || strings.Contains(value, "//") {
		return "", errors.New("PG2DM_BASE_PATH 不能包含重复斜杠")
	}
	segments := strings.Split(strings.TrimPrefix(value, "/"), "/")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return "", errors.New("PG2DM_BASE_PATH 不能包含空段或点段")
		}
		if strings.ContainsAny(segment, `\?#%<>"'`) {
			return "", errors.New("PG2DM_BASE_PATH 包含非法字符")
		}
		for _, character := range segment {
			if unicode.IsSpace(character) || unicode.IsControl(character) {
				return "", errors.New("PG2DM_BASE_PATH 不能包含空白或控制字符")
			}
		}
	}
	return value, nil
}

func isAPIRequest(requestPath string) bool {
	return requestPath == "/api" || strings.HasPrefix(requestPath, "/api/")
}

func cloneURL(original *url.URL, requestPath string) *url.URL {
	cloned := *original
	cloned.Path = requestPath
	cloned.RawPath = ""
	return &cloned
}
