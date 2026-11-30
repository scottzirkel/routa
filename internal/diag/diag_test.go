package diag

import "testing"

func TestRequiredBinaryAbsenceFails(t *testing.T) {
	check := checkRequiredBinary("definitely-not-installed-routa-test-bin", "install it")

	if check.Status != Fail {
		t.Fatalf("status = %q, want %q", check.Status, Fail)
	}
	if check.Hint != "install it" {
		t.Fatalf("hint = %q", check.Hint)
	}
}

func TestOptionalBinaryAbsenceIsNonBlocking(t *testing.T) {
	check := checkOptionalBinary("definitely-not-installed-routa-test-bin", "optional")

	if check.Status != Absent {
		t.Fatalf("status = %q, want %q", check.Status, Absent)
	}
}

func TestMacResolverCheckByOwner(t *testing.T) {
	for _, tt := range []struct {
		owner  string
		status Status
		detail string
	}{
		{"routa", OK, "sends *.test to routa's DNS"},
		{"other", Warn, "written by another tool"},
		{"", OK, "not present"},
	} {
		c := checkMacResolver(tt.owner)
		if c.Status != tt.status || c.Detail != tt.detail {
			t.Fatalf("checkMacResolver(%q) = %s %q, want %s %q", tt.owner, c.Status, c.Detail, tt.status, tt.detail)
		}
	}
}
