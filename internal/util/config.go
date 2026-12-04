// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package util

import (
	"os"
	"strings"

	"github.com/olekukonko/tablewriter"
	"github.com/olekukonko/tablewriter/tw"
)

type Config struct {
	Port string `envconfig:"SERVER_PORT" default:"80" json:"-"`
	// Regions            []string `envconfig:"REGIONS" required:"true" json:"regions"`
	// CloudAdminUsername string   `envconfig:"OS_USERNAME" required:"true" json:"cloudAdminUser"`
	// CloudAdminPassword string   `envconfig:"OS_PASSWORD" required:"true" json:"-"`
	DBAddress             string  `envconfig:"DB_ADDRESS"                json:"dbAddress"            required:"true"`
	DBUser                string  `envconfig:"DB_USER"                   json:"dbUser"               required:"true"`
	DBPassword            string  `envconfig:"DB_PASSWORD"               json:"-"                    required:"true"`
	DBRootPassword        string  `envconfig:"DB_ROOT_PASSWORD"          json:"-"                    required:"true"`
	DBPort                string  `envconfig:"DB_PORT"                   json:"dbPort"               required:"true"`
	DBName                string  `envconfig:"DB_NAME"                   json:"dbDbName"             required:"true"`
	DBMaxIdleConnections  int     `envconfig:"DB_MAX_IDLE_CONNECTIONS"   json:"dBMaxIdleConnections"                 default:"10"`
	DBMaxOpenConnections  int     `envconfig:"DB_MAX_OPEN_CONNECTIONS"   json:"dbMaxOpenConnections"                 default:"100"`
	DBConnMaxLifetimeSec  int     `envconfig:"DB_CONN_MAX_LIFETIME_SEC"  json:"dbConnMaxLifetimeSec"                 default:"300"`
	DBTrace               bool    `envconfig:"DB_TRACE"                  json:"-"                                    default:"false"`
	DBMvCalcPeriodMinutes int     `envconfig:"DB_MV_CALC_PERIOD_MINUTES" json:"-"                                    default:"200"`
	GQLDepthLimit         int     `envconfig:"GQL_DEPTH_LIMIT"           json:"-"                                    default:"100"`
	GQLBatchLimit         int     `envconfig:"GQL_BATCH_LIMIT"           json:"-"                                    default:"30"`
	GQLHttpRateLimit      float64 `envconfig:"GQL_HTTP_RATE_LIMIT"       json:"-"                                    default:"100.0"`
	GQLHttpRateBurst      int     `envconfig:"GQL_HTTP_RATE_BURST"       json:"-"                                    default:"100"`
	// VasApiAddress              string   `envconfig:"VAS_API_ADDRESS" required:"true"
	// json:"vasApiAddress"`
	//VasApiToken                string   `envconfig:"VAS_API_TOKEN" required:"true" json:"-"`
	//NvdApiToken                string   `envconfig:"NVD_API_TOKEN" required:"true" json:"-"`
	//OidcClientId               string   `envconfig:"OIDC_CLIENT_ID" required:"true" json:"-"`
	//OidcUrl                    string   `envconfig:"OIDC_URL" required:"true" json:"-"`
	// Environment                string   `envconfig:"ENVIRONMENT" required:"true"
	// json:"environment"`
	//// https://pkg.go.dev/github.com/robfig/cron#hdr-Predefined_schedules
	// DiscoverySchedule string `envconfig:"DISOVERY_SCHEDULE" default:"0 0 0 * * *"
	// json:"discoverySchedule"`
	SeedMode                 bool   `envconfig:"SEED_MODE"                   default:"false"         json:"seedMode"              required:"false"`
	AuthTokenSecret          string `envconfig:"AUTH_TOKEN_SECRET"                                   json:"-"                     required:"false"`
	AuthTokenSecrets         string `envconfig:"AUTH_TOKEN_SECRETS"                                  json:"-"                     required:"false"`
	AuthOidcClientId         string `envconfig:"AUTH_OIDC_CLIENT_ID"                                 json:"-"                     required:"false"`
	AuthOidcUrl              string `envconfig:"AUTH_OIDC_URL"                                       json:"-"                     required:"false"`
	AuthzOpenFgaApiUrl       string `envconfig:"AUTHZ_FGA_API_URL"                                   json:"-"                     required:"false"`
	AuthzOpenFgaApiToken     string `envconfig:"AUTHZ_FGA_API_TOKEN"                                 json:"-"                     required:"false"`
	AuthzOpenFgaStoreName    string `envconfig:"AUTHZ_FGA_STORE_NAME"                                json:"-"                     required:"false"`
	AuthzModelFilePath       string `envconfig:"AUTHZ_MODEL_FILE_PATH"                               json:"-"                     required:"false"`
	DefaultIssuePriority     int64  `envconfig:"DEFAULT_ISSUE_PRIORITY"      default:"100"           json:"defaultIssuePriority"`
	DefaultRepositoryName    string `envconfig:"DEFAULT_REPOSITORY_NAME"     default:"nvd"           json:"defaultRepositoryName"`
	CurrentUser              string `envconfig:"CURRENT_USER"                default:"heureka-admin" json:"currentUser"           required:"false"`
	ScannerRunRetentionCount uint64 `envconfig:"SCANNER_RUN_RETENTION_COUNT" default:"0"             json:"-"                     required:"false"`
	// CurrentUser is a placeholder variable to be implemented for future user context functionality
	CacheEnable                   bool   `envconfig:"CACHE_ENABLE"                      default:"false" json:"-"`
	CacheValkeyUrl                string `envconfig:"CACHE_VALKEY_URL"                  default:""      json:"-"`
	CacheValkeyPassword           string `envconfig:"CACHE_VALKEY_PASSWORD"             default:""      json:"-"`
	CacheValkeyUsername           string `envconfig:"CACHE_VALKEY_USERNAME"             default:""      json:"-"`
	CacheValkeyClientName         string `envconfig:"CACHE_VALKEY_CLIENT_NAME"          default:""      json:"-"`
	CacheMonitorMSec              int64  `envconfig:"CACHE_MONITOR_MSEC"                default:"0"     json:"-"`
	CacheMaxDbConcurrentRefreshes int    `envconfig:"CACHE_MAX_DB_CONCURRENT_REFRESHES" default:"-1"    json:"-"`
	CacheThrottleIntervalMSec     int64  `envconfig:"CACHE_THROTTLE_INTERVAL_MSEC"      default:"0"     json:"-"`
	CacheThrottlePerInterval      int    `envconfig:"CACHE_THROTTLE_PER_INTERVAL"       default:"1"     json:"-"`
	CpuProfilerFilePath           string `envconfig:"CPU_PROFILER_FILE_PATH"            default:""      json:"-"`

	AIEnable        bool    `envconfig:"AI_ENABLE"          default:"false"     json:"-"`
	AISAPProxyURL   string  `envconfig:"AI_SAP_PROXY_URL"   default:""          json:"-"`
	AISAPProxyModel string  `envconfig:"AI_SAP_PROXY_MODEL" default:""          json:"-"`
	AISAPProxyToken string  `envconfig:"AI_SAP_PROXY_TOKEN" default:""          json:"-"`
	AIProvider      string  `envconfig:"AI_PROVIDER" default:"anthropic" json:"-"`
	AIHttpRateLimit float64 `envconfig:"AI_HTTP_RATE_LIMIT" default:"5.0" json:"-"`
	AIHttpRateBurst int     `envconfig:"AI_HTTP_RATE_BURST" default:"5"   json:"-"`

	AuditRabbitmqEnable    bool   `envconfig:"AUDIT_RABBITMQ_ENABLE"     default: "false" "json:"-"`
	AuditRabbitmqQueueName string `envconfig:"AUDIT_RABBITMQ_QUEUE_NAME" default: ""      "json:"-"`

	// SlaMetrics controls the background collector that exposes the
	// heureka_issue_match_sla_count gauge (open vulnerabilities per support group
	// and severity, bucketed by SLA state) on the /metrics endpoint.
	SlaMetricsEnable        bool `envconfig:"SLA_METRICS_ENABLE"         default:"false" json:"slaMetricsEnable"`
	SlaMetricsPeriodMinutes int  `envconfig:"SLA_METRICS_PERIOD_MINUTES" default:"15"    json:"-"`
	SlaMetricsDueSoonDays   int  `envconfig:"SLA_METRICS_DUE_SOON_DAYS"  default:"14"    json:"slaMetricsDueSoonDays"`
}

