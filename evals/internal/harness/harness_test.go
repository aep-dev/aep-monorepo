package harness

import "testing"

func TestParseStreamJSONAgyEventFormat(t *testing.T) {
	sample := `
{"event":"init","conversation_id":"abc","init":{"cwd":"/tmp"}}
{"event":"step_update","step_update":{"step_index":0,"state":"DONE","step_type":"user_input"}}
{"event":"step_update","step_update":{"step_index":1,"state":"DONE","step_type":"run_command"}}
{"event":"step_update","step_update":{"step_index":2,"state":"DONE","step_type":"agent_response","usage":{"input_tokens":15780,"output_tokens":23,"thinking_tokens":21,"cache_read_tokens":0,"total_tokens":15803}}}
{"event":"result","result":{"conversation_id":"abc","status":"SUCCESS","response":"{\"remaining_books\":[]}\n","duration_seconds":3.0,"num_turns":2,"usage":{"input_tokens":15780,"output_tokens":23,"thinking_tokens":21,"cache_read_tokens":4000,"total_tokens":15803}}}
`
	res := parseStreamJSON("agy", "gemini-neon-medium", []byte(sample))
	if res.Model != "gemini-neon-medium" {
		t.Fatalf("model = %q, want gemini-neon-medium", res.Model)
	}
	if res.Turns != 2 {
		t.Fatalf("turns = %d, want 2", res.Turns)
	}
	if res.ToolCalls != 1 {
		t.Fatalf("tool calls = %d, want 1", res.ToolCalls)
	}
	if res.Usage.TotalTokens != 15803 || res.Usage.InputTokens != 15780 || res.Usage.OutputTokens != 23 || res.Usage.CacheReadTokens != 4000 {
		t.Fatalf("unexpected usage: %+v", res.Usage)
	}
	if res.FinalOutput != "{\"remaining_books\":[]}\n" {
		t.Fatalf("final output = %q", res.FinalOutput)
	}
}

func TestAgyPhaseClassification(t *testing.T) {
	sample := `
{"event":"step_update","step_update":{"step_index":0,"state":"DONE","step_type":"user_input"}}
{"event":"step_update","step_update":{"step_index":1,"state":"DONE","step_type":"agent_response","usage":{"input_tokens":18000,"output_tokens":50,"cache_read_tokens":0,"total_tokens":18050}}}
{"event":"step_update","step_update":{"step_index":2,"state":"DONE","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"curl -s http://127.0.0.1:9000/openapi.json"},"output":"{...25kb...}"}}}
{"event":"step_update","step_update":{"step_index":3,"state":"DONE","step_type":"agent_response","usage":{"input_tokens":8000,"output_tokens":100,"cache_read_tokens":16000,"total_tokens":8100}}}
{"event":"step_update","step_update":{"step_index":4,"state":"DONE","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"curl -s http://127.0.0.1:9000/orgs/acme/workspaces/core-api/tickets"},"output":"{\"results\":[]}"}}}
{"event":"step_update","step_update":{"step_index":5,"state":"DONE","step_type":"agent_response","usage":{"input_tokens":2000,"output_tokens":120,"cache_read_tokens":22000,"total_tokens":2120}}}
{"event":"step_update","step_update":{"step_index":6,"state":"DONE","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"curl -s -X POST http://127.0.0.1:9000/orgs/acme/workspaces/core-api/tickets/1:close"},"output":"{}"}}}
{"event":"step_update","step_update":{"step_index":7,"state":"DONE","step_type":"agent_response","usage":{"input_tokens":1500,"output_tokens":200,"cache_read_tokens":24000,"total_tokens":1700}}}
{"event":"result","result":{"status":"SUCCESS","response":"done","num_turns":1,"usage":{"input_tokens":29500,"output_tokens":470,"cache_read_tokens":62000,"total_tokens":29970}}}
`
	res := parseStreamJSON("agy", "", []byte(sample))
	if len(res.Steps) != 7 {
		t.Fatalf("expected 7 steps (4 llm + 3 tool), got %d", len(res.Steps))
	}
	byPhase := map[string]PhaseTokens{}
	var sumIn, sumCache, sumOut int
	for _, p := range res.Phases {
		byPhase[p.Phase] = p
		sumIn += p.InputTokens
		sumCache += p.CacheTokens
		sumOut += p.OutputTokens
	}
	if byPhase["init"].InputTokens != 18000 {
		t.Fatalf("init input = %d, want 18000", byPhase["init"].InputTokens)
	}
	if byPhase["discovery"].InputTokens != 8000 || byPhase["discovery"].ToolCalls != 1 {
		t.Fatalf("discovery = %+v, want input=8000 calls=1", byPhase["discovery"])
	}
	if byPhase["execution"].InputTokens != 2000 || byPhase["execution"].ToolCalls != 2 {
		t.Fatalf("execution = %+v, want input=2000 calls=2", byPhase["execution"])
	}
	if byPhase["synthesis"].InputTokens != 1500 || byPhase["synthesis"].OutputTokens != 200 {
		t.Fatalf("synthesis = %+v, want input=1500 out=200", byPhase["synthesis"])
	}
	if sumIn != 29500 || sumCache != 62000 || sumOut != 470 {
		t.Fatalf("phase totals (%d/%d/%d) do not conserve trial totals (29500/62000/470)", sumIn, sumCache, sumOut)
	}
}

