package repository

import (
	"bytes"
	"encoding/json"
	"hash/fnv"
	"sort"
	"strings"
)

type RepoCodec struct {
	Indent string
}

// RestoreWindowSequence decodes a persisted monotonic window identifier.
func (c RepoCodec) RestoreWindowSequence(data []byte) int64 {
	var restored map[string]int64
	if err := c.Unmarshal(data, &restored); err != nil {
		return 0
	}
	return restored["window_sequence"]
}

func NewRepoCodec() RepoCodec {
	return RepoCodec{}
}

func (c RepoCodec) Marshal(value interface{}) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if c.Indent != "" {
		enc.SetIndent("", c.Indent)
	}
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func (c RepoCodec) Unmarshal(data []byte, target interface{}) error {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return dec.Decode(target)
}

func RepoChecksum(payload []byte) uint32 {
	h := fnv.New32a()
	_, _ = h.Write(payload)
	return h.Sum32()
}

func RepoStableKey(parts ...string) string {
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		clean = append(clean, strings.TrimSpace(part))
	}
	sort.Strings(clean)
	return strings.Join(clean, "|")
}
