// Schema for hex/site configuration.

title?:       string
description?: string
github_url?:  string

sections?: [...{
	name:   string
	prefix: string
	title:  string
}]

redirects?: [...{
	from: string
	to:   string
}]

api?: {
	spec?: string
}

markdown?: {
	gfm?:             bool
	footnotes?:       bool
	definition_list?: bool
	typographer?:     bool
	linkify?:         bool
	highlight?:       bool
	unsafe?:          bool
}

search?: {
	index_budget?: int
}
