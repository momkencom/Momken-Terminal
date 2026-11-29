package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/httpapi"
)

func main() {
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}
	server := &http.Server{
		Addr: addr, Handler: httpapi.New(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Momken Terminal API listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}
