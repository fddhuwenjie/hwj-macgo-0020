package clockidcodec

import (
	"errors"
	"fmt"
	"time"
)

const (
	MaxServiceIDLength    = 128
	MinServiceIDLength    = 1
	MaxIDLength           = 256
	MinIDLength           = 1
	DefaultClockPrecision = time.Millisecond
)

var (
	ErrInvalidID       = errors.New("clockidcodec: invalid id")
	ErrInvalidLength   = errors.New("clockidcodec: invalid length")
	ErrInvalidChecksum = errors.New("clockidcodec: invalid checksum")
	ErrPayloadTooLarge = errors.New("clockidcodec: payload too large")
	ErrInvalidTime     = errors.New("clockidcodec: invalid time")
	ErrEmptyValue      = errors.New("clockidcodec: empty value")
)

// ValidateLength checks that len(value) is within [min, max].
func ValidateLength(name, value string, min, max int) error {
	if min < 0 || max < min {
		return fmt.Errorf("%w: invalid bounds [%d,%d]", ErrInvalidLength, min, max)
	}
	if len(value) < min {
		return fmt.Errorf("%w: %s length %d < %d", ErrInvalidLength, name, len(value), min)
	}
	if len(value) > max {
		return fmt.Errorf("%w: %s length %d > %d", ErrInvalidLength, name, len(value), max)
	}
	return nil
}

// ValidateID validates a string ID without normalization.
func ValidateID(id string) error {
	_, err := ParseID(id)
	return err
}

// ValidateTime checks that t is not zero.
func ValidateTime(t time.Time) error {
	if t.IsZero() {
		return fmt.Errorf("%w", ErrInvalidTime)
	}
	return nil
}

// DeepCopyStringMap returns a deep copy of a string map.
func DeepCopyStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// DeepCopyBytes returns a deep copy of b.
func DeepCopyBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	out := make([]byte, len(b))
	copy(out, b)
	return out
}

// IsZeroTime reports whether t is the zero time.
func IsZeroTime(t time.Time) bool { return t.IsZero() }
