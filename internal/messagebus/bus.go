package messagebus

import (
	"sync"
	"time"

	"liaotian/internal/protocol"
)

type Message struct {
	Type       protocol.MessageType
	FromUserID string
	FromUsername string
	ToUserID   string
	ToUsername string
	Content    string
	Timestamp  time.Time
	RawMessage *protocol.Message
}

type Subscriber struct {
	UserID   string
	Username string
	Channel  chan *Message
}

type MessageBus struct {
	subscribers sync.Map
	broadcast   chan *Message
	private     chan *Message
	stop        chan struct{}
}

func New() *MessageBus {
	return &MessageBus{
		broadcast: make(chan *Message, 1024),
		private:   make(chan *Message, 1024),
		stop:      make(chan struct{}),
	}
}

func (mb *MessageBus) Start() {
	go mb.processLoop()
}

func (mb *MessageBus) Stop() {
	close(mb.stop)
}

func (mb *MessageBus) processLoop() {
	for {
		select {
		case msg := <-mb.broadcast:
			mb.handleBroadcast(msg)
		case msg := <-mb.private:
			mb.handlePrivate(msg)
		case <-mb.stop:
			return
		}
	}
}

func (mb *MessageBus) handleBroadcast(msg *Message) {
	mb.subscribers.Range(func(_, value interface{}) bool {
		sub := value.(*Subscriber)
		if sub.UserID != msg.FromUserID {
			select {
			case sub.Channel <- msg:
			default:
			}
		}
		return true
	})
}

func (mb *MessageBus) handlePrivate(msg *Message) {
	if subVal, ok := mb.subscribers.Load(msg.ToUserID); ok {
		sub := subVal.(*Subscriber)
		select {
		case sub.Channel <- msg:
		default:
		}
	}
	if subVal, ok := mb.subscribers.Load(msg.FromUserID); ok {
		sub := subVal.(*Subscriber)
		select {
		case sub.Channel <- msg:
		default:
		}
	}
}

func (mb *MessageBus) Subscribe(userID, username string) chan *Message {
	ch := make(chan *Message, 64)
	sub := &Subscriber{
		UserID:   userID,
		Username: username,
		Channel:  ch,
	}
	mb.subscribers.Store(userID, sub)
	return ch
}

func (mb *MessageBus) Unsubscribe(userID string) {
	if subVal, ok := mb.subscribers.Load(userID); ok {
		sub := subVal.(*Subscriber)
		close(sub.Channel)
		mb.subscribers.Delete(userID)
	}
}

func (mb *MessageBus) PublishBroadcast(msg *Message) {
	select {
	case mb.broadcast <- msg:
	case <-time.After(time.Millisecond * 100):
	}
}

func (mb *MessageBus) PublishPrivate(msg *Message) {
	select {
	case mb.private <- msg:
	case <-time.After(time.Millisecond * 100):
	}
}

func (mb *MessageBus) GetSubscriberCount() int {
	count := 0
	mb.subscribers.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	return count
}

func (mb *MessageBus) GetOnlineUsers() []*Subscriber {
	var users []*Subscriber
	mb.subscribers.Range(func(_, value interface{}) bool {
		users = append(users, value.(*Subscriber))
		return true
	})
	return users
}
