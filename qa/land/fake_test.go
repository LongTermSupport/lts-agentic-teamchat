package land

// Fake is a Forge held in memory: what the remote's branches point at, the check runs of each
// sha, and the errors a test wants each read or the push to fail with.
type Fake struct {
	Heads    map[string]string
	Runs     map[string][]CheckRun
	HeadsErr error
	RunsErr  error
	PushErr  error
	Pushed   []string
	Branched []string
}

func (f *Fake) PushBranch(sha, branch string) (string, error) {
	if f.PushErr != nil {
		return "", f.PushErr
	}
	f.Branched = append(f.Branched, sha+" "+branch)
	return "new -> " + branch, nil
}

func (f *Fake) BranchHead(branch string) (string, bool, error) {
	if f.HeadsErr != nil {
		return "", false, f.HeadsErr
	}
	sha, ok := f.Heads[branch]
	return sha, ok, nil
}

func (f *Fake) CheckRuns(sha string) ([]CheckRun, error) {
	if f.RunsErr != nil {
		return nil, f.RunsErr
	}
	return f.Runs[sha], nil
}

func (f *Fake) PushMain(sha string) (string, error) {
	if f.PushErr != nil {
		return "", f.PushErr
	}
	f.Pushed = append(f.Pushed, sha)
	return "0000000..1111111 -> main", nil
}
