package review

import (
	"fmt"
	"strings"

	"jjgo/internal/jj"
)

// ExportMarkdown formats a shareable Markdown summary of all non-self revisions and their review progress.
func ExportMarkdown(repoName string, revs []jj.Revision, store *Store, aliases []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Code Review Summary — %s\n\n", repoName)

	count := 0
	for _, rev := range revs {
		var recPtr *Record
		if store != nil {
			if rec, ok := store.Get(rev.ChangeID); ok {
				recPtr = &rec
			}
		}
		isOther, eff := Evaluate(rev, recPtr, aliases)
		if !isOther {
			continue
		}
		count++
		summary := rev.Summary()
		if summary == "" {
			summary = "(no description)"
		}
		author := rev.AuthorName
		if rev.AuthorEmail != "" {
			author = fmt.Sprintf("%s <%s>", rev.AuthorName, rev.AuthorEmail)
		}
		fmt.Fprintf(&b, "- **[%s]** `%s` (`%s`) — %s (%s)\n",
			strings.ToUpper(string(eff)),
			rev.DisplayChangeID(),
			rev.ShortCommitID(),
			summary,
			author,
		)
		if recPtr != nil && len(recPtr.ReviewedFiles) > 0 {
			fmt.Fprintf(&b, "  - Files checked: %d\n", len(recPtr.ReviewedFiles))
		}
		if recPtr != nil && strings.TrimSpace(recPtr.Note) != "" {
			note := strings.ReplaceAll(strings.TrimSpace(recPtr.Note), "\n", "\n    ")
			fmt.Fprintf(&b, "  - Note: %s\n", note)
		}
	}

	if count == 0 {
		b.WriteString("_No non-self changes in the current log._\n")
	}
	return b.String()
}
