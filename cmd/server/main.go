package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/integ-life/integ-feedback/internal/api"
	"github.com/integ-life/integ-feedback/internal/auth"
	"github.com/integ-life/integ-feedback/internal/inbox"
	"github.com/integ-life/integ-feedback/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	db := mustEnv("DATABASE_URL")
	repo, err := store.Open(ctx, db)
	if err != nil {
		log.Fatal(err)
	}
	defer repo.Close()
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			pruneCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			if err := repo.PruneAttachments(pruneCtx); err != nil && ctx.Err() == nil {
				log.Print("feedback attachment retention cleanup failed")
			}
			cancel()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	origins := split(os.Getenv("ALLOWED_ORIGINS"))
	resolver := auth.New(os.Getenv("OIDC_USERINFO_URL"))
	public := env("PUBLIC_URL", "https://discuss.integ.life")
	widget := &api.Widget{Repo: repo, PublicURL: public, OAuth: api.OAuth{Issuer: env("INTEG_AUTH_ISSUER", "https://auth.integ.life"), ClientID: env("INTEG_AUTH_CLIENT_ID", "integ-feedback"),
		ClientSecret: os.Getenv("INTEG_AUTH_CLIENT_SECRET"), RedirectURI: public + "/oauth/callback", Client: &http.Client{Timeout: 10 * time.Second}}}
	if secret := inboxSecret(); secret != "" {
		notifier := inbox.New(repo, env("INBOX_NOTIFY_URL", "http://127.0.0.1:8768/api/notify"), secret, public+"/admin")
		widget.Stored = notifier.Wake
		go notifier.Run(ctx)
	} else {
		log.Print("no inbox secret: new feedback is stored but not announced")
	}
	// A photo from a slow phone needs more than a few seconds to arrive.
	srv := &http.Server{Addr: env("HTTP_ADDR", ":8080"), Handler: widget.Handler(api.New(repo, resolver, origins).Handler()), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	log.Printf("integ-feedback listening on %s", srv.Addr)
	if err = srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// inboxSecret is SB Inbox's local-sender secret, handed over by systemd (LoadCredential=notify-secret:...).
func inboxSecret() string {
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	if dir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(dir, "notify-secret"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func mustEnv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("%s is required", k)
	}
	return v
}
func split(v string) []string {
	var out []string
	for _, x := range strings.Split(v, ",") {
		if strings.TrimSpace(x) != "" {
			out = append(out, strings.TrimSpace(x))
		}
	}
	return out
}
