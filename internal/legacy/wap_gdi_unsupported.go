//go:build !windows || !amd64

package legacy

func NewWAPGDIBackend() (WAPGDIBackend, error) {
	return nil, wapGDIPending("native GDI+ backend is currently Windows amd64 only")
}
