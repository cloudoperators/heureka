// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package entity

import "time"

type IssueMatchStatusValue string

const (
	IssueMatchStatusValuesNew           IssueMatchStatusValue = "new"
	IssueMatchStatusValuesRiskAccepted  IssueMatchStatusValue = "risk_accepted"
	IssueMatchStatusValuesFalsePositive IssueMatchStatusValue = "false_positive"
	IssueMatchStatusValuesMitigated     IssueMatchStatusValue = "mitigated"
	IssueMatchStatusValuesNone          IssueMatchStatusValue = "none"
)

func (e IssueMatchStatusValue) String() string {
	return string(e)
}

func NewIssueMatchStatusValue(s string) IssueMatchStatusValue {
	switch s {
	case IssueMatchStatusValuesRiskAccepted.String():
		return IssueMatchStatusValuesRiskAccepted
	case IssueMatchStatusValuesFalsePositive.String():
		return IssueMatchStatusValuesFalsePositive
	case IssueMatchStatusValuesMitigated.String():
		return IssueMatchStatusValuesMitigated
	}

	return IssueMatchStatusValuesNew
}

var AllIssueMatchStatusValues = []string{
	IssueMatchStatusValuesNew.String(),
	IssueMatchStatusValuesRiskAccepted.String(),
	IssueMatchStatusValuesFalsePositive.String(),
	IssueMatchStatusValuesMitigated.String(),
}

type UpdateIssueMatchInput struct {
	Status  *IssueMatchStatusValue
	UserId  *int64
	Comment string
}

type IssueMatch struct {
	Metadata
	Id                    int64                 `json:"id"`
	Status                IssueMatchStatusValue `json:"status,omitempty"`
	Acknowledged          bool                  `json:"acknowledged,omitempty"`
	User                  *User                 `json:"user,omitempty"`
	UserId                int64                 `json:"user_id,omitempty"`
	Severity              Severity              `json:"severity,omitempty"`
	ComponentInstance     *ComponentInstance    `json:"component_instance,omitempty"`
	ComponentInstanceId   int64                 `json:"component_instance_id,omitempty"`
	Issue                 *Issue                `json:"issue,omitempty"`
	IssueId               int64                 `json:"issue_id,omitempty"`
	RemediationDate       time.Time             `json:"remediation_date,omitempty"`
	TargetRemediationDate time.Time             `json:"target_remediation_date,omitempty"`
}

func (im *IssueMatch) GetId() int64 {
	return im.Id
}

func (im *IssueMatch) SetId(id int64) {
	im.Id = id
}

type IssueMatchFilter struct {
	Paginated
	Id                       []*int64          `json:"id"`
	ServiceCCRN              []*string         `json:"service_ccrn"`
	SeverityValue            []*string         `json:"severity_value"`
	Status                   []*string         `json:"status"`
	IssueId                  []*int64          `json:"issue_id"`
	ComponentInstanceId      []*int64          `json:"component_instance_id"`
	ServiceId                []*int64          `json:"service_id"`
	SupportGroupCCRN         []*string         `json:"support_group_ccrn"`
	Region                   []*string         `json:"region"`
	Search                   []*string         `json:"search"`
	ComponentCCRN            []*string         `json:"component_ccrn"`
	PrimaryName              []*string         `json:"primary_name"`
	IssueType                []*string         `json:"issue_type"`
	Acknowledged             *bool             `json:"acknowledged"`
	State                    []StateFilterType `json:"state"`
	ServiceOwnerUsername     []*string         `json:"service_owner_username"`
	ServiceOwnerUniqueUserId []*string         `json:"service_owner_unique_user_id"`
	TargetRemediationDate    *TimeFilter       `json:"target_remediation_date"`
	IncludeComponentInstance bool              `json:"include_component_instance"`
	IncludeService           bool              `json:"include_service"`
	IncludeIssueVariants     bool              `json:"include_issue_variants"`
}

func (f *IssueMatchFilter) Get() any {
	return f
}

func (f *IssueMatchFilter) Ensure() Filter {
	if f == nil {
		return &IssueMatchFilter{}
	}

	return f
}

type IssueMatchResult struct {
	WithCursor
	*IssueMatch
}
