package birc

import "errors"

var errSASLAndClientCert = errors.New("you can't enable SASL and TLSClientCertificate at the same time")