func TestParseStreamJSONClaudeAndAgy(t *testing.T) {
	sample := `
{"type":"system","subtype":"init","model":"claude-sonnet-4"}
{"type":"assistant","message":{"model":"claude-sonnet-4","content":[{"type":"tool_use","name":"Bash"}],"usage":{"input_tokens":500,"output_tokens":80}}}
{"type":"assistant","message":{"model":"claude-sonnet-4","content":[{"type":"text","text":"All done."}],"usage":{"input_tokens":600,"output_tokens":90}}}
{"type":"result","subtype":"success","num_turns":2,"result":"{\"remaining_books\":[]}","usage":{"input_tokens":1100,"output_tokens":170,"cache_read_input_tokens":400,"cache_creation_input_tokens":100}}
`
	res := parseStreamJSON("claude", "", []byte(sample))
	if res.Model != "claude-sonnet-4" {
		t.Fatalf("model = %q, want claude-sonnet-4", res.Model)
	}
	if res.Turns != 2 {
		t.Fatalf("turns = %d, want 2", res.Turns)
	}
	if res.ToolCalls != 1 {
		t.Fatalf("tool calls = %d, want 1", res.ToolCalls)
	}
	if res.Usage.InputTokens != 1100 || res.Usage.OutputTokens != 170 || res.Usage.CacheReadTokens != 400 || res.Usage.CacheWriteTokens != 100 || res.Usage.TotalTokens != 1770 {
		t.Fatalf("unexpected usage: %+v", res.Usage)
	}
	if res.FinalOutput != `{"remaining_books":[]}` {
		t.Fatalf("final output = %q", res.FinalOutput)
	}
}

func TestParseCodexJSON(t *testing.T) {
	sample := `
{"type":"thread.started","model":"o4-mini"}
{"type":"item.completed","item":{"type":"command_execution","command":"curl ..."}}
{"type":"item.completed","item":{"type":"agent_message","text":"Finished lifecycle"}}
{"type":"turn.completed","usage":{"input_tokens":900,"cached_input_tokens":300,"output_tokens":120}}
`
	res := parseCodexJSON("", []byte(sample))
	if res.Model != "o4-mini" {
		t.Fatalf("model = %q, want o4-mini", res.Model)
	}
	if res.Turns != 1 || res.ToolCalls != 1 {
		t.Fatalf("turns=%d toolCalls=%d, want 1/1", res.Turns, res.ToolCalls)
	}
	if res.Usage.TotalTokens != 1320 {
		t.Fatalf("total tokens = %d, want 1320", res.Usage.TotalTokens)
	}
	if res.FinalOutput != "Finished lifecycle" {
		t.Fatalf("final output = %q", res.FinalOutput)
	}
}

func TestParsePiJSON(t *testing.T) {
	sample := `
{"type":"message_end","message":{"role":"assistant","model":"gemini-2.5-pro","content":[{"type":"toolCall","name":"bash"}],"usage":{"input":400,"output":60,"cacheRead":200}}}
{"type":"message_end","message":{"role":"assistant","model":"gemini-2.5-pro","content":[{"type":"text","text":"Done!"}],"usage":{"input":500,"output":40,"cacheRead":200}}}
`
	res := parsePiJSON("", []byte(sample))
	if res.Model != "gemini-2.5-pro" {
		t.Fatalf("model = %q", res.Model)
	}
	if res.Turns != 2 || res.ToolCalls != 1 {
		t.Fatalf("turns=%d toolCalls=%d, want 2/1", res.Turns, res.ToolCalls)
	}
	if res.Usage.TotalTokens != 1400 {
		t.Fatalf("total tokens = %d, want 1400", res.Usage.TotalTokens)
	}
	if res.FinalOutput != "Done!" {
		t.Fatalf("final output = %q", res.FinalOutput)
	}
}
