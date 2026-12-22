// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package enrichment

import (
	"net/http"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
)

type Config struct {
	Enabled  bool   `envconfig:"AI_ENRICHMENT_ENABLED" default:"false"      json:"-"`
	BaseURL  string `envconfig:"AI_SAP_PROXY_URL"      default:""           json:"-"`
	Model    string `envconfig:"AI_SAP_PROXY_MODEL"    default:""           json:"-"`
	Token    string `envconfig:"AI_SAP_PROXY_TOKEN"    default:""           json:"-"`
	Provider string `envconfig:"AI_PROVIDER"           default:"anthropic"  json:"-"`
}

func NewEnricherFromConfig(cfg Config) *Enricher {
	if !cfg.Enabled {
		return nil
	}

	if cfg.BaseURL == "" || cfg.Model == "" || cfg.Token == "" {
		log.WithFields(log.Fields{
			"baseURLSet": cfg.BaseURL != "",
			"modelSet":   cfg.Model != "",
			"tokenSet":   cfg.Token != "",
		}).Error("AI enrichment enabled but required config fields are missing (AI_SAP_PROXY_URL, AI_SAP_PROXY_MODEL, AI_SAP_PROXY_TOKEN); enrichment disabled")

		return nil
	}

	httpClient := &http.Client{Timeout: 60 * time.Second}

	switch strings.ToLower(cfg.Provider) {
	case "openai":
		return NewEnricher(newOpenAICompatibleClient(cfg.BaseURL, cfg.Model, cfg.Token, httpClient))
	default:
		return NewEnricher(newAnthropicClient(cfg.BaseURL, cfg.Model, cfg.Token, httpClient))
	}
}
