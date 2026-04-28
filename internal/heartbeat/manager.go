package heartbeat

import (
	"sync"
	"time"

	"liaotian/internal/protocol"
	"liaotian/internal/session"
)

type HeartbeatManager struct {
	sessionManager *session.Manager
	timeout        time.Duration
	checkInterval  time.Duration
	stopChan       chan struct{}
	mu             sync.Mutex
	handlers       []TimeoutHandler
}

type TimeoutHandler func(sess *session.Session)

func NewHeartbeatManager(sm *session.Manager, timeout, checkInterval time.Duration) *HeartbeatManager {
	return &HeartbeatManager{
		sessionManager: sm,
		timeout:        timeout,
		checkInterval:  checkInterval,
		stopChan:       make(chan struct{}),
		handlers:       make([]TimeoutHandler, 0),
	}
}

func (hm *HeartbeatManager) AddTimeoutHandler(handler TimeoutHandler) {
	hm.mu.Lock()
	defer hm.mu.Unlock()
	hm.handlers = append(hm.handlers, handler)
}

func (hm *HeartbeatManager) Start() {
	go hm.checkLoop()
}

func (hm *HeartbeatManager) Stop() {
	close(hm.stopChan)
}

func (hm *HeartbeatManager) checkLoop() {
	ticker := time.NewTicker(hm.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			hm.checkTimeouts()
		case <-hm.stopChan:
			return
		}
	}
}

func (hm *HeartbeatManager) checkTimeouts() {
	timeoutSessions := hm.sessionManager.GetTimeoutSessions(hm.timeout)

	for _, sess := range timeoutSessions {
		if sess.Conn != nil {
			sess.Conn.Close()
		}

		hm.mu.Lock()
		for _, handler := range hm.handlers {
			handler(sess)
		}
		hm.mu.Unlock()

		hm.sessionManager.Remove(sess.SessionID)
	}
}

func (hm *HeartbeatManager) UpdateHeartbeat(sessionID string) {
	hm.sessionManager.UpdateHeartbeat(sessionID)
}

func (hm *HeartbeatManager) CreateHeartbeatAck() (*protocol.Message, error) {
	return protocol.NewMessage(protocol.TypeHeartbeatAck, nil)
}

func (hm *HeartbeatManager) ParseHeartbeat(msg *protocol.Message) (*protocol.Heartbeat, error) {
	var hb protocol.Heartbeat
	if err := msg.ParsePayload(&hb); err != nil {
		return nil, err
	}
	return &hb, nil
}
