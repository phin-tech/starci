//go:build kubernetes

package main

import (
	"errors"
	"os"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/phin-tech/starci/internal/engine"
	"github.com/phin-tech/starci/internal/engine/kubernetes"
)

// kubernetesEngine reaches the cluster as kubectl would (KUBECONFIG, or the
// service account when in a pod), and makes steps' pods as the environment
// says:
//
//	STARCI_NAMESPACE        where runs and their Jobs are (default: the
//	                        kubeconfig's, or the pod's own)
//	STARCI_POD_IMAGE        starci with git, to prepare each step (required)
//	STARCI_BARE_IMAGE       where bare steps run; without it they are refused
//	STARCI_POD_STORE        STARCI_STORE for the pods (default: STARCI_STORE)
//	STARCI_KUEUE_QUEUE      the Kueue LocalQueue for steps; none if unset
//	STARCI_SERVICE_ACCOUNT  what the pods run as
//	STARCI_GIT_SECRET       a Secret of git configuration, for fetching
//	                        private repositories; given to nothing but the
//	                        container that fetches
//	STARCI_STORE_SECRET     a Secret of credentials for STARCI_POD_STORE
//	STARCI_PULL_SECRET      a Secret for pulling STARCI_POD_IMAGE
//	STARCI_CACHE_DIR        a directory on each node where steps' caches are
//	                        kept between pods (none if unset)
//	STARCI_POD_CPU, STARCI_POD_MEMORY  what each step requests
func kubernetesEngine() (engine.Engine, error) {
	loader := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(clientcmd.NewDefaultClientConfigLoadingRules(), &clientcmd.ConfigOverrides{})
	cfg, err := loader.ClientConfig()
	if err != nil {
		return nil, err
	}
	ns := os.Getenv("STARCI_NAMESPACE")
	if ns == "" {
		if ns, _, err = loader.Namespace(); err != nil || ns == "" {
			ns = "default"
		}
	}
	pods := kubernetes.Pods{
		Image:          os.Getenv("STARCI_POD_IMAGE"),
		BareImage:      os.Getenv("STARCI_BARE_IMAGE"),
		Store:          os.Getenv("STARCI_POD_STORE"),
		Queue:          os.Getenv("STARCI_KUEUE_QUEUE"),
		ServiceAccount: os.Getenv("STARCI_SERVICE_ACCOUNT"),
		GitSecret:      os.Getenv("STARCI_GIT_SECRET"),
		PullSecret:     os.Getenv("STARCI_PULL_SECRET"),
		StoreSecret:    os.Getenv("STARCI_STORE_SECRET"),
		CacheDir:       os.Getenv("STARCI_CACHE_DIR"),
	}
	if pods.Store == "" {
		pods.Store = os.Getenv("STARCI_STORE")
	}
	for name, env := range map[corev1.ResourceName]string{corev1.ResourceCPU: "STARCI_POD_CPU", corev1.ResourceMemory: "STARCI_POD_MEMORY"} {
		if v := os.Getenv(env); v != "" {
			q, err := resource.ParseQuantity(v)
			if err != nil {
				return nil, errors.New(env + ": " + err.Error())
			}
			if pods.Requests == nil {
				pods.Requests = corev1.ResourceList{}
			}
			pods.Requests[name] = q
		}
	}
	if strings.TrimSpace(pods.Image) == "" {
		return nil, errors.New("say which image prepares each step, with STARCI_POD_IMAGE: starci with git, as the repository's Dockerfile builds")
	}
	return &kubernetes.Engine{Config: cfg, Namespace: ns, Pods: pods}, nil
}
