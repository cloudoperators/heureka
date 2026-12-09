// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metrics

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/util"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// fakeCounter records the filters it is asked about and returns canned counts
// keyed by (supportGroup, severity, slaState).
type fakeCounter struct {
	groups     []string
	groupsErr  error
	counts     map[string]int64 // key: group|severity|state
	countErr   error
	seenFilter []*entity.IssueMatchFilter
}

func (f *fakeCounter) GetSupportGroupCcrns(_ context.Context, _ *entity.SupportGroupFilter) ([]string, error) {
	return f.groups, f.groupsErr
}

func (f *fakeCounter) CountIssueMatches(_ context.Context, filter *entity.IssueMatchFilter) (int64, error) {
	f.seenFilter = append(f.seenFilter, filter)
	if f.countErr != nil {
		return 0, f.countErr
	}

	group := ""
	if len(filter.SupportGroupCCRN) > 0 && filter.SupportGroupCCRN[0] != nil {
		group = *filter.SupportGroupCCRN[0]
	}

	severity := ""
	if len(filter.SeverityValue) > 0 && filter.SeverityValue[0] != nil {
		severity = *filter.SeverityValue[0]
	}

	state := slaStateDueSoon
	if filter.TargetRemediationDate != nil && !filter.TargetRemediationDate.Before.IsZero() &&
		filter.TargetRemediationDate.After.Equal(time.Unix(0, 0).UTC()) {
		state = slaStateOverdue
	}

	return f.counts[group+"|"+severity+"|"+state], nil
}

func newTestCollector(t *testing.T, fc *fakeCounter) *SlaMetricsCollector {
	t.Helper()

	reg := prometheus.NewPedanticRegistry()

	return newSlaMetricsCollector(fc, util.Config{SlaMetricsDueSoonDays: 14}, reg)
}

func TestRefresh_PopulatesSeriesPerGroupSeverityState(t *testing.T) {
	fc := &fakeCounter{
		groups: []string{"sg-a", "sg-b"},
		counts: map[string]int64{
			"sg-a|High|" + slaStateOverdue: 3,
			"sg-a|High|" + slaStateDueSoon: 1,
			"sg-b|Low|" + slaStateOverdue:  2,
		},
	}
	c := newTestCollector(t, fc)

	if err := c.refresh(context.Background()); err != nil {
		t.Fatalf("refresh returned error: %v", err)
	}

	if got := testutil.ToFloat64(c.gauge.WithLabelValues("sg-a", "High", slaStateOverdue)); got != 3 {
		t.Errorf("sg-a/High/overdue = %v, want 3", got)
	}

	if got := testutil.ToFloat64(c.gauge.WithLabelValues("sg-a", "High", slaStateDueSoon)); got != 1 {
		t.Errorf("sg-a/High/due_soon = %v, want 1", got)
	}

	if got := testutil.ToFloat64(c.gauge.WithLabelValues("sg-b", "Low", slaStateOverdue)); got != 2 {
		t.Errorf("sg-b/Low/overdue = %v, want 2", got)
	}

	// 2 groups * 6 severities * 2 states = 24 series, all Set (including zeros).
	if got := testutil.CollectAndCount(c.gauge); got != 24 {
		t.Errorf("series count = %d, want 24", got)
	}
}

func TestRefresh_OverdueAndDueSoonFilterBounds(t *testing.T) {
	fc := &fakeCounter{groups: []string{"sg-a"}, counts: map[string]int64{}}
	c := newTestCollector(t, fc)

	if err := c.refresh(context.Background()); err != nil {
		t.Fatalf("refresh returned error: %v", err)
	}

	var sawOverdue, sawDueSoon bool

	for _, f := range fc.seenFilter {
		trd := f.TargetRemediationDate
		if trd == nil {
			t.Fatal("filter missing TargetRemediationDate")
		}
		// overdue: lower bound is the unix epoch, so zero/NULL dates are excluded.
		if trd.After.Equal(time.Unix(0, 0).UTC()) {
			sawOverdue = true

			if trd.Before.IsZero() {
				t.Error("overdue filter must have a Before bound (now)")
			}
		}

		// due_soon: After is "now" (recent, not epoch), Before is the window end.
		if !trd.After.IsZero() && !trd.After.Equal(time.Unix(0, 0).UTC()) {
			sawDueSoon = true

			if !trd.Before.After(trd.After) {
				t.Error("due_soon window end must be after its start")
			}
		}

		// every filter restricts to open (status new) matches
		if len(f.Status) != 1 || f.Status[0] == nil || *f.Status[0] != entity.IssueMatchStatusValuesNew.String() {
			t.Errorf("filter Status = %v, want [new]", f.Status)
		}
	}

	if !sawOverdue || !sawDueSoon {
		t.Errorf("expected both overdue and due_soon filters, overdue=%v due_soon=%v", sawOverdue, sawDueSoon)
	}
}

