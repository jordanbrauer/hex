// Schema for hex/disk configuration.

default?: string

disks?: [string]: {
	driver?: "local"
	root:    string
}
