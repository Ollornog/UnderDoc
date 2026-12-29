// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// A header of the gate with a name of its own is no header the proxy's `request_header -Remote-*` lines strip: the
// start says that the proxy must remove each of them, by name (T-98 review). The default names say nothing.
func TestTheStartNamesRenamedHeaders(t *testing.T) {
	for name, c := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"the default names": {nil, nil},
		"permissions":       {map[string]string{"UNDERDOC_GATE_HEADER_PERMISSIONS": "X-Wiki-Perms"}, []string{"X-Wiki-Perms"}},
		"two":               {map[string]string{"UNDERDOC_GATE_HEADER_GROUPS": "X-Wiki-Roles", "UNDERDOC_GATE_HEADER_ID": "X-Wiki-Id"}, []string{"X-Wiki-Id, X-Wiki-Roles"}},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			var out bytes.Buffer
			if _, err := readGateConfig(slog.New(slog.NewTextHandler(&out, nil))); err != nil {
				t.Fatal(err)
			}
			warned := strings.Contains(out.String(), "the proxy must remove each of them")
			if warned != (len(c.want) > 0) {
				t.Fatalf("warned %v: %s", warned, out.String())
			}
			for _, h := range c.want {
				if !strings.Contains(out.String(), h) {
					t.Errorf("the warning does not name %s: %s", h, out.String())
				}
			}
		})
	}
}
