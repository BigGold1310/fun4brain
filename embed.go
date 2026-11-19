// Package fun4brain embeds the repository-root data files that the server
// needs at runtime. Keeping redirects.csv at the repository root makes it easy
// to review as the single machine-readable record of the old site's URLs.
package fun4brain

import _ "embed"

// RedirectsCSV is the full URL inventory and disposition table.
//
//go:embed redirects.csv
var RedirectsCSV string
