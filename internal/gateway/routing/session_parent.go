package routing

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
)

func IsTitleKind(kind string) bool {
	return kind == "thread_title" || kind == "thread_title_reconsideration" || kind == "title_generation"
}

// IsCommitKind: the Codex app's commit message, pull request text and
// both at once (commit_message, pull_request_message,
// commit_pull_request_message), each asked for in a schema of its own
func IsCommitKind(kind string) bool {
	return kind == "commit_message" || kind == "pull_request_message" || kind == "commit_pull_request_message"
}

func IsDescriptionKind(kind string) bool {
	return kind == "thread_description"
}

// IsSummaryKind: the Codex app's one-line summary of a thread's latest
// message, shown under its title (thread_summary)
func IsSummaryKind(kind string) bool {
	return kind == "thread_summary"
}

// IsPredictionKind: the Codex app's guess at the user's next message,
// shown in its composer (composer_predictions, #1970)
func IsPredictionKind(kind string) bool {
	return kind == "composer_predictions"
}

// SessionMetadata holds identity fields from Codex's client_metadata or
// x-codex-turn-metadata header.
type SessionMetadata struct {
	Turn         string `json:"turn_id"`
	Thread       string `json:"thread_id"`
	Source       string `json:"thread_source"`
	Parent       string `json:"parent_thread_id"`
	Forked       string `json:"forked_from_thread_id"`
	Installation string `json:"installation_id"`
}

func RequestSessionMetadata(h http.Header, body []byte) SessionMetadata {
	var metadata map[string]json.RawMessage
	var m SessionMetadata
	// Every Codex request asks this four or five times, so only the member
	// is decoded: decoding the whole body walked the conversation each time
	// (#3394). A long body is checked and split once (topMember), so it is
	// asked straight away: Codex sends client_metadata last, after the
	// conversation, and looking for the word walked all of it each time.
	if (len(body) >= wirejson.ValidMemoMin || wirejson.BodyHas(body, "client_metadata")) && MetadataOf(body, &metadata) {
		if raw := metadata["x-codex-turn-metadata"]; len(raw) > 0 {
			var text string
			if json.Unmarshal(raw, &text) == nil {
				raw = []byte(text)
			}
			if json.Unmarshal(raw, &m) == nil {
				return m
			}
		} else if len(metadata) > 0 {
			_ = json.Unmarshal(metadata["turn_id"], &m.Turn)
			_ = json.Unmarshal(metadata["thread_id"], &m.Thread)
			// Compatibility projections used by clients without the full blob.
			_ = json.Unmarshal(metadata["thread_source"], &m.Source)
			_ = json.Unmarshal(metadata["parent_thread_id"], &m.Parent)
			if m.Parent == "" {
				_ = json.Unmarshal(metadata["x-codex-parent-thread-id"], &m.Parent)
			}
			_ = json.Unmarshal(metadata["forked_from_thread_id"], &m.Forked)
			_ = json.Unmarshal(metadata["installation_id"], &m.Installation)
			if m.Source != "" || m.Parent != "" || m.Forked != "" {
				return m
			}
		}
	}
	projectedTurn := m.Turn
	m = SessionMetadata{}
	if json.Unmarshal([]byte(h.Get("x-codex-turn-metadata")), &m) != nil {
		return SessionMetadata{Turn: projectedTurn}
	}
	if projectedTurn != "" {
		m.Turn = projectedTurn
	}
	return m
}

// MetadataOf decodes body's client_metadata into md, as decoding body into
// a struct with that one field does: false when body isn't a JSON object or
// the member isn't an object or null.
func MetadataOf(body []byte, md *map[string]json.RawMessage) bool {
	raw, found, ok := wirejson.TopMember(body, "client_metadata")
	if !ok {
		return false
	}
	return !found || json.Unmarshal(raw, md) == nil
}

func RequestCallKind(h http.Header, m SessionMetadata, callKind func(http.Header) string) string {
	if h.Get("x-openai-subagent") != "" || h.Get("x-openai-memgen-request") != "" {
		return callKind(h)
	}
	switch source := strings.TrimSpace(m.Source); source {
	case "", "user", "subagent":
		return callKind(h)
	default:
		if len(source) > 40 {
			source = source[:40]
		}
		return source
	}
}

// TitleParentSession returns the originating chat session for title helper
// requests only. A user-created fork is a separate conversation, even though
// it carries the same fork ancestry.
func TitleParentSession(h http.Header, m SessionMetadata, kind, session string) string {
	if !IsTitleKind(kind) {
		return ""
	}
	for _, id := range []string{m.Parent, m.Forked, h.Get("x-codex-parent-thread-id")} {
		id = strings.TrimSpace(id)
		if id == "" || len(id) > 128 || strings.ContainsAny(id, "\r\n\t") || id == session {
			continue
		}
		return id
	}
	return ""
}
