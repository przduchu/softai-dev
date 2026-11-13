package cli

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestAntiLoopRepeatAndDeepAfterFind(t *testing.T) {
	findArgs, _ := json.Marshal(map[string]string{"search_phrase": "softai-dev"})
	deepArgs, _ := json.Marshal(map[string]string{"search_phrase": "softai-dev"})

	skip, _, _ := shouldSkipRepeatedTool("find_nearby_directory", findArgs, nil)
	if skip {
		t.Fatal("first find should run")
	}
	log := appendToolLog(nil, "find_nearby_directory", findArgs)
	skip, msg, _ := shouldSkipRepeatedTool("deep_scan_directories", deepArgs, log)
	if !skip || msg == "" {
		t.Fatal("deep after find same phrase should skip")
	}
	skip, _, _ = shouldSkipRepeatedTool("find_nearby_directory", findArgs, log)
	if !skip {
		t.Fatal("second identical find should skip")
	}
}

func TestAntiLoopFailedCallDoesNotBlockRetry(t *testing.T) {
	args, _ := json.Marshal(map[string]string{"path": "softai-dev/README.md"})
	skip, _, _ := shouldSkipRepeatedTool("read_file", args, nil)
	if skip {
		t.Fatal("first read should run")
	}
	// symulacja: Błąd → nie dopisujemy do logu
	if toolCallSucceeded("Błąd: no such file") {
		t.Fatal("Błąd is not success")
	}
	skip, _, _ = shouldSkipRepeatedTool("read_file", args, nil)
	if skip {
		t.Fatal("retry after failure must be allowed")
	}
	log := appendToolLog(nil, "read_file", args)
	skip, _, _ = shouldSkipRepeatedTool("read_file", args, log)
	if !skip {
		t.Fatal("retry after success must skip")
	}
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
	skip, _, _ := shouldSkipRepeatedTool("save_memory", a1, nil)
	if skip {
		t.Fatal("first save ok")
	}
	log := appendToolLog(nil, "save_memory", a1)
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
		skip, _, _ := shouldSkipRepeatedTool("save_memory", args, log)
		if skip {
			t.Fatalf("save %d should run", i)
		}
		log = appendToolLog(log, "save_memory", args)
	}
	extra, _ := json.Marshal(map[string]string{"name": "fakt-extra", "content": "x", "hook": "h"})
	skip, msg, _ := shouldSkipRepeatedTool("save_memory", extra, log)
	if !skip || !strings.Contains(msg, "limit") {
		t.Fatalf("%d+1 distinct save_memory must hit global cap, msg=%q", MaxSaveMemoryPerTurn, msg)
	}
}

func TestRewriteProjectRelativeFile(t *testing.T) {
	zachowajKorzenie(t)
	WorkRoot = "/Users/x/Documents/pr/softai-dev"
	DocumentsRoot = "/Users/x/Documents"
	got, ok := rewriteLocalPath("softai-dev/README.md")
	want := filepath.Join(WorkRoot, "README.md")
	if !ok || got != want {
		t.Fatalf("got %q want %q ok=%v", got, want, ok)
	}
}
