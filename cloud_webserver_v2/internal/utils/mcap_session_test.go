package utils

import (
	"bytes"
	"testing"

	"github.com/foxglove/mcap/go/mcap"
)

// writeTestMcap builds a small MCAP with one channel and a few messages. If metadata isn't nil
// it's written right after the header, the same place drivebrain writes it.
func writeTestMcap(t *testing.T, metadata *mcap.Metadata) []byte {
	t.Helper()

	var buf bytes.Buffer
	writer, err := mcap.NewWriter(&buf, &mcap.WriterOptions{Chunked: true, ChunkSize: 1024})
	if err != nil {
		t.Fatalf("could not create writer: %v", err)
	}
	if err := writer.WriteHeader(&mcap.Header{Profile: "test"}); err != nil {
		t.Fatalf("could not write header: %v", err)
	}
	if metadata != nil {
		if err := writer.WriteMetadata(metadata); err != nil {
			t.Fatalf("could not write metadata: %v", err)
		}
	}
	if err := writer.WriteSchema(&mcap.Schema{ID: 1, Name: "test", Encoding: "jsonschema", Data: []byte("{}")}); err != nil {
		t.Fatalf("could not write schema: %v", err)
	}
	if err := writer.WriteChannel(&mcap.Channel{ID: 0, SchemaID: 1, Topic: "/test", MessageEncoding: "json"}); err != nil {
		t.Fatalf("could not write channel: %v", err)
	}
	for i := 0; i < 100; i++ {
		msg := &mcap.Message{ChannelID: 0, Sequence: uint32(i), LogTime: uint64(i), PublishTime: uint64(i), Data: []byte(`{"value": 1}`)}
		if err := writer.WriteMessage(msg); err != nil {
			t.Fatalf("could not write message: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("could not close writer: %v", err)
	}
	return buf.Bytes()
}

func sessionMetadata(values map[string]string) *mcap.Metadata {
	return &mcap.Metadata{Name: SessionMetadataName, Metadata: values}
}

func TestReadMcapSessionInfo(t *testing.T) {
	data := writeTestMcap(t, sessionMetadata(map[string]string{SessionIdKey: "abc123", SessionStreamKey: StreamAutonomy}))

	info, err := ReadMcapSessionInfo(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info == nil || info.SessionId != "abc123" || info.Stream != StreamAutonomy {
		t.Fatalf("got %+v, expected session abc123 on the autonomy stream", info)
	}
}

func TestReadMcapSessionInfoCutOffRecording(t *testing.T) {
	data := writeTestMcap(t, sessionMetadata(map[string]string{SessionIdKey: "abc123", SessionStreamKey: StreamGeneral}))

	// Chop off the end like the car turning off mid run, so there's no summary or footer
	cutOff := data[:len(data)/2]

	info, err := ReadMcapSessionInfo(bytes.NewReader(cutOff))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info == nil || info.SessionId != "abc123" || info.Stream != StreamGeneral {
		t.Fatalf("got %+v, expected session abc123 on the general stream", info)
	}
}

func TestReadMcapSessionInfoNoSession(t *testing.T) {
	data := writeTestMcap(t, nil)

	info, err := ReadMcapSessionInfo(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info != nil {
		t.Fatalf("got %+v, expected no session info", info)
	}

	// Same thing for a cut-off file with no session, it should scan to the end and give up
	info, err = ReadMcapSessionInfo(bytes.NewReader(data[:len(data)/2]))
	if err != nil {
		t.Fatalf("unexpected error on cut-off file: %v", err)
	}
	if info != nil {
		t.Fatalf("got %+v on cut-off file, expected no session info", info)
	}
}

func TestReadMcapSessionInfoIgnoresOtherMetadata(t *testing.T) {
	data := writeTestMcap(t, &mcap.Metadata{Name: "something_else", Metadata: map[string]string{SessionIdKey: "nope"}})

	info, err := ReadMcapSessionInfo(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info != nil {
		t.Fatalf("got %+v, expected no session info", info)
	}
}

func TestReadMcapSessionInfoDefaultsToGeneral(t *testing.T) {
	data := writeTestMcap(t, sessionMetadata(map[string]string{SessionIdKey: "abc123"}))

	info, err := ReadMcapSessionInfo(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info == nil || info.Stream != StreamGeneral {
		t.Fatalf("got %+v, expected the general stream", info)
	}
}

func TestReadMcapSessionInfoBadMetadata(t *testing.T) {
	tests := map[string]map[string]string{
		"missing session id": {SessionStreamKey: StreamGeneral},
		"unknown stream":     {SessionIdKey: "abc123", SessionStreamKey: "camera"},
	}

	for name, values := range tests {
		t.Run(name, func(t *testing.T) {
			data := writeTestMcap(t, sessionMetadata(values))
			if _, err := ReadMcapSessionInfo(bytes.NewReader(data)); err == nil {
				t.Fatalf("expected an error")
			}
		})
	}
}
