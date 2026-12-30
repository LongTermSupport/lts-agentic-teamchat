// Package subagent decides whether a Bash command run by a sub-agent may use teamchat (Plan
// 00005). A sub-agent inherits its session's seat, so what it says goes out under the seat's
// handle; the hook refuses the verbs that speak, change the team, take the seat's deliveries or
// start the session's own processes, and leaves reads alone. This file classifies one verb; the
// command finder and the decision are beside it.
package subagent

import (
	"slices"
	"strings"
)

// Verdict is the decision on one call: allowed, or denied with the reason shown to the
// sub-agent.
type Verdict struct {
	Deny   bool
	Reason string
}

// class is how a verb is judged.
type class int

const (
	// denied: the verb speaks, changes the team, or takes what is the seat's.
	denied class = iota
	// allowed: the verb only reads.
	allowed
	// unlessDigest: allowed except with --digest, which posts.
	unlessDigest
	// unlessRedeliver: allowed except with --redeliver, which takes deliveries again.
	unlessRedeliver
	// workList: allowed only for the list action.
	workList
)

// byName classifies every verb of cli.Verbs() (a test fails on any left out). The reads are
// allowed; every other verb is refused, recv, wait and dropped --redeliver among them, as a
// sub-agent that takes the parent's deliveries starves the parent.
var byName = map[string]class{
	"recv": denied, "wait": denied, "reply": denied, "say": denied, "ping": denied, "restart": denied, "batch": denied, "thread": denied,
	"close": denied, "reopen": denied, "retitle": denied, "bump": denied, "report": denied, "ask-human": denied,
	"brief": denied, "run": denied, "hook": denied, "link": denied, "tls": denied, "seat disconnected": denied,
	"seat set-aside": denied, "seat place-issued": denied, "seat place-lxc": denied, "seat handle": denied,
	"guest check": denied, "guest find-claude": denied, "guest place-bundle": denied,
	"guest membership": denied, "guest remove": denied, "kit assemble": denied, "kit prune": denied, "skills check": denied,
	"mail-notice": denied, "room-mcp": denied,

	"inbox": allowed, "history": allowed, "verify": allowed, "permalink": allowed, "media": allowed, "failures": allowed,
	"status": allowed, "reach": allowed, "version": allowed, "help": allowed, "whoami": allowed, "status-line": allowed,

	"questions": unlessDigest,
	"dropped":   unlessRedeliver,
	"work":      workList,
}

// finalReply is the sentence every refusal ends with.
const finalReply = "A sub-agent cannot use this command: its only channel is its final reply to its parent, so put what you wanted to say or do there."

func refuse(what string) Verdict {
	return Verdict{Deny: true, Reason: "teamchat " + what + " is refused in a sub-agent. " + finalReply}
}

// Classify judges the verb a sub-agent named, as the words after the binary: the verb (one word,
// or two for guest, seat and kit) and then its arguments. A verb no table row names, and no verb
// at all, is refused.
func Classify(verb, args []string) Verdict {
	name := strings.Join(verb, " ")
	c, ok := byName[name]
	if !ok {
		return refuse(strings.TrimSpace(name))
	}
	switch c {
	case denied:
		return refuse(name)
	case allowed:
		return Verdict{}
	case unlessDigest:
		if slices.Contains(args, "--digest") {
			return refuse(name + " --digest")
		}
		return unlessUnread(name, args)
	case unlessRedeliver:
		if slices.Contains(args, "--redeliver") {
			return refuse(name + " --redeliver")
		}
		return unlessUnread(name, args)
	case workList:
		if len(args) > 0 && args[0] == "list" {
			return Verdict{}
		}
		return refuse(name)
	}
	return refuse(name)
}

// unlessUnread allows a conditional verb only when every argument was read: an argument the
// finder could not read (a variable, a substitution) arrives as an empty word, and it may be the
// very flag the condition looks for.
func unlessUnread(name string, args []string) Verdict {
	if slices.Contains(args, "") {
		return refuse(name + " with an argument that is not a literal")
	}
	return Verdict{}
}

// ClassifyBinary judges the other two binaries: every teamchat-admin and teamchat-loadgen verb
// is refused (the first administers the team, the second exists to speak).
func ClassifyBinary(binary string, args []string) Verdict {
	return refuse(strings.TrimSpace(binary + " " + strings.Join(args, " ")))
}
