//go:build !kubernetes

package main

import (
	"errors"

	"github.com/phin-tech/starci/internal/engine"
)

// kubernetesEngine is not in this starci: the Kubernetes engine is compiled
// in only when asked for (docs/adr/0004-an-engine-sdk-behind-a-build-tag.md).
func kubernetesEngine() (engine.Engine, error) {
	return nil, errors.New("this starci was built without the Kubernetes engine; build it with -tags kubernetes")
}
