package main

import (
	"io"
	"net/http"
	"strings"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

const maxPublicRequestBody = 1 << 20

func (a *application) publicHandler() http.Handler {
	mux := http.NewServeMux()
	for route, handler := range a.publicRoutes() {
		route, handler := route, handler
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(io.LimitReader(r.Body, maxPublicRequestBody+1))
			if err != nil {
				http.Error(w, "读取请求失败", http.StatusBadRequest)
				return
			}
			if len(body) > maxPublicRequestBody {
				http.Error(w, "请求体过大", http.StatusRequestEntityTooLarge)
				return
			}
			params := make(map[string]string)
			for _, name := range routeParamNames(route) {
				params[name] = r.PathValue(name)
			}
			req := &sdk.Request{
				Context:      r.Context(),
				Method:       r.Method,
				Path:         r.URL.Path,
				OriginalPath: r.URL.RequestURI(),
				Route:        routePath(route),
				Params:       params,
				Query:        r.URL.Query(),
				Header:       r.Header.Clone(),
				Body:         body,
				RemoteAddr:   r.RemoteAddr,
			}
			writeSDKResponse(w, a.wrap(func(r *sdk.Request) *sdk.Response {
				return handler(nil, r)
			})(nil, req))
		})
	}
	return mux
}

func (a *application) publicRoutes() map[string]sdk.HandlerFunc {
	routes := a.routes()
	for _, route := range []string{
		"GET /api/douban-api/page",
		"GET /api/douban-api/status",
		"GET /api/douban-api/proxy/test",
		"GET /api/douban-api/logs",
		"POST /api/douban-api/logs/clear",
		"POST /api/douban-api/unban",
		"POST /api/douban-api/cache/clear",
	} {
		delete(routes, route)
	}
	return routes
}

func routePath(route string) string {
	if index := strings.IndexByte(route, ' '); index >= 0 {
		return route[index+1:]
	}
	return route
}

func routeParamNames(route string) []string {
	path := routePath(route)
	var names []string
	for _, segment := range strings.Split(path, "/") {
		if len(segment) > 2 && segment[0] == '{' && segment[len(segment)-1] == '}' {
			names = append(names, segment[1:len(segment)-1])
		}
	}
	return names
}

func writeSDKResponse(w http.ResponseWriter, resp *sdk.Response) {
	if resp == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(resp.Status)
	_, _ = w.Write(resp.Body)
}
