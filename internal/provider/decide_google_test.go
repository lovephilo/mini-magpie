package provider

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Google's Decisions API, as its reference gives it
// (aistudio.google.com/api-reference/decisions/create-decision, 11-11):
// the yes-or-no example's request and its answer.
const (
	googleNoulAsk    = `{"model": "gemini-decision-1","input": "Customer message: Hi, I was charged twice for my monthly subscription this morning. Can you refund the duplicate charge?","questions": {"needs_billing_refund": {"type": "noul","instructions": "Determine whether the customer is requesting a billing refund.","criteria": {"true_description": "The customer explicitly asks for a refund or reversal of a charge.","false_description": "The customer is asking a general question or reporting a non-billing issue."}}}}`
	googleNoulAnswer = `{
    "answers": {
      "needs_billing_refund": {
        "type": "noul",
        "confidence": 0.97,
        "noul": 0.97
      }
    },
    "usage": {
      "input_tokens_by_modality": [
        {
          "modality": "text",
          "tokens": 152
        }
      ],
      "total_input_tokens": 152,
      "total_output_tokens": 0,
      "total_tokens": 152
    }
  }`
	// what an object as the input was answered with (WangYeruo on X)
	googleNoType = `{"error":{"code":400,"message":"type parameter is required at input[0]","status":"INVALID_ARGUMENT"}}`
)

func sameJSON(t *testing.T, what string, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("%s: %v in %s", what, err, got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("%s:\n got %s\nwant %s", what, got, want)
	}
}

// A System One request goes to Google as its Decisions API takes it: the
// state as the input, text as it is and an object as its JSON text, a
// choice's undescribed option with an empty description, images as image
// blocks after the text; and its answer comes back as System One's, with
// its usage named as System One names it.
func TestGoogleDecideWire(t *testing.T) {
	ask := strings.Replace(googleNoulAsk, `"input"`, `"state"`, 1)
	sameJSON(t, "text state", DecideAsk(ViaGoogle, GoogleDecision, []byte(ask)), googleNoulAsk)

	obj := `{"model":"gemini-decision-1","state":{"message":"fix the build","previous_message_kind":"coding"},"questions":{"intent":{"type":"choice","instructions":"Which?","criteria":{"coding":null,"chat":"small talk"}}},"images":["data:image/png;base64,iVBORw0KGgo=","https://example.com/a.jpg"]}`
	sameJSON(t, "object state", DecideAsk(ViaGoogle, GoogleDecision, []byte(obj)),
		`{"model":"gemini-decision-1","input":[{"type":"text","text":"{\"message\":\"fix the build\",\"previous_message_kind\":\"coding\"}"},{"type":"image","data":"iVBORw0KGgo=","mime_type":"image/png"},{"type":"image","uri":"https://example.com/a.jpg"}],"questions":{"intent":{"type":"choice","instructions":"Which?","criteria":{"coding":"","chat":"small talk"}}}}`)

	status, b := DecideResult(ViaGoogle, 200, []byte(googleNoulAnswer))
	if status != 200 {
		t.Fatalf("status %d", status)
	}
	sameJSON(t, "answer", b, `{"answers":{"needs_billing_refund":{"type":"noul","confidence":0.97,"noul":0.97}},"usage":{"input_tokens":152,"output_tokens":0}}`)

	// an input its filters blocked answers nothing: a 400 that says why
	status, b = DecideResult(ViaGoogle, 200, []byte(`{"answers":{},"prompt_feedback":{"block_reason":"safety","block_reason_message":"Harmful content."}}`))
	if status != 400 || APIError(b, "") != "Google blocked the input (safety): Harmful content." {
		t.Fatalf("blocked: %d %s", status, b)
	}
	// a refusal is passed on as Google gave it
	if status, b = DecideResult(ViaGoogle, 400, []byte(googleNoType)); status != 400 || string(b) != googleNoType {
		t.Fatalf("refusal: %d %s", status, b)
	}
	// and nothing changes for any other way of asking
	for _, via := range []string{ViaSystemOne, ViaVercel} {
		if got := DecideAsk(via, "jev-latest", []byte(obj)); string(got) != obj {
			t.Fatalf("%s: %s", via, got)
		}
		if status, got := DecideResult(via, 200, []byte(googleNoulAnswer)); status != 200 || string(got) != googleNoulAnswer {
			t.Fatalf("%s answer: %d %s", via, status, got)
		}
	}
}
