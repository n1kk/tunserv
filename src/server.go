package main

import (
	"net/http"
	"strings"
)

// Middleware is a handler that receives writer, request, and a next function
// to continue the chain. Not calling next stops the chain (like returning a response).
type Middleware func(http.ResponseWriter, *http.Request, http.HandlerFunc)

type route struct {
	path    string
	handler Middleware
}

type Server struct {
	routes []route
}

func newServer() *Server {
	return &Server{}
}

// Handle registers a middleware. If path is empty it runs for all requests,
// otherwise it only runs when the request path has a matching prefix.
func (srv *Server) Handle(path string, handler Middleware) {
	srv.routes = append(srv.routes, route{path: path, handler: handler})
}

func (srv *Server) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	idx := 0
	var next http.HandlerFunc
	next = func(writer http.ResponseWriter, req *http.Request) {
		for idx < len(srv.routes) {
			rt := srv.routes[idx]
			idx++
			if rt.path != "" && !strings.HasPrefix(req.URL.Path, rt.path) {
				continue
			}
			rt.handler(writer, req, next)
			return
		}
	}
	next(writer, req)
}

// asMiddleware wraps an http.Handler as a terminal middleware
func asMiddleware(handler http.Handler) Middleware {
	return func(writer http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
		handler.ServeHTTP(writer, req)
	}
}