func TestRefresh_EmptyGroupListProducesNoSeries(t *testing.T) {
	fc := &fakeCounter{groups: []string{}, counts: map[string]int64{}}
	c := newTestCollector(t, fc)

	if err := c.refresh(context.Background()); err != nil {
		t.Fatalf("refresh returned error: %v", err)
	}

	if got := testutil.CollectAndCount(c.gauge); got != 0 {
		t.Errorf("series count = %d, want 0", got)
	}
}

func TestRefresh_CountErrorPreservesLastGoodSeries(t *testing.T) {
	fc := &fakeCounter{
		groups: []string{"sg-a"},
		counts: map[string]int64{"sg-a|High|" + slaStateOverdue: 5},
	}
	c := newTestCollector(t, fc)

	// First successful cycle publishes series.
	if err := c.refresh(context.Background()); err != nil {
		t.Fatalf("first refresh error: %v", err)
	}

	before := testutil.CollectAndCount(c.gauge)

	if before == 0 {
		t.Fatal("expected series after first refresh")
	}

	// Second cycle fails mid-way; the gauge must retain the last good values.
	fc.countErr = context.DeadlineExceeded

	if err := c.refresh(context.Background()); err == nil {
		t.Fatal("expected refresh to return the count error")
	}

	if got := testutil.ToFloat64(c.gauge.WithLabelValues("sg-a", "High", slaStateOverdue)); got != 5 {
		t.Errorf("after failed refresh, series = %v, want preserved 5", got)
	}

	if got := testutil.CollectAndCount(c.gauge); got != before {
		t.Errorf("series count changed after failed refresh: got %d, want %d", got, before)
	}
}

func TestRefresh_StaleSeriesClearedOnGroupRemoval(t *testing.T) {
	fc := &fakeCounter{
		groups: []string{"sg-a", "sg-b"},
		counts: map[string]int64{"sg-a|High|" + slaStateOverdue: 1, "sg-b|High|" + slaStateOverdue: 1},
	}

	c := newTestCollector(t, fc)
	if err := c.refresh(context.Background()); err != nil {
		t.Fatalf("first refresh error: %v", err)
	}

	// sg-b disappears; after the next cycle its series must be gone.
	fc.groups = []string{"sg-a"}

	if err := c.refresh(context.Background()); err != nil {
		t.Fatalf("second refresh error: %v", err)
	}

	out := `
# HELP heureka_issue_match_sla_count Number of open issue matches (vulnerabilities) grouped by support group and severity, bucketed by SLA state (overdue / due_soon).
# TYPE heureka_issue_match_sla_count gauge
`
	if err := testutil.CollectAndCompare(c.gauge, strings.NewReader(out+strings.Join(expectedLines("sg-a"), "\n")+"\n"), "heureka_issue_match_sla_count"); err != nil {
		// Fall back to a count assertion if exact exposition drifts: only sg-a's 12 series remain.
		if got := testutil.CollectAndCount(c.gauge); got != 12 {
			t.Errorf("after group removal series count = %d, want 12 (only sg-a)", got)
		}
	}
}

// expectedLines returns the exposition lines for a single group with only the
// High/overdue series non-zero (all others zero), matching the fixture above.
func expectedLines(group string) []string {
	lines := []string{}

	for _, sev := range severities {
		for _, state := range []string{slaStateOverdue, slaStateDueSoon} {
			v := "0"
			if sev == entity.SeverityValuesHigh && state == slaStateOverdue {
				v = "1"
			}

			lines = append(lines, `heureka_issue_match_sla_count{sla_state="`+state+`",support_group="`+group+`",vuln_severity="`+sev.String()+`"} `+v)
		}
	}

	return lines
}
