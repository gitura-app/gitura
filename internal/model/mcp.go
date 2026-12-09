package model

// MCPSignIn is an agent the user signed in to the server build's MCP endpoint, as Settings lists it.
type MCPSignIn struct {
	ID         int64  `json:"id"`
	ClientName string `json:"client_name"`
	CreatedAt  string `json:"created_at"`
	// LastUsedAt is "" until the agent first calls a tool; it is updated at most once a minute.
	LastUsedAt string `json:"last_used_at"`
}
