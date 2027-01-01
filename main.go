package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"time"
)

//go:embed web mini-framework
var files embed.FS

func main() {
	addr := flag.String("addr", ":8080", "adresse d'écoute")
	wait := flag.Duration("wait", 20*time.Second, "attente d'autres joueurs")
	countdown := flag.Duration("countdown", 10*time.Second, "compte à rebours avant la partie")
	flag.Parse()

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
	log.Fatal(http.ListenAndServe(*addr, nil))
}
