package router

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

type HandlerFunc func(w http.ResponseWriter, r *http.Request)

type Middleware func(HandlerFunc) HandlerFunc

type Route struct {
	Method      string
	Path        string
	Handler     HandlerFunc
	Middlewares []Middleware
	Pattern     *regexp.Regexp
}

type RouteGroup struct {
	prefix      string
	middlewares []Middleware
	routes      []*Route
}

type Router struct {
	mu              sync.RWMutex
	routes          []*Route
	groups          []*RouteGroup
	middlewares     []Middleware
	notFound        HandlerFunc
	methodNotAllowed HandlerFunc
	server          *http.Server
	addr            string
}

func NewRouter() *Router {
	r := &Router{
		routes:      make([]*Route, 0),
		groups:      make([]*RouteGroup, 0),
		middlewares: make([]Middleware, 0),
		addr:        ":8080",
	}
	r.notFound = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, `{"error":"not found","path":"%s"}`, r.URL.Path)
	}
	r.methodNotAllowed = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMethodNotAllowed)
		fmt.Fprintf(w, `{"error":"method not allowed","method":"%s"}`, r.Method)
	}
	return r
}

func (rt *Router) AddMiddleware(mw Middleware) *Router {
	rt.middlewares = append(rt.middlewares, mw)
	return rt
}

func (rt *Router) Use(mw ...Middleware) *Router {
	for _, m := range mw {
		rt.middlewares = append(rt.middlewares, m)
	}
	return rt
}

func (rt *Router) Group(prefix string, middlewares ...Middleware) *RouteGroup {
	group := &RouteGroup{
		prefix:      prefix,
		middlewares: middlewares,
		routes:      make([]*Route, 0),
	}
	rt.groups = append(rt.groups, group)
	return group
}

func (g *RouteGroup) Get(path string, handler HandlerFunc, middlewares ...Middleware) *RouteGroup {
	g.addRoute("GET", path, handler, middlewares...)
	return g
}

func (g *RouteGroup) Post(path string, handler HandlerFunc, middlewares ...Middleware) *RouteGroup {
	g.addRoute("POST", path, handler, middlewares...)
	return g
}

func (g *RouteGroup) Put(path string, handler HandlerFunc, middlewares ...Middleware) *RouteGroup {
	g.addRoute("PUT", path, handler, middlewares...)
	return g
}

func (g *RouteGroup) Delete(path string, handler HandlerFunc, middlewares ...Middleware) *RouteGroup {
	g.addRoute("DELETE", path, handler, middlewares...)
	return g
}

func (g *RouteGroup) Patch(path string, handler HandlerFunc, middlewares ...Middleware) *RouteGroup {
	g.addRoute("PATCH", path, handler, middlewares...)
	return g
}

func (g *RouteGroup) Any(path string, handler HandlerFunc, middlewares ...Middleware) *RouteGroup {
	g.addRoute("ANY", path, handler, middlewares...)
	return g
}

func (g *RouteGroup) addRoute(method, path string, handler HandlerFunc, middlewares ...Middleware) {
	fullPath := g.prefix
	if path != "/" {
		if !strings.HasSuffix(fullPath, "/") && !strings.HasPrefix(path, "/") {
			fullPath += "/"
		}
		fullPath += path
	}
	fullPath = normalizePath(fullPath)

	pattern := buildPattern(fullPath)
	route := &Route{
		Method:      method,
		Path:        fullPath,
		Handler:     handler,
		Middlewares: append(g.middlewares, middlewares...),
		Pattern:     pattern,
	}
	g.routes = append(g.routes, route)
}

func (rt *Router) Get(path string, handler HandlerFunc, middlewares ...Middleware) *Router {
	rt.addRoute("GET", path, handler, middlewares...)
	return rt
}

func (rt *Router) Post(path string, handler HandlerFunc, middlewares ...Middleware) *Router {
	rt.addRoute("POST", path, handler, middlewares...)
	return rt
}

func (rt *Router) Put(path string, handler HandlerFunc, middlewares ...Middleware) *Router {
	rt.addRoute("PUT", path, handler, middlewares...)
	return rt
}

func (rt *Router) Delete(path string, handler HandlerFunc, middlewares ...Middleware) *Router {
	rt.addRoute("DELETE", path, handler, middlewares...)
	return rt
}

func (rt *Router) Patch(path string, handler HandlerFunc, middlewares ...Middleware) *Router {
	rt.addRoute("PATCH", path, handler, middlewares...)
	return rt
}

func (rt *Router) Any(path string, handler HandlerFunc, middlewares ...Middleware) *Router {
	rt.addRoute("ANY", path, handler, middlewares...)
	return rt
}

func (rt *Router) Static(pathPrefix, dir string) *Router {
	fs := http.FileServer(http.Dir(dir))
	rt.Get(pathPrefix+"/*filepath", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, pathPrefix)
		if path == "" || path == "/" {
			path = "/"
		}
		r.URL.Path = path
		fs.ServeHTTP(w, r)
	})
	return rt
}

func (rt *Router) SetNotFound(handler HandlerFunc) *Router {
	rt.notFound = handler
	return rt
}

func (rt *Router) SetMethodNotAllowed(handler HandlerFunc) *Router {
	rt.methodNotAllowed = handler
	return rt
}

