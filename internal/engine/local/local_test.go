package local

import (
	"testing"

	"github.com/phin-tech/starci/internal/engine/enginetest"
	"github.com/phin-tech/starci/internal/step"
)

func TestEngine(t *testing.T) {
	enginetest.Run(t, &Engine{Config: step.Config{Machine: "test", StateDir: t.TempDir(), Bare: true}, Slots: 4})
}
