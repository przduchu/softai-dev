package cli

// C4 — minimalny klient MCP (stdio JSON-RPC). Opt-in: mcp.servers=name:command args...
// Format (wpisy |):
//   mcp.servers=fs:npx -y @modelcontextprotocol/server-filesystem /tmp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type mcpServerSpec struct {
	Name string
	Cmd  string
	Args []string
}

var (
	mcpSpecs []mcpServerSpec
	mcpMu    sync.Mutex
	mcpIDSeq atomic.Int64
)

// InitMCP — parsuje mcp.servers z configu.
func InitMCP(raw string) {
	mcpMu.Lock()
	defer mcpMu.Unlock()
	mcpSpecs = nil
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	for _, part := range strings.Split(raw, "|") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		colon := strings.Index(part, ":")
		if colon <= 0 {
			continue
		}
		name := strings.TrimSpace(part[:colon])
		rest := strings.TrimSpace(part[colon+1:])
		fields := strings.Fields(rest)
		if name == "" || len(fields) == 0 {
			continue
		}
		mcpSpecs = append(mcpSpecs, mcpServerSpec{Name: name, Cmd: fields[0], Args: fields[1:]})
	}
}

func mcpListServers() string {
	mcpMu.Lock()
	defer mcpMu.Unlock()
	if len(mcpSpecs) == 0 {
		return "Brak mcp.servers w config (opt-in). Przykład: mcp.servers=fs:npx -y @modelcontextprotocol/server-filesystem /tmp"
	}
	var names []string
	for _, s := range mcpSpecs {
		names = append(names, fmt.Sprintf("- %s → %s %s", s.Name, s.Cmd, strings.Join(s.Args, " ")))
	}
	return "Skonfigurowane serwery MCP:\n" + strings.Join(names, "\n")
}

func findMCP(name string) (mcpServerSpec, bool) {
	mcpMu.Lock()
	defer mcpMu.Unlock()
	for _, s := range mcpSpecs {
		if strings.EqualFold(s.Name, name) {
			return s, true
		}
	}
	return mcpServerSpec{}, false
}

type mcpReq struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int64       `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

type mcpResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func mcpCall(server, tool, argsJSON string) string {
	if server == "" || strings.EqualFold(server, "list") {
		return mcpListServers()
	}
	spec, ok := findMCP(server)
	if !ok {
		return fmt.Sprintf("Błąd: nieznany server MCP %q.\n%s", server, mcpListServers())
	}
	if tool == "" || tool == "list" {
		return mcpRoundTrip(spec, "tools/list", map[string]interface{}{})
	}
	var args map[string]interface{}
	if strings.TrimSpace(argsJSON) != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return fmt.Sprintf("Błąd arguments_json: %v", err)
		}
	}
	return mcpRoundTrip(spec, "tools/call", map[string]interface{}{
		"name":      tool,
		"arguments": args,
	})
}

func mcpRoundTrip(spec mcpServerSpec, method string, params interface{}) string {
	cmd := exec.Command(spec.Cmd, spec.Args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Sprintf("MCP stdin: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Sprintf("MCP stdout: %v", err)
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return fmt.Sprintf("MCP start (%s): %v — sprawdź mcp.servers i PATH", spec.Cmd, err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()

	enc := json.NewEncoder(stdin)
	send := func(method string, params interface{}) (mcpResp, error) {
		id := mcpIDSeq.Add(1)
		req := mcpReq{JSONRPC: "2.0", ID: id, Method: method, Params: params}
		if err := enc.Encode(req); err != nil {
			return mcpResp{}, err
		}
		return mcpReadResponse(stdout, id, 25*time.Second)
	}

	if _, err := send("initialize", map[string]interface{}{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]interface{}{},
		"clientInfo":      map[string]string{"name": "softai-cli", "version": "2c"},
	}); err != nil {
		return fmt.Sprintf("MCP initialize: %v", err)
	}
	_ = enc.Encode(map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})

	resp, err := send(method, params)
	if err != nil {
		return fmt.Sprintf("MCP %s: %v", method, err)
	}
	if resp.Error != nil {
		return fmt.Sprintf("MCP error %d: %s", resp.Error.Code, resp.Error.Message)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, resp.Result, "", "  "); err != nil {
		return string(resp.Result)
	}
	out := pretty.Bytes()
	if len(out) > 32*1024 {
		out = append(out[:32*1024], []byte("…")...)
	}
	return string(out)
}

func mcpReadResponse(r io.Reader, wantID int64, timeout time.Duration) (mcpResp, error) {
	type result struct {
		resp mcpResp
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		br := bufio.NewReader(r)
		for {
			line, err := br.ReadBytes('\n')
			if err != nil {
				ch <- result{err: err}
				return
			}
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}
			var resp mcpResp
			if json.Unmarshal(line, &resp) != nil {
				continue
			}
			if resp.ID == wantID {
				ch <- result{resp: resp}
				return
			}
		}
	}()
	select {
	case res := <-ch:
		return res.resp, res.err
	case <-time.After(timeout):
		return mcpResp{}, fmt.Errorf("timeout %s", timeout)
	}
}
