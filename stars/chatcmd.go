// stars/chatcmd.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package stars

import (
	"errors"
	"strings"
)

// ExecuteChatCommand runs a dot command typed in the CRC-style chat box
// against the most recent scope context.
func (sp *Scope) ExecuteChatCommand(text string) (string, error) {
	if !sp.hasLastCtx {
		return "", errors.New("NO ACTIVE STARS DISPLAY")
	}
	text = strings.ToUpper(strings.TrimSpace(text))
	if text == "" {
		return "", nil
	}
	status, err := sp.executeSTARSCommand(&sp.lastCtx, text)
	if err != nil {
		return "", err
	}
	return status.Output, nil
}
