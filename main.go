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
		fmt.Printf("Error: %v\n", err)
		return
	}
	defer listener.Close()

	fmt.Printf("Elite TCP Proxy Server running on port %s\n", port)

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

	clientConn.SetReadDeadline(time.Now().Add(15 * time.Second))
	reader := bufio.NewReader(clientConn)
	req, err := http.ReadRequest(reader)
	if err != nil {
		return
	}
	clientConn.SetReadDeadline(time.Time{})

	// HAPUS HEADER PROXY (Biar jadi Elite / Anonymous Proxy)
	// Ini kuncinya biar gak di-drop sama web cek host / cek ip
	req.Header.Del("Proxy-Connection")
	req.Header.Del("Proxy-Authorization")
	req.Header.Del("X-Forwarded-For")
	req.Header.Del("Via")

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

	// Koneksi ke target
	targetConn, err := net.DialTimeout("tcp", targetAddr, 10*time.Second)
	if err != nil {
		if isConnect {
			clientConn.Write([]byte("HTTP/1.1 503 Service Unavailable\r\n\r\n"))
		}
		return
	}
	defer targetConn.Close()

	if isConnect {
		// Kirim respon sukses established ke apk vpn
		_, err = clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		if err != nil {
			return
		}
	} else {
		// Kirim request yang udah dibersihkan headernya (untuk HTTP biasa)
		err = req.Write(targetConn)
		if err != nil {
			return
		}
	}

	// Tunneling data murni
	errChan := make(chan error, 2)
	go func() {
		_, err := io.Copy(targetConn, reader)
		errChan <- err
	}()
	go func() {
		_, err := io.Copy(clientConn, targetConn)
		errChan <- err
	}()

	<-errChan
}
