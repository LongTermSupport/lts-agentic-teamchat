// Package toolguard decides whether a seat may use a tool (Plan 00004 Tasks 4.1 to 4.3, Plan 00024
// Task 1.6). It is a pure function of the seat's role, whether it is the room seat, whether the
// team's liaison is active, the tool and, for a shell tool, the command. The default is deny: the
// room seat may use only NoticeTool, a liaison may use only what is named read-only here, and a
// coordinator may not ask a human directly while a liaison is there to ask for it. A call the guard
// cannot judge is an error, never a pass.
package toolguard

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	teamroles "github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
)

// The rules a denial names.
const (
	RuleAskUserQuestion  = "ask-user-question-with-liaison"
	RuleWriteTool        = "liaison-write-tool"
	RuleUnclassifiedTool = "liaison-unclassified-tool"
	RuleCommand          = "liaison-command"
	RuleRoomSeatTool     = "room-seat-tool"
)

// NoticeTool is the one tool that does anything a room seat may use: the MCP server
// NoticeServer's NoticeName, as Claude Code names it (Plan 00024 Task 1.6).
const (
	NoticeServer = "teamchat-room"
	NoticeName   = "mail_notice"
	NoticeTool   = "mcp__" + NoticeServer + "__" + NoticeName
)

// LockEnv is set, to anything, by the launcher of the room seat. It locks the seat whatever its
// link, team and role are, and it is what lets the seat read mail.
const LockEnv = "TEAMCHAT_ROOM_SEAT"

// ErrUnjudgeable is the error of a call the guard cannot reach a verdict on.
var ErrUnjudgeable = errors.New("toolguard: cannot judge the call")

const (
	toolAskUserQuestion = "AskUserQuestion"
	toolBash            = "Bash"
	// toolSearch only loads the definition of a tool the seat already has, which is how NoticeTool
	// is reached when Claude Code defers it.
	toolSearch = "ToolSearch"
	// shellMeta are the characters that make a command more than one simple command, or that
	// write, expand or substitute: none of them is in a command a liaison may run.
	shellMeta = ";&|<>`$\\\"'(){}*?~#!\n\r"
)

var (
	readTools  = []string{"Read", "Grep", "Glob"}
	writeTools = []string{"Edit", "Write", "NotebookEdit"}
	// The commands a liaison may run: the teamchat and git verbs that only read, and two that list.
	teamchatVerbs = []string{"recv", "status"}
	gitVerbs      = []string{"status", "log", "diff", "show"}
	plainCommands = []string{"ls", "pwd"}
	// gitWriting are the option prefixes that make a read-only git verb write, run a program or
	// read a file outside the repository (--no-index).
	gitWriting = []string{"--output", "--ext-diff", "--open-files-in-pager", "--exec", "--no-index"}
)

// Input is what the guard judges.
type Input struct {
	Role          string
	Tool          string
	Command       string
	LiaisonActive bool
	// RoomSeat is whether the seat reads mail from outside the team: it is locked to NoticeTool.
	RoomSeat bool
}

// Verdict is the guard's answer: Rule and Why name a denial.
type Verdict struct {
	Allow bool
	Rule  string
	Why   string
}

var allowed = Verdict{Allow: true}

func denied(rule, why string) Verdict { return Verdict{Rule: rule, Why: why} }

// Decide is the verdict on one tool call.
func Decide(in Input) (Verdict, error) {
	if in.RoomSeat && in.Tool != "" {
		return roomSeat(in), nil
	}
	if in.Role == "" || in.Tool == "" {
		return Verdict{}, fmt.Errorf("%w: the role %q and the tool %q must both be named", ErrUnjudgeable, in.Role, in.Tool)
	}
	switch {
	case teamroles.IsCoordinator(in.Role):
		return coordinator(in), nil
	case teamroles.IsLiaison(in.Role):
		return liaison(in)
	}
	return allowed, nil
}

// roomSeat holds whatever the seat's role is, known or not: what it reads comes from outside.
func roomSeat(in Input) Verdict {
	if in.Tool == NoticeTool || in.Tool == toolSearch {
		return allowed
	}
	return denied(RuleRoomSeatTool, in.Tool+" is not for the room seat, which only posts the mail notice with "+NoticeTool)
}

func coordinator(in Input) Verdict {
	if in.Tool == toolAskUserQuestion && in.LiaisonActive {
		return denied(RuleAskUserQuestion, "the team's liaison carries your questions to its humans: ask them with teamchat ask-human")
	}
	return allowed
}

func liaison(in Input) (Verdict, error) {
	switch {
	case slices.Contains(readTools, in.Tool):
		return allowed, nil
	case slices.Contains(writeTools, in.Tool):
		return denied(RuleWriteTool, in.Tool+" changes files, and a liaison is read-only"), nil
	case in.Tool == toolBash:
		return bash(in.Command)
	}
	return denied(RuleUnclassifiedTool, in.Tool+" is not a tool a liaison may use"), nil
}

// bash is the verdict on a liaison's shell command: one simple command of the few that only read.
func bash(command string) (Verdict, error) {
	words := strings.Fields(command)
	if len(words) == 0 {
		return Verdict{}, fmt.Errorf("%w: a shell call names no command", ErrUnjudgeable)
	}
	switch {
	case strings.ContainsAny(command, shellMeta):
		return denied(RuleCommand, "a liaison runs one plain command, with no pipe, redirect, substitution or quote"), nil
	case readOnly(words):
		return allowed, nil
	}
	return denied(RuleCommand, strings.Join(words, " ")+" is not a command a liaison may run"), nil
}

// readOnly is whether the words are one of the commands that only read.
func readOnly(words []string) bool {
	switch {
	case slices.Contains(plainCommands, words[0]):
		return true
	case words[0] == "teamchat":
		return len(words) > 1 && slices.Contains(teamchatVerbs, words[1])
	case words[0] == "git":
		return len(words) > 1 && slices.Contains(gitVerbs, words[1]) && !writingOption(words[2:])
	}
	return false
}

func writingOption(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool {
		return slices.ContainsFunc(gitWriting, func(p string) bool { return strings.HasPrefix(a, p) })
	})
}
