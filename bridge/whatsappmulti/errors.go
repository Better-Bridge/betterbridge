package bwhatsapp

import "errors"

var (
	errBadMessageID     = errors.New("MessageID does not match format of {senderJID}:{messageID}")
	errNoNumber         = errors.New("whatsapp's telephone number need to be configured")
	errGroupByName      = errors.New("please specify group's JID from the list above instead of the name")
	errGroupNameChanges = errors.New("group name might change")
	errGroupAmbiguous   = errors.New("there is more than one group with that name")
	errNotFileInfo      = errors.New("message attachment is not a file")
)
