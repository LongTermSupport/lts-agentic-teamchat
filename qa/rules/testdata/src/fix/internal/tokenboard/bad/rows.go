package bad

import (
	"io"
	"io/fs"
	"io/ioutil"
	"os"
	"os/exec"
	"syscall"
)

// Each row of the raw-read and environment tables, taken as a value so one line proves one row
// (a wrong package path or name in a row leaves its line unreported).
var (
	OpenFile       = os.OpenFile                // want `os.OpenFile reads raw output`
	ReadDir        = os.ReadDir                 // want `os.ReadDir reads raw output`
	IoutilReadAll  = ioutil.ReadAll             // want `ioutil.ReadAll reads raw output`
	IoutilReadFile = ioutil.ReadFile            // want `ioutil.ReadFile reads raw output`
	Combined       = (*exec.Cmd).CombinedOutput // want `exec.Cmd.CombinedOutput reads raw output`
	StdoutPipe     = (*exec.Cmd).StdoutPipe     // want `exec.Cmd.StdoutPipe reads raw output`
	StderrPipe     = (*exec.Cmd).StderrPipe     // want `exec.Cmd.StderrPipe reads raw output`
	Run            = (*exec.Cmd).Run            // want `exec.Cmd.Run reads raw output`
	Start          = (*exec.Cmd).Start          // want `exec.Cmd.Start reads raw output`
	FileRead       = (*os.File).Read            // want `os.File.Read reads raw output`
	Copy           = io.Copy                    // want `io.Copy reads raw output`
	FsReadFile     = fs.ReadFile                // want `fs.ReadFile reads raw output`
	FsReadDir      = fs.ReadDir                 // want `fs.ReadDir reads raw output`
	Expand         = os.ExpandEnv               // want `os.ExpandEnv reads variables the rule cannot name`
	ExpandFunc     = os.Expand                  // want `os.Expand reads variables the rule cannot name`
	SysEnviron     = syscall.Environ            // want `syscall.Environ reads variables the rule cannot name`
)

// SysToken reads a credential variable through syscall.
func SysToken() (string, bool) {
	return syscall.Getenv("MY_API_TOKEN") // want `reads the environment variable "MY_API_TOKEN"`
}

// Named is a constant passed as the variable's name: judged by its value, not called not-constant.
const apiToken = "API_TOKEN"

// FromConst reads a credential variable through a named constant.
func FromConst() string {
	return os.Getenv(apiToken) // want `reads the environment variable "API_TOKEN"`
}

// More credential stores named.
const (
	EnvSuffix = ".env.x"                     // want `names a credential store`
	EnvLong   = "/srv/.env.production.local" // want `names a credential store`
	ClaudeDir = "/home/u/.claude"            // want `names a credential store`
	SecretOne = "secret.json"                // want `names a credential store`
	Npm       = "/home/u/.npmrc"             // want `names a credential store`
	Pem       = "server.pem"                 // want `names a credential store`
	KeyFile   = "/keys/id_" + "ed25519"      // want `names a credential store`
	Passphr   = "x/.pgpass"                  // want `names a credential store`
	Copy2     = "cp .env /tmp"               // want `names a credential store`
)
