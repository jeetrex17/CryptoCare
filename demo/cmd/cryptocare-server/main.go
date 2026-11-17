// CryptoCare demo policy service (HTTP contract v0.1). Ciphertext-only
// storage; browser WebCrypto owns encryption; simulated local hash-chain
// audit; demo separate synthetic-account sessions. Local only: binds 127.0.0.1.
package main

import (
	"log"
	"net/http"
	"os"

	"cryptocare-demo/internal/httpsvc"
	"cryptocare-demo/internal/store"
)

func main() {
	dbPath := getenv("CRYPTOCARE_DB", "cryptocare-db.json")
	addr := getenv("CRYPTOCARE_ADDR", "127.0.0.1:8080")
	webDir := os.Getenv("CRYPTOCARE_WEB") // peer UI directory; empty = API only

	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc := httpsvc.New(st, webDir, addr)
	if err := svc.ConfigureKeys(dbPath + ".keys.json"); err != nil {
		log.Fatalf("open synthetic key vault: %v", err)
	}
	log.Printf("CryptoCare demo policy service on http://%s (db %s)", addr, dbPath)
	log.Printf("DEMO HARNESS: separate synthetic-account sessions, simulated local-hash-chain audit, ciphertext-only storage")
	log.Fatal(http.ListenAndServe(addr, svc.Handler()))
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
