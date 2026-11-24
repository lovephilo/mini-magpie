package gateway

import (
	"testing"
)

func TestCachePartialUpdateMatrix(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		hour         int
	}{
		{"A_zeroFilled", `"cache_creation_input_tokens":20,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0}`, 15},
		{"B_partial5m", `"cache_creation_input_tokens":20,"cache_creation":{"ephemeral_5m_input_tokens":3,"ephemeral_1h_input_tokens":0}`, 15},
		{"C_partialBoth", `"cache_creation_input_tokens":20,"cache_creation":{"ephemeral_5m_input_tokens":3,"ephemeral_1h_input_tokens":2}`, 12},
		{"D_partial1h", `"cache_creation_input_tokens":20,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":2}`, 12},
		{"E_pure5m", `"cache_creation_input_tokens":20,"cache_creation":{"ephemeral_5m_input_tokens":20,"ephemeral_1h_input_tokens":0}`, 15},
		{"F_pure1h", `"cache_creation_input_tokens":20,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":20}`, 30},
		{"G_unreported", `"cache_creation_input_tokens":20`, 15},
		{"H_zeroTotal", `"cache_creation_input_tokens":0`, 15},
		{"I_zeroTotalSplit", `"cache_creation_input_tokens":0,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0}`, 15},
		{"J_noCache", `"output_tokens":7`, 15},
		{"K_splitOnly", `"cache_creation":{"ephemeral_5m_input_tokens":15,"ephemeral_1h_input_tokens":5}`, 15},
		{"L_consistent", `"cache_creation_input_tokens":20,"cache_creation":{"ephemeral_5m_input_tokens":15,"ephemeral_1h_input_tokens":5}`, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			delta := `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{` + tc.fields + `}}`
			t.Run("continuation", func(t *testing.T) { checkCacheContinuation(t, delta, tc.hour) })
			t.Run("search", func(t *testing.T) { checkCacheSearch(t, delta, tc.hour) })
		})
	}
}

func TestCacheZeroFilledPartialUpdateOmitsSplit(t *testing.T) {
	before := Usage{CacheWrite: 30, CacheWrite1h: 10}
	for _, tc := range []struct {
		name  string
		total int
	}{
		{"positiveTotal", 20},
		{"zeroTotal", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := aUsage{CacheCreationInputTokens: tc.total, CacheCreation: &aCacheCreation{}}.Usage().Plus(before, true)
			got := u.Anthropic().CacheCreation
			if tc.total > 0 {
				if got != nil {
					t.Fatalf("zero-filled partial update rendered split %+v, want none", got)
				}
			} else if got == nil || *got != (aCacheCreation{}) {
				t.Fatalf("zero-total split = %+v, want reported zero split", got)
			}
		})
	}
}
