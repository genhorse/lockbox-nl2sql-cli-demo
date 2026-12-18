# Models Directory (`docker/models`)

This directory is the default host mount for `llama-server` (`${MODELS_DIR:-./models}:/models:ro`).
Large `.gguf` weights are intentionally not committed to Git; place downloaded models here
or point `MODELS_DIR` in `docker/.env` to an existing directory on your machine.

## Where to download GGUF models

- **Hugging Face (primary source):** Search for official or community GGUF repositories for
  the Gemma 4 family (for example, `unsloth` or `ggml-org` collections) and download the
  quantization that fits your hardware:
  - `gemma-4-E2B-it-Q4_K_M.gguf` — fastest CPU/WSL2 smoke tests and weak laptops.
  - `gemma-4-12B-it-Q4_K_M.gguf` — stronger SQL/join accuracy for demo runs (slower on CPU).
  - Larger `*-it` quantizations (such as `31B`) — for workstations/GPUs when scaling via
    config without changing Go code.
- **llama.cpp releases / docs:** Check `ggml-org/llama.cpp` on GitHub for compatible
  `llama-server` builds (`LLAMA_TAG` / `LLAMA_ASSET`) and GGUF notes.

## Wiring into Docker Compose

1. Copy `docker/.env.example` to `docker/.env`.
2. Set `MODEL_FILE` (and optionally `MODELS_DIR`, `LLM_THREADS`, `LLM_CTX`).
3. Keep `LLM_MODEL` aligned with the model name expected by your CLI config.

Example:

```dotenv
MODELS_DIR=./models
MODEL_FILE=gemma-4-12B-it-Q4_K_M.gguf
LLM_THREADS=8
LLM_CTX=4096
```
## Integrity check

Verify file size and sha256sum after downloading so a truncated GGUF does not fail mid-load inside llama-server.
