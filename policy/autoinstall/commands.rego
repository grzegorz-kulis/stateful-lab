# Rules for hosts/autoinstall/user-data. The installer only accepts a command
# as a string or a list of strings; anything else aborts the install with
# "Malformed autoinstall". An unquoted ": " inside a command turns it into a
# YAML mapping, which only shows up at install time otherwise.
package main

import rego.v1

command_keys := {"early-commands", "late-commands", "error-commands"}

deny contains msg if {
	some key in command_keys
	some i, cmd in input.autoinstall[key]
	not valid_command(cmd)
	msg := sprintf("autoinstall.%s[%d] is not a command string or list of strings; quote the whole command", [key, i])
}

valid_command(cmd) if is_string(cmd)

valid_command(cmd) if {
	is_array(cmd)
	every part in cmd {
		is_string(part)
	}
}
