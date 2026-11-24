package protocol

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// Codex offers its image tool, the namespace image_gen with its function
// imagegen, to a provider it reads as the OpenAI actor, as magpie's is
// (#870). A Codex backend (a ChatGPT sign-in, sub2api) takes it, and a
// call to it is drawn through magpie (drawing_route.go). A vendor's
// Responses API that knows no namespaces turns the whole request away with
// a bare 400, so a plain chat broke (#949). Such a vendor is asked again
// without the tool, and once that works it isn't sent it again.

// ImageNamespace is the namespace Codex's image tool is offered in.
const ImageNamespace = "image_gen"

// ImageToolRefused is how unfit remembers a provider refusing it.
const ImageToolRefused = "tool:" + ImageNamespace

// MayDropImageTool reports whether p is one that may not take Codex's
// image tool: anything but a ChatGPT sign-in and OpenAI's own API.
func MayDropImageTool(p provider.Provider) bool {
	return (p.Account == nil || p.Account.Agent != "codex") && !strings.HasSuffix(p.VendorHost(), "openai.com")
}

// WithoutImageTool is a Responses body without Codex's image tool among its
// tools, and whether it had it.
func WithoutImageTool(body []byte) ([]byte, bool) {
	if !wirejson.BodyHas(body, `"`+ImageNamespace+`"`) {
		return body, false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil {
		return body, false
	}
	tools, _ := m["tools"].([]any)
	kept := make([]any, 0, len(tools))
	for _, t := range tools {
		if tm, _ := t.(map[string]any); tm != nil && tm["type"] == "namespace" && tm["name"] == ImageNamespace {
			continue
		}
		kept = append(kept, t)
	}
	if len(kept) == len(tools) {
		return body, false
	}
	if len(kept) == 0 {
		delete(m, "tools")
		delete(m, "tool_choice")
	} else {
		m["tools"] = kept
	}
	out, err := wirejson.MarshalPlain(m)
	if err != nil {
		return body, false
	}
	return out, true
}

// WithoutImageToolReq is a translated request without Codex's image tool,
// which it offers flat (image_gen__imagegen), and whether it had it.
func WithoutImageToolReq(req *Request) (*Request, bool) {
	var kept []Tool
	for _, t := range req.Tools {
		if ns, ok := req.Namespaced[t.Name]; ok && ns.Namespace == ImageNamespace {
			continue
		}
		kept = append(kept, t)
	}
	if len(kept) == len(req.Tools) {
		return req, false
	}
	r := *req
	r.Tools = kept
	if len(kept) == 0 && r.ToolChoice != "" && r.ToolChoice != "none" {
		r.ToolChoice = ""
	}
	return &r, true
}
