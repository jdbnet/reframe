// Copyright (C) 2026 JDB-NET Limited
// SPDX-License-Identifier: GPL-3.0-or-later

package encoder

import "strings"

// ShlexSplit splits a flag string on whitespace, keeping quoted sections together.
func ShlexSplit(s string) []string {
	var out []string
	var b strings.Builder
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			b.WriteByte(c)
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if c == ' ' || c == '\t' {
			if b.Len() > 0 {
				out = append(out, b.String())
				b.Reset()
			}
			continue
		}
		b.WriteByte(c)
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}

func hasFlagToken(flags, token string) bool {
	for _, tok := range ShlexSplit(flags) {
		if tok == token || strings.HasPrefix(tok, token+"=") {
			return true
		}
	}
	return false
}
