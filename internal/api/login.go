package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/integ-life/integ-feedback/internal/store"
)

// Sign-in is integ-auth's product protocol: Authorization Code + PKCE with a confidential client, exchanged here.
// The central access token never reaches a browser. The browser gets this service's own host-only cookie; sites
// under integ.life are same-site, so the widget's requests carry it, and only registered origins may read answers.

type OAuth struct {
	Issuer, ClientID, ClientSecret, RedirectURI string
	Client                                      *http.Client
}

func (o OAuth) ready() bool { return o.ClientID != "" && o.ClientSecret != "" }

const (
	sessionCookie = "__Host-integ_feedback"
	oauthCookie   = "__Host-integ_feedback_oauth"
	sessionLife   = 30 * 24 * time.Hour
	adminLife     = 7 * 24 * time.Hour
)

func setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// challengeOf is PKCE's S256.
func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func hashToken(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

func (g *Widget) currentSession(r *http.Request) (store.Session, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return store.Session{}, store.ErrNotFound
	}
	return g.Repo.SessionFor(r.Context(), hashToken(c.Value))
}

// afterLogin lists the owner's pages a sign-in may return to; anything else is the widget's popup.
var afterLogin = map[string]string{"admin": "/admin", "comments": "/admin/comments"}

func (g *Widget) login(w http.ResponseWriter, r *http.Request) {
	if !g.OAuth.ready() {
		problem(w, 503, "login_unavailable", "Sign-in is not configured")
		return
	}
	next := "popup"
	if _, page := afterLogin[r.URL.Query().Get("next")]; page {
		next = r.URL.Query().Get("next")
	}
	lang := r.URL.Query().Get("lang")
	if !wordPattern.MatchString(lang) {
		lang = "en"
	}
	state, verifier := randomToken(), randomToken()
	setCookie(w, oauthCookie, strings.Join([]string{state, verifier, next, lang}, "."), 1800)
	q := url.Values{"response_type": {"code"}, "client_id": {g.OAuth.ClientID}, "redirect_uri": {g.OAuth.RedirectURI}, "state": {state},
		"code_challenge": {challengeOf(verifier)}, "code_challenge_method": {"S256"}, "ui_locales": {lang}, "theme": {g.OAuth.ClientID}}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, g.OAuth.Issuer+"/authorize?"+q.Encode(), http.StatusFound)
}

func (g *Widget) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	c, err := r.Cookie(oauthCookie)
	var parts []string
	if err == nil {
		parts = strings.SplitN(c.Value, ".", 4)
	}
	if len(parts) != 4 || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(r.URL.Query().Get("state"))) != 1 {
		g.loginPage(w, 400, "en", false)
		return
	}
	setCookie(w, oauthCookie, "", -1)
	verifier, next, lang := parts[1], parts[2], parts[3]
	if iss := r.URL.Query().Get("iss"); iss != "" && strings.TrimRight(iss, "/") != g.OAuth.Issuer {
		g.loginPage(w, 400, lang, false)
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		g.loginPage(w, 400, lang, false)
		return
	}
	s, err := g.OAuth.exchange(r.Context(), code, verifier)
	if err != nil {
		log.Printf("integ-auth exchange failed: %v", err)
		g.loginPage(w, 502, lang, false)
		return
	}
	token, now := randomToken(), time.Now()
	if err = g.Repo.CreateSession(r.Context(), hashToken(token), s, now.Add(sessionLife), now.Add(adminLife)); err != nil {
		g.loginPage(w, 503, lang, false)
		return
	}
	setCookie(w, sessionCookie, token, int(sessionLife.Seconds()))
	if to, page := afterLogin[next]; page {
		http.Redirect(w, r, to, http.StatusSeeOther)
		return
	}
	g.loginPage(w, 200, lang, true)
}

