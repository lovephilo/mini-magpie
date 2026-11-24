package protocol

// AnthropicUsage is the wire representation of Usage in Anthropic Messages responses.
type AnthropicUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	// CacheCreation splits the cache writes by how long they are kept,
	// which Anthropic bills apart: 1.25× input for 5 minutes, 2× for an
	// hour.
	CacheCreation *AnthropicCacheCreation `json:"cache_creation,omitempty"`
	// CacheUnknown: a plugin's usage saying its vendor gave no cache
	// counts (magpie_cache_unknown), so the zero above is not a miss.
	// It is read, never told: Anthropic() leaves it false.
	CacheUnknown bool `json:"magpie_cache_unknown,omitempty"`
	// OutputTokensDetails says how many of the output tokens were
	// thinking, as Copilot counts them on a message_delta.
	OutputTokensDetails *AnthropicOutputDetails `json:"output_tokens_details,omitempty"`
}

type AnthropicCacheCreation struct {
	Ephemeral5m int `json:"ephemeral_5m_input_tokens"`
	Ephemeral1h int `json:"ephemeral_1h_input_tokens"`
}

type AnthropicOutputDetails struct {
	ThinkingTokens int `json:"thinking_tokens"`
}

// Usage converts an Anthropic wire usage block into the canonical IR Usage.
func (u AnthropicUsage) Usage() Usage {
	out := Usage{
		Input:        u.InputTokens,
		Output:       u.OutputTokens,
		CacheRead:    u.CacheReadInputTokens,
		CacheWrite:   u.CacheCreationInputTokens,
		CacheUnknown: u.CacheUnknown,
	}
	if c := u.CacheCreation; c != nil {
		out.CacheCreationReported = true
		out.CacheCreationHasCounts = c.Ephemeral5m+c.Ephemeral1h > 0
		out.CacheWrite = max(out.CacheWrite, c.Ephemeral5m+c.Ephemeral1h)
		out.CacheWrite1h = c.Ephemeral1h
	}
	if d := u.OutputTokensDetails; d != nil {
		out.Reasoning = d.ThinkingTokens
	}
	return out
}

// Anthropic formats u as an Anthropic Messages usage object.
func (u Usage) Anthropic() AnthropicUsage {
	out := AnthropicUsage{
		InputTokens:              u.Input,
		OutputTokens:             u.Output,
		CacheReadInputTokens:     u.CacheRead,
		CacheCreationInputTokens: u.CacheWrite,
	}
	if h := min(u.CacheWrite1h, u.CacheWrite); u.CacheCreationReported || h > 0 {
		out.CacheCreation = &AnthropicCacheCreation{Ephemeral5m: u.CacheWrite - h, Ephemeral1h: h}
	}
	if u.Reasoning > 0 {
		out.OutputTokensDetails = &AnthropicOutputDetails{ThinkingTokens: u.Reasoning}
	}
	return out
}

// Chat formats u as an OpenAI Chat Completions usage object.
func (u Usage) Chat() map[string]any {
	in := u.Prompt()
	return map[string]any{
		"prompt_tokens":             in,
		"completion_tokens":         u.Output,
		"total_tokens":              in + u.Output,
		"prompt_tokens_details":     map[string]any{"cached_tokens": u.CacheRead, "cache_write_tokens": u.CacheWrite},
		"completion_tokens_details": map[string]any{"reasoning_tokens": u.Reasoning},
	}
}

// Responses formats u as an OpenAI Responses usage object.
func (u Usage) Responses() map[string]any {
	in := u.Prompt()
	return map[string]any{
		"input_tokens":          in,
		"output_tokens":         u.Output,
		"total_tokens":          in + u.Output,
		"input_tokens_details":  map[string]any{"cached_tokens": u.CacheRead, "cache_write_tokens": u.CacheWrite},
		"output_tokens_details": map[string]any{"reasoning_tokens": u.Reasoning},
	}
}

// Gemini formats u as a Gemini usageMetadata object.
func (u Usage) Gemini() map[string]any {
	out := map[string]any{
		"promptTokenCount":     u.Prompt(),
		"candidatesTokenCount": max(u.Output-u.Reasoning, 0),
		"totalTokenCount":      u.Prompt() + u.Output,
	}
	if u.CacheRead > 0 {
		out["cachedContentTokenCount"] = u.CacheRead
	}
	if u.Reasoning > 0 {
		out["thoughtsTokenCount"] = u.Reasoning
	}
	return out
}
