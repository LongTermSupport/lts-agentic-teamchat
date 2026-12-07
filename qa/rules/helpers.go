package rules

import (
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// The packages and names the rules use by path suffix, so the fixtures and the real module share
// the tables.
const (
	rulesPkg         = "qa/rules"
	keeperPkg        = "internal/teamchat/member/keeper"
	matrixPkg        = "internal/teamchat/matrix"
	teamchatAdminPkg = "internal/teamchat/admin"
	stringsPkg       = "strings"
	syscallPkg       = "syscall"
	methodRead       = "Read"
	builtinPanic     = "panic"
)

// allowance excuses one function of one package from a rule. It is data, with the reason,
// never a comment in the code. pkg is a package path suffix, as for an owner.
type allowance struct {
	pkg    string
	fn     string // the enclosing function; "" is a package-level declaration
	reason string
}

// classRecord is a bounded record that carries a failed call's class (matrix.Class) and no
// more: its decoder refuses any text but a short single line, so the detail is reported beside it.
type classRecord struct {
	pkg, typ, reason string
}

// classRecords are the records project_class_without_detail lets hold matrix.Class.
var classRecords = []classRecord{
	{
		pkg: "internal/teamchat/status", typ: "Problem",
		reason: "a problem is one line of at most 512 bytes, or the team's whole record is lost (project_problem_error_text): the class is what a problem holds when the cause does not fit (health's viewProblem tries matrix.Cause first)",
	},
	{
		pkg: "internal/teamchat/seat", typ: "NoticeRecord",
		reason: "notice.json's why is refused unless one line; the failed call itself is returned beside the record",
	},
}

// waiterCountAllowances are the test functions whose claim is that nothing at all is armed on
// their fake clock, so a count of every waiter is the claim itself (project_fakeclock_count).
// A row excuses an assertion of the count, never a wait on it.
var waiterCountAllowances = []allowance{
	{
		pkg:    "internal/teamchat/member/client",
		fn:     "world.noLink",
		reason: "LN3: with no link the client answers at once and never waits, so any armed timer is a wait it must not make",
	},
	{
		pkg:    "internal/teamchat/member/client",
		fn:     "TestASendNeverRetries",
		reason: "a send never reconnects or waits, so any armed timer is a wait it must not make",
	},
	{
		pkg:    "internal/teamchat/member/inbox",
		fn:     "TestOneDeliveryRecordsTheAuthFrameThenTheContent",
		reason: "the inbox client is the only code on its clock, and a finished delivery leaves no phase timer of any kind armed",
	},
	{
		pkg:    "internal/teamchat/member/faketranscript",
		fn:     "TestRecordNeverWritesNothing",
		reason: "a record whose delay is Never arms nothing at all on the transcript's clock",
	},
}

// agentBranches are the declarations outside package agent that may name or compare a launch
// value (project_agent_branch): its one list, the two checks of a value read from a file or a
// frame, and cli's names and spelling of it. fn "" is a package-level declaration.
var agentBranches = []allowance{
	{pkg: teamchatStatePkg, fn: "", reason: "the one list of launch values"},
	{pkg: teamchatStatePkg, fn: "SessionPID.check", reason: "session.pid's value check"},
	{pkg: teamchatWirePkg, fn: "Launch.check", reason: "the launch frame's value check"},
	{pkg: teamchatCLIPkg, fn: "", reason: "cli's names for the launch values"},
	{pkg: teamchatCLIPkg, fn: "ParseLaunch", reason: "--resume-recorded refused on plain"},
	{pkg: teamchatCLIPkg, fn: "Launch.fromFlags", reason: "the spelling"},
}

// connReadAllowances are the functions project_test_conn_read does not judge, each with its
// reason; the owner decided each row (the one row and no other).
var connReadAllowances = []allowance{
	{pkg: "internal/teamchat/member/fakeinbox", fn: "Inbox.accept", reason: "the fake inbox's accept loop runs in its own goroutine for the inbox's life and ends when Close closes the listener, which every test's cleanup does; it holds no test's wait, and binding it to a test's TB was tried and does not compile"},
}

// identityFoldAllowances are the functions project_identity_fold does not judge: each reads a
// GitHub name back from a file the program wrote in the folded form.
var identityFoldAllowances = []allowance{
	{pkg: "internal/teamchat/member/state", fn: "validRef", reason: "validates the member's own state file, whose references the sender wrote after proto.LowercaseRefRepo folded them; a person never writes it"},
}

// allowedIn is whether the allowance table excuses the function of this package.
func allowedIn(pass *analysis.Pass, fn string, allow []allowance) bool {
	for _, a := range allow {
		if a.fn == fn && ownedBy(pass.Pkg.Path(), a.pkg) {
			return true
		}
	}
	return false
}

// receiverNamed is the named type a method is declared on, nil for a plain function.
func receiverNamed(f *types.Func) *types.Named {
	sig, ok := f.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return nil
	}
	t := sig.Recv().Type()
	if p, isPtr := t.(*types.Pointer); isPtr {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return nil
	}
	return named
}

// isDuration is whether t is time.Duration.
func isDuration(t types.Type) bool {
	n, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := n.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == "time" && obj.Name() == "Duration"
}

// indexWords is a list of parameter indexes as a fact says them: "0 2".
func indexWords(idx []int) string {
	words := make([]string, len(idx))
	for i, n := range idx {
		words[i] = strconv.Itoa(n)
	}
	return strings.Join(words, " ")
}
