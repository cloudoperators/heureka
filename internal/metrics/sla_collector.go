// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metrics

import (
	"context"
	"time"

	"github.com/cloudoperators/heureka/internal/database/mariadb"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/util"
	"github.com/go-co-op/gocron"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/sirupsen/logrus"
)

const (
	defaultPeriodMinutes = 15
	defaultDueSoonDays   = 14

	// refreshTimeout bounds a single collection cycle so a pathologically slow
	// batch of count queries cannot run unbounded.
	refreshTimeout = 5 * time.Minute

	slaStateOverdue = "overdue"
	slaStateDueSoon = "due_soon"
)

// issueMatchCounter is the slice of the database the collector needs. It is
// satisfied by *mariadb.SqlDatabase, whose methods are plain SQL with no authz,
// which is exactly right for a system-wide metric. Keeping it as an interface
// lets the refresh logic be unit-tested without a database.
type issueMatchCounter interface {
	CountIssueMatches(ctx context.Context, filter *entity.IssueMatchFilter) (int64, error)
	GetSupportGroupCcrns(ctx context.Context, filter *entity.SupportGroupFilter) ([]string, error)
}

// severities enumerated explicitly (rather than entity.AllSeverityValues) so that
// Unknown is included — an issue match with an unknown rating must still surface
// in the metric, otherwise it would silently escape SLA alerting.
var severities = []entity.SeverityValues{
	entity.SeverityValuesNone,
	entity.SeverityValuesLow,
	entity.SeverityValuesMedium,
	entity.SeverityValuesHigh,
	entity.SeverityValuesCritical,
	entity.SeverityValuesUnknown,
}

// openStatuses restricts the counts to vulnerabilities that are not yet resolved.
// Matches that have been mitigated, marked false-positive, or risk-accepted have
// been handled and must not count as SLA breaches.
var openStatuses = []*string{strPtr(entity.IssueMatchStatusValuesNew.String())}

// SlaMetricsCollector periodically counts open issue matches (vulnerabilities)
// grouped by support group and severity, split into SLA buckets, and exposes
// them as a Prometheus gauge on the default registry (hence on /metrics).
type SlaMetricsCollector struct {
	db        issueMatchCounter
	cfg       util.Config
	scheduler *gocron.Scheduler
	gauge     *prometheus.GaugeVec
}

// NewSlaMetricsCollector builds the collector and registers its gauge on the
// default Prometheus registry so it appears on the existing /metrics endpoint.
func NewSlaMetricsCollector(db *mariadb.SqlDatabase, cfg util.Config) *SlaMetricsCollector {
	return newSlaMetricsCollector(db, cfg, prometheus.DefaultRegisterer)
}

// newSlaMetricsCollector is the testable constructor: it accepts the counter
// interface and an explicit registerer so tests can use a private registry.
func newSlaMetricsCollector(db issueMatchCounter, cfg util.Config, reg prometheus.Registerer) *SlaMetricsCollector {
	gauge := promauto.With(reg).NewGaugeVec(prometheus.GaugeOpts{
		Name: "heureka_issue_match_sla_count",
		Help: "Number of open issue matches (vulnerabilities) grouped by support group and severity, bucketed by SLA state (overdue / due_soon).",
	}, []string{"support_group", "vuln_severity", "sla_state"})

	return &SlaMetricsCollector{
		db:        db,
		cfg:       cfg,
		scheduler: gocron.NewScheduler(time.UTC),
		gauge:     gauge,
	}
}

// Start schedules the periodic refresh loop. Mirrors mariadb.MvEngine: a gocron
// job in SingletonMode so cycles never overlap, started asynchronously.
func (c *SlaMetricsCollector) Start() {
	periodMinutes := c.cfg.SlaMetricsPeriodMinutes
	if periodMinutes <= 0 {
		periodMinutes = defaultPeriodMinutes
	}

	logrus.Debugf("SLA metrics collector scheduling period set to %d minutes", periodMinutes)

	_, err := c.scheduler.Every(periodMinutes).Minutes().SingletonMode().Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
		defer cancel()

		if err := c.refresh(ctx); err != nil {
			logrus.WithError(err).Error("SLA metrics collector refresh error")
		}
	})
	if err != nil {
		logrus.WithError(err).Error("SLA metrics collector Do() error")
	}

	c.scheduler.StartAsync()
}

// Stop clears the scheduler (mirrors mariadb.MvEngine.Stop).
func (c *SlaMetricsCollector) Stop() {
	c.scheduler.Clear()
}

// refresh runs one full collection cycle. It computes every count into a local
// map first and only then resets and repopulates the gauge (compute-then-swap):
// this way a query failure mid-cycle neither blanks the previously good series
// nor leaves a half-populated gauge.
func (c *SlaMetricsCollector) refresh(ctx context.Context) error {
	groups, err := c.db.GetSupportGroupCcrns(ctx, &entity.SupportGroupFilter{})
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	window := time.Duration(c.dueSoonDays()) * 24 * time.Hour
	windowEnd := now.Add(window)

	// epoch is the lower bound for the overdue bucket. Without it, matches with no
	// remediation date (zero/NULL) would satisfy "target <= now" and be miscounted
	// as overdue. A lower bound of the unix epoch excludes those while matching all
	// real past deadlines.
	epoch := time.Unix(0, 0).UTC()

	type key struct {
		group    string
		severity string
		state    string
	}

	counts := make(map[key]float64, len(groups)*len(severities)*2)

	for _, group := range groups {
		for _, sev := range severities {
			sevStr := sev.String()

			overdue, err := c.db.CountIssueMatches(ctx, slaFilter(&group, sevStr, &entity.TimeFilter{After: epoch, Before: now}))
			if err != nil {
				return err
			}

			dueSoon, err := c.db.CountIssueMatches(ctx, slaFilter(&group, sevStr, &entity.TimeFilter{After: now, Before: windowEnd}))
			if err != nil {
				return err
			}

			counts[key{group, sevStr, slaStateOverdue}] = float64(overdue)
			counts[key{group, sevStr, slaStateDueSoon}] = float64(dueSoon)
		}
	}

	// Swap: every count succeeded, so clear stale series and publish the new set.
	c.gauge.Reset()

	for k, v := range counts {
		c.gauge.WithLabelValues(k.group, k.severity, k.state).Set(v)
	}

	return nil
}

func (c *SlaMetricsCollector) dueSoonDays() int {
	if c.cfg.SlaMetricsDueSoonDays <= 0 {
		return defaultDueSoonDays
	}

	return c.cfg.SlaMetricsDueSoonDays
}

// slaFilter builds an IssueMatchFilter for one (support group, severity) scoped to
// open matches whose target remediation date falls in the given time range. State
// is left empty, which the query builder treats as "not deleted".
func slaFilter(supportGroup *string, severity string, trd *entity.TimeFilter) *entity.IssueMatchFilter {
	return &entity.IssueMatchFilter{
		SupportGroupCCRN:      []*string{supportGroup},
		SeverityValue:         []*string{strPtr(severity)},
		Status:                openStatuses,
		TargetRemediationDate: trd,
	}
}

func strPtr(s string) *string {
	return &s
}
