package diagram

var graphSeeds = []string{
	release,
	"kanban\n todo[To do]\n  a[one]@{ ticket: T-1, priority: 'High' }\n done\n  [two]",
	"gitGraph TB:\ncommit\nbranch a order: 2\ncommit type: HIGHLIGHT tag: \"t\"\ncheckout main\nmerge a\ncherry-pick id: \"x\"",
}
