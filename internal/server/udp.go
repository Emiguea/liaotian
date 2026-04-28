package server

import (
	"fmt"
	"net"
	"sync"
	"time"

	"liaotian/internal/auth"
	"liaotian/internal/heartbeat"
	"liaotian/internal/messagebus"
	"liaotian/internal/persistence"
	"liaotian/internal/protocol"
	"liaotian/internal/session"
)

type UDPServer struct {
	addr        string
	conn        *net.UDPConn
	authManager *auth.AuthManager
	sessionMgr  *session.Manager
	messageBus  *messagebus.MessageBus
	heartbeatMgr *heartbeat.HeartbeatManager
	logger      *persistence.MessageLogger
	stopChan    chan struct{}

	addrToSession sync.Map
}

func NewUDPServer(
	addr string,
	authMgr *auth.AuthManager,
	sessionMgr *session.Manager,
	msgBus *messagebus.MessageBus,
	hbMgr *heartbeat.HeartbeatManager,
	logger *persistence.MessageLogger,
) *UDPServer {
	return &UDPServer{
		addr:         addr,
		authManager:  authMgr,
		sessionMgr:   sessionMgr,
		messageBus:   msgBus,
		heartbeatMgr: hbMgr,
		logger:       logger,
		stopChan:     make(chan struct{}),
	}
}

func (s *UDPServer) Start() error {
	udpAddr, err := net.ResolveUDPAddr("udp", s.addr)
	if err != nil {
		return err
	}

	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return err
	}
	s.conn = conn

	fmt.Printf("[UDP] Server listening on %s\n", s.addr)

	go s.receiveLoop()

	return nil
}

func (s *UDPServer) Stop() {
	close(s.stopChan)
	if s.conn != nil {
		s.conn.Close()
	}
}

func (s *UDPServer) receiveLoop() {
	buffer := make([]byte, 65535)

	for {
		select {
		case <-s.stopChan:
			return
		default:
		}

		s.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		n, clientAddr, err := s.conn.ReadFromUDP(buffer)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			select {
			case <-s.stopChan:
				return
			default:
				continue
			}
		}

		data := make([]byte, n)
		copy(data, buffer[:n])

		go s.handlePacket(data, clientAddr)
	}
}

func (s *UDPServer) handlePacket(data []byte, clientAddr *net.UDPAddr) {
	msg, err := protocol.DecodeUDP(data)
	if err != nil {
		return
	}

	addrKey := clientAddr.String()

	var sess *session.Session
	if sessVal, ok := s.addrToSession.Load(addrKey); ok {
		sess = sessVal.(*session.Session)
	} else {
		sess = &session.Session{
			ConnType:      session.ConnTypeUDP,
			UDPAddr:       clientAddr,
			ConnectedAt:   time.Now(),
			LastHeartbeat: time.Now(),
		}
		s.sessionMgr.Add(sess)
		s.addrToSession.Store(addrKey, sess)
		fmt.Printf("[UDP] New connection from %s, session: %s\n", clientAddr, sess.SessionID)
	}

	if err := s.handleMessage(sess, msg); err != nil {
		fmt.Printf("[UDP] Handle message error: %v\n", err)
	}
}

func (s *UDPServer) handleMessage(sess *session.Session, msg *protocol.Message) error {
	switch msg.Type {
	case protocol.TypeRegisterRequest:
		return s.handleRegister(sess, msg)
	case protocol.TypeAuthRequest:
		return s.handleAuth(sess, msg)
	case protocol.TypeChatBroadcast:
		return s.handleChatBroadcast(sess, msg)
	case protocol.TypeChatPrivate:
		return s.handleChatPrivate(sess, msg)
	case protocol.TypeHeartbeat:
		return s.handleHeartbeat(sess, msg)
	case protocol.TypeUserListReq:
		return s.handleUserList(sess, msg)
	case protocol.TypeLogout:
		return s.handleLogout(sess, msg)
	default:
		return s.sendError(sess, protocol.CodeInvalidFormat, "unknown message type")
	}
}

