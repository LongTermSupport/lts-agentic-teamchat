// Package waithelp is a fixture's helper in another package: a function whose body waits.
package waithelp

// WaitFor waits for the channel.
func WaitFor(ch chan int) {
	<-ch
}