func (o OAuth) exchange(ctx context.Context, code, verifier string) (store.Session, error) {
	var s store.Session
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {o.RedirectURI}, "code_verifier": {verifier}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.Issuer+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		return s, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(o.ClientID, o.ClientSecret)
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err = o.fetch(req, &token); err != nil || token.AccessToken == "" {
		return s, errors.Join(errors.New("token"), err)
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, o.Issuer+"/userinfo", nil)
	if err != nil {
		return s, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	var user struct {
		Sub         string   `json:"sub"`
		Name        string   `json:"name"`
		DisplayName string   `json:"display_name"`
		Email       string   `json:"email"`
		Roles       []string `json:"roles"`
	}
	if err = o.fetch(req, &user); err != nil || user.Sub == "" {
		return s, errors.Join(errors.New("userinfo"), err)
	}
	s = store.Session{UserID: user.Sub, Email: clean(user.Email, 320)}
	for _, name := range []string{user.DisplayName, user.Name, user.Email, "User"} {
		if s.Name = clean(name, 80); s.Name != "" {
			break
		}
	}
	for _, role := range user.Roles {
		s.Admin = s.Admin || role == "admin"
	}
	return s, nil
}

func (o OAuth) fetch(req *http.Request, into any) error {
	res, err := o.Client.Do(req)
	if err != nil {
		return errors.New("unreachable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(into)
}

var loginDone = map[string][2]string{
	"en": {"You are signed in. Close this window and go back to your feedback.", "Sign-in did not finish. Close this window; your text is still there."},
	"zh": {"已登录。关闭这个窗口，回到你的反馈。", "登录没有完成。关闭这个窗口，你写的内容还在。"},
	"es": {"Has iniciado sesión. Cierra esta ventana y vuelve a tu comentario.", "No se completó el inicio de sesión. Cierra esta ventana; tu texto sigue ahí."},
	"hi": {"आप साइन इन हो गए हैं। यह विंडो बंद करें और अपनी प्रतिक्रिया पर लौटें।", "साइन इन पूरा नहीं हुआ। यह विंडो बंद करें; आपका लिखा हुआ सुरक्षित है।"},
	"ar": {"تم تسجيل الدخول. أغلق هذه النافذة وعد إلى ملاحظاتك.", "لم يكتمل تسجيل الدخول. أغلق هذه النافذة؛ ما كتبته ما زال موجودًا."},
	"ja": {"ログインしました。このウィンドウを閉じて、フィードバックに戻ってください。", "ログインが完了しませんでした。このウィンドウを閉じてください。入力内容は残っています。"},
	"fr": {"Vous êtes connecté. Fermez cette fenêtre et revenez à votre avis.", "La connexion n’a pas abouti. Fermez cette fenêtre ; votre texte est toujours là."},
	"id": {"Anda sudah masuk. Tutup jendela ini dan kembali ke masukan Anda.", "Proses masuk belum selesai. Tutup jendela ini; tulisan Anda masih ada."},
}

// The message carries no data: the widget asks /v1/widget/session itself. It also asks when its window gets the
// focus back, so sign-in works when the opener is gone.
var loginTemplate = template.Must(template.New("login").Parse(`<!doctype html><html lang="{{.Lang}}" dir="{{.Dir}}"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Integ.Life</title>
<style nonce="{{.Nonce}}">body{font:17px/1.6 system-ui,sans-serif;max-width:26rem;margin:20vh auto;padding:0 1.25rem;text-align:center;color-scheme:light dark}</style>
<p>{{.Text}}</p>{{if .OK}}<script nonce="{{.Nonce}}">if(window.opener){window.opener.postMessage("integ-feedback:signed-in","*");window.close()}</script>{{end}}</html>`))

func (g *Widget) loginPage(w http.ResponseWriter, status int, lang string, ok bool) {
	lang, _, _ = strings.Cut(strings.ToLower(lang), "-")
	text, known := loginDone[lang]
	if !known {
		lang, text = "en", loginDone["en"]
	}
	data := struct {
		Lang, Dir, Nonce, Text string
		OK                     bool
	}{lang, "ltr", randomToken(), text[1], ok}
	if ok {
		data.Text = text[0]
	}
	if lang == "ar" {
		data.Dir = "rtl"
	}
	pageHeaders(w, "script-src 'nonce-"+data.Nonce+"'; style-src 'nonce-"+data.Nonce+"'")
	w.WriteHeader(status)
	_ = loginTemplate.Execute(w, data)
}

func pageHeaders(w http.ResponseWriter, csp string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; "+csp+"; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Referrer-Policy", "same-origin")
}
