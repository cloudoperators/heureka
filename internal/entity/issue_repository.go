// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package entity

type BaseIssueRepository struct {
	Metadata
	Id            int64          `json:"id"`
	Name          string         `json:"name,omitempty"`
	Url           string         `json:"url,omitempty"`
	IssueVariants []IssueVariant `json:"issue_variants,omitempty"`
	Services      []Service      `json:"services,omitempty"`
}

func (bir *BaseIssueRepository) GetId() int64 {
	return bir.Id
}

func (bir *BaseIssueRepository) SetId(id int64) {
	bir.Id = id
}

type IssueRepositoryFilter struct {
	Paginated
	Id          []*int64          `json:"id"`
	ServiceId   []*int64          `json:"service_id"`
	Name        []*string         `json:"name"`
	ServiceCCRN []*string         `json:"service_ccrn"`
	State       []StateFilterType `json:"state"`
}

func (f *IssueRepositoryFilter) Get() any {
	return f
}

func (f *IssueRepositoryFilter) Ensure() Filter {
	if f == nil {
		return &IssueRepositoryFilter{}
	}

	return f
}

func NewIssueRepositoryFilter() *IssueRepositoryFilter {
	return &IssueRepositoryFilter{
		Paginated: Paginated{
			First: nil,
			After: nil,
		},
		Id:          nil,
		ServiceId:   nil,
		Name:        nil,
		ServiceCCRN: nil,
	}
}

type IssueRepositoryAggregations struct{}

type IssueRepository struct {
	BaseIssueRepository
	IssueRepositoryService
}

type IssueRepositoryResult struct {
	WithCursor
	*IssueRepositoryAggregations
	*IssueRepository
}

type ServiceIssueVariantResult struct {
	WithCursor
	*ServiceIssueVariant
}
