# softai-dev — Coding Assistant AI Infrastructure

This repository defines the infrastructure for running a local coding assistant AI using containerized Ollama. 

It is separated from the `trader` trading project and designed specifically to host coding LLMs (e.g. `qwen2.5-coder`) for developer productivity (acting as a backend for tools like Cline, Continue, Cursor, or VS Code extensions).

---

## 🛠️ Design & Features

1. **Port Isolation:** Exposes port **`11435`** on the host, preventing conflicts with the main trading LLM infrastructure (`trader-llm`) which runs on port `11434`.
2. **Shared SSD Volume:** Uses the fast 150 GB SSD partition (`/mnt/traderdata/ollama` or `/opt/trader-data/ollama`) to store LLM model files. Sharing the volume between both containers saves disk space by preventing duplicate model downloads.
3. **Hardware Acceleration:** Native GPU passthrough enabled for NVIDIA cards using the Docker Compose resources block.

---

## 🚀 Getting Started

### 1. Start the coding AI container
Ensure Docker and the NVIDIA Container Toolkit are installed, then run:
```bash
docker compose up -d
```

### 2. Pull the Coding Models
Run the helper script to download the code-specific models (`qwen2.5-coder:7b` for speed, `qwen2.5-coder:14b` for complex tasks):
```bash
chmod +x pull-models.sh
./pull-models.sh
```

### 3. Connect to your IDE
Configure your IDE extension (e.g., **Continue**, **Cline**, or **Cursor**) to use:
* **API Endpoint:** `http://localhost:11435` (or `http://127.0.0.1:11435`)
* **Provider:** `ollama`
* **Models:** `qwen2.5-coder:7b` / `qwen2.5-coder:14b`
