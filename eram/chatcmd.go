// eram/chatcmd.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package eram

import (
	"errors"
	"strings"
)

// ExecuteChatCommand runs a dot command typed in the CRC-style chat box
// against the most recent scope context.
func (ep *Scope) ExecuteChatCommand(text string) (string, error) {
	if !ep.hasLastCtx {
		return "", errors.New("NO ACTIVE ERAM DISPLAY")
	}
	text = strings.ToUpper(strings.TrimSpace(text))
	if text == "" {
		return "", nil
	}
	status, err, handled := ep.tryExecuteUserCommand(&ep.lastCtx, text, nil, nil)
	if err != nil {
		return "", err
	}
	if !handled {
		return "", errors.New("UNKNOWN COMMAND")
	}
	var parts []string
	if len(status.feedbackArea) > 0 {
		parts = append(parts, strings.Join(status.feedbackArea, " "))
	}
	if len(status.responseArea) > 0 {
		parts = append(parts, strings.Join(status.responseArea, " "))
	}
	return strings.Join(parts, "\n"), nil
}
