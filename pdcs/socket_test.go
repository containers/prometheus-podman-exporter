package pdcs

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

func TestSocketFailureClassification(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	i := PodmanInstance{session: &socketSession{done: ctx.Done(), cancel: stop}}
	for _, err := range []error{errors.New("Podman API rejected request"), ErrDeadline, context.Canceled, context.DeadlineExceeded} {
		i.recordRequest("network_list", time.Now(), err)
		if !i.session.active() {
			t.Fatalf("unexpected disconnect on %v", err)
		}
	}
	i.recordRequest("network_list", time.Now(), &net.OpError{Op: "read", Net: "unix", Err: io.EOF})
	if i.session.active() {
		t.Fatal("transport error did not disconnect")
	}
}

func TestStaleSocketFailure(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()
	instances := []PodmanInstance{{session: &socketSession{done: ctx.Done(), cancel: stop}}}
	RegisterHealthMetrics(prometheus.NewRegistry(), instances)
	instances[0].health.up.Set(1)
	instances[0].recordRequest("network_list", time.Now(), io.EOF)
	var m dto.Metric
	if err := instances[0].health.up.Write(&m); err != nil || m.GetGauge().GetValue() != 1 {
		t.Fatal("stale failure overwrote recovered state")
	}
}
