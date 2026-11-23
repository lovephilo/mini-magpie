package usage

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

const (
	piLead       = "01a1d480-175f-7297-b482-4707b3e6e44c"
	piChild      = "01a1d480-2447-77e7-b4d4-1747dc3bd17c"
	piOtherChild = "01a1d480-2447-77e7-b4d4-1747dc3bd17d"
	piLeadName   = "2026-11-13T10-42-06-815Z_" + piLead
	piModel      = "deepseek/deepseek-flash"
)

// piGatewayFixture copies the real Pi 1.4.0 / pi-subagents 0.88.1 session
// headers and assistant message, changing the provider and token counts to
// the case being checked. No network or live agent configuration is used.
func piGatewayFixture(t *testing.T, children []string, separate bool) time.Time {
	t.Helper()
	sessionHome(t)
	piDir := filepath.Join(os.Getenv("HOME"), "pi")
	t.Setenv("PI_CODING_AGENT_DIR", piDir)
	cfg := settings.Load()
	cfg.ModelPrices = map[string]settings.ModelPrice{"*/" + piModel: {Input: new(2.0), Output: new(10.0), CacheRead: new(0.0), CacheWrite: new(0.0)}}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	fixture := filepath.Join("..", "sessions", "testdata", "pi-subagents", "sessions", "--work-sub--")
	leadBytes, err := os.ReadFile(filepath.Join(fixture, piLeadName+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	leadHeader := leadBytes[:0]
	for i, b := range leadBytes {
		if b == '\n' {
			leadHeader = leadBytes[:i+1]
			break
		}
	}
	leadPath := filepath.Join(piDir, "sessions", "--work-sub--", piLeadName+".jsonl")
	if err := os.MkdirAll(filepath.Dir(leadPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(leadPath, leadHeader, 0600); err != nil {
		t.Fatal(err)
	}
	childFixture := filepath.Join(fixture, piLeadName, "f02b704a-f55f-4568-98ba-05388c32fb11", "run-0", "session.jsonl")
	data, err := os.Open(childFixture)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	var header, message map[string]any
	scan := bufio.NewScanner(data)
	for scan.Scan() {
		var line map[string]any
		if err := json.Unmarshal(scan.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		if line["type"] == "session" {
			header = line
		}
		m, ok := line["message"].(map[string]any)
		if ok && m["role"] == "assistant" {
			message = line
			break
		}
	}
	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}
	if header == nil || message == nil {
		t.Fatal("fixture lacks the real Pi header or assistant message")
	}
	at, err := time.Parse(time.RFC3339Nano, message["timestamp"].(string))
	if err != nil {
		t.Fatal(err)
	}
	m := message["message"].(map[string]any)
	m["provider"] = "my-custom-gateway"
	m["usage"] = map[string]any{"input": 100, "output": 10, "cacheRead": 0, "cacheWrite": 0}
	header["parentSession"] = leadPath
	root := filepath.Join(piDir, "sessions", "--work-sub--", piLeadName)
	if separate {
		root = filepath.Join(os.Getenv("HOME"), "pi-subagents")
		cfg := filepath.Join(piDir, "extensions", "subagent", "config.json")
		if err := os.MkdirAll(filepath.Dir(cfg), 0700); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]string{"defaultSessionDir": root})
		if err := os.WriteFile(cfg, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range children {
		header["id"] = id
		message["id"] = fmt.Sprintf("fixture-%d", i)
		a, _ := json.Marshal(header)
		b, _ := json.Marshal(message)
		path := filepath.Join(root, fmt.Sprintf("run-%d", i), "run-0", "session.jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(append(a, '\n'), append(b, '\n')...), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return at
}

func TestPiSubagentGatewayUsage(t *testing.T) {
	for _, separate := range []bool{false, true} {
		t.Run(fmt.Sprintf("separate-directory=%t", separate), func(t *testing.T) {
			at := piGatewayFixture(t, []string{piChild}, separate)
			Append(Record{Time: at, Agent: "pi", Provider: "relay", Model: piModel, Session: piChild, Input: 100, Output: 10, Status: 200})
			calls := sessions.Calls(time.Time{})
			if len(calls) != 1 || calls[0].Session != piLead || calls[0].SourceSession != piChild {
				t.Fatalf("local calls must retain both lead and child identity: %+v", calls)
			}
			listed := sessions.List(0)
			if len(listed) != 1 || listed[0].ID != piLead || listed[0].Input != 100 || listed[0].Output != 10 {
				t.Fatalf("Pi child should still be shown in its lead session: %+v", listed)
			}
			gateway, direct := Summaries(All)
			if gateway.Input+direct.Input != 100 || gateway.Output+direct.Output != 10 || gateway.Calls+direct.Calls != 1 || math.Abs(gateway.Cost+direct.Cost-0.0003) > 1e-12 {
				t.Errorf("usage counted the same call twice: gateway=%+v direct=%+v", gateway.Totals, direct.Totals)
			}
			for name, result := range map[string]Totals{"ledger": LedgerOf(All, Filter{}).Sum, "requests": QueryPage(All, Filter{}, 0, 100).Sum} {
				if result.Calls != 1 || result.Input != 100 || result.Output != 10 || math.Abs(result.Cost-0.0003) > 1e-12 {
					t.Errorf("%s counted the same call twice: %+v", name, result)
				}
			}
			page := QueryPage(All, Filter{}, 0, 100)
			if page.Total != 1 || page.Through.Calls != 1 || page.Direct.Calls != 0 {
				t.Errorf("requests should retain the gateway row only: total=%d through=%+v direct=%+v", page.Total, page.Through, page.Direct)
			}
		})
	}
}

func TestPiSubagentGatewayKeepsIndependentCalls(t *testing.T) {
	for _, tc := range []struct {
		name, gatewayAgent, gatewaySession string
		source                             string
		children                           []string
		mapping                            map[string]string
		wantCalls                          int
	}{
		{"different Pi subagents", "pi", piChild, "", []string{piChild, piOtherChild}, nil, 2},
		{"different Pi session", "pi", piLead, "", []string{piChild}, nil, 2},
		{"plugin session with same id", "plugin-agent", piChild, "", []string{piChild}, nil, 2},
		{"plugin mapped to Pi", "plugin-agent", piChild, "", []string{piChild}, map[string]string{"plugin-agent": "pi"}, 2},
		{"independent reported call", "pi", piChild, SourceReported, []string{piChild}, nil, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := piGatewayFixture(t, tc.children, false)
			if tc.mapping != nil {
				cfg := settings.Load()
				cfg.ClientAgents = tc.mapping
				if err := settings.Save(cfg); err != nil {
					t.Fatal(err)
				}
			}
			Append(Record{Time: at, Agent: tc.gatewayAgent, Provider: "relay", Model: piModel, Session: tc.gatewaySession, Input: 100, Output: 10, Status: 200, Source: tc.source})
			page := QueryPage(All, Filter{}, 0, 100)
			ledger := LedgerOf(All, Filter{})
			for name, rows := range map[string][]Row{"requests": page.Rows, "ledger": ledger.Rows} {
				for _, row := range rows {
					if row.Source == "log" && (row.Session != piLead || row.NativeSession != "") {
						t.Errorf("%s: local call should show its lead and no invented request header: %+v", name, row)
					}
				}
			}
			_, direct := Summaries(All)
			for name, result := range map[string]Totals{"requests": page.Sum, "ledger": ledger.Sum} {
				if result.Calls != tc.wantCalls || result.Input != tc.wantCalls*100 || result.Output != tc.wantCalls*10 {
					t.Errorf("%s merged independent calls: %+v", name, result)
				}
			}
			if direct.Calls != 1 || len(direct.Sessions) != 1 || direct.Sessions[0].ID != piLead {
				t.Errorf("remaining local call must be shown under its lead: %+v", direct)
			}
		})
	}
}

func TestPiSubagentGatewayCompetesOnlyWithPi(t *testing.T) {
	at := piGatewayFixture(t, []string{piChild}, false)
	cfg := settings.Load()
	cfg.ClientAgents = map[string]string{"pi": "other-agent"}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"plugin-agent", "pi"} {
		Append(Record{Time: at, Agent: agent, Provider: "relay", Model: piModel, Session: piChild, Input: 100, Output: 10, Status: 200})
	}
	for name, result := range map[string]Totals{"requests": QueryPage(All, Filter{}, 0, 100).Sum, "ledger": LedgerOf(All, Filter{}).Sum} {
		if result.Calls != 2 || result.Input != 200 || result.Output != 20 {
			t.Errorf("%s: Pi and plugin calls must each count once: %+v", name, result)
		}
	}
	if d := Direct(All); d.Calls != 0 {
		t.Errorf("the matching Pi call was left as direct: %+v", d.Totals)
	}
}

func TestPiSubagentGatewayAmbiguous(t *testing.T) {
	at := piGatewayFixture(t, []string{piChild}, false)
	for range 2 {
		Append(Record{Time: at, Agent: "pi", Provider: "relay", Model: piModel, Session: piChild, Input: 100, Output: 10, Status: 200})
	}
	for name, result := range map[string]Totals{"requests": QueryPage(All, Filter{}, 0, 100).Sum, "ledger": LedgerOf(All, Filter{}).Sum} {
		if result.Calls != 3 || result.Input != 300 || result.Output != 30 {
			t.Errorf("%s guessed which identical request matched: %+v", name, result)
		}
	}
}

func TestPiSubagentGatewayCompetingLocalCalls(t *testing.T) {
	at := time.Now()
	tokens := sessions.Tokens{Input: 100, Output: 10}
	calls := []sessions.Call{
		{Time: at, Agent: "pi", Session: piLead, SourceSession: piChild, Model: piModel, Tokens: tokens},
		{Time: at, Agent: "other-agent", Session: piChild, Model: piModel, Tokens: tokens},
	}
	record := Record{Time: at, Agent: "pi", Provider: "relay", Model: piModel, Session: piChild, Input: 100, Output: 10, Status: 200}
	if matched := gatewayMatches([]Record{record}, calls); len(matched) != 0 {
		t.Fatalf("one request with two eligible local calls was guessed: %+v", matched)
	}
}

// The old Requests cache can contain rows with the lead ID alone, even when
// the source file has not changed. A restart must rebuild it, and a later
// restart must preserve the child's identity in the new compact cache.
func TestPiSubagentRequestsCacheUpgrade(t *testing.T) {
	at := piGatewayFixture(t, []string{piChild}, false)
	Append(Record{Time: at, Agent: "pi", Provider: "relay", Model: piModel, Session: piChild, Input: 100, Output: 10, Status: 200})
	least := requestDiskLeast
	requestDiskLeast = 1
	t.Cleanup(func() { requestDiskSaves.Wait(); requestDiskLeast = least })
	st := readRequestState(Clock())
	if err := os.MkdirAll(filepath.Dir(requestDiskPath()), 0700); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(requestDiskPath())
	if err != nil {
		t.Fatal(err)
	}
	w := bufio.NewWriter(out)
	oldBinary := sourceKey(rowSource, "calls-v16")
	if err := writeDiskEntry(w, diskHeader(oldBinary, st.root, st.meta)); err != nil {
		t.Fatal(err)
	}
	for _, source := range st.sources {
		calls := sessions.ReadCallSource(source)
		for i := range calls {
			calls[i].SourceSession = ""
		}
		chunk := sessionChunk(source, calls, sessionRowPricer(st.cfg))
		if err := writeDiskEntry(w, diskEntry(nil, chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	forget := func() {
		requestDiskSaves.Wait()
		requestCache.Lock()
		requestCache.chunks = map[string]*rowChunk{}
		requestCache.pages, requestCache.parts, requestCache.pairs, requestCache.heats = nil, nil, nil, nil
		requestCache.key = ""
		requestCache.Unlock()
		sessions.Reset()
	}
	var reads atomic.Int32
	page := func() RequestPage {
		reads.Store(0)
		got := queryPage(All, Filter{}, 0, 100, func(s sessions.CallSource) []sessions.Call {
			reads.Add(1)
			return sessions.ReadCallSource(s)
		})
		if got.Total != 1 || got.Sum.Input != 100 || got.Sum.Output != 10 {
			t.Errorf("cache returned duplicate or lost calls: %d rows, %+v", got.Total, got.Sum)
		}
		return got
	}
	forget()
	page()
	if reads.Load() == 0 {
		t.Fatal("the old Requests cache was reused instead of rebuilt")
	}
	requestDiskSaves.Wait()
	forget()
	page()
	if reads.Load() != 0 {
		t.Fatalf("the new Requests cache was not reloaded: %d source reads", reads.Load())
	}
}
