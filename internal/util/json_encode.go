// SPDX-FileCopyrightText: 2025 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package util

import (
	"encoding/json"
)

func ConvertStrToJsonNoError(jsonStr *string) *map[string]any {
	if jsonStr == nil {
		return nil
	}

	var jsonResult *map[string]any

	err := json.Unmarshal([]byte(*jsonStr), &jsonResult)
	if err != nil {
		return nil
	}

	return jsonResult
}

func ConvertJsonToStrNoError(jsonVar *map[string]any) string {
	if jsonVar == nil {
		return ""
	}

	jsonBytes, err := json.Marshal(jsonVar)
	if err != nil {
		return ""
	}

	jsonStr := string(jsonBytes)

	return jsonStr
}

func ConvertJsonPointerToValue(jsonVar *map[string]any) map[string]any {
	if jsonVar == nil {
		return map[string]any{}
	}

	return *jsonVar
}