func (s *UDPServer) handleRegister(sess *session.Session, msg *protocol.Message) error {
	var req protocol.RegisterRequest
	if err := msg.ParsePayload(&req); err != nil {
		return s.sendError(sess, protocol.CodeInvalidFormat, "invalid register request")
	}

	user, err := s.authManager.Register(req.Username, req.Password)
	resp := &protocol.RegisterResponse{}

	if err != nil {
		if err == auth.ErrUserExists {
			resp.Code = protocol.CodeUserExists
			resp.Message = "username already exists"
		} else {
			resp.Code = protocol.CodeServerError
			resp.Message = err.Error()
		}
	} else {
		resp.Code = protocol.CodeSuccess
		resp.Message = "registration successful"
		fmt.Printf("[UDP] User registered: %s (%s)\n", user.Username, user.UserID)
	}

	respMsg, err := protocol.NewMessage(protocol.TypeRegisterResp, resp)
	if err != nil {
		return err
	}

	return s.sendToSession(sess, respMsg)
}

func (s *UDPServer) handleAuth(sess *session.Session, msg *protocol.Message) error {
	var req protocol.AuthRequest
	if err := msg.ParsePayload(&req); err != nil {
		return s.sendError(sess, protocol.CodeInvalidFormat, "invalid auth request")
	}

	resp := &protocol.AuthResponse{}

	if sess.IsAuthenticated {
		resp.Code = protocol.CodeAlreadyLogged
		resp.Message = "already logged in"
	} else {
		user, err := s.authManager.Login(req.Username, req.Password)
		if err != nil {
			if err == auth.ErrUserNotFound {
				resp.Code = protocol.CodeUserNotFound
				resp.Message = "user not found"
			} else if err == auth.ErrInvalidPassword {
				resp.Code = protocol.CodeInvalidCreds
				resp.Message = "invalid credentials"
			} else {
				resp.Code = protocol.CodeServerError
				resp.Message = "server error"
			}
		} else {
			if existingSess, exists := s.sessionMgr.GetByUsername(user.Username); exists && existingSess.SessionID != sess.SessionID {
				s.handleDisconnect(existingSess, "login elsewhere")
			}

			s.sessionMgr.Authenticate(sess.SessionID, user.UserID, user.Username)
			s.messageBus.Subscribe(user.UserID, user.Username)

			resp.Code = protocol.CodeSuccess
			resp.Message = "login successful"
			resp.UserID = user.UserID

			fmt.Printf("[UDP] User authenticated: %s (%s)\n", user.Username, user.UserID)
			s.logger.LogUserJoin(user.UserID, user.Username)

			go s.broadcastUserJoin(user.Username)
		}
	}

	respMsg, err := protocol.NewMessage(protocol.TypeAuthResponse, resp)
	if err != nil {
		return err
	}

	return s.sendToSession(sess, respMsg)
}

func (s *UDPServer) handleChatBroadcast(sess *session.Session, msg *protocol.Message) error {
	if !sess.IsAuthenticated {
		return s.sendError(sess, protocol.CodeNotLoggedIn, "not logged in")
	}

	var chatMsg protocol.ChatMessage
	if err := msg.ParsePayload(&chatMsg); err != nil {
		return s.sendError(sess, protocol.CodeInvalidFormat, "invalid chat message")
	}

	chatMsg.FromUser = sess.Username
	chatMsg.Time = time.Now().Format("15:04:05")

	broadcastMsg, err := protocol.NewMessage(protocol.TypeChatBroadcast, chatMsg)
	if err != nil {
		return err
	}

	s.sessionMgr.BroadcastExcept(broadcastMsg, sess.SessionID)

	s.logger.LogChatMessage(sess.Username, "", chatMsg.Content, protocol.TypeChatBroadcast)

	fmt.Printf("[UDP] Broadcast from %s: %s\n", sess.Username, chatMsg.Content)
	return nil
}

