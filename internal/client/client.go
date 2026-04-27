package client

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"liaotian/internal/protocol"
)

type ConnType string

const (
	ConnTypeTCP ConnType = "tcp"
	ConnTypeUDP ConnType = "udp"
)

type Client struct {
	connType   ConnType
	serverAddr string
	conn       net.Conn
	udpConn    *net.UDPConn
	udpAddr    *net.UDPAddr
	codec      *protocol.Codec
	username   string
	userID     string
	isLoggedIn bool
	stopChan   chan struct{}
	wg         sync.WaitGroup
	mu         sync.Mutex
	inputChan  chan string
	hbTicker   *time.Ticker
}

func NewClient(connType ConnType, serverAddr string) *Client {
	return &Client{
		connType:   connType,
		serverAddr: serverAddr,
		stopChan:   make(chan struct{}),
		inputChan:  make(chan string, 10),
	}
}

func (c *Client) Connect() error {
	var err error

	if c.connType == ConnTypeTCP {
		c.conn, err = net.Dial("tcp", c.serverAddr)
		if err != nil {
			return err
		}
		c.codec = protocol.NewCodec(c.conn, c.conn)
	} else {
		udpAddr, err := net.ResolveUDPAddr("udp", c.serverAddr)
		if err != nil {
			return err
		}
		c.udpAddr = udpAddr
		c.udpConn, err = net.DialUDP("udp", nil, udpAddr)
		if err != nil {
			return err
		}
	}

	c.wg.Add(2)
	go c.receiveLoop()
	go c.inputLoop()
	go c.heartbeatLoop()

	return nil
}

func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()

	close(c.stopChan)

	if c.hbTicker != nil {
		c.hbTicker.Stop()
	}

	if c.conn != nil {
		c.conn.Close()
	}
	if c.udpConn != nil {
		c.udpConn.Close()
	}
}

func (c *Client) Wait() {
	c.wg.Wait()
}

func (c *Client) receiveLoop() {
	defer c.wg.Done()

	for {
		select {
		case <-c.stopChan:
			return
		default:
		}

		if c.connType == ConnTypeTCP {
			c.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
			msg, err := c.codec.Read()
			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					continue
				}
				select {
				case <-c.stopChan:
					return
				default:
					fmt.Printf("\n[!] Connection error: %v\n", err)
					os.Exit(1)
				}
			}
			c.handleMessage(msg)
		} else {
			buffer := make([]byte, 65535)
			c.udpConn.SetReadDeadline(time.Now().Add(1 * time.Second))
			n, _, err := c.udpConn.ReadFromUDP(buffer)
			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					continue
				}
				select {
				case <-c.stopChan:
					return
				default:
					fmt.Printf("\n[!] Connection error: %v\n", err)
					os.Exit(1)
				}
			}

			msg, err := protocol.DecodeUDP(buffer[:n])
			if err != nil {
				continue
			}
			c.handleMessage(msg)
		}
	}
}

func (c *Client) inputLoop() {
	defer c.wg.Done()

	scanner := bufio.NewScanner(os.Stdin)
	for {
		select {
		case <-c.stopChan:
			return
		default:
		}

		if scanner.Scan() {
			line := scanner.Text()
			select {
			case c.inputChan <- line:
			case <-c.stopChan:
				return
			}
		}
	}
}

func (c *Client) heartbeatLoop() {
	c.hbTicker = time.NewTicker(30 * time.Second)
	defer c.hbTicker.Stop()

	for {
		select {
		case <-c.hbTicker.C:
			if c.isLoggedIn {
				c.sendHeartbeat()
			}
		case <-c.stopChan:
			return
		}
	}
}

func (c *Client) sendHeartbeat() {
	hb := &protocol.Heartbeat{
		UserID: c.userID,
		Seq:    uint32(time.Now().Unix()),
	}

	msg, err := protocol.NewMessage(protocol.TypeHeartbeat, hb)
	if err != nil {
		return
	}

	if c.connType == ConnTypeTCP {
		c.codec.Write(msg)
	} else {
		data, _ := protocol.EncodeUDP(msg)
		c.udpConn.Write(data)
	}
}