func (rt *Router) addRoute(method, path string, handler HandlerFunc, middlewares ...Middleware) {
	pattern := buildPattern(normalizePath(path))
	route := &Route{
		Method:      method,
		Path:        normalizePath(path),
		Handler:     handler,
		Middlewares: middlewares,
		Pattern:     pattern,
	}
	rt.mu.Lock()
	rt.routes = append(rt.routes, route)
	rt.mu.Unlock()
}

func (rt *Router) Routes() []*Route {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.routes
}

func (rt *Router) Addr() string {
	return rt.addr
}

func (rt *Router) SetAddr(addr string) *Router {
	rt.addr = addr
	return rt
}

func (rt *Router) Handler() http.Handler {
	return rt.buildHandler()
}

func (rt *Router) buildHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt.mu.RLock()
		routes := make([]*Route, len(rt.routes))
		copy(routes, rt.routes)
		rt.mu.RUnlock()

		fullPath := r.URL.Path
		if rt.matchRoute(routes, w, r, fullPath) {
			return
		}

		rt.notFound(w, r)
	})
}

func (rt *Router) matchRoute(routes []*Route, w http.ResponseWriter, r *http.Request, path string) bool {
	for _, route := range routes {
		if route.Pattern.MatchString(path) {
			if route.Method != "ANY" && route.Method != r.Method {
				continue
			}

			params := extractParams(route.Pattern, route.Path, path)
			ctx := context.WithValue(r.Context(), "routeParams", params)

			handler := route.Handler

			for i := len(rt.middlewares) - 1; i >= 0; i-- {
				handler = rt.middlewares[i](handler)
			}
			for i := len(route.Middlewares) - 1; i >= 0; i-- {
				handler = route.Middlewares[i](handler)
			}

			handler(w, r.WithContext(ctx))
			return true
		}
	}
	return false
}

func (rt *Router) Start(addr string) error {
	rt.addr = addr
	mux := rt.buildHandler()

	rt.server = &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	log.Printf("[Router] Starting server on %s", addr)
	return rt.server.ListenAndServe()
}

func (rt *Router) StartTLS(addr, certFile, keyFile string) error {
	rt.addr = addr
	mux := rt.buildHandler()

	rt.server = &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	log.Printf("[Router] Starting TLS server on %s", addr)
	return rt.server.ListenAndServeTLS(certFile, keyFile)
}

func (rt *Router) Shutdown(ctx context.Context) error {
	if rt.server != nil {
		log.Printf("[Router] Shutting down server...")
		return rt.server.Shutdown(ctx)
	}
	return nil
}

func (rt *Router) Close() error {
	if rt.server != nil {
		return rt.server.Close()
	}
	return nil
}

func (rt *Router) RouteCount() int {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return len(rt.routes)
}

func buildPattern(path string) *regexp.Regexp {
	pattern := "^"
	parts := strings.Split(path, "/")
	for _, part := range parts {
		if part == "" {
			continue
		}
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			pattern += "/([^/]+)"
		} else if part == "*filepath" {
			pattern += "/(.+)"
		} else {
			pattern += "/" + regexp.QuoteMeta(part)
		}
	}
	pattern += "/?$"
	return regexp.MustCompile(pattern)
}

func extractParams(pattern *regexp.Regexp, templatePath, actualPath string) map[string]string {
	params := make(map[string]string)

	matches := pattern.FindStringSubmatch(actualPath)
	if len(matches) > 1 {
		templateParts := strings.Split(templatePath, "/")
		matchIdx := 1
		for _, part := range templateParts {
			if part == "" {
				continue
			}
			if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
				paramName := part[1 : len(part)-1]
				if matchIdx < len(matches) {
					params[paramName] = matches[matchIdx]
					matchIdx++
				}
			} else if part == "*filepath" {
				if matchIdx < len(matches) {
					params["filepath"] = matches[matchIdx]
					matchIdx++
				}
			}
		}
	}

	return params
}

func GetRouteParams(r *http.Request) map[string]string {
	if params, ok := r.Context().Value("routeParams").(map[string]string); ok {
		return params
	}
	return make(map[string]string)
}

func GetRouteParam(r *http.Request, name string) string {
	params := GetRouteParams(r)
	return params[name]
}

func normalizePath(path string) string {
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	for strings.Contains(path, "//") {
		path = strings.ReplaceAll(path, "//", "/")
	}
	if len(path) > 1 && strings.HasSuffix(path, "/") {
		path = path[:len(path)-1]
	}
	return path
}

type RouteInfo struct {
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Middlewares []string `json:"middlewares"`
}

func (rt *Router) GetRoutesInfo() []RouteInfo {
	rt.mu.RLock()
	defer rt.mu.RUnlock()

	info := make([]RouteInfo, 0, len(rt.routes))
	for _, route := range rt.routes {
		mwNames := make([]string, 0, len(route.Middlewares))
		for range route.Middlewares {
			mwNames = append(mwNames, "middleware")
		}
		info = append(info, RouteInfo{
			Method:      route.Method,
			Path:        route.Path,
			Middlewares: mwNames,
		})
	}
	return info
}

func (rt *Router) ServeMux() *http.ServeMux {
	mux := http.NewServeMux()
	for _, route := range rt.routes {
		mux.HandleFunc(route.Method+" "+route.Path, route.Handler)
	}
	return mux
}

func (g *RouteGroup) Routes() []*Route {
	return g.routes
}

func (g *RouteGroup) Prefix() string {
	return g.prefix
}