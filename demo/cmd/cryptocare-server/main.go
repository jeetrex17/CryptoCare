// CryptoCare Fabric-backed local development API. Encrypted content stays off-chain;
// real chaincode and committed organization endorsements enforce workflow state.
package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"cryptocare-demo/internal/fabricledger"
	"cryptocare-demo/internal/httpsvc"
	"cryptocare-demo/internal/store"
)

func main() {
	dbPath := getenv("CRYPTOCARE_DB", "cryptocare-db.json")
	addr := getenv("CRYPTOCARE_ADDR", "127.0.0.1:8080")
	host, _, addressErr := net.SplitHostPort(addr)
	ip := net.ParseIP(host)
	if addressErr != nil || host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		log.Fatal("published-fixture demo must bind a loopback address")
	}
	webDir := os.Getenv("CRYPTOCARE_WEB") // peer UI directory; empty = API only

	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc := httpsvc.New(st, webDir, addr)
	if err := svc.ConfigureKeys(dbPath + ".keys.json"); err != nil {
		log.Fatalf("open synthetic key vault: %v", err)
	}
	config := os.Getenv("CRYPTOCARE_FABRIC_CONFIG")
	if config == "" {
		log.Fatal("CRYPTOCARE_FABRIC_CONFIG is required; start the real network with python3 network/manage.py up/deploy. No simulated ledger fallback is available.")
	}
	ledger, err := fabricledger.Open(config)
	if err != nil {
		log.Fatalf("Fabric configuration: %v", err)
	}
	defer ledger.Close()
	if err = svc.ValidateForMigration(); err != nil {
		log.Fatal(err)
	}
	if err = st.AttachFabric(ledger, os.Getenv("CRYPTOCARE_FABRIC_IMPORT") == "1"); err != nil {
		log.Fatalf("attach real Fabric ledger: %v", err)
	}
	log.Printf("CryptoCare demo policy service on http://%s (db %s)", addr, dbPath)
	log.Printf("DEMO HARNESS: separate synthetic-account sessions, Hyperledger Fabric committed workflow and audit, ciphertext-only storage")
	server := &http.Server{Addr: addr, Handler: svc.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 * 1024}
	log.Fatal(server.ListenAndServe())
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
