package waitbad

import "testing"

// The defect: the only way out of the wait is the test's own end.
func TestSelectArm(t *testing.T) {
	events := make(chan int)
	select {
	case <-events:
	case <-t.Context().Done(): // want `unbounded wait \(project_test_wait_unbounded\)`
		t.Fatal("no event")
	}
}

func TestBareReceive(t *testing.T) {
	<-t.Context().Done() // want `unbounded wait \(project_test_wait_unbounded\)`
}

func TestBenchmarkAndInterface(t *testing.T) {
	var tb testing.TB = t
	<-tb.Context().Done() // want `unbounded wait \(project_test_wait_unbounded\)`
}
