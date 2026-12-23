package cli

import (
	"encoding/json"
	"testing"
)

func TestNormalizeToolArgsFindDirAlias(t *testing.T) {
	args := normalizeToolArgs("find_nearby_directory", map[string]string{"dir": "softai-dev"})
	if args["search_phrase"] != "softai-dev" {
		t.Fatalf("dir alias: got %#v", args)
	}
	args = normalizeToolArgs("deep_scan_directories", map[string]string{"query": "trader"})
	if args["search_phrase"] != "trader" {
		t.Fatalf("query alias: got %#v", args)
	}
	// kanoniczny nie nadpisywany
	args = normalizeToolArgs("find_nearby_directory", map[string]string{
		"search_phrase": "keep", "dir": "other",
	})
	if args["search_phrase"] != "keep" {
		t.Fatalf("canonical preserved: %q", args["search_phrase"])
	}
	// abs/UNC → root, nie search_phrase
	args = normalizeToolArgs("find_nearby_directory", map[string]string{
		"dir": `\\asys-duchu\share`, "query": "bosa",
	})
	if args["root"] != `\\asys-duchu\share` || args["search_phrase"] != "bosa" {
		t.Fatalf("abs root+phrase: %#v", args)
	}
}

func TestNormalizeToolArgsJSON(t *testing.T) {
	raw := json.RawMessage(`{"dir":"softai-dev"}`)
	out := normalizeToolArgsJSON("find_nearby_directory", raw)
	var m map[string]string
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["search_phrase"] != "softai-dev" {
		t.Fatalf("got %#v", m)
	}
}

func TestIsStallReplyAsks(t *testing.T) {
	if !isStallReply("Czy chciałbyś, żebym wykonał głębszy skan z powrotem od ~/Documents/pr?") {
		t.Fatal("czy chciałbyś should stall")
	}
	if !isStallReply("Do you want me to continue the scan?") {
		t.Fatal("do you want should stall")
	}
	if !isStallReply("Zaczynam od otworzenia pliku CANON.md.") {
		t.Fatal("zaczynam od should stall")
	}
	if isStallReply("Projekt softai-dev to agent CLI w Go z Ollamą. Struktura: cmd/, internal/.") {
		t.Fatal("normal summary should not stall")
	}
}
