package pdcs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"go.podman.io/podman/v6/cmd/podman/registry"
	"go.podman.io/podman/v6/pkg/bindings"
	"go.podman.io/podman/v6/pkg/domain/entities"
	"go.podman.io/podman/v6/pkg/domain/infra/tunnel"
)

type PodmanInstance struct {
	Name            string
	ContainerEngine entities.ContainerEngine
	ImageEngine     entities.ImageEngine
	socket          *socketState
	session         *socketSession
	health          *healthMetrics
	cache           *instanceCache
	statsTimeout    time.Duration
}

type instanceCache struct {
	sizes  containerSizeCache
	images ImageReport
	disk   diskUsageReport
}

// SetupRegistry retains the original startup API for callers using default settings.
func SetupRegistry(sockets map[string]string) []PodmanInstance {
	instances, err := NewRegistry(context.Background(), sockets, time.Second)
	if err != nil {
		panic(err)
	}

	return instances
}

// NewRegistry keeps unreachable sockets pending. StartWorkers retries them and
// Connected provides the initialized instance to collectors after recovery.
func NewRegistry(ctx context.Context, sockets map[string]string, timeout time.Duration) ([]PodmanInstance, error) {
	// disable logrus output
	logrus.SetOutput(io.Discard)

	var instances []PodmanInstance

	if len(sockets) == 0 {
		// use libpod
		registry.PodmanConfig()

		containerEngine, err := registry.NewContainerEngine(&cobra.Command{}, []string{})
		if err != nil {
			return nil, err
		}

		imageEngine, err := registry.NewImageEngine(&cobra.Command{}, []string{})
		if err != nil {
			return nil, err
		}

		instances = []PodmanInstance{
			{Name: "", ContainerEngine: containerEngine, ImageEngine: imageEngine},
		}
	} else {
		var err error

		instances, err = socketInstances(ctx, sockets)
		if err != nil {
			return nil, err
		}
	}

	for i := range instances {
		instances[i].cache = &instanceCache{}
		instances[i].statsTimeout = timeout
	}

	return instances, nil
}

var (
	// Podman's SSH dialer mutates ssh_config.DefaultUserSettings.
	sshDialMu            sync.Mutex
	errInvalidSocket     = errors.New("invalid Podman socket configuration")
	errSocketUnavailable = errors.New("podman socket unavailable")
)

type socketState struct {
	uri        string
	initialErr error
	ready      atomic.Pointer[PodmanInstance]
}

// Connected returns a snapshot with initialized engines and primed caches.
func (i *PodmanInstance) Connected() (PodmanInstance, error) {
	if i.socket == nil {
		return *i, nil
	}

	if ready := i.socket.ready.Load(); ready != nil && ready.session.active() {
		return *ready, nil
	}

	return *i, errSocketUnavailable
}

func validSocket(uri string) bool {
	u, err := url.Parse(uri)
	if err != nil {
		return false
	}

	switch u.Scheme {
	case "unix":
		return strings.HasPrefix(uri, "unix://") && (u.Host != "" || len(u.Path) > 1)
	case "tcp":
		return strings.HasPrefix(uri, "tcp://") && u.Hostname() != "" && u.Port() != ""
	case "ssh":
		return u.Hostname() != ""
	default:
		return false
	}
}

func socketInstances(ctx context.Context, sockets map[string]string) ([]PodmanInstance, error) {
	instances := make([]PodmanInstance, 0, len(sockets))
	for name, uri := range sockets {
		if strings.TrimSpace(name) == "" || !validSocket(uri) {
			return nil, fmt.Errorf("%w for instance %q", errInvalidSocket, name)
		}

		instances = append(instances, PodmanInstance{Name: name, socket: &socketState{uri: uri}})
	}

	var checks sync.WaitGroup

	for idx := range instances {
		// SSH dialing has its own timeout and can ignore context cancellation.
		// Let the worker make the first attempt after startup.
		if instances[idx].socket.isSSH() {
			continue
		}

		checks.Go(func() {
			instance := &instances[idx]

			instance.socket.initialErr = instance.connect(ctx)
		})
	}

	checks.Wait()

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	return instances, nil
}

func (p *socketState) isSSH() bool {
	return strings.HasPrefix(strings.ToLower(p.uri), "ssh://")
}

func (i *PodmanInstance) connect(ctx context.Context) error {
	const (
		socketTimeout = 3 * time.Second
		sshTimeout    = 45 * time.Second
	)

	timeout := socketTimeout
	if i.socket.isSSH() {
		timeout = sshTimeout

		sshDialMu.Lock()
		defer sshDialMu.Unlock()

		if ctx.Err() != nil {
			return ctx.Err()
		}
	}

	// The bindings keep the connection context for subsequent requests. Limit
	// only the handshake and leave a successful connection alive until shutdown.
	attempt, cancel := context.WithCancel(ctx)
	timer := time.AfterFunc(timeout, cancel)
	client, err := bindings.NewConnection(attempt, i.socket.uri)
	stopped := timer.Stop()

	if err != nil {
		cancel()

		return err
	}

	if !stopped {
		cancel()

		return context.DeadlineExceeded
	}

	conn, err := bindings.GetClient(client)
	if err != nil {
		cancel()

		return err
	}

	i.session = &socketSession{done: attempt.Done(), cancel: cancel, closeIdle: conn.Client.CloseIdleConnections}
	i.ContainerEngine = &tunnel.ContainerEngine{ClientCtx: client}
	i.ImageEngine = &tunnel.ImageEngine{ClientCtx: client}

	return nil
}
