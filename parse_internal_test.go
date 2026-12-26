// SPDX-License-Identifier: Apache-2.0

package tomlrig

import (
	"strings"
	"testing"
)

func TestUnquoteBasicTrailingBackslash(t *testing.T) {
	t.Parallel()

	// stripComment rejects trailing-backslash strings before unquoteBasic during
	// full-document parsing; test the defensive bounds guard directly here.
	_, err := unquoteBasic(`"trailing\"`)
	if err == nil || !strings.Contains(err.Error(), "incomplete escape sequence") {
		t.Fatalf("expected incomplete escape sequence error, got %v", err)
	}
}
