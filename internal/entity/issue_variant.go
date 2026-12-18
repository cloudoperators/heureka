// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package entity

type IssueVariant struct {
	Metadata
	Id                int64            `json:"id"`
	IssueRepositoryId int64            `json:"issue_repository_id,omitempty"`
	IssueRepository   *IssueRepository `json:"issue_repository,omitempty"`
	SecondaryName     string           `json:"secondary_name,omitempty"`
	IssueId           int64            `json:"issue_id,omitempty"`
	Issue             *Issue           `json:"issue,omitempty"`
	Severity          Severity         `json:"severity,omitempty"`
	Description       string           `json:"description,omitempty"`
	ExternalUrl       string           `json:"external_url,omitempty"`
}

func (iv *IssueVariant) GetId() int64 {
	return iv.Id
}

func (iv *IssueVariant) SetId(id int64) {
	iv.Id = id
}

type IssueVariantFilter struct {
	Paginated
	Id                []*int64          `json:"id"`
	SecondaryName     []*string         `json:"secondary_name"`
	IssueId           []*int64          `json:"issue_id"`
	IssueRepositoryId []*int64          `json:"issue_repository_id"`
	ServiceId         []*int64          `json:"service_id"`
	IssueMatchId      []*int64          `json:"issue_match_id"`
	State             []StateFilterType `json:"state"`
}

func (f *IssueVariantFilter) Get() any {
	return f
}

func (f *IssueVariantFilter) Ensure() Filter {
	if f == nil {
		return &IssueVariantFilter{}
	}

	return f
}

func NewIssueVariantFilter() *IssueVariantFilter {
	return &IssueVariantFilter{
		Paginated: Paginated{
			First: nil,
			After: nil,
		},
		Id:                nil,
		SecondaryName:     nil,
		IssueId:           nil,
		IssueRepositoryId: nil,
		ServiceId:         nil,
		IssueMatchId:      nil,
	}
}

type IssueVariantAggregations struct{}

type IssueVariantResult struct {
	WithCursor
	*IssueVariantAggregations
	*IssueVariant
}

type ServiceIssueVariant struct {
	IssueVariant
	ServiceId int64 `json:"service_id"`
	Priority  int64 `json:"priority"`
}

type ServiceIssueVariantFilter struct {
	Paginated
	ComponentInstanceId []*int64          `json:"component_instance_id"`
	IssueId             []*int64          `json:"issue_id"`
	State               []StateFilterType `json:"state"`
}

func (f *ServiceIssueVariantFilter) Get() any {
	return f
}

func (f *ServiceIssueVariantFilter) Ensure() Filter {
	if f == nil {
		return &ServiceIssueVariantFilter{}
	}

	return f
}

func NewServiceIssueVariantFilter() *ServiceIssueVariantFilter {
	return &ServiceIssueVariantFilter{
		Paginated: Paginated{
			First: nil,
			After: nil,
		},
		ComponentInstanceId: nil,
	}
}
