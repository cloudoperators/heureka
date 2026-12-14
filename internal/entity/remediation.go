// SPDX-FileCopyrightText: 2025 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package entity

import "time"

type RemediationType string

const (
	RemediationTypeFalsePositive RemediationType = "false_positive"
	RemediationTypeRiskAccepted  RemediationType = "risk_accepted"
	RemediationTypeMitigation    RemediationType = "mitigation"
	RemediationTypeRescore       RemediationType = "rescore"
	RemediationTypeEscalation    RemediationType = "escalation"
	RemediationTypeFiltered      RemediationType = "filtered"
	RemediationTypeUnknown       RemediationType = "unknown"
)

func (e RemediationType) String() string {
	return string(e)
}

func NewRemediationType(s string) RemediationType {
	switch s {
	case RemediationTypeFalsePositive.String():
		return RemediationTypeFalsePositive
	case RemediationTypeRiskAccepted.String():
		return RemediationTypeRiskAccepted
	case RemediationTypeMitigation.String():
		return RemediationTypeMitigation
	case RemediationTypeRescore.String():
		return RemediationTypeRescore
	case RemediationTypeEscalation.String():
		return RemediationTypeEscalation
	case RemediationTypeFiltered.String():
		return RemediationTypeFiltered
	}

	return RemediationTypeUnknown
}

var AllRemediationTypes = []string{
	RemediationTypeFalsePositive.String(),
	RemediationTypeRiskAccepted.String(),
	RemediationTypeMitigation.String(),
	RemediationTypeRescore.String(),
	RemediationTypeEscalation.String(),
	RemediationTypeFiltered.String(),
}

type Remediation struct {
	Metadata
	Id              int64           `json:"id"`
	Type            RemediationType `json:"type,omitempty"`
	URL             string          `json:"url,omitempty"`
	Description     string          `json:"description,omitempty"`
	RemediationDate time.Time       `json:"remediation_date,omitempty"`
	ExpirationDate  time.Time       `json:"expiration_date,omitempty"`
	Severity        SeverityValues  `json:"severity,omitempty"`
	Service         string          `json:"service,omitempty"`
	ServiceId       int64           `json:"service_id,omitempty"`
	Component       string          `json:"component,omitempty"`
	ComponentId     int64           `json:"component_id,omitempty"`
	Issue           string          `json:"issue,omitempty"`
	IssueId         int64           `json:"issue_id,omitempty"`
	RemediatedBy    string          `json:"remediated_by,omitempty"`
	RemediatedById  int64           `json:"remediated_by_id,omitempty"`
	Assignee        string          `json:"assignee,omitempty"`
	AssigneeId      int64           `json:"assignee_id,omitempty"`
}

func (r *Remediation) GetId() int64 {
	return r.Id
}

func (r *Remediation) SetId(id int64) {
	r.Id = id
}

type RemediationFilter struct {
	Paginated
	Id          []*int64          `json:"id"`
	Severity    []*string         `json:"severity"`
	Service     []*string         `json:"service"`
	ServiceId   []*int64          `json:"service_id"`
	Component   []*string         `json:"component"`
	ComponentId []*int64          `json:"component_id"`
	Issue       []*string         `json:"issue"`
	IssueId     []*int64          `json:"issue_id"`
	Type        []*string         `json:"type"`
	URL         []*string         `json:"url"`
	State       []StateFilterType `json:"state"`
	Search      []*string         `json:"search"`
}

func (f *RemediationFilter) Get() any {
	return f
}

func (f *RemediationFilter) Ensure() Filter {
	if f == nil {
		return &RemediationFilter{}
	}

	return f
}

type RemediationResult struct {
	WithCursor
	*Remediation
}
