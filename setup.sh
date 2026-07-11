#!/bin/bash

# Kolory dla lepszej czytelności logów
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${BLUE}===============================================${NC}"
echo -e "${BLUE}   Inicjalizacja Środowiska SoftAI Agent CLI   ${NC}"
echo -e "${BLUE}===============================================${NC}"

# 1. Sprawdzenie i generowanie config.properties jeśli brakuje
if [ ! -f "config.properties" ]; then
    echo -e "${YELLOW}[!] config.properties nie istnieje. Generowanie domyślnej konfiguracji...${NC}"
    cat << 'EOF' > config.properties
# Konfiguracja lokalnego backendu Ollama (port 11435 dla softai-dev)
ollama.url=http://localhost:11435/api/chat
ollama.model=qwen2.5-coder:14b

# Konfiguracja Agenta i System Promptu
agent.name=SoftAI Agent
agent.domain=pl.softai.dev.cli
agent.system_prompt=Jesteś lokalnym, w pełni autonomicznym agentem AI o nazwie SoftAI Agent. Działasz lokalnie w środowisku WSL2/Linux. Masz do dyspozycji narzędzia systemowe 'list_directory', 'read_file', 'execute_git_command' oraz 'execute_github_command'. Jeśli deweloper prosi Cię o sprawdzenie projektu, katalogu lub plików, użyj odpowiedniego narzędzia, aby samodzielnie zbadać strukturę i zawartość. Nie zgaduj, co jest w plikach – przeczytaj je za pomocą narzędzi.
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