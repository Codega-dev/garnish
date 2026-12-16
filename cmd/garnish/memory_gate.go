package main

// memoryGateRequested reports whether the --memory-gate flag appears in args.
// Only an element equal to exactly "--memory-gate" counts; forms like
// "--memory-gate=1" or "-memory-gate" do not.
func memoryGateRequested(args []string) bool {
	for _, a := range args {
		if a == "--memory-gate" {
			return true
		}
	}
	return false
}
