package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/caarlos0/env/v11"
)

func TestConfigFromWithoutLoadConfig(t *testing.T) {
	if _, err := configFrom(t.Context()); err == nil || !strings.Contains(err.Error(), "PreRunE: loadConfig") {
		t.Errorf("configFrom() = %v, want an error naming loadConfig", err)
	}
}

func TestConfigError(t *testing.T) {
	err := configError(env.AggregateError{Errors: []error{errors.New("first problem"), errors.New("second problem")}})
	if got, want := err.Error(), "invalid configuration:\n  first problem\n  second problem"; got != want {
		t.Errorf("configError() = %q, want %q", got, want)
	}
	other := errors.New("not aggregated")
	err = configError(other)
	if !errors.Is(err, other) || err.Error() != "invalid configuration: not aggregated" {
		t.Errorf("configError() = %q", err)
	}
}