func (c *Client) handleMessage(msg *protocol.Message) {
	switch msg.Type {
	case protocol.TypeChatBroadcast:
		var chatMsg protocol.ChatMessage
		if err := msg.ParsePayload(&chatMsg); err == nil {
			fmt.Printf("\r[广播] [%s] %s: %s\n", chatMsg.Time, chatMsg.FromUser, chatMsg.Content)
			fmt.Print("> ")
		}

	case protocol.TypeChatPrivate:
		var chatMsg protocol.ChatMessage
		if err := msg.ParsePayload(&chatMsg); err == nil {
			if chatMsg.FromUser == c.username {
				fmt.Printf("\r[私聊] 你 -> %s: %s\n", chatMsg.ToUser, chatMsg.Content)
			} else {
				fmt.Printf("\r[私聊] [%s] %s: %s\n", chatMsg.Time, chatMsg.FromUser, chatMsg.Content)
			}
			fmt.Print("> ")
		}

	case protocol.TypeUserJoin:
		var event protocol.UserJoinEvent
		if err := msg.ParsePayload(&event); err == nil {
			fmt.Printf("\r[系统] 用户 %s 加入了聊天室\n", event.Username)
			fmt.Print("> ")
		}

	case protocol.TypeUserLeave:
		var event protocol.UserLeaveEvent
		if err := msg.ParsePayload(&event); err == nil {
			fmt.Printf("\r[系统] 用户 %s 离开了聊天室 (%s)\n", event.Username, event.Reason)
			fmt.Print("> ")
		}

	case protocol.TypeUserListResp:
		var resp protocol.UserListResponse
		if err := msg.ParsePayload(&resp); err == nil {
			fmt.Printf("\r[在线用户] 共 %d 人:\n", resp.Total)
			for _, u := range resp.Users {
				fmt.Printf("  - %s\n", u.Username)
			}
			fmt.Print("> ")
		}

	case protocol.TypeHeartbeatAck:
	case protocol.TypeAuthResponse:
		var resp protocol.AuthResponse
		if err := msg.ParsePayload(&resp); err == nil {
			if resp.Code == protocol.CodeSuccess {
				c.isLoggedIn = true
				c.userID = resp.UserID
				fmt.Printf("\r[*] 登录成功! 用户ID: %s\n", resp.UserID)
			} else {
				fmt.Printf("\r[!] 登录失败: %s\n", resp.Message)
			}
			fmt.Print("> ")
		}

	case protocol.TypeRegisterResp:
		var resp protocol.RegisterResponse
		if err := msg.ParsePayload(&resp); err == nil {
			if resp.Code == protocol.CodeSuccess {
				fmt.Printf("\r[*] 注册成功! 请使用 /login 命令登录\n")
			} else {
				fmt.Printf("\r[!] 注册失败: %s\n", resp.Message)
			}
			fmt.Print("> ")
		}

	case protocol.TypeError:
		var errMsg protocol.ErrorMessage
		if err := msg.ParsePayload(&errMsg); err == nil {
			fmt.Printf("\r[错误] %s\n", errMsg.Message)
			fmt.Print("> ")
		}
	}
}

func (c *Client) SendMessage(msg *protocol.Message) error {
	if c.connType == ConnTypeTCP {
		return c.codec.Write(msg)
	} else {
		data, err := protocol.EncodeUDP(msg)
		if err != nil {
			return err
		}
		_, err = c.udpConn.Write(data)
		return err
	}
}

func (c *Client) Register(username, password string) error {
	req := &protocol.RegisterRequest{
		Username: username,
		Password: password,
	}

	msg, err := protocol.NewMessage(protocol.TypeRegisterRequest, req)
	if err != nil {
		return err
	}

	return c.SendMessage(msg)
}

func (c *Client) Login(username, password string) error {
	req := &protocol.AuthRequest{
		Username: username,
		Password: password,
	}

	msg, err := protocol.NewMessage(protocol.TypeAuthRequest, req)
	if err != nil {
		return err
	}

	c.username = username
	return c.SendMessage(msg)
}

