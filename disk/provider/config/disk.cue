// Schema for hex/disk configuration.

default?: string

disks?: [string]: {
	// Driver names are open because a Backend hook supplies any
	// implementation the application wires: local, s3, minio, gcs, or
	// its own. An unset driver defaults to local.
	driver?: string
	root:    string
}
