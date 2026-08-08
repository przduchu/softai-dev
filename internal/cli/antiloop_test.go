package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAntiLoopRepeatAndDeepAfterFind(t *testing.T) {
	findArgs, _ := json.Marshal(map[string]string{"search_phrase": "softai-dev"})
	deepArgs, _ := json.Marshal(map[string]string{"search_phrase": "softai-dev"})

	skip, _, log := shouldSkipRepeatedTool("find_nearby_directory", findArgs, nil)
	if skip {
		t.Fatal("first find should run")
	}
	skip, msg, log := shouldSkipRepeatedTool("deep_scan_directories", deepArgs, log)
	if !skip || msg == "" {
		t.Fatal("deep after find same phrase should skip")
	}
	skip, _, log = shouldSkipRepeatedTool("find_nearby_directory", findArgs, log)
	if !skip {
		t.Fatal("second identical find should skip")
	}
	_ = log
}

func TestLooksLikeGlob(t *testing.T) {
	if !looksLikeGlobPattern("*.go") || !looksLikeGlobPattern("**/*.md") {
		t.Fatal("glob patterns")
	}
	if looksLikeGlobPattern("func RunSession") {
		t.Fatal("code pattern misclassified")
	}
}

func TestAntiLoopSaveMemorySameName(t *testing.T) {
	a1, _ := json.Marshal(map[string]string{"name": "softai-dev-rebuild-script", "content": "v1", "hook": "h"})
	a2, _ := json.Marshal(map[string]string{"name": "softai-dev-rebuild-script", "content": "v2 inne", "hook": "h2"})
	skip, _, log := shouldSkipRepeatedTool("save_memory", a1, nil)
	if skip {
		t.Fatal("first save ok")
	}
	skip, msg, _ := shouldSkipRepeatedTool("save_memory", a2, log)
	if !skip || msg == "" {
		t.Fatal("second save same name must skip even if content differs")
	}
}

func TestAntiLoopSaveMemoryGlobalCap(t *testing.T) {
	var log []string
	for i := 0; i < MaxSaveMemoryPerTurn; i++ {
		args, _ := json.Marshal(map[string]string{
			"name": fmt.Sprintf("fakt-%d", i), "content": "x", "hook": "h",
		})
		skip, _, newLog := shouldSkipRepeatedTool("save_memory", args, log)
		if skip {
			t.Fatalf("save %d should run", i)
		}
		log = newLog
	}
	extra, _ := json.Marshal(map[string]string{"name": "fakt-extra", "content": "x", "hook": "h"})
	skip, msg, _ := shouldSkipRepeatedTool("save_memory", extra, log)
	if !skip || !strings.Contains(msg, "limit") {
		t.Fatalf("%d+1 distinct save_memory must hit global cap, msg=%q", MaxSaveMemoryPerTurn, msg)
	}
}
