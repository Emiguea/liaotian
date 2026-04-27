package main

import (
	"flag"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"liaotian/internal/protocol"
)

var (
	defaultServer = flag.String("server", "localhost:8080", "Default TCP server address")
)

type GUIClient struct {
	conn       net.Conn
	codec      *protocol.Codec
	username   string
	userID     string
	isLoggedIn bool
	stopChan   chan struct{}
	wg         sync.WaitGroup
	mu         sync.Mutex

	app        fyne.App
	window     fyne.Window
	chatView   *widget.TextGrid
	inputEntry *widget.Entry
	sendBtn    *widget.Button
	userList   *widget.List
	users      []string

	serverEntry *widget.Entry
	usernameEntry *widget.Entry
	passwordEntry *widget.Entry
	loginBtn   *widget.Button
	registerBtn *widget.Button
	statusLabel *widget.Label
}

func NewGUIClient() *GUIClient {
	c := &GUIClient{
		stopChan: make(chan struct{}),
		users:    make([]string, 0),
	}
	return c
}

func (c *GUIClient) Run() {
	c.app = app.New()
	c.app.Settings().SetTheme(theme.DarkTheme())
	c.window = c.app.NewWindow("聊天客户端")
	c.window.Resize(fyne.NewSize(800, 600))

	c.createLoginUI()

	c.window.ShowAndRun()
}

func (c *GUIClient) createLoginUI() {
	c.serverEntry = widget.NewEntry()
	c.serverEntry.SetText(*defaultServer)
	c.serverEntry.SetPlaceHolder("服务器地址 (localhost:8080)")

	c.usernameEntry = widget.NewEntry()
	c.usernameEntry.SetPlaceHolder("用户名")

	c.passwordEntry = widget.NewPasswordEntry()
	c.passwordEntry.SetPlaceHolder("密码")

	c.statusLabel = widget.NewLabel("")

	c.loginBtn = widget.NewButtonWithIcon("登录", theme.LoginIcon(), func() {
		c.doLogin()
	})

	c.registerBtn = widget.NewButtonWithIcon("注册", theme.ContentAddIcon(), func() {
		c.doRegister()
	})

	form := container.NewVBox(
		widget.NewLabel("服务器地址"),
		c.serverEntry,
		widget.NewLabel("用户名"),
		c.usernameEntry,
		widget.NewLabel("密码"),
		c.passwordEntry,
		container.NewHBox(c.loginBtn, c.registerBtn),
		c.statusLabel,
	)

	center := container.NewCenter(container.NewPadded(form))
	c.window.SetContent(center)
}

func (c *GUIClient) createChatUI() {
	c.chatView = widget.NewTextGrid()
	c.chatView.SetStyleRange(0, 0, 0, 0, &widget.CustomTextGridStyle{
		FGColor: theme.PrimaryColor(),
	})

	scrollChat := container.NewScroll(c.chatView)

	c.inputEntry = widget.NewEntry()
	c.inputEntry.SetPlaceHolder("输入消息... (按回车发送, @用户名 发送私聊)")
	c.inputEntry.OnSubmitted = func(text string) {
		c.sendMessage(text)
	}

	c.sendBtn = widget.NewButtonWithIcon("发送", theme.MailSendIcon(), func() {
		c.sendMessage(c.inputEntry.Text)
	})

	c.userList = widget.NewList(
		func() int {
			return len(c.users)
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("template")
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			o.(*widget.Label).SetText(c.users[i])
		},
	)

	sendBox := container.NewBorder(nil, nil, nil, c.sendBtn, c.inputEntry)

	usersLabel := widget.NewLabel("在线用户")
	userPanel := container.NewBorder(usersLabel, nil, nil, nil, c.userList)

	split := container.NewHSplit(scrollChat, userPanel)
	split.SetOffset(0.75)

	content := container.NewBorder(nil, sendBox, nil, nil, split)

	logoutBtn := widget.NewButtonWithIcon("退出登录", theme.LogoutIcon(), func() {
		c.doLogout()
	})

	refreshBtn := widget.NewButtonWithIcon("刷新列表", theme.ViewRefreshIcon(), func() {
		c.requestUserList()
	})

	toolbar := container.NewHBox(logoutBtn, refreshBtn)

	top := container.NewBorder(toolbar, nil, nil, nil,
		widget.NewLabel(fmt.Sprintf("聊天客户端 - %s", c.username)),
	)

	finalContent := container.NewBorder(top, nil, nil, nil, content)

	c.window.SetContent(finalContent)
}

