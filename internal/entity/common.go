// SPDX-FileCopyrightText: 2025 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package entity

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	interutil "github.com/cloudoperators/heureka/internal/util"

	"github.com/goark/go-cvss/v3/metric"
	gocvss20 "github.com/pandatix/go-cvss/20"
	gocvss40 "github.com/pandatix/go-cvss/40"
	"github.com/sirupsen/logrus"
)

type HeurekaEntity interface {
	IssueVariant |
		IssueVariantAggregations |
		IssueVariantResult |
		BaseIssueRepository |
		ServiceIssueVariantResult |
		IssueRepository |
		IssueRepositoryAggregations |
		IssueRepositoryResult |
		ResultList |
		ListOptions |
		PageInfo |
		Severity |
		Cvss |
		Component |
		ComponentResult |
		ComponentAggregations |
		ComponentInstance |
		ComponentInstanceResult |
		ComponentInstanceAggregations |
		ComponentVersion |
		ComponentVersionResult |
		ComponentVersionAggregations |
		BaseService |
		Service |
		ServiceAggregations |
		ServiceWithAggregations |
		ServiceResult |
		SupportGroup |
		SupportGroupResult |
		SupportGroupAggregations |
		SupportGroupService |
		SupportGroupUser |
		User |
		UserResult |
		UserAggregations |
		IssueWithAggregations |
		IssueAggregations |
		Issue |
		IssueResult |
		IssueMatch |
		IssueMatchResult |
		HeurekaFilter |
		IssueCount |
		IssueTypeCounts |
		IssueSeverityCounts |
		ServiceIssueVariant |
		Remediation |
		RemediationResult |
		Patch |
		PatchResult |
		Comment |
		CommentResult |
		IssueTrendBucket |
		SystemicCVEAggregate
}

type HeurekaFilter interface {
	IssueMatchFilter |
		IssueFilter |
		UserFilter |
		SupportGroupFilter |
		ServiceFilter |
		ComponentInstanceFilter |
		TimeFilter |
		IssueVariantFilter |
		ComponentFilter |
		ComponentVersionFilter |
		IssueRepositoryFilter |
		SeverityFilter |
		RemediationFilter |
		PatchFilter |
		CommentFilter
}

type HasCursor interface {
	Cursor() *string
}

type WithCursor struct {
	Value string
}

func (c WithCursor) Cursor() *string {
	return &c.Value
}

type ResultList struct {
	TotalCount *int64
	PageInfo   *PageInfo
}

type ListOptions struct {
	ShowTotalCount      bool `json:"show_total_count"`
	ShowPageInfo        bool `json:"show_page_info"`
	IncludeAggregations bool `json:"include_aggregations"`
	Order               []Order
}

func NewListOptions() *ListOptions {
	return &ListOptions{
		ShowTotalCount:      false,
		ShowPageInfo:        false,
		IncludeAggregations: false,
		Order:               []Order{},
	}
}

type PageInfo struct {
	HasNextPage     *bool   `json:"has_next_page,omitempty"`
	HasPreviousPage *bool   `json:"has_previous_page,omitempty"`
	IsValidPage     *bool   `json:"is_valid_page,omitempty"`
	PageNumber      *int    `json:"page_number,omitempty"`
	NextPageAfter   *string `json:"next_page_after,omitempty"`
	StartCursor     *string `json:"deprecated,omitempty"` //@todo remove as deprecated
	EndCursor       *string `json:"end_cursor,omitempty"` //@todo remove as deprecated
	Pages           []Page  `json:"pages,omitempty"`
}

type Page struct {
	After      *string `json:"after,omitempty"`
	PageNumber *int    `json:"page_number,omitempty"`
	IsCurrent  bool    `json:"is_current,omitempty"`
	PageCount  *int    `json:"page_count,omitempty"`
}

type List[T any] struct {
	TotalCount *int64
	PageInfo   *PageInfo
	Elements   []T
}

type TimeFilter struct {
	After  time.Time `json:"after"`
	Before time.Time `json:"before"`
}

type Paginated struct {
	First *int    `json:"first"`
	After *string `json:"from"`
}

func (p *Paginated) GetPaginated() *Paginated {
	return p
}

type Filter interface {
	GetPaginated() *Paginated
	Get() any
	Ensure() Filter
}

type Severity struct {
	Value string
	Score float64
	Cvss  Cvss
}

type Cursor struct {
	Statement string
	Value     int64
	Limit     int
}

