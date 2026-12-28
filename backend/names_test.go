package main

import "testing"

func TestCleanChannelName(t *testing.T) {
	tests := []struct {
		input string
		want  string
		valid bool
	}{
		{"#General", "general", true},
		{"room_2", "room_2", true},
		{"a-channel", "a-channel", true},
		{"", "", false},
		{"#-bad", "", false},
		{"two words", "", false},
		{"a", "a", true},
	}
	for _, test := range tests {
		got, err := cleanChannelName(test.input)
		if (err == nil) != test.valid || got != test.want {
			t.Errorf("cleanChannelName(%q) = %q, %v; want %q, valid=%v",
				test.input, got, err, test.want, test.valid)
		}
	}
}

func TestValidateNick(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
		valid bool
	}{
		{"MyNick", "mynick", true},
		{"#guest_1", "guest_1", true},
		{"", "", false},
		{"no spaces", "", false},
		{"way-too-long-nickname-name", "", false},
	} {
		got, err := validateNick(test.input)
		if (err == nil) != test.valid || got != test.want {
			t.Errorf("validateNick(%q) = %q, %v; want %q, valid=%v",
				test.input, got, err, test.want, test.valid)
		}
	}
}
