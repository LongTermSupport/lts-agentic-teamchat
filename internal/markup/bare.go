package markup

import (
	"regexp"
	"strconv"
)

var (
	// linked matches what a reader can already click, or what no reader reads as a mention: a
	// markdown link, an autolink and a bare URL.
	linked = regexp.MustCompile(`\[[^\]]*\]\([^)]*\)|<[^>]*>|[a-z]+://\S+`)
	word   = regexp.MustCompile(`[\p{L}\p{N}_#]+`)
	plainQ = regexp.MustCompile(`^Q[1-9][0-9]{0,8}$`)
)

// BareQuestions are the numbers of the plain `Q<n>` words of text: those outside tokens, code and
// links, which a reader cannot click.
func BareQuestions(text string) []int {
	var out []int
	for _, run := range plainRuns(text) {
		for _, w := range word.FindAllString(linked.ReplaceAllString(run, " "), -1) {
			if !plainQ.MatchString(w) {
				continue
			}
			// Nine digits at most, so the number always fits.
			if n, err := strconv.Atoi(w[1:]); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}
