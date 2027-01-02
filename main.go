package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"
)

//go:embed web mini-framework
var files embed.FS

func main() {
	addr := flag.String("addr", ":8080", "adresse d'écoute")
	wait := flag.Duration("wait", 20*time.Second, "attente d'autres joueurs")
	countdown := flag.Duration("countdown", 10*time.Second, "compte à rebours avant la partie")
	flag.Parse()
	if port := os.Getenv("PORT"); port != "" { // imposé par l'hébergeur
		*addr = ":" + port
	}

	s := newServer(*wait, *countdown)
	go s.run()

	web, err := fs.Sub(files, "web")
	if err != nil {
		log.Fatal(err)
	}

	http.Handle("/", http.FileServer(http.FS(web)))
	http.Handle("/mini-framework/", http.FileServer(http.FS(files)))
	http.HandleFunc("/ws", s.serveWS)

	log.Printf("Serveur prêt sur %s", *addr)
	srv := &http.Server{
		Addr: *addr, Handler: secure(http.DefaultServeMux),
		// Sans limites, des connexions volontairement lentes finiraient par bloquer le serveur.
		ReadTimeout: 10 * time.Second, WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10,
	}
	log.Fatal(srv.ListenAndServe())
}

// secure ajoute les protections du navigateur : seuls nos fichiers peuvent s'exécuter,
// et aucun autre site ne peut afficher le jeu dans un cadre.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
