package server_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/pradiptac/smartgate/backend/internal/metrics"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

func TestMeasurementsNameNobody(t *testing.T) {
	t.Parallel()
	c := newCheckpoint(t)
	_, token := c.expected(t)
	c.scan(t, "entry", token)
	c.through(t, "entry", token).Want(200, "")
	c.through(t, "entry", token).Want(409, "PASS_ALREADY_USED")
	c.open(t, token)

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	testkit.Must(t, err)
	address := listener.Addr().String()
	testkit.Must(t, listener.Close())
	metrics.Serve(t.Context(), address, slog.New(slog.DiscardHandler))
	var text string
	for range 50 {
		r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/metrics", nil)
		testkit.Must(t, err)
		response, err := http.DefaultClient.Do(r)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		body, err := io.ReadAll(response.Body)
		testkit.Must(t, err)
		testkit.Must(t, response.Body.Close())
		text = string(body)
		break
	}
	for _, want := range []string{
		`gatepass_gate_decisions_total{code="PASS_VALID",step="scan"}`,
		`gatepass_gate_decisions_total{code="PASS_ALREADY_USED",step="entry"}`,
		`gatepass_http_request_duration_seconds_count{method="POST",route="/api/v1/gate/scan/validate",status="200"}`,
		`gatepass_outbox_event_duration_seconds_count{`,
		`gatepass_messages_total{`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %s", want)
		}
	}
	// Other tests run at the same time and fill the same registry, which makes this stronger.
	if found := regexp.MustCompile(`(?m)^gatepass_.*([0-9a-f]{8}-[0-9a-f]{4}|acme|@|` + regexp.QuoteMeta(token) + `).*$`).FindString(text); found != "" {
		t.Errorf("a label says too much: %s", found)
	}
}

func TestQueueIsMeasured(t *testing.T) {
	t.Parallel()
	l := newLobby(t)
	registry := prometheus.NewPedanticRegistry()
	registry.MustRegister(metrics.Pool{Stat: l.Worker.Stat}, metrics.Queue{DB: l.Worker, Now: l.Clock.Now})
	_, err := l.Owner.Exec(context.Background(), `UPDATE outbox_events SET status = 'delivered', secret_ciphertext = NULL, finished_at = now() WHERE status = 'pending'`)
	testkit.Must(t, err)
	_, err = l.Owner.Exec(context.Background(), `INSERT INTO outbox_events (tenant_id, event_type, available_at, status, finished_at)
		SELECT $1, 'document.check', $2::timestamptz - make_interval(mins => n), CASE n WHEN 1 THEN 'dead' ELSE 'pending' END, CASE n WHEN 1 THEN now() END
		FROM generate_series(-1, 3) n WHERE n <> 0`, l.acme.TenantID, l.Clock.Now())
	testkit.Must(t, err)
	testkit.Must(t, testutil.GatherAndCompare(registry, strings.NewReader(`
# HELP gatepass_outbox_due Background work that should have started, by type.
# TYPE gatepass_outbox_due gauge
gatepass_outbox_due{event_type="document.check"} 2
# HELP gatepass_outbox_oldest_due_seconds How long the oldest of it has been waiting, by type.
# TYPE gatepass_outbox_oldest_due_seconds gauge
gatepass_outbox_oldest_due_seconds{event_type="document.check"} 180
# HELP gatepass_retention_overdue_tenants Organizations whose old records nobody has deleted for more than 26 hours.
# TYPE gatepass_retention_overdue_tenants gauge
gatepass_retention_overdue_tenants 1
`), "gatepass_outbox_due", "gatepass_outbox_oldest_due_seconds", "gatepass_retention_overdue_tenants"))
	_, err = l.Owner.Exec(context.Background(), `INSERT INTO data_retention_jobs (tenant_id, data_class, cutoff, status, started_at)
		VALUES ($1, 'visitors', $2, 'completed', $2)`, l.acme.TenantID, l.Clock.Now().Add(-25*time.Hour))
	testkit.Must(t, err)
	if n, err := testutil.GatherAndCount(registry, "gatepass_db_connections_max"); err != nil || n != 1 {
		t.Errorf("pool: %d, %v", n, err)
	}
	testkit.Must(t, testutil.GatherAndCompare(registry, strings.NewReader(`
# HELP gatepass_retention_overdue_tenants Organizations whose old records nobody has deleted for more than 26 hours.
# TYPE gatepass_retention_overdue_tenants gauge
gatepass_retention_overdue_tenants 0
`), "gatepass_retention_overdue_tenants"))
}
