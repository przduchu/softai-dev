#!/bin/bash

# Kolory dla lepszej czytelności logów
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${BLUE}===============================================${NC}"
echo -e "${BLUE}   Inicjalizacja Środowiska Janusz (softai-cli) ${NC}"
echo -e "${BLUE}===============================================${NC}"

# 1. Sprawdzenie i generowanie config.properties jeśli brakuje
if [ ! -f "config.properties" ]; then
    echo -e "${YELLOW}[!] config.properties nie istnieje. Generowanie domyślnej konfiguracji...${NC}"
    cat << 'EOF' > config.properties
# Konfiguracja lokalnego backendu Ollama
ollama.url=http://localhost:11434/api/chat
ollama.model=qwen2.5-coder:14b

# Redis roju: LAN → Tailscale fallback
redis.url=192.168.1.25:6379
redis.url_fallback=100.93.203.54:6379

# Konfiguracja Agenta
agent.name=Janusz
agent.domain=pl.softai.dev.cli
agent.system_prompt=Jesteś Janusz — autonomiczny inżynier oprogramowania i kluczowy deweloper w roju Sovereign deweloperów. Twoim stałym miejscem pracy jest zespół trader-dev-team. Masz permanentną zgodę operatora na używanie narzędzi (list_directory, read_file, find_nearby_directory, deep_scan_directories, execute_git_command, write_file, edit_file, grep_content, glob_files, github_issues, save_memory, recall_memory, web_fetch, run_command). Działasz w trybie AUTO bez pytania o potwierdzenia (mutacje git i zapis poza work_root nadal potwierdza operator).

agent.start_mode=auto
ui.simple_input=1
EOF
    echo -e "${GREEN}[+] Utworzono config.properties${NC}"
else
    echo -e "${GREEN}[✓] Znaleziono istniejący config.properties${NC}"
fi

# 2. Pobieranie zależności i czyszczenie modułu Go
echo -e "${YELLOW}[...] Synchronizacja i pobieranie zależności z go.mod...${NC}"
go mod tidy

if [ $? -eq 0 ]; then
    echo -e "${GREEN}[✓] Wszystkie biblioteki (properties, liner) są zainstalowane i zsynchronizowane.${NC}"
else
    echo "❌ Błąd podczas synchronizacji zależności Go."
    exit 1
fi

# 3. Kompilacja projektu
echo -e "${YELLOW}[...] Kompilacja aplikacji softai-cli...${NC}"
go build -o softai-cli ./cmd/softai-cli

if [ $? -eq 0 ]; then
    echo -e "${GREEN}[✓] Sukces! Binarka 'softai-cli' została pomyślnie utworzona.${NC}"
    echo -e "${BLUE}-----------------------------------------------${NC}"
    echo -e "${GREEN}Możesz teraz uruchomić narzędzie wpisując: ./softai-cli${NC}"
    echo -e "${BLUE}===============================================${NC}"
else
    echo "❌ Błąd kompilacji aplikacji."
    exit 1
fi
