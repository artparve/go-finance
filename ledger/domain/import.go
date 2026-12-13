package domain

const (
	MaxImportWorkers = 16
	MaxImportRows    = 1000
)

type ImportError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type BulkResult struct {
	Accepted int           `json:"accepted"`
	Rejected int           `json:"rejected"`
	Errors   []ImportError `json:"errors"`
}
