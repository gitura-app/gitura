package model

// ServerLink is the gitura server the desktop app follows, for Settings.
type ServerLink struct {
	// URL is the server's address; "" when the app keeps everything in this machine's database.
	URL string `json:"url"`
	// SignedIn is false when the app has no usable sign-in to URL, and has to sign in again.
	SignedIn bool `json:"signed_in"`
}
