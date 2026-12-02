package notification

// SnapshotTotal is the decoded money block of an order event payload
// (exported here so the consumer/use case can decode JSON into it).
type SnapshotTotal struct {
	MinorUnits   int64  `json:"minor_units"`
	CurrencyCode string `json:"currency_code"`
}