func NewSeverityFromRating(rating SeverityValues) Severity {
	// These values are based on the CVSS v3.1 specification
	// https://www.first.org/cvss/v3.1/specification-document#Qualitative-Severity-Rating-Scale
	// https://nvd.nist.gov/vuln-metrics/cvss
	// They are the lower bounds of the CVSS Score ranges that correlate to each given Rating
	score := 0.0

	switch rating {
	case SeverityValuesLow:
		score = 0.1
	case SeverityValuesMedium:
		score = 4.0
	case SeverityValuesHigh:
		score = 7.0
	case SeverityValuesCritical:
		score = 9.0
	}

	return Severity{
		Value: string(rating),
		Score: score,
		Cvss:  Cvss{},
	}
}

func NewSeverity(url string) Severity {
	switch {
	case strings.HasPrefix(url, "CVSS:4.0"):
		return newSeverityV4(url)
	case strings.HasPrefix(url, "CVSS:2.0"), url != "" && !strings.HasPrefix(url, "CVSS:"):
		return newSeverityV2(url)
	default:
		return newSeverityV3(url)
	}
}

func newSeverityV3(url string) Severity {
	ev, err := metric.NewEnvironmental().Decode(url)
	if err != nil {
		logrus.WithField("cvssUrl", url).WithError(err).Warning("Error while parsing CVSS Url.")
	}

	severity := "unknown"
	score := 0.0
	cvss := Cvss{}

	if ev != nil {
		severity = ev.Severity().String()
		score = ev.Score()

		var externalUrl string

		switch ev.Ver {
		case metric.V3_0:
			externalUrl = fmt.Sprintf(
				"https://nvd.nist.gov/vuln-metrics/cvss/v3-calculator?vector=%s&version=3.0",
				url,
			)
		case metric.V3_1:
			externalUrl = fmt.Sprintf(
				"https://nvd.nist.gov/vuln-metrics/cvss/v3-calculator?vector=%s&version=3.1",
				url,
			)
		case metric.VUnknown:
			externalUrl = ""
		}

		cvss = Cvss{
			Vector:        url,
			ExternalUrl:   externalUrl,
			Base:          ev.Base,
			Temporal:      ev.Temporal,
			Environmental: ev,
		}
	}

	return Severity{
		Value: severity,
		Score: score,
		Cvss:  cvss,
	}
}

func newSeverityV4(url string) Severity {
	c, err := gocvss40.ParseVector(url)
	if err != nil {
		logrus.WithField("cvssUrl", url).WithError(err).Warning("Error while parsing CVSS Url.")
		return Severity{Value: "unknown", Score: 0.0, Cvss: Cvss{}}
	}

	score := c.Score()

	return Severity{
		Value: ratingFromScore(score),
		Score: score,
		Cvss: Cvss{
			Vector:      url,
			ExternalUrl: fmt.Sprintf("https://www.first.org/cvss/calculator/4.0#%s", url),
		},
	}
}

func newSeverityV2(url string) Severity {
	vector := strings.TrimPrefix(url, "CVSS:2.0/")

	c, err := gocvss20.ParseVector(vector)
	if err != nil {
		logrus.WithField("cvssUrl", url).WithError(err).Warning("Error while parsing CVSS Url.")
		return Severity{Value: "unknown", Score: 0.0, Cvss: Cvss{}}
	}

	score := c.BaseScore()

	return Severity{
		Value: ratingFromScore(score),
		Score: score,
		Cvss: Cvss{
			Vector: url,
		},
	}
}

func ratingFromScore(score float64) string {
	switch {
	case score >= 9.0:
		return string(SeverityValuesCritical)
	case score >= 7.0:
		return string(SeverityValuesHigh)
	case score >= 4.0:
		return string(SeverityValuesMedium)
	case score >= 0.1:
		return string(SeverityValuesLow)
	default:
		return string(SeverityValuesNone)
	}
}

type Cvss struct {
	Vector        string
	ExternalUrl   string
	Base          *metric.Base
	Temporal      *metric.Temporal
	Environmental *metric.Environmental
}

type Metadata struct {
	CreatedAt time.Time `json:"created_at"`
	CreatedBy int64     `json:"created_by"`
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy int64     `json:"updated_by"`
	DeletedAt time.Time `json:"deleted_at"`
}

func (m *Metadata) SetCreatedBy(id int64) {
	m.CreatedBy = id
}

func (m *Metadata) SetUpdatedBy(id int64) {
	m.UpdatedBy = id
}

type StateFilterType int

const (
	Active StateFilterType = iota
	Deleted
)

var StateFilterTypeMap = map[StateFilterType]string{
	Active:  "active",
	Deleted: "deleted",
}

func (sft StateFilterType) String() string {
	return StateFilterTypeMap[sft]
}

type Json map[string]any

func (j Json) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}

	return json.Marshal(j)
}

func (j Json) String() string {
	return interutil.ConvertJsonToStrNoError((*map[string]any)(&j))
}

type Entity interface {
	SetId(int64)
	GetId() int64
	SetCreatedBy(int64)
	SetUpdatedBy(int64)
}
