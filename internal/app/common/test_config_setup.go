// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package common

import (
	"github.com/cloudoperators/heureka/internal/util"
)

func GetRevokedAuthzTestConfig() *util.Config {
	cfg := &util.Config{CurrentUser: "testuser"}

	return cfg
}

func GetAuthzTestConfig(url string) *util.Config {
	cfg := &util.Config{CurrentUser: "testuser"}

	cfg.AuthzOpenFgaApiUrl = url
	cfg.AuthzOpenFgaApiToken = ""
	cfg.AuthzOpenFgaStoreName = "heureka-test"
	cfg.AuthzModelFilePath = "./../../openfga/model/model.fga"

	return cfg
}
