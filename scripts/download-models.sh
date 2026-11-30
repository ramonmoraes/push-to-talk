#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p models

readonly release_url=https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models
readonly every_model="nemotron,parakeet,whisper"
requested_models="${MODELS:-all}"
[ "$requested_models" = "all" ] && requested_models="$every_model"

sentence_splitter_needed=false

download_model_dir() {
  local dir=$1
  if [ -d "models/$dir" ]; then echo "✓ $dir"; return; fi
  echo "↓ $dir"
  curl -fL --progress-bar "$release_url/$dir.tar.bz2" | tar xj -C models
}

download_sentence_splitter() {
  if [ -f models/silero_vad.onnx ]; then echo "✓ silero_vad.onnx"; return; fi
  echo "↓ silero_vad.onnx"
  curl -fL --progress-bar -o models/silero_vad.onnx "$release_url/silero_vad.onnx"
}

IFS=',' read -ra model_ids <<< "$requested_models"
for model_id in "${model_ids[@]}"; do
  model_id=$(echo "$model_id" | tr '[:upper:]' '[:lower:]' | xargs)
  case "$model_id" in
    nemotron) download_model_dir sherpa-onnx-nemotron-3.5-asr-streaming-0.6b-560ms-int8-2026-06-11 ;;
    parakeet) download_model_dir sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8; sentence_splitter_needed=true ;;
    whisper)  download_model_dir sherpa-onnx-whisper-turbo; sentence_splitter_needed=true ;;
    "") ;;
    *) echo "unknown model '$model_id' (known: $every_model)" >&2; exit 1 ;;
  esac
done

if $sentence_splitter_needed; then download_sentence_splitter; fi
