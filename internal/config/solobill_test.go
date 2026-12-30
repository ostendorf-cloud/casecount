// SPDX-License-Identifier: Elastic-2.0
package config

import (
	"crypto/rand"
	"strings"
	"testing"
)

func TestConnections(t *testing.T) {
	value := rand.Text()
	entry := `{"local":"019b72cd-bdce-7541-8069-78490982a211","business":"019b72cd-bdce-7541-8069-78490982a212","server":"https://example.com","credential":"` + value + `"}`
	for _, bad := range []string{"[]", "[{}]", "[" + entry + "," + entry + "]", "[" + strings.Replace(entry, "https:", "http:", 1) + "]", "[" + strings.Replace(entry, value, "", 1) + "]"} {
		if _, e := connections(Secret(bad)); e == nil || strings.Contains(e.Error(), value) {
			t.Fatal("unsafe connection")
		}
	}
}
