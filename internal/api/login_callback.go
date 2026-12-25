package api

import (
	"html/template"
	"net/http"
)

const (
	loginFinished = "Done. Close this tab and return to SpotyGo."
	loginOutdated = "This tab belongs to an earlier sign-in. Close it and use the latest one."
	loginRefused  = "Authorization failed: "
)

var loginPage = template.Must(template.New("login").Parse(`<!doctype html><html><head><meta charset="utf-8"><title>SpotyGo</title></head>` +
	`<body style="background:#121214;color:#f4f4f5;font-family:sans-serif;display:grid;place-items:center;height:100vh;margin:0">` +
	`<div style="text-align:center"><h2 style="color:#1db954">SpotyGo</h2><p>{{.}}</p></div></body></html>`))

type pkceCallback struct {
	code string
	err  string
}

func loginCallbackHandler(state string, answers chan<- pkceCallback) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		answer := pkceCallback{code: query.Get("code"), err: query.Get("error")}
		if query.Get("state") != state || (answer.code == "" && answer.err == "") {
			showLoginPage(w, http.StatusBadRequest, loginOutdated)
			return
		}
		select {
		case answers <- answer:
		default:
		}
		if answer.err != "" {
			showLoginPage(w, http.StatusOK, loginRefused+answer.err)
			return
		}
		showLoginPage(w, http.StatusOK, loginFinished)
	}
}

func showLoginPage(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = loginPage.Execute(w, message)
}
