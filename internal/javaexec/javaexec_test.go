package javaexec

import "testing"

func TestParse(t *testing.T) {
	const normal = "openjdk version \"21.0.5\" 2024-10-15 LTS\nOpenJDK Runtime Environment Temurin-21.0.5+11\n"
	cases := map[string]struct{ line, version string }{
		normal: {`openjdk version "21.0.5" 2024-10-15 LTS`, "21.0.5"},
		"Picked up JAVA_TOOL_OPTIONS: -Xmx1g\r\n" + normal: {`openjdk version "21.0.5" 2024-10-15 LTS`, "21.0.5"},
		"outra coisa\nsem versão":                          {"outra coisa", ""},
		"":                                                 {"", ""},
	}
	for in, want := range cases {
		line, version := parse(in)
		if line != want.line || version != want.version {
			t.Errorf("parse(%q) = %q, %q; quer %q, %q", in, line, version, want.line, want.version)
		}
	}
}
