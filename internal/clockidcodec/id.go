package clockidcodec

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	IDByteLength = 16
	IDHexLength  = IDByteLength * 2
)

// ID is a hex-encoded 128-bit identifier used by aggregates and journal records.
type ID string

// NewID returns a random ID.
func NewID() (ID, error) {
	b := make([]byte, IDByteLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("clockidcodec: generate id: %w", err)
	}
	return ID(hex.EncodeToString(b)), nil
}

// MustNewID panics if NewID fails. It is intended for tests and initialization.
func MustNewID() ID {
	id, err := NewID()
	if err != nil {
		panic(err)
	}
	return id
}

// ParseID parses a hex ID and validates its length.
func ParseID(s string) (ID, error) {
	if len(s) != IDHexLength {
		return "", fmt.Errorf("%w: got %d, want %d", ErrInvalidID, len(s), IDHexLength)
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidID, err)
	}
	if strings.ToLower(s) != s {
		return "", fmt.Errorf("%w: id must be lowercase hex", ErrInvalidID)
	}
	return ID(s), nil
}

// MustParseID panics if ParseID fails.
func MustParseID(s string) ID {
	id, err := ParseID(s)
	if err != nil {
		panic(err)
	}
	return id
}

func (id ID) String() string { return string(id) }

func (id ID) Bytes() ([]byte, error) {
	return hex.DecodeString(string(id))
}

func (id ID) IsZero() bool { return id == "" }

func (id ID) Valid() bool {
	_, err := ParseID(string(id))
	return err == nil
}

// IDFromBytes encodes bytes as a lowercase hex ID.
func IDFromBytes(b []byte) (ID, error) {
	if len(b) != IDByteLength {
		return "", fmt.Errorf("%w: got %d bytes", ErrInvalidID, len(b))
	}
	return ID(hex.EncodeToString(b)), nil
}
