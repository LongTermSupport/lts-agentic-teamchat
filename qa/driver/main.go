// Command driver is the go vet tool that runs teamchat's project rules:
//
//	go vet -vettool=<built driver> ./...
//
// go-qa (go-qa-ci, configured by qa/go-qa.toml) builds it for each run and uses it as go vet's
// tool over the root module; go-qa-ci's driver registers its bundled analyzers beside the rules
// here.
package main

import (
	"github.com/LongTermSupport/go-qa-ci/driver"
	kitrules "github.com/LongTermSupport/lts-agentic-go-kit/qa/rules"
	"golang.org/x/tools/go/analysis"

	"github.com/LongTermSupport/lts-agentic-teamchat/qa/rules"
)

// analyzers is the project's rules and, from the kit's qa module, the two on what an exit answer
// stands for: only those two, not the kit's whole set.
func analyzers() []*analysis.Analyzer {
	return append(rules.All(), kitrules.ExitAnswer, kitrules.ExitFoldedToAbsence)
}

func main() {
	driver.Main(analyzers()...)
}
