package cli

// C1 — rejestr tooli z klasą ryzyka (read|network|mutate). Extra toolsy włączane configiem
// agent.tools_extra=search,browser,mcp (csv). Guard używa risk=mutate jak git/github_write.

import (
	"strings"
	"sync"
)

type ToolRisk string

const (
	RiskRead    ToolRisk = "read"
	RiskNetwork ToolRisk = "network"
	RiskMutate  ToolRisk = "mutate"
)

type ToolMeta struct {
	Name  string
	Risk  ToolRisk
	Extra string // grupa: "" = core, "search"|"browser"|"mcp"
}

var (
	regMu    sync.RWMutex
	toolMeta = map[string]ToolMeta{}
	// EnabledExtras — z config agent.tools_extra (po InitToolRegistry).
	EnabledExtras = map[string]bool{}
)

func init() {
	// Core — zawsze dostępne.
	core := []ToolMeta{
		{Name: "list_directory", Risk: RiskRead},
		{Name: "read_file", Risk: RiskRead},
		{Name: "find_nearby_directory", Risk: RiskRead},
		{Name: "deep_scan_directories", Risk: RiskRead},
		{Name: "execute_git_command", Risk: RiskMutate}, // Guard i tak rozróżnia read-only
		{Name: "write_file", Risk: RiskMutate},
		{Name: "edit_file", Risk: RiskMutate},
		{Name: "grep_content", Risk: RiskRead},
		{Name: "glob_files", Risk: RiskRead},
		{Name: "github_issues", Risk: RiskNetwork},
		{Name: "github_write", Risk: RiskMutate},
		{Name: "save_memory", Risk: RiskMutate},
		{Name: "recall_memory", Risk: RiskRead},
		{Name: "search_thread_history", Risk: RiskRead},
		{Name: "web_fetch", Risk: RiskNetwork},
		{Name: "run_command", Risk: RiskNetwork},
	}
	for _, m := range core {
		toolMeta[m.Name] = m
	}
	// Extra (włączane przez tools_extra)
	extras := []ToolMeta{
		{Name: "web_search", Risk: RiskNetwork, Extra: "search"},
		{Name: "code_search", Risk: RiskRead, Extra: "search"},
		{Name: "browser_snapshot", Risk: RiskNetwork, Extra: "browser"},
		{Name: "browser_open", Risk: RiskMutate, Extra: "browser"},
		{Name: "mcp_call", Risk: RiskMutate, Extra: "mcp"},
	}
	for _, m := range extras {
		toolMeta[m.Name] = m
	}
}

// InitToolRegistry — parsuje agent.tools_extra (csv: search,browser,mcp,all).
func InitToolRegistry(extrasCSV string) {
	regMu.Lock()
	defer regMu.Unlock()
	EnabledExtras = map[string]bool{}
	for _, p := range strings.Split(extrasCSV, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if p == "all" {
			EnabledExtras["search"] = true
			EnabledExtras["browser"] = true
			EnabledExtras["mcp"] = true
			continue
		}
		EnabledExtras[p] = true
	}
}

func extraEnabled(group string) bool {
	regMu.RLock()
	defer regMu.RUnlock()
	if group == "" {
		return true
	}
	return EnabledExtras[group]
}

// ActiveTools — AgentTools + ekstra zarejestrowane i włączone.
func ActiveTools() []Tool {
	out := make([]Tool, 0, len(AgentTools)+8)
	out = append(out, AgentTools...)
	for _, t := range ExtraTools {
		meta, ok := toolMeta[t.Function.Name]
		if !ok || !extraEnabled(meta.Extra) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// ToolRiskOf — ryzyko narzędzia (domyślnie read).
func ToolRiskOf(name string) ToolRisk {
	regMu.RLock()
	defer regMu.RUnlock()
	if m, ok := toolMeta[name]; ok {
		return m.Risk
	}
	return RiskRead
}

// RegistryRequiresConfirm — mutate z rejestru (poza specjalnymi ścieżkami git/write/pamięci).
func RegistryRequiresConfirm(name string) (bool, string) {
	if ToolRiskOf(name) == RiskMutate {
		switch name {
		case "execute_git_command", "write_file", "edit_file", "github_write":
			return false, "" // obsłużone w guardReason szczegółowo
		case "save_memory":
			// Lokalna wiedza ~/.softai/threads/<id>/memory — w AUTO/TRUSTED bez Guard.
			return false, ""
		}
		return true, "narzędzie klasy mutate (" + name + ")"
	}
	return false, ""
}
