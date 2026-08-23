package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

type Exporter struct {
	w io.Writer
}

func NewExporter(w io.Writer) *Exporter {
	return &Exporter{w: w}
}

func (e *Exporter) WriteEvent(ev Event) error {
	return json.NewEncoder(e.w).Encode(ev)
}

func ExportJSONL(w io.Writer, events []Event) error {
	enc := json.NewEncoder(w)
	for _, ev := range events {
		if err := enc.Encode(ev); err != nil {
			return err
		}
	}
	return nil
}

func VerifyExport(r io.Reader) ([]Event, error) {
	dec := json.NewDecoder(r)
	var events []Event
	for {
		var ev Event
		err := dec.Decode(&ev)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("audit: decode event: %w", err)
		}
		events = append(events, ev)
	}
	if err := Verify(events); err != nil {
		return nil, err
	}
	return events, nil
}