func (s *UDPServer) handleChatPrivate(sess *session.Session, msg *protocol.Message) error {
	if !sess.IsAuthenticated {
		return s.sendError(sess, protocol.CodeNotLoggedIn, "not logged in")
	}

	var chatMsg protocol.ChatMessage
	if err := msg.ParsePayload(&chatMsg); err != nil {
		return s.sendError(sess, protocol.CodeInvalidFormat, "invalid chat message")
	}

	chatMsg.FromUser = sess.Username
	chatMsg.Time = time.Now().Format("15:04:05")

	targetSess, exists := s.sessionMgr.GetByUsername(chatMsg.ToUser)
	if !exists {
		return s.sendError(sess, protocol.CodeUserNotFound, "user not online")
	}

	privateMsg, err := protocol.NewMessage(protocol.TypeChatPrivate, chatMsg)
	if err != nil {
		return err
	}

	if targetSess.ConnType == session.ConnTypeTCP {
		if err := targetSess.Codec.Write(privateMsg); err != nil {
			return err
		}
	} else {
		if err := s.sendToSession(targetSess, privateMsg); err != nil {
			return err
		}
	}

	if err := s.sendToSession(sess, privateMsg); err != nil {
		return err
	}

	s.logger.LogChatMessage(sess.Username, chatMsg.ToUser, chatMsg.Content, protocol.TypeChatPrivate)

	fmt.Printf("[UDP] Private from %s to %s: %s\n", sess.Username, chatMsg.ToUser, chatMsg.Content)
	return nil
}

func (s *UDPServer) handleHeartbeat(sess *session.Session, msg *protocol.Message) error {
	s.heartbeatMgr.UpdateHeartbeat(sess.SessionID)

	ack, err := s.heartbeatMgr.CreateHeartbeatAck()
	if err != nil {
		return err
	}

	return s.sendToSession(sess, ack)
}

func (s *UDPServer) handleUserList(sess *session.Session, msg *protocol.Message) error {
	if !sess.IsAuthenticated {
		return s.sendError(sess, protocol.CodeNotLoggedIn, "not logged in")
	}

	users := s.sessionMgr.ListAuthenticated()
	userList := make([]protocol.UserInfo, 0, len(users))

	for _, u := range users {
		userList = append(userList, protocol.UserInfo{
			UserID:   u.UserID,
			Username: u.Username,
			Status:   "online",
		})
	}

	resp := &protocol.UserListResponse{
		Users: userList,
		Total: len(userList),
	}

	respMsg, err := protocol.NewMessage(protocol.TypeUserListResp, resp)
	if err != nil {
		return err
	}

	return s.sendToSession(sess, respMsg)
}

func (s *UDPServer) handleLogout(sess *session.Session, msg *protocol.Message) error {
	if !sess.IsAuthenticated {
		return s.sendError(sess, protocol.CodeNotLoggedIn, "not logged in")
	}

	s.handleDisconnect(sess, "logout")
	return nil
}

func (s *UDPServer) handleDisconnect(sess *session.Session, reason string) {
	if sess.IsAuthenticated {
		fmt.Printf("[UDP] User %s disconnected: %s\n", sess.Username, reason)
		s.messageBus.Unsubscribe(sess.UserID)
		s.logger.LogUserLeave(sess.UserID, sess.Username, reason)

		go s.broadcastUserLeave(sess.Username, reason)
	} else {
		fmt.Printf("[UDP] Session %s disconnected: %s\n", sess.SessionID, reason)
	}

	s.addrToSession.Delete(sess.UDPAddr.String())
	s.sessionMgr.Remove(sess.SessionID)
}

func (s *UDPServer) broadcastUserJoin(username string) {
	event := &protocol.UserJoinEvent{
		Username: username,
		Time:     time.Now().Format("15:04:05"),
	}

	msg, err := protocol.NewMessage(protocol.TypeUserJoin, event)
	if err != nil {
		return
	}

	s.sessionMgr.Broadcast(msg)
}

func (s *UDPServer) broadcastUserLeave(username, reason string) {
	event := &protocol.UserLeaveEvent{
		Username: username,
		Reason:   reason,
		Time:     time.Now().Format("15:04:05"),
	}

	msg, err := protocol.NewMessage(protocol.TypeUserLeave, event)
	if err != nil {
		return
	}

	s.sessionMgr.Broadcast(msg)
}

func (s *UDPServer) sendError(sess *session.Session, code protocol.ResponseCode, message string) error {
	errMsg := &protocol.ErrorMessage{
		Code:    code,
		Message: message,
	}

	msg, err := protocol.NewMessage(protocol.TypeError, errMsg)
	if err != nil {
		return err
	}

	return s.sendToSession(sess, msg)
}

func (s *UDPServer) sendToSession(sess *session.Session, msg *protocol.Message) error {
	if sess.UDPAddr == nil {
		return nil
	}

	data, err := protocol.EncodeUDP(msg)
	if err != nil {
		return err
	}

	_, err = s.conn.WriteToUDP(data, sess.UDPAddr)
	return err
}
