package persistence

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"liaotian/internal/protocol"
)

type LogEntry struct {
	ID        string              `json:"id"`
	Type      protocol.MessageType `json:"type"`
	FromUser  string              `json:"from_user"`
	ToUser    string              `json:"to_user,omitempty"`
	Content   string              `json:"content"`
	Timestamp string              `json:"timestamp"`
}

type MessageLogger struct {
	logDir     string
	currentFile *os.File
	mu         sync.Mutex
	buffer     []*LogEntry
	bufferSize int
	flushTicker *time.Ticker
	stopChan    chan struct{}
}

func NewMessageLogger(logDir string, bufferSize int) (*MessageLogger, error) {
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return nil, err
	}

	logger := &MessageLogger{
		logDir:     logDir,
		buffer:     make([]*LogEntry, 0, bufferSize),
		bufferSize: bufferSize,
		stopChan:   make(chan struct{}),
	}

	if err := logger.openNewLogFile(); err != nil {
		return nil, err
	}

	logger.flushTicker = time.NewTicker(5 * time.Second)
	go logger.flushLoop()

	return logger, nil
}

func (ml *MessageLogger) openNewLogFile() error {
	ml.mu.Lock()
	defer ml.mu.Unlock()

	if ml.currentFile != nil {
		ml.currentFile.Close()
	}

	filename := fmt.Sprintf("messages_%s.log", time.Now().Format("20060102"))
	filepath := filepath.Join(ml.logDir, filename)

	file, err := os.OpenFile(filepath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}

	ml.currentFile = file
	return nil
}

func (ml *MessageLogger) Log(entry *LogEntry) {
	ml.mu.Lock()
	defer ml.mu.Unlock()

	entry.ID = generateID()
	entry.Timestamp = time.Now().Format(time.RFC3339)

	ml.buffer = append(ml.buffer, entry)

	if len(ml.buffer) >= ml.bufferSize {
		ml.flushLocked()
	}
}

func (ml *MessageLogger) LogChatMessage(from, to, content string, msgType protocol.MessageType) {
	entry := &LogEntry{
		Type:    msgType,
		FromUser: from,
		ToUser:   to,
		Content:  content,
	}
	ml.Log(entry)
}

func (ml *MessageLogger) LogUserJoin(userID, username string) {
	entry := &LogEntry{
		Type:    protocol.TypeUserJoin,
		FromUser: username,
		Content:  "user joined",
	}
	ml.Log(entry)
}

func (ml *MessageLogger) LogUserLeave(userID, username, reason string) {
	entry := &LogEntry{
		Type:    protocol.TypeUserLeave,
		FromUser: username,
		Content:  reason,
	}
	ml.Log(entry)
}

func (ml *MessageLogger) flushLocked() {
	if len(ml.buffer) == 0 {
		return
	}

	now := time.Now().Format("20060102")
	currentFilename := fmt.Sprintf("messages_%s.log", now)
	if ml.currentFile != nil {
		fileInfo, _ := ml.currentFile.Stat()
		if fileInfo.Name() != currentFilename {
			ml.openNewLogFile()
		}
	}

	for _, entry := range ml.buffer {
		data, err := json.Marshal(entry)
		if err != nil {
			continue
		}
		ml.currentFile.Write(data)
		ml.currentFile.WriteString("\n")
	}

	ml.currentFile.Sync()

	ml.buffer = ml.buffer[:0]
}

func (ml *MessageLogger) Flush() {
	ml.mu.Lock()
	defer ml.mu.Unlock()
	ml.flushLocked()
}

func (ml *MessageLogger) flushLoop() {
	for {
		select {
		case <-ml.flushTicker.C:
			ml.Flush()
		case <-ml.stopChan:
			ml.flushTicker.Stop()
			ml.Flush()
			if ml.currentFile != nil {
				ml.currentFile.Close()
			}
			return
		}
	}
}

func (ml *MessageLogger) Close() {
	close(ml.stopChan)
}

func generateID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
