package secrets

// resetSeenForTest empties the process-wide seen set.
func resetSeenForTest() {
	processSeen.mu.Lock()
	processSeen.m = nil
	processSeen.mu.Unlock()
}
