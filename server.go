package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"sync/atomic"
)

//go:embed web
var webFiles embed.FS

// runWeb bedient die Oberfläche nur auf diesem Rechner. Die Messwerte gibt es nur mit dem Schlüssel aus der
// Adresse, denn Kommandozeilen können Zugangsdaten enthalten. Er steht hinter dem #, wird also vom Browser
// nicht mit der Seite angefragt.
func runWeb(s *Sampler, port int) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	token, launch := rand.Text(), "start-"+rand.Text()
	url := fmt.Sprintf("http://%s/#%s", ln.Addr(), token)
	fmt.Printf("KI-Monitor läuft: %s\nBeenden: Knopf „Monitor beenden“ im Browser, Strg+C oder dieses Fenster schließen.\n", url)
	switch {
	case hasDesktop() && elevated():
		fmt.Println("Mit Administrator- oder root-Rechten gestartet: Bitte die Adresse selbst im Browser öffnen, sonst bekäme auch er diese Rechte.")
	case hasDesktop():
		// Der Browser bekommt nur einen Einmalschlüssel: Unter Linux kann jeder Benutzer fremde Kommandozeilen lesen.
		if err := openBrowser(fmt.Sprintf("http://%s/#%s", ln.Addr(), launch)); err != nil {
			fmt.Println("Browser nicht gestartet, bitte die Adresse von Hand öffnen:", err)
		}
	default:
		p := ln.Addr().(*net.TCPAddr).Port
		fmt.Printf("Von einem anderen Rechner: ssh -L %d:127.0.0.1:%d <server>, dann die Adresse dort öffnen.\n", p, p)
	}
	quit, done := make(chan struct{}), make(chan struct{})
	srv := &http.Server{Handler: newHandler(s, token, launch, sync.OnceFunc(func() { close(quit) }))}
	go func() {
		<-quit
		srv.Shutdown(context.Background()) // wartet, bis die Antwort an den Browser heraus ist
		close(done)
	}()
	if err := srv.Serve(ln); err != http.ErrServerClosed {
		return err
	}
	<-done
	return nil
}

func newHandler(s *Sampler, token, launch string, quit func()) http.Handler {
	files, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	requires := func(key string, next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(key)) != 1 {
				http.Error(w, "Schlüssel fehlt oder ist falsch", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			next(w, r)
		}
	}
	protected := func(next http.HandlerFunc) http.HandlerFunc { return requires(token, next) }
	var used atomic.Bool
	mux.HandleFunc("POST /api/login", requires(launch, func(w http.ResponseWriter, r *http.Request) {
		if used.Swap(true) {
			http.Error(w, "Einmalschlüssel schon benutzt", http.StatusForbidden)
			return
		}
		json.NewEncoder(w).Encode(token)
	}))
	mux.HandleFunc("GET /api/snapshot", protected(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(s.snapshot())
	}))
	mux.HandleFunc("POST /api/quit", protected(func(w http.ResponseWriter, r *http.Request) { quit() }))
	mux.HandleFunc("GET /api/name", protected(func(w http.ResponseWriter, r *http.Request) {
		addr, err := netip.ParseAddr(r.FormValue("ip"))
		if err != nil {
			http.Error(w, "ungültige Adresse", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(s.names.lookup(addr.String()))
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}
