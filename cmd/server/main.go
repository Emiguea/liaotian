package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"liaotian/internal/auth"
	"liaotian/internal/heartbeat"
	"liaotian/internal/messagebus"
	"liaotian/internal/persistence"
	"liaotian/internal/session"
	"liaotian/internal/server"
)

var (
	tcpAddr     = flag.String("tcp", ":8080", "TCP listen address")
	udpAddr     = flag.String("udp", ":8081", "UDP listen address")
	logDir      = flag.String("log", "./logs", "Message log directory")
	hbTimeout   = flag.Duration("timeout", 60*time.Second, "Heartbeat timeout")
	hbInterval  = flag.Duration("interval", 10*time.Second, "Heartbeat check interval")
	bufferSize  = flag.Int("buffer", 100, "Log buffer size")
)

func printBanner() {
	banner := `
██████╗ ███████╗████████╗██████╗  ██████╗ 
██╔══██╗██╔════╝╚══██╔══╝██╔══██╗██╔═══██╗
██████╔╝█████╗     ██║   ██████╔╝██║   ██║
██╔══██╗██╔══╝     ██║   ██╔══██╗██║   ██║
██║  ██║███████╗   ██║   ██║  ██║╚██████╔╝
╚═╝  ╚═╝╚══════╝   ╚═╝   ╚═╝  ╚═╝ ╚═════╝ 
`
	fmt.Println(banner)
	fmt.Println("=== TCP/UDP Concurrent Chat Server ===")
	fmt.Printf("TCP Address: %s\n", *tcpAddr)
	fmt.Printf("UDP Address: %s\n", *udpAddr)
	fmt.Printf("Heartbeat Timeout: %v\n", *hbTimeout)
	fmt.Printf("Heartbeat Interval: %v\n", *hbInterval)
	fmt.Println("=========================================")
}

func main() {
	flag.Parse()

	printBanner()

	userStore := auth.NewMemoryUserStore()
	authManager := auth.NewAuthManager(userStore)

	fmt.Println("[*] Creating default admin user (username: admin, password: admin123)")
	_, err := authManager.Register("admin", "admin123")
	if err != nil {
		fmt.Printf("[!] Failed to create admin user: %v\n", err)
	}

	sessionMgr := session.NewManager()
	msgBus := messagebus.New()
	msgBus.Start()

	logger, err := persistence.NewMessageLogger(*logDir, *bufferSize)
	if err != nil {
		fmt.Printf("[!] Failed to create message logger: %v\n", err)
		os.Exit(1)
	}

	hbMgr := heartbeat.NewHeartbeatManager(sessionMgr, *hbTimeout, *hbInterval)
	hbMgr.AddTimeoutHandler(func(sess *session.Session) {
		fmt.Printf("[!] Session timeout: %s (user: %s)\n", sess.SessionID, sess.Username)
	})
	hbMgr.Start()

	tcpServer := server.NewTCPServer(
		*tcpAddr,
		authManager,
		sessionMgr,
		msgBus,
		hbMgr,
		logger,
	)

	if err := tcpServer.Start(); err != nil {
		fmt.Printf("[!] Failed to start TCP server: %v\n", err)
		os.Exit(1)
	}

	udpServer := server.NewUDPServer(
		*udpAddr,
		authManager,
		sessionMgr,
		msgBus,
		hbMgr,
		logger,
	)

	if err := udpServer.Start(); err != nil {
		fmt.Printf("[!] Failed to start UDP server: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("[*] Server started successfully!")
	fmt.Println("[*] Press Ctrl+C to stop")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	<-sigChan

	fmt.Println("\n[*] Shutting down server...")

	tcpServer.Stop()
	udpServer.Stop()
	hbMgr.Stop()
	msgBus.Stop()
	logger.Close()

	fmt.Println("[*] Server stopped. Goodbye!")
}
