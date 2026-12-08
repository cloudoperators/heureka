// SPDX-FileCopyrightText: 2025 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package util

import "testing"

func TestIsValidJsonPathKey(t *testing.T) {
	valid := []string{
		"foo",
		"_foo",
		"foo_bar",
		"foo-bar",
		"fooBar",
		"foo123",
		"foo.bar",
		"foo.bar.baz",
		"foo[0]",
		"foo[123]",
		"foo.bar[0].baz",
		"_",
	}
	for _, k := range valid {
		if !IsValidJsonPathKey(k) {
			t.Errorf("expected valid: %q", k)
		}
	}

	invalid := []string{
		"",
		"123",
		"-foo",
		"123foo",
		"foo'bar",
		"foo) = 1 OR '1'='1",
		"foo\nbar",
		"foo bar",
		"foo;DROP TABLE",
		"foo`bar",
		"foo\"bar",
		"<injected>",
		".",
		"[0]",
		"foo.",
		".foo",
	}
	for _, k := range invalid {
		if IsValidJsonPathKey(k) {
			t.Errorf("expected invalid: %q", k)
		}
	}
}
