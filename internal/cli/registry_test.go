package cli

import "testing"

func TestInitToolRegistryAndActiveTools(t *testing.T) {
	InitToolRegistry("")
	nCore := len(ActiveTools())
	if nCore < len(AgentTools) {
		t.Fatalf("core tools missing: %d", nCore)
	}
	InitToolRegistry("search,browser")
	n := len(ActiveTools())
	if n <= nCore {
		t.Fatalf("extras not added: core=%d all=%d", nCore, n)
	}
	InitToolRegistry("all")
	if !EnabledExtras["mcp"] || !EnabledExtras["search"] {
		t.Fatal("all should enable mcp+search")
	}
}

func TestToolRiskMutate(t *testing.T) {
	if ToolRiskOf("browser_open") != RiskMutate {
		t.Fatal("browser_open mutate")
	}
	if ToolRiskOf("web_search") != RiskNetwork {
		t.Fatal("web_search network")
	}
	must, _ := RegistryRequiresConfirm("browser_open")
	if !must {
		t.Fatal("browser_open should require confirm via registry")
	}
	must, _ = RegistryRequiresConfirm("save_memory")
	if must {
		t.Fatal("save_memory must NOT require confirm via registry (AUTO-friendly)")
	}
}
