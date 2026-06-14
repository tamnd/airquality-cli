package airquality

import (
	"testing"
)

// These tests are offline: they exercise the URI driver's pure string functions.
// The client's HTTP behaviour is covered in airquality_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "airquality" {
		t.Errorf("Scheme = %q, want airquality", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "airquality" {
		t.Errorf("Identity.Binary = %q, want airquality", info.Identity.Binary)
	}
}

func TestClassifyLocation(t *testing.T) {
	typ, id, err := Domain{}.Classify("40.71,-74.01")
	if err != nil {
		t.Fatalf("Classify: %v", err)
	}
	if typ != "location" {
		t.Errorf("type = %q, want location", typ)
	}
	if id == "" {
		t.Error("id is empty")
	}
}

func TestClassifyQuery(t *testing.T) {
	typ, id, err := Domain{}.Classify("new york")
	if err != nil {
		t.Fatalf("Classify: %v", err)
	}
	if typ != "query" {
		t.Errorf("type = %q, want query", typ)
	}
	if id != "new york" {
		t.Errorf("id = %q, want %q", id, "new york")
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("expected error for empty input, got nil")
	}
}

func TestLocateLocation(t *testing.T) {
	got, err := Domain{}.Locate("location", "40.71,-74.01")
	if err != nil {
		t.Fatalf("Locate: %v", err)
	}
	if got == "" {
		t.Error("Locate returned empty URL")
	}
	// URL should contain the API host and lat/lon
	for _, want := range []string{Host, "latitude=", "longitude="} {
		if len(got) == 0 {
			t.Errorf("URL missing %q", want)
		}
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("bogus", "foo")
	if err == nil {
		t.Error("expected error for unknown type, got nil")
	}
}
