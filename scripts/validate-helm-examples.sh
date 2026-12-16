#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CHART_DIR="$ROOT_DIR/deploy/helm/cagnard"
CHART_REL="deploy/helm/cagnard"
HELM_IMAGE="${HELM_IMAGE:-alpine/helm:3.15.4}"

lint_chart() {
  if command -v helm >/dev/null 2>&1; then
    helm lint "$CHART_DIR"
  elif command -v docker >/dev/null 2>&1; then
    docker run --rm \
      -v "$ROOT_DIR:/workspace:ro" \
      -w /workspace \
      "$HELM_IMAGE" \
      lint "$CHART_REL"
  else
    echo "helm is not installed and docker is unavailable for fallback validation" >&2
    exit 1
  fi
}

render_chart() {
  local values_file="$1"
  local values_rel="${values_file#$ROOT_DIR/}"
  shift

  if command -v helm >/dev/null 2>&1; then
    helm template cagnard "$CHART_DIR" -f "$values_file" "$@"
  elif command -v docker >/dev/null 2>&1; then
    docker run --rm \
      -v "$ROOT_DIR:/workspace:ro" \
      -w /workspace \
      "$HELM_IMAGE" \
      template cagnard "$CHART_REL" -f "$values_rel" "$@"
  else
    echo "helm is not installed and docker is unavailable for fallback validation" >&2
    exit 1
  fi
}

lint_chart

while IFS= read -r values_file; do
  echo "Rendering ${values_file#$ROOT_DIR/}"
  render_chart "$values_file" >/dev/null
done < <(find "$CHART_DIR/examples" -name "*.yaml" -type f | sort)

render_backend() {
  render_chart "$CHART_DIR/examples/demo-values.yaml" --show-only templates/deployment-backend.yaml \
    --set-string backend.podAnnotations.example=kept "$@"
}

echo "Checking backend configuration rollouts"
new_config='backend.config.inline.content=auth.publicUrl = "https://files.example.test"'
original=$(render_backend --set-string 'backend.config.inline.content=auth.publicUrl = "https://old.example.test"')
changed=$(render_backend --set-string "$new_config")
unrelated=$(render_backend --set-string "$new_config" --set frontend.replicaCount=2)
for deployment in "$original" "$changed"; do
  if ! grep -Eq '^        checksum/cagnard-config: [0-9a-f]{64}$' <<<"$deployment" ||
     ! grep -q '^        example: kept$' <<<"$deployment"; then
    echo "Expected the inline config checksum alongside custom backend pod annotations" >&2
    exit 1
  fi
done
if [[ "$original" == "$changed" || "$changed" != "$unrelated" ]]; then
  echo "Only the inline configuration change should update the backend Deployment" >&2
  exit 1
fi

for override in existingConfigMap.name=external existingSecret.name=external existingVolume.enabled=true inline.enabled=false; do
  external=$(render_backend --set "backend.config.$override" --set backend.config.existingVolume.volume.configMap.name=external)
  if [[ "$external" == *checksum/cagnard-config:* || "$external" != *"example: kept"* ]]; then
    echo "Expected only custom pod annotations with backend.config.$override" >&2
    exit 1
  fi
done
