package xfs

import "regexp"

// ForumName and ForumSize read the name and the size of a file from the code
// for forums that many file pages offer to copy, for a site that writes them
// nowhere else the script's patterns look. The size is in bytes when it comes
// without a unit.
var (
	ForumName = regexp.MustCompile(`(?i)\[URL=[^\]]+\]([^\[\]]+?) - +[\d.,]+ ?(?:[KMGT]?B)?\[/URL\]`)
	ForumSize = regexp.MustCompile(`(?i)\[URL=[^\]]+\][^\[\]]+? - +([\d.,]+) ?([KMGT]?B)?\[/URL\]`)
)
