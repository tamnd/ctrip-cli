package ctrip

// Result is a single hotel or destination suggestion from Ctrip.
type Result struct {
	Rank  int    `json:"rank"  table:"rank"`
	Name  string `json:"name"  kit:"id" table:"name"`
	City  string `json:"city"           table:"city"`
	Type  string `json:"type"           table:"type"`
	Score string `json:"score"          table:"score"`
	Price string `json:"price"          table:"price"`
}
