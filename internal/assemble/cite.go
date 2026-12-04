package assemble

import (
	"regexp"
	"strconv"
	"strings"
)

var citeRe = regexp.MustCompile(`\[(\d+(?:\s*,\s*\d+)*)\]`)

// Citations parses bracketed source numbers from an answer, such as [2],
// [1, 3] or [1][4]. It returns the distinct numbers that refer to one of the
// n passages (in first-use order) and the ones that do not exist.
func Citations(answer string, n int) (valid, invalid []int) {
	seen := map[int]bool{}
	for _, m := range citeRe.FindAllStringSubmatch(answer, -1) {
		for _, part := range strings.Split(m[1], ",") {
			k, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || seen[k] {
				continue
			}
			seen[k] = true
			if k >= 1 && k <= n {
				valid = append(valid, k)
			} else {
				invalid = append(invalid, k)
			}
		}
	}
	return valid, invalid
}
