// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package e2e_common

import (
	"github.com/cloudoperators/heureka/internal/api/graphql/graph/model"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/util"

	. "github.com/onsi/gomega"
	"github.com/samber/lo"
)

var (
	SystemUserName         = "systemuser"
	SystemUserUniqueUserId = "S0000000"
)

type Number interface {
	int | int64
}

func SubtractSystemUsers[T Number](n T) T {
	return n - 1
}

func SubtractSystemUserName(v []*string) []*string {
	return lo.Filter(v, func(val *string, _ int) bool {
		return val == nil || *val != SystemUserName
	})
}

func SubtractSystemUserNameFromValueItems(v []*model.ValueItem) []*model.ValueItem {
	return lo.Filter(v, func(val *model.ValueItem, _ int) bool {
		return val == nil || *val.Value != SystemUserUniqueUserId
	})
}

func SubtractSystemUserUniqueUserId(v []*string) []*string {
	return lo.Filter(v, func(val *string, _ int) bool {
		return val == nil || *val != SystemUserUniqueUserId
	})
}

func SubtractSystemUserUniqueUserIdVL(v []string) []string {
	return lo.Filter(v, func(val string, _ int) bool {
		return val != SystemUserUniqueUserId
	})
}

func SubtractSystemUserNameVL(v []string) []string {
	return lo.Filter(v, func(val string, _ int) bool {
		return val != SystemUserName
	})
}

func SubtractSystemUsersEntity(v []entity.UserResult) []entity.UserResult {
	return lo.Filter(v, func(val entity.UserResult, _ int) bool {
		return val.UniqueUserID != SystemUserUniqueUserId
	})
}

func SubtractSystemUserId(v []int64) []int64 {
	return lo.Filter(v, func(val int64, _ int) bool {
		return val != util.SystemUserId
	})
}

func ExpectNonSystemUserCount(n, expectedN int) {
	Expect(SubtractSystemUsers(n)).To(Equal(expectedN))
}

func ExpectNonSystemUserNames(v, expectedV []*string) {
	Expect(SubtractSystemUserName(v)).To(Equal(expectedV))
}

func ExpectNonSystemUserUniqueUserIds(v, expectedV []*string) {
	Expect(SubtractSystemUserUniqueUserId(v)).To(Equal(expectedV))
}

type User struct {
	UniqueUserID string
	Type         entity.UserType
	Name         string
	Email        string
}

func QueryCreateUser(port string, user User) *model.User {
	respData, err := ExecuteGqlQueryFromFileWithHeaders[struct {
		User model.User `json:"createUser"`
	}](
		port,
		"../api/graphql/graph/queryCollection/user/create.graphql",
		map[string]any{
			"input": map[string]string{
				"uniqueUserId": user.UniqueUserID,
				"type":         entity.GetUserTypeString(user.Type),
				"name":         user.Name,
				"email":        user.Email,
			},
		},
		nil,
	)

	Expect(err).ToNot(HaveOccurred())

	return &respData.User
}

func QueryUpdateUser(port string, user User, uid string) *model.User {
	respData, err := ExecuteGqlQueryFromFileWithHeaders[struct {
		User model.User `json:"updateUser"`
	}](
		port,
		"../api/graphql/graph/queryCollection/user/update.graphql",
		map[string]any{
			"id": uid,
			"input": map[string]string{
				"name": user.Name,
				"type": entity.GetUserTypeString(user.Type),
			},
		},
		nil,
	)

	Expect(err).ToNot(HaveOccurred())

	return &respData.User
}

func QueryGetUser(port string, uniqueUserId string) *model.UserConnection {
	respData, err := ExecuteGqlQueryFromFileWithHeaders[struct {
		Users model.UserConnection `json:"Users"`
	}](
		port,
		"../api/graphql/graph/queryCollection/user/listUsers.graphql",
		map[string]any{
			"filter": map[string]string{"uniqueUserId": uniqueUserId},
			"first":  1,
			"after":  "0",
		},
		nil,
	)

	Expect(err).ToNot(HaveOccurred())

	return &respData.Users
}

func QueryDeleteUser(port string, id string) string {
	respData, err := ExecuteGqlQueryFromFileWithHeaders[struct {
		Id string `json:"deleteUser"`
	}](
		port,
		"../api/graphql/graph/queryCollection/user/delete.graphql",
		map[string]any{"id": id},
		nil,
	)

	Expect(err).ToNot(HaveOccurred())

	return respData.Id
}
