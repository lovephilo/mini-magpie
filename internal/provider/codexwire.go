package provider

import (
	"context"
	"net/http"
	"net/url"

	"github.com/klauspost/compress/zstd"
	"github.com/lovephilo/mini-magpie/internal/provider/codexwire"
)

// Package-internal bridge to internal/provider/codexwire preserving provider's
// exported and internal Codex wire helpers while isolating Codex protocol
// formatting, tool-name/strict-schema shaping, and zstd compression.

func CodexToolName(name string) string { return codexwire.CodexToolName(name) }
func CodexToolNamesBack(declared []string) map[string]string {
	return codexwire.CodexToolNamesBack(declared)
}
func CodexToolNames(body []byte) []byte { return codexwire.CodexToolNames(body) }

func codexToolStrict(m map[string]any) bool { return codexwire.FixToolStrict(m) }
func codexStrictTool(t map[string]any) bool { return codexwire.StrictTool(t) }

func SetBody(req *http.Request, b []byte) { codexwire.SetBody(req, b) }
func LetGo(req *http.Request)             { codexwire.LetGo(req) }

func newCodexZstd() *zstd.Encoder      { return codexwire.NewZstdEncoder() }
func CodexZstdForTests(on bool) func() { return codexwire.CodexZstdForTests(on) }
func CodexCompressed(req *http.Request, body []byte) int {
	return codexwire.CodexCompressed(req, body, CodexBase)
}
func codexTurnURL(u *url.URL) bool { return codexwire.CodexTurnURL(u, CodexBase) }
func CodexTurnURL(u *url.URL) bool { return codexwire.CodexTurnURL(u, CodexBase) }

func codexSign(token func(context.Context) (tok, accountID string, err error)) func(context.Context, *http.Request, []byte) error {
	return codexwire.Sign(token, codexVersion, newerVersion, CodexClient)
}
func codexClientHeaders(h http.Header, ver string) {
	codexwire.ClientHeaders(h, ver, CodexClient())
}
func codexAccountHeaders(accountID string) map[string]string {
	return codexwire.AccountHeaders(accountID, codexVersion(), CodexClient())
}
func codexUserAgent(v string) string           { return codexwire.UserAgent(v) }
func codexPromptsPath() string                 { return codexwire.PromptsPath() }
func saveCodexPrompts(b []byte)                { codexwire.SavePrompts(b) }
func codexInstructions(model string) string    { return codexwire.Instructions(model) }
func codexBody(body []byte) []byte             { return codexwire.Body(body) }
func codexInput(input []any) []any             { return codexwire.Input(input) }
func InstructionsAfterInput(model string) bool { return codexwire.InstructionsAfterInput(model) }
func DeveloperMessage(text string) map[string]any {
	return codexwire.DeveloperMessage(text)
}
func BoundCallID(id string) string                { return codexwire.BoundCallID(id) }
func DeclareSearch(body []byte, lite bool) []byte { return codexwire.DeclareSearch(body, lite) }
