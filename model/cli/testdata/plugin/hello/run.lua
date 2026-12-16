local disk = require("disk")
disk.write(cmd.flags().get_string("out"), "hello from plugin")
