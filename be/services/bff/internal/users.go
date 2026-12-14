package internal

import "strings"

// DevUser represents one of the four fixed sample users for local development.
type DevUser struct {
	UserID       string   `json:"userId"`
	TenantID     string   `json:"tenantId"`
	TenantName   string   `json:"tenantName"`
	Capabilities []string `json:"capabilities"`
}

const (
	TenantAID = "11111111-1111-1111-1111-111111111111"
	TenantBID = "22222222-2222-2222-2222-222222222222"
)

var devUsers = map[string]DevUser{
	"an": {
		UserID:       "an",
		TenantID:     TenantAID,
		TenantName:   "Công ty A",
		Capabilities: []string{"order.create"},
	},
	"binh": {
		UserID:       "binh",
		TenantID:     TenantAID,
		TenantName:   "Công ty A",
		Capabilities: []string{"order.create", "order.approve"},
	},
	"chi": {
		UserID:       "chi",
		TenantID:     TenantAID,
		TenantName:   "Công ty A",
		Capabilities: []string{"order.approve", "stock.adjust"},
	},
	"dung": {
		UserID:       "dung",
		TenantID:     TenantBID,
		TenantName:   "Công ty B",
		Capabilities: []string{"order.create", "order.approve", "stock.adjust"},
	},
}

// LookupDevUser resolves a sample user by username.
func LookupDevUser(name string) (DevUser, bool) {
	u, ok := devUsers[strings.TrimSpace(strings.ToLower(name))]
	return u, ok
}
