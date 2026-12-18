// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package entity

type BaseService struct {
	Metadata
	Id             int64         `json:"id"`
	CCRN           string        `json:"ccrn,omitempty"`
	Domain         string        `json:"domain,omitempty"`
	Region         string        `json:"region,omitempty"`
	SupportGroup   *SupportGroup `json:"support_group,omitempty"`
	SupportGroupId int64         `db:"service_support_group_id,omitempty"`
	Owners         []User        `json:"owners,omitempty"`
	Priority       int64         `json:"priority,omitempty"`
}

type ServiceAggregations struct {
	ComponentInstances int64
	IssueMatches       int64
}

type ServiceWithAggregations struct {
	Service
	ServiceAggregations
}

type ServiceFilter struct {
	Paginated
	SupportGroupCCRN    []*string         `json:"support_group_ccrn"`
	Id                  []*int64          `json:"id"`
	CCRN                []*string         `json:"ccrn"`
	Domain              []*string         `json:"domian"`
	Region              []*string         `json:"region"`
	OwnerName           []*string         `json:"owner_name"`
	OwnerId             []*int64          `json:"owner_id"`
	IssueId             []*int64          `json:"issue_id"`
	ComponentInstanceId []*int64          `json:"component_instance_id"`
	IssueRepositoryId   []*int64          `json:"issue_repository_id"`
	SupportGroupId      []*int64          `json:"support_group_id"`
	Search              []*string         `json:"search"`
	State               []StateFilterType `json:"state"`
}

func (f *ServiceFilter) Get() any {
	return f
}

func (f *ServiceFilter) Ensure() Filter {
	if f == nil {
		return &ServiceFilter{}
	}

	return f
}

type Service struct {
	BaseService
	IssueRepositoryService
}

func (s *Service) GetId() int64 {
	return s.Id
}

func (s *Service) SetId(id int64) {
	s.Id = id
}

type ServiceResult struct {
	WithCursor
	*ServiceAggregations
	*Service
}