func (c *Config) ConfigToConsole() {
	data := [][]string{
		{"Port:", c.Port},
		//{"Regions", fmt.Sprintf("%v", c.Regions)},
		//{"CloudAdmin Username", c.CloudAdminUsername},
		//{"CloudAdmin Password", strings.Repeat("*", 10)},
		{"Database Address", c.DBAddress},
		{"Database Port", c.DBPort},
		{"Database Name", c.DBName},
		{"Database Username", c.DBUser},
		{"Database Password", strings.Repeat("*", 10)},
		//{"VAS API Address", c.VasApiAddress},
		//{"Environment", c.Environment},
		//{"Postgres Password", strings.Repeat("*", 10)},
		//{"VAS API Token", strings.Repeat("*", 10)},
		//{"NVD API Token", strings.Repeat("*", 10)},
		//{"OIDC Client Id", strings.Repeat("*", 10)},
		//{"OIDC URL", c.OidcUrl},
		//{"Discovery Schedule", c.DiscoverySchedule},
	}
	table := tablewriter.NewWriter(os.Stdout)
	table.Header([]string{"Variable", "Value"})
	table.Configure(func(config *tablewriter.Config) {
		config.Row.Formatting.Alignment = tw.AlignLeft
	})
	_ = table.Bulk(data)
	_ = table.Render()
}

const HeurekaFiglet = `
 _   _                     _         
| | | | ___ _   _ _ __ ___| | ____ _ 
| |_| |/ _ \ | | | '__/ _ \ |/ / _' |
|  _  |  __/ |_| | | |  __/   < (_| |
|_| |_|\___|\__,_|_|  \___|_|\_\__,_|
`
