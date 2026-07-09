#!/usr/bin/env bash
# Pull coding models into Ollama
echo "== Pulling Qwen 2.5 Coder (7B) for coding assistance =="
docker compose exec -T ollama-coder ollama pull qwen2.5-coder:7b

echo "== Pulling Qwen 2.5 Coder (14B) for deep code reasoning =="
docker compose exec -T ollama-coder ollama pull qwen2.5-coder:14b

echo "== Ollama Coding Models Status =="
docker compose exec -T ollama-coder ollama list