func (c *GUIClient) doLogin() {
	server := c.serverEntry.Text
	username := c.usernameEntry.Text
	password := c.passwordEntry.Text

	if server == "" || username == "" || password == "" {
		c.statusLabel.SetText("请填写所有字段")
		return
	}

	c.statusLabel.SetText("正在连接...")

	var err error
	c.conn, err = net.Dial("tcp", server)
	if err != nil {
		c.statusLabel.SetText(fmt.Sprintf("连接失败: %v", err))
		return
	}

	c.codec = protocol.NewCodec(c.conn, c.conn)

	c.wg.Add(1)
	go c.receiveLoop()

	c.statusLabel.SetText("正在登录...")

	req := &protocol.AuthRequest{
		Username: username,
		Password: password,
	}

	msg, err := protocol.NewMessage(protocol.TypeAuthRequest, req)
	if err != nil {
		c.statusLabel.SetText(fmt.Sprintf("创建消息失败: %v", err))
		c.conn.Close()
		return
	}

	if err := c.codec.Write(msg); err != nil {
		c.statusLabel.SetText(fmt.Sprintf("发送消息失败: %v", err))
		c.conn.Close()
		return
	}
}

func (c *GUIClient) doRegister() {
	server := c.serverEntry.Text
	username := c.usernameEntry.Text
	password := c.passwordEntry.Text

	if server == "" || username == "" || password == "" {
		c.statusLabel.SetText("请填写所有字段")
		return
	}

	c.statusLabel.SetText("正在连接...")

	var err error
	c.conn, err = net.Dial("tcp", server)
	if err != nil {
		c.statusLabel.SetText(fmt.Sprintf("连接失败: %v", err))
		return
	}

	c.codec = protocol.NewCodec(c.conn, c.conn)

	c.statusLabel.SetText("正在注册...")

	req := &protocol.RegisterRequest{
		Username: username,
		Password: password,
	}

	msg, err := protocol.NewMessage(protocol.TypeRegisterRequest, req)
	if err != nil {
		c.statusLabel.SetText(fmt.Sprintf("创建消息失败: %v", err))
		c.conn.Close()
		return
	}

	if err := c.codec.Write(msg); err != nil {
		c.statusLabel.SetText(fmt.Sprintf("发送消息失败: %v", err))
		c.conn.Close()
		return
	}

	go func() {
		c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		resp, err := c.codec.Read()
		if err != nil {
			c.statusLabel.SetText(fmt.Sprintf("读取响应失败: %v", err))
			c.conn.Close()
			return
		}

		if resp.Type == protocol.TypeRegisterResp {
			var regResp protocol.RegisterResponse
			if err := resp.ParsePayload(&regResp); err == nil {
				if regResp.Code == protocol.CodeSuccess {
					c.statusLabel.SetText("注册成功! 请点击登录")
				} else {
					c.statusLabel.SetText(fmt.Sprintf("注册失败: %s", regResp.Message))
				}
			}
		}
		c.conn.Close()
	}()
}

func (c *GUIClient) doLogout() {
	if !c.isLoggedIn {
		return
	}

	msg, _ := protocol.NewMessage(protocol.TypeLogout, nil)
	c.codec.Write(msg)

	c.isLoggedIn = false
	c.username = ""
	c.userID = ""

	close(c.stopChan)
	c.wg.Wait()
	c.conn.Close()

	c.stopChan = make(chan struct{})
	c.createLoginUI()
}

func (c *GUIClient) sendMessage(text string) {
	if !c.isLoggedIn {
		return
	}

	text = strings.TrimSpace(text)
	if text == "" {
		return
	}

	var msg *protocol.Message
	var err error

	if strings.HasPrefix(text, "@") {
		parts := strings.SplitN(text[1:], " ", 2)
		if len(parts) < 2 {
			c.addSystemMessage("用法: @用户名 消息内容")
			return
		}

		toUser := parts[0]
		content := parts[1]

		chatMsg := &protocol.ChatMessage{
			ToUser:  toUser,
			Content: content,
		}

		msg, err = protocol.NewMessage(protocol.TypeChatPrivate, chatMsg)
		if err == nil {
			c.addPrivateMessage("我", toUser, content)
		}
	} else {
		chatMsg := &protocol.ChatMessage{
			Content: text,
		}

		msg, err = protocol.NewMessage(protocol.TypeChatBroadcast, chatMsg)
		if err == nil {
			c.addBroadcastMessage("我", text)
		}
	}

	if err != nil {
		c.addSystemMessage(fmt.Sprintf("创建消息失败: %v", err))
		return
	}

	c.codec.Write(msg)
	c.inputEntry.SetText("")
}

