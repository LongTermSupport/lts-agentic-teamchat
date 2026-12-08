// Package admin stands for an operator text tree of the module.
package admin

import (
	"errors"
	"fmt"
	"io"
)

const seatNext = "next"

var usage = "ccy --teams <seat>@team" // want `a launch that spells out the seat`

func placeholder() string {
	return "prints SEAT@TEAM on stdout" // want `a seat placeholder a person is told to fill`
}

func literalRepair() string {
	return "member park --team <team> --handle <handle>" // want `a command that names the seat`
}

func concatRepair(n string) string {
	return "member add --team alpha --seat " + n // want `a command that names the seat`
}

func formatRepair(h string) error {
	return fmt.Errorf("member park --handle %s", h) // want `a command that names the seat`
}

func writerRepair(w io.Writer, h string) error {
	_, err := fmt.Fprintf(w, "run member reissue --handle %q now", h) // want `a command that names the seat`
	return err
}

func usagef(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}

func ownFormat(h string) error {
	return usagef("member reissue --handle %s", h) // want `a command that names the seat`
}

func filledList(canonical string) string {
	return fmt.Sprintf("ccy --teams %s", canonical) // want `a launch with its seat list filled in`
}

func choiceRows(name string) string {
	return fmt.Sprintf("seat %s free", name) // want `a choice's row labelled by its seat`
}

type seatRow struct{ Handle string }

func optionLabel(s seatRow) string {
	return fmt.Sprintf("%s held", s.Handle) // want `a choice's row that shows a handle, which carries the seat`
}

func declared() {
	var text = "ccy --teams 2@team" // want `a launch that spells out the seat`
	_ = text
}

func nextIsTheMachines() error {
	return usagef("--avoid goes with --seat %s only", seatNext)
}

func nextLiteral() string {
	return "member add --team alpha --seat next --kind lxc"
}

func substituted() string {
	return `member reissue --team alpha --handle "$(teamchat seat handle --team alpha)" --credential token`
}

func byTeam(team string) string {
	return fmt.Sprintf("ccy --teams %s", team)
}

func diagnosis(n int) error {
	return fmt.Errorf("seat %d is held", n)
}

func notAChoice(name string) string {
	return fmt.Sprintf("seat %s free", name)
}

func plainError() error {
	return errors.New("the handle is not a member handle")
}
