//go:build probe_pi || probe_sqlite || probe_tsnet

package main

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

var dependencyChecks []func() string

var dependencyResults = sync.OnceValue(func() []string {
	results := make([]string, 0, len(dependencyChecks))
	for _, check := range dependencyChecks {
		results = append(results, check())
	}
	return results
})

func showDependencyChecks() {
	for _, result := range dependencyResults() {
		ui.Text(result)
	}
}
