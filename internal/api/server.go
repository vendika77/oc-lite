package api

import (
	"io/fs"
	"net/http"
	"net/url"
	"strings"

	"oc-lite/internal/kube"
)

// Server serves the OC-Lite REST/SSE API and embedded web frontend.
type Server struct {
	manager  *kube.Manager
	demoMode bool
	webFS    fs.FS
	mux      *http.ServeMux
}

// NewServer constructs the HTTP handler with security middleware and API routes.
func NewServer(manager *kube.Manager, webFS fs.FS, demoMode bool) *Server {
	s := &Server{
		manager:  manager,
		demoMode: demoMode,
		webFS:    webFS,
		mux:      http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.securityMiddleware(s.mux)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/contexts", s.handleListContexts)
	s.mux.HandleFunc("POST /api/contexts/reload", s.handleReloadContexts)
	s.mux.HandleFunc("POST /api/contexts/oc-token", s.handleAddOCToken)
	s.mux.HandleFunc("POST /api/contexts/import-oc", s.handleImportLocalOC)
	s.mux.HandleFunc("DELETE /api/contexts/session", s.handleDeleteTokenSession)

	s.mux.HandleFunc("GET /api/namespaces", s.handleListNamespaces)
	s.mux.HandleFunc("GET /api/resources/{kind}", s.handleListResources)
	s.mux.HandleFunc("GET /api/yaml/{kind}/{namespace}/{name}", s.handleGetYAML)
	s.mux.HandleFunc("PUT /api/yaml/{kind}/{namespace}/{name}", s.handleUpdateYAML)
	s.mux.HandleFunc("GET /api/secrets/{namespace}/{name}/decoded", s.handleGetSecretDecoded)
	s.mux.HandleFunc("PUT /api/secrets/{namespace}/{name}/data", s.handleUpdateSecretData)
	s.mux.HandleFunc("GET /api/configmaps/{namespace}/{name}/detail", s.handleGetConfigMapDetail)
	s.mux.HandleFunc("PUT /api/configmaps/{namespace}/{name}/data", s.handleUpdateConfigMapData)

	s.mux.HandleFunc("GET /api/workloads/{kind}/{namespace}/{name}/pods", s.handleListWorkloadPods)
	s.mux.HandleFunc("GET /api/workloads/{kind}/{namespace}/{name}/logs/stream", s.handleStreamWorkloadLogs)
	s.mux.HandleFunc("GET /api/pods/{namespace}/{name}/overview", s.handleGetPodOverview)

	s.mux.HandleFunc("POST /api/actions/restart", s.handleRolloutRestart)
	s.mux.HandleFunc("POST /api/actions/scale", s.handleScaleResource)
	s.mux.HandleFunc("DELETE /api/pods/{namespace}/{name}", s.handleDeletePod)
	s.mux.HandleFunc("GET /api/pods/{namespace}/{name}/logs/stream", s.handleStreamPodLogs)
	s.mux.HandleFunc("POST /api/compare", s.handleCompareResources)

	if s.webFS != nil {
		fileServer := http.FileServer(http.FS(s.webFS))
		s.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			if r.URL.Path == "/" || r.URL.Path == "/index.html" {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
		})
	}
}

func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")

		if isMutatingMethod(r.Method) {
			if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
				writeJSONError(w, http.StatusForbidden, "Forbidden", "cross-site mutating requests are not permitted")
				return
			}
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
				if !isSameOrigin(origin, r.Host) {
					writeJSONError(w, http.StatusForbidden, "Forbidden", "cross-origin mutating requests are not permitted")
					return
				}
			}
		}

		next.ServeHTTP(w, r)
	})
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func isSameOrigin(origin, reqHost string) bool {
	if origin == "" || origin == "null" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.EqualFold(u.Host, reqHost)
}
