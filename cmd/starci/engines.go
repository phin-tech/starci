package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/phin-tech/starci/internal/engine"
)

// pickEngine is the engine called name. The local engine is made by local,
// since how depends on the run; every other is made from the environment.
func pickEngine(name string, local func() (engine.Engine, error)) (engine.Engine, error) {
	switch name {
	case "", "local":
		return local()
	case "kubernetes":
		return kubernetesEngine()
	}
	return nil, fmt.Errorf("there is no engine called %q: there are local and kubernetes", name)
}

// controllerCmd runs an engine's controller: the service that carries out
// the runs handed to it, until it is stopped.
func controllerCmd(args []string) error {
	fs := flag.NewFlagSet("controller", flag.ExitOnError)
	engineName := fs.String("engine", os.Getenv("STARCI_ENGINE"), "the engine whose controller to run (default: STARCI_ENGINE)")
	install := fs.Bool("install", false, "first put what the engine needs in its cluster (for Kubernetes, the StarciRun kind)")
	fs.Parse(args)
	if *engineName == "" {
		return errors.New("say which engine's controller to run, with --engine or STARCI_ENGINE")
	}
	eng, err := pickEngine(*engineName, func() (engine.Engine, error) {
		return nil, errors.New("the local engine has no controller: it runs a run in the process that started it")
	})
	if err != nil {
		return err
	}
	ctl, ok := eng.(engine.Controller)
	if !ok {
		return fmt.Errorf("the %s engine has no controller", eng.Name())
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *install {
		in, ok := eng.(interface{ Install(context.Context) error })
		if !ok {
			return fmt.Errorf("the %s engine has nothing to install", eng.Name())
		}
		if err := in.Install(ctx); err != nil {
			return err
		}
	}
	fmt.Printf("controller: carrying out %s runs\n", eng.Name())
	return ctl.Control(ctx)
}

// fetchable reports why an engine that runs steps elsewhere could not fetch
// from cloneURL, or "" if it can: a path is on this computer, and they are not.
func fetchable(cloneURL string) string {
	if filepath.IsAbs(cloneURL) || strings.HasPrefix(cloneURL, "file://") || strings.HasPrefix(cloneURL, ".") {
		return fmt.Sprintf("steps that run elsewhere cannot fetch the commit from %s, a path on this computer; say where they can with --clone-url", cloneURL)
	}
	return ""
}
