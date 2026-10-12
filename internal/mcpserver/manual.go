package mcpserver

import (
	_ "embed"
)

// manualText is the Hewn manual for agents (design §8). It is the server's
// instructions and, from T1, part of get_next_session. The behavioural rules
// live here and nowhere else: tool descriptions describe (decision 0015).
//
//go:embed manual.md
var manualText string
