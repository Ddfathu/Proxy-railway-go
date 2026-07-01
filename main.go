package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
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

	fmt.Printf("Ultra Fast TCP Proxy Server running on port %s\n", port)

	for {
		clientConn, err := listener.Accept()
		if err != nil {
			continue
		}
		go handleRawConnection(clientConn)
	}
}

func handleRawConnection(clientConn net.Conn) {
	defer clientConn.Close()

	// Timeout singkat untuk membaca header awal dari APK VPN
	clientConn.SetReadDeadline(time.Now().Add(5 * time.Second))

	reader := bufio.NewReader(clientConn)
	firstLine, err := reader.ReadString('\n')
	if err != nil {
		return
	}

	// Reset timeout setelah baris pertama terbaca
	clientConn.SetReadDeadline(time.Time{})

	var targetAddr string
	isConnect := false

	// Cek apakah method-nya CONNECT (HTTPS) atau GET/POST (HTTP biasa)
	if strings.HasPrefix(firstLine, "CONNECT") {
		isConnect = true
		parts := strings.Split(firstLine, " ")
		if len(parts) >= 2 {
			targetAddr = parts[1]
		}
	} else {
		// Jika HTTP biasa, cari header Host secara manual di sisa buffer awal
		targetAddr = parseHostFromHeaders(firstLine, reader)
	}

	if targetAddr == "" {
		return
	}

	// Pastikan ada port-nya
	if !strings.Contains(targetAddr, ":") {
		if isConnect {
			targetAddr += ":443"
		} else {
			targetAddr += ":80"
		}
	}

	// Hubungkan langsung ke website target (seperti check-host.net)
	targetConn, err := net.DialTimeout("tcp", targetAddr, 7 * time.Second)
	if err != nil {
		if isConnect {
			clientConn.Write([]byte("HTTP/1.1 503 Service Unavailable\r\n\r\n"))
		}
		return
	}
	defer targetConn.Close()

	if isConnect {
		// Jawab ke APK VPN bahwa tunnel sudah terbentuk
		_, err = clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		if err != nil {
			return
		}
		// Lewati sisa header CONNECT dari APK VPN hingga ketemu baris kosong (\r\n\r\n)
		for {
			line, err := reader.ReadString('\n')
			if err != nil || line == "\r\n" || line == "\n" {
				break
			}
		}
	} else {
		// Jika HTTP biasa, tulis kembali baris pertama dan sisa data yang sudah sempat dibaca reader
		targetConn.Write([]byte(firstLine))
	}

	// Pipa data dua arah secara murni (TCP Passthrough sekelas VLESS)
	errChan := make(chan error, 2)
	go func() {
		_, err := io.Copy(targetConn, reader) // Menguras sisa data di buffer reader
		errChan <- err
	}()
	go func() {
		_, err := io.Copy(clientConn, targetConn)
		errChan <- err
	}()

	<-errChan
}

func parseHostFromHeaders(firstLine string, reader *bufio.Reader) string {
	// Fallback jika HTTP biasa, cari baris "Host: ..."
	for {
		line, err := reader.ReadString('\n')
		if err != nil || line == "\r\n" || line == "\n" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "host:") {
			host := strings.TrimSpace(line[5:])
			return host
		}
	}
	return ""
}
