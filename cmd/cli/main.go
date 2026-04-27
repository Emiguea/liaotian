package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"liaotian/internal/client"
	"liaotian/internal/terminal"
)

var (
	serverAddr = flag.String("server", "localhost:8080", "Server address (TCP)")
	udpAddr    = flag.String("udp", "localhost:8081", "Server address (UDP)")
	useUDP     = flag.Bool("udp", false, "Use UDP protocol")
)

func main() {
	flag.Parse()

	terminal.PrintBanner()

	var connType client.ConnType
	var addr string

	if *useUDP {
		connType = client.ConnTypeUDP
		addr = *udpAddr
		fmt.Printf("[*] 使用 UDP 协议连接: %s\n", addr)
	} else {
		connType = client.ConnTypeTCP
		addr = *serverAddr
		fmt.Printf("[*] 使用 TCP 协议连接: %s\n", addr)
	}

	c := client.NewClient(connType, addr)

	if err := c.Connect(); err != nil {
		fmt.Printf("[!] 连接失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("[*] 连接成功!")
	fmt.Println()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		fmt.Println("\n[*] 正在退出...")
		c.Logout()
		c.Close()
		os.Exit(0)
	}()

	c.RunInteractive()
}
