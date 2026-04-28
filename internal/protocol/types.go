package protocol

const (
	MagicNumber    uint32 = 0x4C49414F
	Version        uint8  = 0x01
	MaxPayloadSize        = 1024 * 1024
	HeaderSize            = 22
)

type MessageType uint8

const (
	TypeAuthRequest     MessageType = 0x01
	TypeAuthResponse    MessageType = 0x02
	TypeRegisterRequest MessageType = 0x03
	TypeRegisterResp    MessageType = 0x04
	TypeChatBroadcast   MessageType = 0x05
	TypeChatPrivate     MessageType = 0x06
	TypeHeartbeat       MessageType = 0x07
	TypeHeartbeatAck    MessageType = 0x08
	TypeUserListReq     MessageType = 0x09
	TypeUserListResp    MessageType = 0x0A
	TypeUserJoin        MessageType = 0x0B
	TypeUserLeave       MessageType = 0x0C
	TypeLogout          MessageType = 0x0D
	TypeError           MessageType = 0xFF
)

type ResponseCode uint8

const (
	CodeSuccess        ResponseCode = 0x00
	CodeInvalidCreds   ResponseCode = 0x01
	CodeUserExists     ResponseCode = 0x02
	CodeUserNotFound   ResponseCode = 0x03
	CodeAlreadyLogged  ResponseCode = 0x04
	CodeNotLoggedIn    ResponseCode = 0x05
	CodePayloadTooLarge ResponseCode = 0x06
	CodeInvalidFormat  ResponseCode = 0x07
	CodeServerError    ResponseCode = 0x08
)

type Message struct {
	MagicNumber uint32
	Version     uint8
	Type        MessageType
	MessageID   uint32
	Timestamp   int64
	Payload     []byte
}

type AuthRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type AuthResponse struct {
	Code    ResponseCode `json:"code"`
	Message string       `json:"message"`
	UserID  string       `json:"user_id,omitempty"`
}

type RegisterRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type RegisterResponse struct {
	Code    ResponseCode `json:"code"`
	Message string       `json:"message"`
}

type ChatMessage struct {
	FromUser string `json:"from_user"`
	ToUser   string `json:"to_user,omitempty"`
	Content  string `json:"content"`
	Time     string `json:"time"`
}

type UserInfo struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Status   string `json:"status"`
}

type UserListResponse struct {
	Users []UserInfo `json:"users"`
	Total int        `json:"total"`
}

type UserJoinEvent struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Time     string `json:"time"`
}

type UserLeaveEvent struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Reason   string `json:"reason"`
	Time     string `json:"time"`
}

type ErrorMessage struct {
	Code    ResponseCode `json:"code"`
	Message string       `json:"message"`
}

type Heartbeat struct {
	UserID string `json:"user_id"`
	Seq    uint32 `json:"seq"`
}
