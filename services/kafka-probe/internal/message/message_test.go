package message

import (
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	in := Message{RunID: "r1", Partition: 2, Seq: 42, SentAt: time.Date(2026, 11, 12, 10, 0, 0, 123, time.UTC)}
	out, err := Decode(in.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("round trip: got %+v, want %+v", out, in)
	}
}

func TestDecodeRejectsForeignRecords(t *testing.T) {
	for name, value := range map[string]string{
		"not json":      "hello",
		"missing runID": `{"partition":0,"seq":1}`,
		"empty":         "",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode([]byte(value)); err == nil {
				t.Fatalf("Decode(%q) succeeded, want error", value)
			}
		})
	}
}
