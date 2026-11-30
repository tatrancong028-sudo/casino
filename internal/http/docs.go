package httpapi

import (
	_ "embed"
	"net/http"
	"strings"
)

//go:embed openapi.yaml
var adminOpenAPISpec []byte

//go:embed openapi-public.yaml
var publicOpenAPISpec []byte

//go:embed docs.html
var adminSwaggerHTML []byte

//go:embed docs-public.html
var publicSwaggerHTML []byte

func (s *Server) adminDocs(w http.ResponseWriter, r *http.Request) {
	writeHTML(w, adminSwaggerHTML)
}

func (s *Server) adminOpenAPI(w http.ResponseWriter, r *http.Request) {
	writeYAML(w, adminOpenAPISpec)
}

func (s *Server) publicDocs(w http.ResponseWriter, r *http.Request) {
	writeHTML(w, publicSwaggerHTML)
}

func (s *Server) publicOpenAPI(w http.ResponseWriter, r *http.Request) {
	writeYAML(w, publicOpenAPISpec)
}

func writeHTML(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func writeYAML(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func openAPIPaths(spec []byte) map[string]map[string]struct{} {
	out := map[string]map[string]struct{}{}
	var path string
	for _, line := range strings.Split(string(spec), "\n") {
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
