package main

// startupGCPercent is the pure start-up collector decision: given the GC
// percent the runtime derived from GOGC (100 when unset, -1 for off), it
// returns the percent garnish uses. The runtime default 100 becomes 50;
// any other value is a person's choice and comes back unchanged.
func startupGCPercent(runtimePercent int) int {
	if runtimePercent == 100 {
		return 50
	}
	return runtimePercent
}
