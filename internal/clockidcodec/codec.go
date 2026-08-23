package clockidcodec

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

const (
	// FrameHeaderLength is the byte length of a frame header:
	// payload length(4) + sequence(8) + version(8) + checksum(4).
	FrameHeaderLength = 24
	MaxPayloadLength  = 4 * 1024 * 1024 // 4 MiB
)

// Codec encodes and decodes immutable frames with length, sequence, version and checksum.
type Codec interface {
	Encode(payload []byte) ([]byte, error)
	Decode(frame []byte) ([]byte, error)
}

// FrameCodec is the default binary codec.
type FrameCodec struct{}

// NewFrameCodec returns a FrameCodec.
func NewFrameCodec() *FrameCodec { return &FrameCodec{} }

// Checksum returns the IEEE checksum of payload.
func Checksum(payload []byte) uint32 { return crc32.ChecksumIEEE(payload) }

// Encode implements Codec with sequence and version fixed to zero.
func (c *FrameCodec) Encode(payload []byte) ([]byte, error) {
	return EncodeFramed(0, 0, payload)
}

// Decode implements Codec, discarding sequence and version after validation.
func (c *FrameCodec) Decode(frame []byte) ([]byte, error) {
	_, _, payload, err := DecodeFramed(frame)
	return payload, err
}

// EncodeFramed builds a frame: len(4) || seq(8) || version(8) || crc32(4) || payload.
func EncodeFramed(seq, version uint64, payload []byte) ([]byte, error) {
	if len(payload) > MaxPayloadLength {
		return nil, fmt.Errorf("%w: %d > %d", ErrPayloadTooLarge, len(payload), MaxPayloadLength)
	}
	frame := make([]byte, FrameHeaderLength+len(payload))
	binary.BigEndian.PutUint32(frame[0:4], uint32(len(payload)))
	binary.BigEndian.PutUint64(frame[4:12], seq)
	binary.BigEndian.PutUint64(frame[12:20], version)
	binary.BigEndian.PutUint32(frame[20:24], Checksum(payload))
	copy(frame[FrameHeaderLength:], payload)
	return frame, nil
}

// DecodeFramed validates a frame and returns its parts.
func DecodeFramed(frame []byte) (seq, version uint64, payload []byte, err error) {
	if len(frame) < FrameHeaderLength {
		return 0, 0, nil, fmt.Errorf("%w: frame length %d", ErrInvalidLength, len(frame))
	}
	n := int(binary.BigEndian.Uint32(frame[0:4]))
	if n < 0 || n > MaxPayloadLength {
		return 0, 0, nil, fmt.Errorf("%w: payload length %d", ErrPayloadTooLarge, n)
	}
	if len(frame) != FrameHeaderLength+n {
		return 0, 0, nil, fmt.Errorf("%w: frame length %d != %d", ErrInvalidLength, len(frame), FrameHeaderLength+n)
	}
	seq = binary.BigEndian.Uint64(frame[4:12])
	version = binary.BigEndian.Uint64(frame[12:20])
	want := binary.BigEndian.Uint32(frame[20:24])
	payload = make([]byte, n)
	copy(payload, frame[FrameHeaderLength:])
	if got := Checksum(payload); got != want {
		return 0, 0, nil, fmt.Errorf("%w: got %08x want %08x", ErrInvalidChecksum, got, want)
	}
	return seq, version, payload, nil
}

// Encode delegates to the default frame codec.
func Encode(payload []byte) ([]byte, error) { return NewFrameCodec().Encode(payload) }

// Decode delegates to the default frame codec.
func Decode(frame []byte) ([]byte, error) { return NewFrameCodec().Decode(frame) }
