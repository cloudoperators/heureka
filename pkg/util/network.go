// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package util

import (
	"fmt"
	"math/rand"
	"net"
)

func IsPortFree(port string) bool {
	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return false
	}

	_ = ln.Close()

	return true
}

func GetRandomFreePort() string {
	const min, max = 1024, 65535 // Use only user accesible ports

	rndNumber := rand.Intn(max-min+1) + min

	port := fmt.Sprintf("2%04d", rndNumber)
	if IsPortFree(port) {
		return port
	}

	return GetRandomFreePort()
}

func GetRandomFreePortInt() int {
	const min, max = 1024, 65535 // Use only user accesible ports

	rndNumber := rand.Intn(max-min+1) + min

	port := fmt.Sprintf("2%04d", rndNumber)
	if IsPortFree(port) {
		return rndNumber
	}

	return GetRandomFreePortInt()
}
