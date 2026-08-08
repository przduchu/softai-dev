package cli

// ExtraTools — C2/C3/C4 (włączane agent.tools_extra=search,browser,mcp|all).

var ExtraTools = []Tool{
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "web_search",
			Description: "Wyszukiwanie w sieci (DuckDuckGo HTML). Zwraca tytuły+URL; potem web_fetch/browser_snapshot.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"query": {Type: "string", Description: "Zapytanie wyszukiwania."},
				},
				Required: []string{"query"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "code_search",
			Description: "Szukanie w kodzie (rg jeśli dostępne, inaczej grep_content).",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"pattern": {Type: "string", Description: "Wzorzec / regex."},
					"path":    {Type: "string", Description: "Katalog startowy (default '.')."},
					"glob":    {Type: "string", Description: "Opcjonalny filtr plików (np. '*.go')."},
				},
				Required: []string{"pattern"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "browser_snapshot",
			Description: "Snapshot strony: title, nagłówki H1–H3, linki (HTTP, z SSRF guard).",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"url": {Type: "string", Description: "URL http(s)."},
				},
				Required: []string{"url"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "browser_open",
			Description: "Otwiera URL w systemowej przeglądarce (mutate — Guard).",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"url": {Type: "string", Description: "URL http(s)."},
				},
				Required: []string{"url"},
			},
		},
	},
	{
		Type: "function",
		Function: FunctionDesc{
			Name:        "mcp_call",
			Description: "Wywołanie narzędzia MCP (opt-in mcp.servers). server=list listuje; tool=list listuje tools serwera.",
			Parameters: Parameters{
				Type: "object",
				Properties: map[string]Property{
					"server":          {Type: "string", Description: "Nazwa z mcp.servers lub 'list'."},
					"tool":            {Type: "string", Description: "Nazwa toola MCP lub 'list'."},
					"arguments_json":  {Type: "string", Description: "JSON obiektu argumentów."},
				},
				Required: []string{"server"},
			},
		},
	},
}
