package httpapi

import (
	_ "embed"
	"net/http"
	"strings"
)

//go:embed openapi.yaml
var openAPISpec []byte

//go:embed docs.html
var swaggerUIHTML []byte

func (s *Server) adminDocs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(swaggerUIHTML)
}

func (s *Server) adminOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(openAPISpec)
}

func openAPIAdminPaths() map[string]map[string]struct{} {
	out := map[string]map[string]struct{}{}
	var path string
	for _, line := range strings.Split(string(openAPISpec), "\n") {
		if strings.HasPrefix(line, "  /") && strings.HasSuffix(line, ":") {
			path = strings.TrimSuffix(strings.TrimSpace(line), ":")
			if _, ok := out[path]; !ok {
				out[path] = map[string]struct{}{}
			}
			continue
		}
		if path == "" {
			continue
		}
		trimmed := strings.TrimSpace(line)
		switch trimmed {
		case "get:", "post:", "put:", "patch:", "delete:":
			out[path][strings.TrimSuffix(trimmed, ":")] = struct{}{}
		}
		if len(line) >= 2 && line[0] != ' ' && line[1] != ' ' {
			path = ""
		}
	}
	return out
}
