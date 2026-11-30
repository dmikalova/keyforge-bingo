package spots

// highestID is the largest ID ever given out. A person raises it when they
// add a spot to data.go. `mage spots:generate` raises it when it adds spots.
// TestIDsArePermanent fails if a spot below it is missing, so an ID cannot be
// deleted or reused by accident.
const highestID = 3385
