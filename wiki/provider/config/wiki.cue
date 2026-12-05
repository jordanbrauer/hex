// Schema for hex/wiki configuration.

site?: {
	title?:       string
	description?: string
	github_url?:  string
}

sections?: [...{
	name:   string
	prefix: string
	title:  string
}]

theme?: {
	dev?: bool
}
