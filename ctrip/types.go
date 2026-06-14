package ctrip

// Result is a single hotel or destination suggestion from Ctrip.
type Result struct {
	Rank  int    `json:"rank"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Score string `json:"score"`
	Price string `json:"price"`
}
