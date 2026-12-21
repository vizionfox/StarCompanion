package telemetry

// ContractCache keeps the tracked contract's details, which the game sends
// only once per revision.
type ContractCache struct {
	revision float64
	details  Msg
}

// Apply puts the cached details into frames that carry only the revision.
func (c *ContractCache) Apply(frame Msg) {
	contract := frame.Msg("actor", "state", "tracked_contract")
	if contract == nil {
		c.details = nil
		return
	}
	rev, _ := contract.Num("revision")
	if d := contract.Msg("details"); d != nil {
		c.revision, c.details = rev, d
	} else if c.details != nil && rev == c.revision {
		contract["details"] = c.details
	}
}
