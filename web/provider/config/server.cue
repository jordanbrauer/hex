// Schema for hex/web configuration.

address?:       string
read_timeout?:  string
write_timeout?: string
idle_timeout?:  string
health_path?:   string
ready_path?:    string

cors?:               bool
disable_request_id?: bool
disable_recover?:    bool
disable_logger?:     bool
disable_security_headers?: bool

security_headers?: {
	hsts?:                     bool
	hsts_max_age?:             string
	hsts_include_subdomains?:  bool
	hsts_preload?:             bool
	trust_proxy?:              bool
	content_type_options?:     string
	referrer_policy?:          string
	frame_options?:            string
	content_security_policy?:  string
}
