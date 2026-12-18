package infomaniakdav

import "github.com/castrowithcee/qatlas-connect/internal/provider/dav"

// server binds the shared DAV client to this provider's name and its one origin.
var server = dav.Server{Name: "Infomaniak", Origin: origin}
