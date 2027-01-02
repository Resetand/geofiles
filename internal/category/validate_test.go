package category

import (
	"errors"
	"regexp/syntax"
	"strings"
	"testing"
)

func TestValidateRegexp(t *testing.T) {
	var invalid *syntax.Error
	if err := ValidateRegexp("("); !errors.As(err, &invalid) {
		t.Fatalf("lost regexp syntax error: %v", err)
	}
	if err := ValidateRegexp(strings.Repeat("a", 65537)); err == nil {
		t.Fatal("accepted oversized pattern")
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		"tld-!cn": true, "!cn": true, "t3code": true,
		"": false, "example.org": false, "bad/name": false, "cn@ads": false, "Mixed": false,
	} {
		if ValidName(name) != want {
			t.Errorf("ValidName(%q) should be %t", name, want)
		}
	}
}
