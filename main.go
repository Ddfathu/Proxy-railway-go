package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

func handleTunneling(w http.ResponseWriter, r *http.Request) {
	// Setup timeout biar koneksi gak gantung
	destConn, err := net.DialTimeout("tcp", r.Host, 10*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	defer destConn.Close()

	// Ambil koneksi mentah (hijack) dari client
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "Hijacking not supported", http.StatusInternalServerError)
		return
	}
	clientConn, _, err := hijacker.Hijack()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	defer clientConn.Close()

	// Kirim status 200 Connection Established ke aplikasi VPN kamu
	clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	// Lakukan copy data dua arah secara murni (TCP Passthrough)
	go func() {
		io.Copy(destConn, clientConn)
	}()
	io.Copy(clientConn, destConn)
}

func handleHTTP(w http.ResponseWriter, r *http.Request) {
	// Menghandle request HTTP biasa jika ada
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	defer resp.Body.Close()
	
	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	server := &http.Server{
		Addr: ":" + port,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodConnect {
				handleTunneling(w, r)
			} else {
				handleHTTP(w, r)
			}
		}),
		// Disable TLS handshake internal agar tidak tabrakan dengan Railway
		TLSConfig: &tls.Config{InsecureSkipVerify: true},
	}

	fmt.Printf("HTTP Tunnel Proxy running on port %s...\n", port)
	if err := server.ListenAndServe(); err != nil {
		fmt.Println("Error starting server:", err)
	}
}
