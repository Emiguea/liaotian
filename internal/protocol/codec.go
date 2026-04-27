package protocol

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"time"
)

var (
	ErrInvalidMagic    = errors.New("invalid magic number")
	ErrInvalidVersion  = errors.New("invalid protocol version")
	ErrPayloadTooLarge = errors.New("payload too large")
	ErrIncompleteData  = errors.New("incomplete data")
)

type Codec struct {
	reader *bufio.Reader
	writer io.Writer
}

func NewCodec(r io.Reader, w io.Writer) *Codec {
	return &Codec{
		reader: bufio.NewReader(r),
		writer: w,
	}
}

func (c *Codec) Encode(msg *Message) ([]byte, error) {
	if len(msg.Payload) > MaxPayloadSize {
		return nil, ErrPayloadTooLarge
	}

	buf := new(bytes.Buffer)

	if err := binary.Write(buf, binary.BigEndian, msg.MagicNumber); err != nil {
		return nil, err
	}

	if err := binary.Write(buf, binary.BigEndian, msg.Version); err != nil {
		return nil, err
	}

	if err := binary.Write(buf, binary.BigEndian, msg.Type); err != nil {
		return nil, err
	}

	if err := binary.Write(buf, binary.BigEndian, msg.MessageID); err != nil {
		return nil, err
	}

	if err := binary.Write(buf, binary.BigEndian, msg.Timestamp); err != nil {
		return nil, err
	}

	payloadLen := uint32(len(msg.Payload))
	if err := binary.Write(buf, binary.BigEndian, payloadLen); err != nil {
		return nil, err
	}

	if payloadLen > 0 {
		if _, err := buf.Write(msg.Payload); err != nil {
			return nil, err
		}
	}

	return buf.Bytes(), nil
}

func (c *Codec) Decode() (*Message, error) {
	headerBuf := make([]byte, HeaderSize)
	if _, err := io.ReadFull(c.reader, headerBuf); err != nil {
		return nil, err
	}

	msg := &Message{}
	offset := 0

	msg.MagicNumber = binary.BigEndian.Uint32(headerBuf[offset:])
	offset += 4

	if msg.MagicNumber != MagicNumber {
		return nil, ErrInvalidMagic
	}

	msg.Version = headerBuf[offset]
	offset += 1

	if msg.Version != Version {
		return nil, ErrInvalidVersion
	}

	msg.Type = MessageType(headerBuf[offset])
	offset += 1

	msg.MessageID = binary.BigEndian.Uint32(headerBuf[offset:])
	offset += 4

	msg.Timestamp = int64(binary.BigEndian.Uint64(headerBuf[offset:]))
	offset += 8

	payloadLen := binary.BigEndian.Uint32(headerBuf[offset:])
	offset += 4

	if payloadLen > MaxPayloadSize {
		return nil, ErrPayloadTooLarge
	}

	if payloadLen > 0 {
		msg.Payload = make([]byte, payloadLen)
		if _, err := io.ReadFull(c.reader, msg.Payload); err != nil {
			return nil, err
		}
	}

	return msg, nil
}

func (c *Codec) Write(msg *Message) error {
	data, err := c.Encode(msg)
	if err != nil {
		return err
	}
	_, err = c.writer.Write(data)
	return err
}

func (c *Codec) Read() (*Message, error) {
	return c.Decode()
}

func NewMessage(msgType MessageType, payload interface{}) (*Message, error) {
	var payloadBytes []byte
	var err error

	if payload != nil {
		payloadBytes, err = json.Marshal(payload)
		if err != nil {
			return nil, err
		}
	}

	return &Message{
		MagicNumber: MagicNumber,
		Version:     Version,
		Type:        msgType,
		MessageID:   uint32(time.Now().UnixNano() & 0xFFFFFFFF),
		Timestamp:   time.Now().UnixMilli(),
		Payload:     payloadBytes,
	}, nil
}

func (msg *Message) ParsePayload(v interface{}) error {
	if len(msg.Payload) == 0 {
		return nil
	}
	return json.Unmarshal(msg.Payload, v)
}

func EncodeUDP(msg *Message) ([]byte, error) {
	if len(msg.Payload) > MaxPayloadSize {
		return nil, ErrPayloadTooLarge
	}

	buf := new(bytes.Buffer)

	if err := binary.Write(buf, binary.BigEndian, msg.MagicNumber); err != nil {
		return nil, err
	}

	if err := binary.Write(buf, binary.BigEndian, msg.Version); err != nil {
		return nil, err
	}

	if err := binary.Write(buf, binary.BigEndian, msg.Type); err != nil {
		return nil, err
	}

	if err := binary.Write(buf, binary.BigEndian, msg.MessageID); err != nil {
		return nil, err
	}

	if err := binary.Write(buf, binary.BigEndian, msg.Timestamp); err != nil {
		return nil, err
	}

	payloadLen := uint32(len(msg.Payload))
	if err := binary.Write(buf, binary.BigEndian, payloadLen); err != nil {
		return nil, err
	}

	if payloadLen > 0 {
		if _, err := buf.Write(msg.Payload); err != nil {
			return nil, err
		}
	}

	return buf.Bytes(), nil
}

func DecodeUDP(data []byte) (*Message, error) {
	if len(data) < HeaderSize {
		return nil, ErrIncompleteData
	}

	msg := &Message{}
	offset := 0

	msg.MagicNumber = binary.BigEndian.Uint32(data[offset:])
	offset += 4

	if msg.MagicNumber != MagicNumber {
		return nil, ErrInvalidMagic
	}

	msg.Version = data[offset]
	offset += 1

	if msg.Version != Version {
		return nil, ErrInvalidVersion
	}

	msg.Type = MessageType(data[offset])
	offset += 1

	msg.MessageID = binary.BigEndian.Uint32(data[offset:])
	offset += 4

	msg.Timestamp = int64(binary.BigEndian.Uint64(data[offset:]))
	offset += 8

	payloadLen := binary.BigEndian.Uint32(data[offset:])
	offset += 4

	if payloadLen > MaxPayloadSize {
		return nil, ErrPayloadTooLarge
	}

	if uint32(len(data)-offset) < payloadLen {
		return nil, ErrIncompleteData
	}

	if payloadLen > 0 {
		msg.Payload = make([]byte, payloadLen)
		copy(msg.Payload, data[offset:offset+int(payloadLen)])
	}

	return msg, nil
}
