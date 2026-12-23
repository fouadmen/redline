package diagram

var graphSeeds = []string{
	release,
	system,
	spec,
	bank,
	"block\n columns 1\n db((\"DB\"))\n block:ID\n A B:2\n end\n space:2\n ID --> db\n A x--x B\n style A fill:#969",
	"kanban\n todo[To do]\n  a[one]@{ ticket: T-1, priority: 'High' }\n done\n  [two]",
	"gitGraph TB:\ncommit\nbranch a order: 2\ncommit type: HIGHLIGHT tag: \"t\"\ncheckout main\nmerge a\ncherry-pick id: \"x\"",
}
