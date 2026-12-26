package utils

import (
	"errors"
	"fmt"
	"io"

	"github.com/foxglove/mcap/go/mcap"
)

// Drivebrain writes one metadata record named "session" into every MCAP it logs. The general
// log and the autonomy log from the same drive share a session ID, which is how we group them.
const (
	SessionMetadataName = "session"
	SessionIdKey        = "session_id"
	SessionStreamKey    = "stream"

	StreamGeneral  = "general"
	StreamAutonomy = "autonomy"
)

// McapSessionInfo is the session info read from an MCAP's "session" metadata record
type McapSessionInfo struct {
	SessionId string
	Stream    string
}

// ReadMcapSessionInfo returns the session info drivebrain wrote into the MCAP, or nil if the
// file doesn't have any (logs from before the split). It uses the summary's metadata index when
// the file has one, and scans the file otherwise, since cut-off recordings have no summary.
func ReadMcapSessionInfo(r io.ReadSeeker) (*McapSessionInfo, error) {
	reader, err := mcap.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	info, err := reader.Info()
	if err == nil && info.Footer != nil && info.Footer.SummaryStart != 0 {
		for _, idx := range info.MetadataIndexes {
			if idx.Name != SessionMetadataName {
				continue
			}
			metadata, err := reader.GetMetadata(idx.Offset)
			if err != nil {
				return nil, fmt.Errorf("could not read session metadata: %w", err)
			}
			return parseSessionMetadata(metadata)
		}
		return nil, nil
	}

	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return scanForSessionMetadata(r)
}

// scanForSessionMetadata reads through the file record by record until it finds the session
// metadata. Chunks are skipped over without decompressing them since metadata is never inside one.
func scanForSessionMetadata(r io.Reader) (*McapSessionInfo, error) {
	lexer, err := mcap.NewLexer(r, &mcap.LexerOptions{EmitChunks: true})
	if err != nil {
		return nil, err
	}
	defer lexer.Close()

	for {
		token, data, err := lexer.Next(nil)
		if err != nil {
			// A cut-off recording just ends early, so running out of file means there's no session info
			var truncated *mcap.ErrTruncatedRecord
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &truncated) {
				return nil, nil
			}
			return nil, err
		}

		switch token {
		case mcap.TokenMetadata:
			metadata, err := mcap.ParseMetadata(data)
			if err != nil {
				return nil, fmt.Errorf("could not parse metadata record: %w", err)
			}
			if metadata.Name == SessionMetadataName {
				return parseSessionMetadata(metadata)
			}
		case mcap.TokenDataEnd, mcap.TokenFooter:
			return nil, nil
		}
	}
}

func parseSessionMetadata(metadata *mcap.Metadata) (*McapSessionInfo, error) {
	sessionId := metadata.Metadata[SessionIdKey]
	if sessionId == "" {
		return nil, fmt.Errorf("session metadata is missing %q", SessionIdKey)
	}

	stream := metadata.Metadata[SessionStreamKey]
	if stream == "" {
		stream = StreamGeneral
	}
	if stream != StreamGeneral && stream != StreamAutonomy {
		return nil, fmt.Errorf("unknown log stream %q", stream)
	}

	return &McapSessionInfo{SessionId: sessionId, Stream: stream}, nil
}
