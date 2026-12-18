// Schema for hex/session configuration.

driver?:        "auto" | "file" | "sql"
lifetime?:      string
idle_timeout?:  string
gc_interval?:   string
max_bytes?:     int & >0
max_values?:    int & >0

file?: {
	dir?: string
}

cookie?: {
	name?:      string
	path?:      string
	domain?:    string
	secure?:    bool
	http_only?: bool
	same_site?: "lax" | "strict" | "none"
}
