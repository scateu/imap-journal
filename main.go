package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	addr := flag.String("addr", ":993", "Listen address (use :993 for TLS, :143 for plain)")
	journalPath := flag.String("journal", "journal.org", "Path to journal.org file")
	certFile := flag.String("cert", "", "TLS certificate file (optional, enables TLS)")
	keyFile := flag.String("key", "", "TLS key file (optional, enables TLS)")
	plainAddr := flag.String("plain", "", "Additional plain-text listen address (e.g. :143)")
	flag.Parse()

	journal, err := NewJournal(*journalPath)
	if err != nil {
		log.Fatalf("Failed to initialize journal: %v", err)
	}

	srv := NewServer(journal)

	// Start TLS listener if certs provided
	if *certFile != "" && *keyFile != "" {
		go func() {
			log.Printf("Starting IMAP TLS server on %s", *addr)
			if err := srv.ListenAndServeTLS(*addr, *certFile, *keyFile); err != nil {
				log.Fatalf("TLS server error: %v", err)
			}
		}()
	}

	// Start plain text listener
	plainListenAddr := *plainAddr
	if plainListenAddr == "" && (*certFile == "" || *keyFile == "") {
		plainListenAddr = *addr
	}
	if plainListenAddr != "" {
		go func() {
			log.Printf("Starting IMAP plain server on %s", plainListenAddr)
			if err := srv.ListenAndServe(plainListenAddr); err != nil {
				log.Fatalf("Plain server error: %v", err)
			}
		}()
	}

	// Wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Println("Shutting down...")
}
