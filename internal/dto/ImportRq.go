package dto

// ImportResult holds the result of an import operation.
type ImportResult struct {
	Created int      `json:"created" description:"Number of newly created items"`
	Updated int      `json:"updated" description:"Number of updated items"`
	Skipped int      `json:"skipped" description:"Number of items skipped because the gateway would reject them"`
	Errors  []string `json:"errors,omitempty" description:"List of errors encountered during import"`
	// Warnings are problems the gateway ignores, usually unknown (mistyped) keys.
	Warnings []string `json:"warnings,omitempty" description:"Keys the gateway would ignore"`
}
