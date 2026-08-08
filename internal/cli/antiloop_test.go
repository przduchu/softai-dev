package cli

import (
	"encoding/json"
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
