package main

// perfTracingOn reports whether perf tracing should be on for the given
// command-line arguments and memory-gate flag.
func perfTracingOn(args []string, memoryGate bool) bool {
	if memoryGate {
		return true
	}
	for _, a := range args {
		if a == "--perf" {
			return true
		}
	}
	return false
}
