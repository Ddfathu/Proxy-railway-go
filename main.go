package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	listener, err := net.Listen("tcp", "0.0.0.0:"+port)
	if err != nil {
		fmt.Printf("Error starting listener: %v\n", err)
		return
	}
	defer listener.Close()

	fmt.Printf("TCP Proxy Server running on port %s\n", port)

	for {
		clientConn, err := listener.Accept()
		if err != nil {
			continue
		}
		go handleClient(clientConn)
	}
}

func handleClient(clientConn net.Conn) {
	defer clientConn.Close()

	// Set timeout awal untuk membaca request
	clientConn.SetReadDeadline(time.Now().Add(15 * time.Second))

	reader := bufio.NewReader(clientConn)
	req, err := http.ReadRequest(reader)
	if err != nil {
		return
	}

	// Reset timeout setelah request berhasil dibaca
	clientConn.SetReadDeadline(time.Time{})

	var targetAddr string
	isConnect := req.Method == http.MethodConnect

	if isConnect {
		targetAddr = req.URL.Host
		if !strings.Contains(targetAddr, ":") {
			targetAddr += ":443"
		}
	} else {
		targetAddr = req.Host
		if !strings.Contains(targetAddr, ":") {
			targetAddr += ":80"
		}
	}

	// Dial ke website target (misal: Domainesia)
	targetConn, err := net.DialTimeout("tcp", targetAddr, 10*time.Second)
	if err != nil {
		if isConnect {
			clientConn.Write([]byte("HTTP/1.1 503 Service Unavailable\r\n\r\n"))
		}
		return
	}
	defer targetConn.Close()

	if isConnect {
		// Kirim balik status sukses ke aplikasi VPN
		_, err = clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		if err != nil {
			return
		}
	} else {
		// Jika HTTP biasa, teruskan request awal yang sempat dibaca
		err = req.Write(targetConn)
		if err != nil {
			return
		}
	}

	// Transfer data dua arah secara murni (Tunneling)
	errChan := make(chan error, 2)
	go func() {
		_, err := io.Copy(targetConn, reader) // Gunakan reader agar sisa buffer terbawa
		errChan <- err
	}()
	go func() {
		_, err := io.Copy(clientConn, targetConn)
		errChan <- err
	}()

	<-errChan
}
