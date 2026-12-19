// Schema for hex/auth configuration.

guard?:    "session" | "basic" | "file"
provider?: "custom" | "file"

basic?: {
	realm?:            string
	allow_plain_http?: bool
}

file?: {
	path?: string
}

throttle?: {
	enabled?:      bool
	limit?:        int & >0
	window?:       string
	failure_only?: bool
	max_keys?:     int & >0
}
