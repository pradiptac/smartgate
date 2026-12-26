package metrics

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
)

func describe(name, help string, labels ...string) *prometheus.Desc {
	return prometheus.NewDesc("gatepass_"+name, help, labels, nil)
}

var (
	poolInUse = describe("db_connections_in_use", "Database connections that work right now.")
	poolIdle  = describe("db_connections_idle", "Database connections that are open and free.")
	poolMax   = describe("db_connections_max", "The most database connections that this process opens.")
	poolWaits = describe("db_connection_waits_total", "Times that work had to wait for a database connection.")
	poolWait  = describe("db_connection_wait_seconds_total", "Time spent on getting database connections.")
)

// Pool measures the database connections of this process.
type Pool struct{ Stat func() *pgxpool.Stat }

// Describe is part of prometheus.Collector.
func (Pool) Describe(out chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{poolInUse, poolIdle, poolMax, poolWaits, poolWait} {
		out <- d
	}
}

// Collect is part of prometheus.Collector.
func (p Pool) Collect(out chan<- prometheus.Metric) {
	s := p.Stat()
	out <- prometheus.MustNewConstMetric(poolInUse, prometheus.GaugeValue, float64(s.AcquiredConns()))
	out <- prometheus.MustNewConstMetric(poolIdle, prometheus.GaugeValue, float64(s.IdleConns()))
	out <- prometheus.MustNewConstMetric(poolMax, prometheus.GaugeValue, float64(s.MaxConns()))
	out <- prometheus.MustNewConstMetric(poolWaits, prometheus.CounterValue, float64(s.EmptyAcquireCount()))
	out <- prometheus.MustNewConstMetric(poolWait, prometheus.CounterValue, s.AcquireDuration().Seconds())
}

var (
	queueDue    = describe("outbox_due", "Background work that should have started, by type.", "event_type")
	queueOldest = describe("outbox_oldest_due_seconds", "How long the oldest of it has been waiting, by type.", "event_type")
	uncleaned   = describe("retention_overdue_tenants", "Organizations whose old records nobody has deleted for more than 26 hours.")
)

// Queue measures the background work of all tenants. Only the worker's login can see it.
type Queue struct {
	DB  *database.DB
	Now func() time.Time
}

// Describe is part of prometheus.Collector.
func (Queue) Describe(out chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{queueDue, queueOldest, uncleaned} {
		out <- d
	}
}

// Collect is part of prometheus.Collector.
func (c Queue) Collect(out chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := c.DB.AcrossTenants(ctx, func(q *db.Queries) error {
		now := c.Now()
		rows, err := q.MeasureOutbox(ctx, now)
		if err != nil {
			return err
		}
		for _, row := range rows {
			out <- prometheus.MustNewConstMetric(queueDue, prometheus.GaugeValue, float64(row.Due), row.EventType)
			out <- prometheus.MustNewConstMetric(queueOldest, prometheus.GaugeValue, now.Sub(row.Oldest).Seconds(), row.EventType)
		}
		tenants, err := q.ListTenantsToClean(ctx, now.Add(-26*time.Hour))
		if err != nil {
			return err
		}
		out <- prometheus.MustNewConstMetric(uncleaned, prometheus.GaugeValue, float64(len(tenants)))
		return nil
	})
	if err != nil {
		out <- prometheus.NewInvalidMetric(queueDue, err)
	}
}
