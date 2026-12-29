// Package nowait is a fixture's helper in another package: a function whose body does not wait.
package nowait

// Note records the value and returns at once.
func Note(ch chan int, v int) {
	select {
	case ch <- v:
	default:
	}
}

// Sum does bounded work in a loop, with no sleep and no yield: it is no wait.
func Sum(n int) int {
	total := 0
	for i := 0; i < n; i++ {
		total += i
	}
	return total
}
