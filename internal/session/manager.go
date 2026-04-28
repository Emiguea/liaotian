package session

import (
	"net"
	"sync"
	"time"

	"liaotian/internal/protocol"
)

type ConnType string

const (
	ConnTypeTCP ConnType = "tcp"
	ConnTypeUDP ConnType = "udp"
)

type Session struct {
	SessionID         string
	UserID            string
	Username          string
	Conn              net.Conn
	ConnType          ConnType
	UDPAddr           *net.UDPAddr
	Codec             *protocol.Codec
	LastHeartbeat     time.Time
	ConnectedAt       time.Time
	IsAuthenticated   bool
}

type Manager struct {
	mu                 sync.Mutex
	sessionsByID       sync.Map
	sessionsByUserID   sync.Map
	sessionsByUsername sync.Map
	sessionsByUDPAddr  sync.Map
}

func NewManager() *Manager {
	return &Manager{}
}

func generateSessionID() string {
	return time.Now().Format("20060102150405") + "-" + randomString(8)
}

func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	bytes := make([]byte, n)
	for i := range bytes {
		bytes[i] = letters[time.Now().UnixNano()%int64(len(letters))]
	}
	return string(bytes)
}

func (m *Manager) Add(session *Session) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if session.SessionID == "" {
		session.SessionID = generateSessionID()
	}

	m.sessionsByID.Store(session.SessionID, session)
	if session.UserID != "" {
		m.sessionsByUserID.Store(session.UserID, session)
	}
	if session.Username != "" {
		m.sessionsByUsername.Store(session.Username, session)
	}
	if session.ConnType == ConnTypeUDP && session.UDPAddr != nil {
		m.sessionsByUDPAddr.Store(session.UDPAddr.String(), session)
	}
}

func (m *Manager) Remove(sessionID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if session, ok := m.sessionsByID.Load(sessionID); ok {
		s := session.(*Session)
		m.sessionsByID.Delete(sessionID)
		if s.UserID != "" {
			m.sessionsByUserID.Delete(s.UserID)
		}
		if s.Username != "" {
			m.sessionsByUsername.Delete(s.Username)
		}
		if s.ConnType == ConnTypeUDP && s.UDPAddr != nil {
			m.sessionsByUDPAddr.Delete(s.UDPAddr.String())
		}
	}
}

func (m *Manager) GetByID(sessionID string) (*Session, bool) {
	if session, ok := m.sessionsByID.Load(sessionID); ok {
		return session.(*Session), true
	}
	return nil, false
}

func (m *Manager) GetByUserID(userID string) (*Session, bool) {
	if session, ok := m.sessionsByUserID.Load(userID); ok {
		return session.(*Session), true
	}
	return nil, false
}

func (m *Manager) GetByUsername(username string) (*Session, bool) {
	if session, ok := m.sessionsByUsername.Load(username); ok {
		return session.(*Session), true
	}
	return nil, false
}

func (m *Manager) GetByUDPAddr(addr string) (*Session, bool) {
	if session, ok := m.sessionsByUDPAddr.Load(addr); ok {
		return session.(*Session), true
	}
	return nil, false
}

func (m *Manager) Authenticate(sessionID, userID, username string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if session, ok := m.sessionsByID.Load(sessionID); ok {
		s := session.(*Session)
		s.UserID = userID
		s.Username = username
		s.IsAuthenticated = true
		s.LastHeartbeat = time.Now()

		m.sessionsByUserID.Store(userID, s)
		m.sessionsByUsername.Store(username, s)
	}
}

func (m *Manager) UpdateHeartbeat(sessionID string) {
	if session, ok := m.sessionsByID.Load(sessionID); ok {
		s := session.(*Session)
		s.LastHeartbeat = time.Now()
	}
}

func (m *Manager) Count() int {
	count := 0
	m.sessionsByID.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	return count
}

func (m *Manager) ListAll() []*Session {
	var sessions []*Session
	m.sessionsByID.Range(func(_, value interface{}) bool {
		sessions = append(sessions, value.(*Session))
		return true
	})
	return sessions
}

func (m *Manager) ListAuthenticated() []*Session {
	var sessions []*Session
	m.sessionsByID.Range(func(_, value interface{}) bool {
		s := value.(*Session)
		if s.IsAuthenticated {
			sessions = append(sessions, s)
		}
		return true
	})
	return sessions
}

func (m *Manager) GetTimeoutSessions(timeout time.Duration) []*Session {
	var sessions []*Session
	deadline := time.Now().Add(-timeout)
	m.sessionsByID.Range(func(_, value interface{}) bool {
		s := value.(*Session)
		if s.LastHeartbeat.Before(deadline) {
			sessions = append(sessions, s)
		}
		return true
	})
	return sessions
}

func (m *Manager) Broadcast(msg *protocol.Message) {
	m.sessionsByID.Range(func(_, value interface{}) bool {
		s := value.(*Session)
		if s.IsAuthenticated && s.ConnType == ConnTypeTCP && s.Codec != nil {
			_ = s.Codec.Write(msg)
		}
		return true
	})
}

func (m *Manager) BroadcastExcept(msg *protocol.Message, excludeSessionID string) {
	m.sessionsByID.Range(func(_, value interface{}) bool {
		s := value.(*Session)
		if s.SessionID != excludeSessionID && s.IsAuthenticated && s.ConnType == ConnTypeTCP && s.Codec != nil {
			_ = s.Codec.Write(msg)
		}
		return true
	})
}

func (m *Manager) SendToUser(username string, msg *protocol.Message) bool {
	if session, ok := m.sessionsByUsername.Load(username); ok {
		s := session.(*Session)
		if s.ConnType == ConnTypeTCP && s.Codec != nil {
			err := s.Codec.Write(msg)
			return err == nil
		}
	}
	return false
}

func (m *Manager) GetOrCreateUDP(udpAddr *net.UDPAddr) *Session {
	addrKey := udpAddr.String()

	if sess, ok := m.GetByUDPAddr(addrKey); ok {
		return sess
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if sess, ok := m.sessionsByUDPAddr.Load(addrKey); ok {
		return sess.(*Session)
	}

	sess := &Session{
		ConnType:      ConnTypeUDP,
		UDPAddr:       udpAddr,
		ConnectedAt:   time.Now(),
		LastHeartbeat: time.Now(),
	}
	sess.SessionID = generateSessionID()

	m.sessionsByID.Store(sess.SessionID, sess)
	m.sessionsByUDPAddr.Store(addrKey, sess)

	return sess
}