func (c *GUIClient) receiveLoop() {
	defer c.wg.Done()

	for {
		select {
		case <-c.stopChan:
			return
		default:
		}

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
				c.addSystemMessage(fmt.Sprintf("连接断开: %v", err))
				return
			}
		}

		c.handleMessage(msg)
	}
}

func (c *GUIClient) handleMessage(msg *protocol.Message) {
	switch msg.Type {
	case protocol.TypeAuthResponse:
		var resp protocol.AuthResponse
		if err := msg.ParsePayload(&resp); err == nil {
			if resp.Code == protocol.CodeSuccess {
				c.isLoggedIn = true
				c.userID = resp.UserID
				c.username = c.usernameEntry.Text
				c.createChatUI()
				c.requestUserList()
			} else {
				c.statusLabel.SetText(fmt.Sprintf("登录失败: %s", resp.Message))
				c.conn.Close()
			}
		}

	case protocol.TypeChatBroadcast:
		var chatMsg protocol.ChatMessage
		if err := msg.ParsePayload(&chatMsg); err == nil {
			if chatMsg.FromUser != c.username {
				c.addBroadcastMessage(chatMsg.FromUser, chatMsg.Content)
			}
		}

	case protocol.TypeChatPrivate:
		var chatMsg protocol.ChatMessage
		if err := msg.ParsePayload(&chatMsg); err == nil {
			if chatMsg.FromUser != c.username {
				c.addPrivateMessage(chatMsg.FromUser, "我", chatMsg.Content)
			}
		}

	case protocol.TypeUserJoin:
		var event protocol.UserJoinEvent
		if err := msg.ParsePayload(&event); err == nil {
			c.addSystemMessage(fmt.Sprintf("用户 %s 加入了聊天室", event.Username))
			c.requestUserList()
		}

	case protocol.TypeUserLeave:
		var event protocol.UserLeaveEvent
		if err := msg.ParsePayload(&event); err == nil {
			c.addSystemMessage(fmt.Sprintf("用户 %s 离开了聊天室", event.Username))
			c.requestUserList()
		}

	case protocol.TypeUserListResp:
		var resp protocol.UserListResponse
		if err := msg.ParsePayload(&resp); err == nil {
			c.users = make([]string, 0, resp.Total)
			for _, u := range resp.Users {
				c.users = append(c.users, u.Username)
			}
			c.userList.Refresh()
		}

	case protocol.TypeError:
		var errMsg protocol.ErrorMessage
		if err := msg.ParsePayload(&errMsg); err == nil {
			c.addSystemMessage(fmt.Sprintf("错误: %s", errMsg.Message))
		}
	}
}

func (c *GUIClient) requestUserList() {
	if !c.isLoggedIn {
		return
	}

	msg, err := protocol.NewMessage(protocol.TypeUserListReq, nil)
	if err != nil {
		return
	}

	c.codec.Write(msg)
}

func (c *GUIClient) addBroadcastMessage(from, content string) {
	c.addMessage(fmt.Sprintf("[广播] %s: %s\n", from, content), theme.PrimaryColor())
}

func (c *GUIClient) addPrivateMessage(from, to, content string) {
	c.addMessage(fmt.Sprintf("[私聊] %s -> %s: %s\n", from, to, content), theme.WarningColor())
}

func (c *GUIClient) addSystemMessage(text string) {
	c.addMessage(fmt.Sprintf("[系统] %s\n", text), theme.HintColor())
}

func (c *GUIClient) addMessage(text string, color fyne.ThemeColorName) {
	c.mu.Lock()
	defer c.mu.Unlock()

	rows := c.chatView.Rows()
	if rows == 0 {
		c.chatView.SetRow(0, widget.TextGridRow{})
	}

	currentRow := c.chatView.Row(c.chatView.Rows() - 1)
	style := &widget.CustomTextGridStyle{
		FGColor: c.app.Settings().Theme().Color(color, fyne.CurrentApp().Settings().ThemeVariant()),
	}

	for _, ch := range text {
		if ch == '\n' {
			c.chatView.SetRow(c.chatView.Rows(), widget.TextGridRow{})
		} else {
			currentRow.Cells = append(currentRow.Cells, widget.TextGridCell{
				Rune:  ch,
				Style: style,
			})
		}
	}

	c.chatView.SetRow(c.chatView.Rows()-1, currentRow)
	c.chatView.Refresh()
}

func main() {
	flag.Parse()
	client := NewGUIClient()
	client.Run()
}
