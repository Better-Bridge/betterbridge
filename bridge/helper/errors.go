package helper

import "errors"

var (
	errBlacklisted  = errors.New("matching blacklist")
	errFileTooLarge = errors.New("file too large to download")
)
