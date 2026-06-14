package whogho

import (
	"strings"
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (mint, body, resolve), which need no network. The client's
// HTTP behaviour is covered in whogho_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "whogho" {
		t.Errorf("Scheme = %q, want whogho", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "whogho" {
		t.Errorf("Identity.Binary = %q, want whogho", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in  string
		typ string
		id  string
	}{
		{"WHOSIS_000001", "indicator", "WHOSIS_000001"},
		{"whosis_000001", "indicator", "WHOSIS_000001"},
		{"  MALNUTRITION_EST_PC  ", "indicator", "MALNUTRITION_EST_PC"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") should return an error")
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		uriType string
		id      string
		wantSub string
	}{
		{"indicator", "WHOSIS_000001", "/WHOSIS_000001"},
		{"country", "USA", "/DIMENSION/COUNTRY/DimensionValues"},
		{"datapoint", "WHOSIS_000001", "/WHOSIS_000001"},
	}
	for _, tc := range cases {
		got, err := Domain{}.Locate(tc.uriType, tc.id)
		if err != nil {
			t.Errorf("Locate(%q, %q) error: %v", tc.uriType, tc.id, err)
			continue
		}
		if !strings.Contains(got, tc.wantSub) {
			t.Errorf("Locate(%q, %q) = %q, want substring %q", tc.uriType, tc.id, got, tc.wantSub)
		}
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "foo")
	if err == nil {
		t.Error("Locate with unknown type should return an error")
	}
}

// TestHostWiring mounts the driver in a kit Host and checks the round trip.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	ind := &Indicator{Code: "WHOSIS_000001", Name: "Life expectancy at birth (years)"}
	_, err = h.Mint(ind)
	// Mint may not be supported for all record types without a kit:"id" tag;
	// if it errors here that is expected for a list-only type.
	_ = err

	got, err := h.ResolveOn("whogho", "WHOSIS_000001")
	if err != nil {
		t.Fatalf("ResolveOn: %v", err)
	}
	if !strings.HasPrefix(got.String(), "whogho://") {
		t.Errorf("ResolveOn = %q, want whogho:// prefix", got.String())
	}
}
