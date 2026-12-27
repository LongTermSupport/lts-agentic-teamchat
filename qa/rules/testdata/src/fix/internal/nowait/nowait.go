// Package nowait is a fixture's helper in another package: a function whose body does not wait.
package nowait

// Note records the value and returns at once.
func Note(ch chan int, v int) {
	select {
	case ch <- v:
	default:
	}
}
