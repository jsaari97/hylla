// Command inventory-server tests inventory and optional sample delivery over HTTPS.
package main

import (
	"bufio"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"
	"uuid"

	"github.com/jsaari97/hylla/internal/kobo/pairing"
	"github.com/jsaari97/hylla/internal/kobo/wifi"
)

func receiver(key string, sample []byte, report func(wifi.Inventory)) http.Handler {
	return newSession(sample).handler(key, sample, report)
}

func (s *session) handler(key string, sample []byte, report func(wifi.Inventory)) http.Handler {
	return s.routes(func(header string) bool {
		return subtle.ConstantTimeCompare([]byte(header), []byte("Bearer "+key)) == 1
	}, sample, report)
}

func (s *session) routes(authorize func(string) bool, sample []byte, report func(wifi.Inventory)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/removal", func(w http.ResponseWriter, r *http.Request) {
		cmd := s.claim()
		if cmd == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		log.Print("Issued sample removal")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(cmd)
	})
	mux.HandleFunc("GET /v1/sample", func(w http.ResponseWriter, r *http.Request) {
		if !s.offer(r.Method == http.MethodGet) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(sample)))
		w.Header().Set("X-Hylla-SHA256", s.digest)
		if r.Method == http.MethodGet {
			log.Printf("Sending sample (%d bytes)", len(sample))
			w.Write(sample)
		}
	})
	mux.HandleFunc("POST /v1/inventory", func(w http.ResponseWriter, r *http.Request) {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		dec.DisallowUnknownFields()
		var inv wifi.Inventory
		if dec.Decode(&inv) != nil || dec.Decode(new(any)) != io.EOF || inv.IDs == nil || !slices.IsSorted(inv.IDs) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for i, id := range inv.IDs {
			parsed, err := uuid.Parse(id)
			if err != nil || parsed.String() != id || (i > 0 && inv.IDs[i-1] == id) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		if !s.accept(inv) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if inv.Result != "" {
			log.Print(inv.Result)
		}
		report(inv)
		w.WriteHeader(http.StatusNoContent)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorize(r.Header.Get("Authorization")) {
			log.Print("Rejected request. Reader key is invalid or revoked.")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func serve(address, path string, send bool) error {
	var sample []byte
	if send {
		var err error
		sample, err = sampleBook()
		if err != nil {
			return err
		}
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	addr := listener.Addr().(*net.TCPAddr)
	if addr.IP.IsUnspecified() {
		return errors.New("select a specific local IP address")
	}
	der, priv, err := pairing.NewCertificate(addr.IP, time.Now().Add(24*time.Hour))
	if err != nil {
		return err
	}
	p := wifi.Pairing{Address: addr.AddrPort(), Certificate: der, Key: rand.Text()}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(p)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	session := newSession(sample)
	if send {
		go func() {
			scanner := bufio.NewScanner(os.Stdin)
			for scanner.Scan() {
				if scanner.Text() == "remove" && session.queueRemoval() {
					log.Print("Queued sample removal")
				} else {
					log.Print("No action. Enter remove after a verified Wi-Fi transfer.")
				}
			}
		}()
	}
	return listen(listener, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}, session.handler(p.Key, sample, logInventory))
}

func logInventory(inv wifi.Inventory) { log.Printf("Managed IDs (%d) %v", len(inv.IDs), inv.IDs) }

func servePaired(id string) error {
	store, err := pairing.Local()
	if err != nil {
		return err
	}
	server, err := store.Load(id)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", server.Address.String())
	if err != nil {
		return err
	}
	defer listener.Close()
	return listen(listener, server.Certificate, newSession(nil).routes(server.Authorize, nil, logInventory))
}

func listen(listener net.Listener, cert tls.Certificate, handler http.Handler) error {
	server := http.Server{
		Handler:      handler,
		TLSConfig:    &tls.Config{Certificates: []tls.Certificate{cert}},
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}
	log.Printf("Listening on %s", listener.Addr())
	return server.ServeTLS(listener, "", "")
}

func main() {
	address := flag.String("listen", "127.0.0.1:0", "local IP and port")
	path := flag.String("pairing", "", "new test pairing file outside the repository")
	send := flag.Bool("send-sample", false, "offer Hylla Transfer 2.1 once")
	paired := flag.String("paired", "", "use an existing USB pairing ID for inventory")
	flag.Parse()
	if *paired != "" {
		if flag.NFlag() != 1 {
			log.Fatal("use -paired alone")
		}
		if err := servePaired(*paired); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *path == "" {
		log.Fatal("specify -pairing")
	}
	if err := serve(*address, *path, *send); err != nil {
		log.Fatal(err)
	}
}
