#!/usr/bin/env bash
# Downloads speech-to-text models (int8 ONNX builds published by sherpa-onnx) into ./models.
# Which ones: MODELS env var, comma-separated (nemotron,parakeet,whisper) or "all" (default).
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p models
base=https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models

models="${MODELS:-all}"
[ "$models" = "all" ] && models="nemotron,parakeet,whisper"

need_vad=false
fetch() {
  local dir=$1
  if [ -d "models/$dir" ]; then echo "✓ $dir"; return; fi
  echo "↓ $dir"
  curl -fL --progress-bar "$base/$dir.tar.bz2" | tar xj -C models
}

IFS=',' read -ra ids <<< "$models"
for id in "${ids[@]}"; do
  id=$(echo "$id" | tr '[:upper:]' '[:lower:]' | xargs)
  case "$id" in
    nemotron) fetch sherpa-onnx-nemotron-3.5-asr-streaming-0.6b-560ms-int8-2026-06-11 ;;
    parakeet) fetch sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8; need_vad=true ;;
    whisper)  fetch sherpa-onnx-whisper-turbo; need_vad=true ;;
    "") ;;
    *) echo "unknown model '$id' (known: nemotron, parakeet, whisper)" >&2; exit 1 ;;
  esac
done

# Parakeet and Whisper are split into sentences by the Silero voice activity detector.
if $need_vad; then
  if [ -f models/silero_vad.onnx ]; then echo "✓ silero_vad.onnx"
  else echo "↓ silero_vad.onnx"; curl -fL --progress-bar -o models/silero_vad.onnx "$base/silero_vad.onnx"; fi
fi
