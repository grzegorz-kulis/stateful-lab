// Package message is the probe's wire format: one JSON object per record,
// readable with any Kafka CLI during a drill.
package message

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Message identifies one probe record. RunID is unique per producer process
// lifetime, so sequences restart cleanly when the producer restarts.
type Message struct {
	RunID     string    `json:"run_id"`
	Partition int32     `json:"partition"`
	Seq       uint64    `json:"seq"`
	SentAt    time.Time `json:"sent_at"`
}

// Encode returns the record value for m.
func (m Message) Encode() []byte {
	// Marshalling a struct of strings, ints and a time cannot fail.
	b, _ := json.Marshal(m)
	return b
}

// Decode parses a record value produced by Encode.
func Decode(b []byte) (Message, error) {
	var m Message
	if err := json.Unmarshal(b, &m); err != nil {
		return Message{}, fmt.Errorf("decode probe message: %w", err)
	}
	if m.RunID == "" {
		return Message{}, errors.New("decode probe message: missing run_id")
	}
	return m, nil
}
