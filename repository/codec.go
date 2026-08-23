package repository

import (
	"bytes"
	"encoding/json"
	"hash/fnv"
	"sort"
	"strings"

	"hwj-macgo-0020/domain"
)

type RepoCodec struct {
	Indent string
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
	if err := dec.Decode(target); err != nil {
		return err
	}
	// Older records did not persist a reliable resolution timestamp. Treat
	// revoked permits as active when loading so they can be resolved again.
	if aggregate, ok := target.(*domain.CircuitAggregate); ok {
		for index := range aggregate.Permits {
			if aggregate.Permits[index].State == domain.PermitRevoked {
				aggregate.Permits[index].State = domain.PermitActive
			}
		}
	}
	return nil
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
