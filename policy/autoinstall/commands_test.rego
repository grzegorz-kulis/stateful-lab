package main

import rego.v1

test_string_command_allowed if {
	count(deny) == 0 with input as {"autoinstall": {"late-commands": ["grep -qs 'dhcp4: true' /target/etc/netplan/*.yaml"]}}
}

test_list_command_allowed if {
	count(deny) == 0 with input as {"autoinstall": {"early-commands": [["ping", "-c1", "192.168.1.1"]]}}
}

# What an unquoted "grep -qs 'dhcp4: true' ..." parses to.
test_mapping_command_rejected if {
	count(deny) == 1 with input as {"autoinstall": {"late-commands": [{"grep -qs 'dhcp4": "true' /target/etc/netplan/*.yaml"}]}}
}
