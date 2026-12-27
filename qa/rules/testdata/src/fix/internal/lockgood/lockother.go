package lockgood

import "sync"

var other sync.Mutex

// Production code that holds a lock across a receive is not this rule's: it judges test files.
func holdAcross(ch chan int) { // want holdAcross:`waits`
	other.Lock()
	defer other.Unlock()
	<-ch
}
