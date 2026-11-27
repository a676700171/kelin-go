package httpapp

// engine is published only after the public registrar installed every route.
func (r *NativeWAPLinkFrontend) IndexRegistered() bool {
	return r != nil && r.engine != nil
}
