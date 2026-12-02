package main

import "time"

const (
	webhookHotkeyOff       = "off"
	deviceMaskRightShift   = 0x00000004
	deviceMaskRightCommand = 0x00000010
	deviceMaskRightOption  = 0x00000040
	deviceMaskRightControl = 0x00002000
	macKeyCodeRightShift   = 60
	macKeyCodeRightCommand = 54
	macKeyCodeRightOption  = 61
	macKeyCodeRightControl = 62
	macKeyCodeF13          = 105
	macKeyCodeF14          = 107
	macKeyCodeF15          = 113
	macKeyCodeF16          = 106
	macKeyCodeF17          = 64
	macKeyCodeF19          = 80
	macKeyCodeF20          = 90
	noWebhookKeyCode       = -1
	webhookKeyEdgeBuffer   = 64
)

const (
	overlayLingersAfterWebhookAccepted = 1500 * time.Millisecond
	overlayLingersAfterWebhookFailed   = 5 * time.Second
)

type webhookHotkey struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	KeyCode            int    `json:"-"`
	DeviceModifierMask uint64 `json:"-"`
}

var webhookHotkeyChoices = []webhookHotkey{
	{ID: webhookHotkeyOff, Title: "Off", KeyCode: noWebhookKeyCode},
	{ID: "right_option", Title: "Right Option ⌥", KeyCode: macKeyCodeRightOption, DeviceModifierMask: deviceMaskRightOption},
	{ID: "right_command", Title: "Right Command ⌘", KeyCode: macKeyCodeRightCommand, DeviceModifierMask: deviceMaskRightCommand},
	{ID: "right_control", Title: "Right Control ⌃", KeyCode: macKeyCodeRightControl, DeviceModifierMask: deviceMaskRightControl},
	{ID: "right_shift", Title: "Right Shift ⇧", KeyCode: macKeyCodeRightShift, DeviceModifierMask: deviceMaskRightShift},
	{ID: "f13", Title: "F13", KeyCode: macKeyCodeF13},
	{ID: "f14", Title: "F14", KeyCode: macKeyCodeF14},
	{ID: "f15", Title: "F15", KeyCode: macKeyCodeF15},
	{ID: "f16", Title: "F16", KeyCode: macKeyCodeF16},
	{ID: "f17", Title: "F17", KeyCode: macKeyCodeF17},
	{ID: "f19", Title: "F19", KeyCode: macKeyCodeF19},
	{ID: "f20", Title: "F20", KeyCode: macKeyCodeF20},
}

func webhookHotkeyByID(id string) webhookHotkey {
	for _, choice := range webhookHotkeyChoices {
		if choice.ID == id {
			return choice
		}
	}
	return webhookHotkeyChoices[0]
}
