package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/chats"
	"app/handlers/documents"
	"app/handlers/registrations"
	"app/handlers/sessions"
	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show)

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/register", registrations.Create).Name("register")
		route.Post("/register", registrations.Store)
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", sessions.Destroy)
		route.Get("/dashboard", documents.Index).Name("dashboard")
		route.Get("/documents/{document}", documents.Show).Name("documents.show")
		route.Post("/documents", documents.Store)
		// Each message calls paid or quota-limited providers; one count covers both routes.
		throttle := middleware.ThrottlePerMinute(20).WithBucket("chat")
		route.Get("/chats", chats.Index).Name("chats.index")
		route.Post("/chats", chats.Store).Name("chats.store").Middleware(throttle).Timeout(chats.RouteTimeout)
		route.Get("/chats/{conversation}", chats.Show).Name("chats.show")
		route.Post("/chats/{conversation}/messages", chats.Reply).Name("chats.reply").Middleware(throttle).Timeout(chats.RouteTimeout)
		route.Delete("/chats/{conversation}", chats.Destroy).Name("chats.destroy")
		route.Redirect("/ask", "/chats")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
