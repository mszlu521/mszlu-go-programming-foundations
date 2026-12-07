package main

import "testing"

func TestSplitCommandEmptyTitle(t *testing.T) {
	for _, line := range []string{"add", "add   "} {
		command, argument, hasArgument := splitCommand(line)
		if command != "add" || argument != "" || hasArgument {
			t.Fatalf("input=%q got (%q, %q, %v)", line, command, argument, hasArgument)
		}
	}
}

func TestSplitCommand(t *testing.T) {
	cases := []struct {
		name, input, command, argument string
		hasArgument                    bool
	}{
		{name: "command and title", input: "add 复习网络", command: "add", argument: "复习网络", hasArgument: true},
		{name: "command only", input: "list", command: "list"},
		{name: "trim surrounding spaces", input: "  add 复习网络  ", command: "add", argument: "复习网络", hasArgument: true},
		{name: "blank line", input: "   "},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			command, argument, hasArgument := splitCommand(test.input)
			if command != test.command || argument != test.argument || hasArgument != test.hasArgument {
				t.Fatalf("splitCommand(%q) = (%q, %q, %v), want (%q, %q, %v)",
					test.input, command, argument, hasArgument,
					test.command, test.argument, test.hasArgument)
			}
		})
	}
}
