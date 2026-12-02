#!/bin/sh
# A kind cluster for the Kubernetes engine's tests (internal/engine/kubernetes):
#
#   dev/kind.sh          make it, or bring it up to date
#   dev/kind.sh image    rebuild starci's image and load it, after a change
#   dev/kind.sh delete
#
# Three nodes, one of them labelled gpu=true for the placement test; Floci in
# the namespace starci-test, as the shared store; /tmp/starci-kind on every
# node, where the tests keep the repositories their steps fetch from; and
# starci:dev, starci built for the nodes with git beside it.
set -eu
cd "$(dirname "$0")/.."
cluster=starci
shared=/tmp/starci-kind

image() {
	arch=$(docker info --format '{{.Architecture}}')
	case "$arch" in aarch64) arch=arm64 ;; x86_64) arch=amd64 ;; esac
	work=$(mktemp -d)
	CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$work/starci" ./cmd/starci
	cat >"$work/Dockerfile" <<'DOCKERFILE'
FROM alpine:3
RUN apk add --no-cache git ca-certificates
COPY starci /usr/local/bin/starci
DOCKERFILE
	docker build -q -t starci:dev "$work" >/dev/null
	rm -rf "$work"
	kind load docker-image starci:dev --name "$cluster" >/dev/null
	echo "starci:dev loaded"
}

case "${1:-}" in
delete)
	kind delete cluster --name "$cluster"
	exit
	;;
image)
	image
	exit
	;;
esac

mkdir -p "$shared"
if ! kind get clusters | grep -qx "$cluster"; then
	kind create cluster --name "$cluster" --config - <<EOF2
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
  - role: control-plane
  - role: worker
    extraMounts: [{hostPath: $shared, containerPath: $shared}]
  - role: worker
    labels: {gpu: "true"}
    extraMounts: [{hostPath: $shared, containerPath: $shared}]
EOF2
fi
kubectl --context "kind-$cluster" apply -f - >/dev/null <<'EOF2'
apiVersion: v1
kind: Namespace
metadata: {name: starci-test}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: floci, namespace: starci-test}
spec:
  selector: {matchLabels: {app: floci}}
  template:
    metadata: {labels: {app: floci}}
    spec:
      # Or the Service's FLOCI_PORT=tcp://... is taken for Floci's own.
      enableServiceLinks: false
      containers:
        - name: floci
          image: floci/floci
          ports: [{containerPort: 4566}]
---
apiVersion: v1
kind: Service
metadata: {name: floci, namespace: starci-test}
spec:
  selector: {app: floci}
  ports: [{port: 4566, targetPort: 4566}]
EOF2
image
kubectl --context "kind-$cluster" -n starci-test rollout status deploy/floci --timeout=180s >/dev/null
# The store the tests' pods share: a bucket in Floci, which keeps it until
# Floci is restarted.
kubectl --context "kind-$cluster" -n starci-test run "bucket-$$" --rm -i --restart=Never --quiet \
	--image=curlimages/curl -- curl -fsS -X PUT http://floci:4566/starci-test >/dev/null
echo "kind-$cluster is ready"
