package assistant

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestPcBuildFixture runs the shared contract fixture: the same JSON is
// executed by the Python mirror (assistant-py/tests/test_validator.py), so
// the two validators cannot drift apart silently.
func TestPcBuildFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "build_cases.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fixture struct {
		Cases []struct {
			Name              string `json:"name"`
			Parts             map[BuildRole]struct {
				SKU        string         `json:"sku"`
				Attributes map[string]struct {
					Kind   string   `json:"kind"`
					String string   `json:"string"`
					Number *float64 `json:"number"`
					Bool   *bool    `json:"bool"`
				} `json:"attributes"`
			} `json:"parts"`
			ExpectCompatible bool     `json:"expect_compatible"`
			ExpectKinds      []string `json:"expect_kinds"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(fixture.Cases) < 10 {
		t.Fatalf("fixture must stay substantial, got %d cases", len(fixture.Cases))
	}

	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			parts := make(map[BuildRole]Product, len(tc.Parts))
			for role, p := range tc.Parts {
				attrs := make(map[string]Value, len(p.Attributes))
				for key, v := range p.Attributes {
					switch v.Kind {
					case "number":
						attrs[key] = Value{Kind: "number", Number: *v.Number}
					case "bool":
						attrs[key] = Value{Kind: "bool", Bool: *v.Bool}
					default:
						attrs[key] = Value{Kind: "string", String: v.String}
					}
				}
				parts[BuildRole(role)] = Product{SKU: p.SKU, Attributes: attrs}
			}

			report := validatePcBuild(parts)
			if report.Compatible != tc.ExpectCompatible {
				t.Fatalf("compatible = %v, want %v; issues: %+v", report.Compatible, tc.ExpectCompatible, report.Issues)
			}

			present := map[BuildIssueKind]bool{}
			for _, iss := range report.Issues {
				present[iss.Kind] = true
			}
			for _, want := range tc.ExpectKinds {
				if !present[BuildIssueKind(want)] {
					t.Fatalf("expected kind %q missing; issues: %+v", want, report.Issues)
				}
			}
			if tc.ExpectCompatible {
				for _, iss := range report.Issues {
					if iss.Kind.broken() {
						t.Fatalf("compatible report must not carry broken kinds: %+v", report.Issues)
					}
				}
			}
		})
	}
}