func (c *Client) SendBroadcast(content string) error {
	if !c.isLoggedIn {
		return fmt.Errorf("not logged in")
	}

	chatMsg := &protocol.ChatMessage{
		Content: content,
	}

	msg, err := protocol.NewMessage(protocol.TypeChatBroadcast, chatMsg)
	if err != nil {
		return err
	}

	return c.SendMessage(msg)
}

func (c *Client) SendPrivate(toUser, content string) error {
	if !c.isLoggedIn {
		return fmt.Errorf("not logged in")
	}

	chatMsg := &protocol.ChatMessage{
		ToUser:  toUser,
		Content: content,
	}

	msg, err := protocol.NewMessage(protocol.TypeChatPrivate, chatMsg)
	if err != nil {
		return err
	}

	return c.SendMessage(msg)
}

func (c *Client) RequestUserList() error {
	if !c.isLoggedIn {
		return fmt.Errorf("not logged in")
	}

	msg, err := protocol.NewMessage(protocol.TypeUserListReq, nil)
	if err != nil {
		return err
	}

	return c.SendMessage(msg)
}

func (c *Client) Logout() error {
	if !c.isLoggedIn {
		return nil
	}

	msg, err := protocol.NewMessage(protocol.TypeLogout, nil)
	if err != nil {
		return err
	}

	return c.SendMessage(msg)
}

func (c *Client) RunInteractive() {
	fmt.Println("=== 欢迎使用聊天客户端 ===")
	fmt.Println("命令列表:")
	fmt.Println("  /register <用户名> <密码> - 注册新用户")
	fmt.Println("  /login <用户名> <密码>    - 登录")
	fmt.Println("  /logout                   - 退出登录")
	fmt.Println("  /users                    - 查看在线用户")
	fmt.Println("  /msg <用户名> <内容>      - 发送私聊消息")
	fmt.Println("  /help                     - 显示帮助信息")
	fmt.Println("  /quit                     - 退出程序")
	fmt.Println("直接输入文本发送广播消息")
	fmt.Println("===========================")

	for {
		select {
		case <-c.stopChan:
			return
		default:
		}

		fmt.Print("> ")
		select {
		case line := <-c.inputChan:
			c.processInput(line)
		case <-c.stopChan:
			return
		}
	}
}

func (c *Client) processInput(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}

	parts := strings.Fields(line)

	if len(parts) == 0 {
		return
	}

	switch parts[0] {
	case "/help":
		fmt.Println("命令列表:")
		fmt.Println("  /register <用户名> <密码> - 注册新用户")
		fmt.Println("  /login <用户名> <密码>    - 登录")
		fmt.Println("  /logout                   - 退出登录")
		fmt.Println("  /users                    - 查看在线用户")
		fmt.Println("  /msg <用户名> <内容>      - 发送私聊消息")
		fmt.Println("  /help                     - 显示帮助信息")
		fmt.Println("  /quit                     - 退出程序")
		fmt.Println("直接输入文本发送广播消息")

	case "/quit":
		c.Logout()
		c.Close()
		os.Exit(0)

	case "/register":
		if len(parts) < 3 {
			fmt.Println("用法: /register <用户名> <密码>")
			return
		}
		c.Register(parts[1], parts[2])

	case "/login":
		if len(parts) < 3 {
			fmt.Println("用法: /login <用户名> <密码>")
			return
		}
		c.Login(parts[1], parts[2])

	case "/logout":
		c.Logout()
		c.isLoggedIn = false
		c.username = ""
		fmt.Println("已退出登录")

	case "/users":
		c.RequestUserList()

	case "/msg":
		if len(parts) < 3 {
			fmt.Println("用法: /msg <用户名> <内容>")
			return
		}
		toUser := parts[1]
		content := strings.Join(parts[2:], " ")
		c.SendPrivate(toUser, content)

	default:
		if strings.HasPrefix(line, "/") {
			fmt.Println("未知命令，输入 /help 查看帮助")
			return
		}
		c.SendBroadcast(line)
	}
}
